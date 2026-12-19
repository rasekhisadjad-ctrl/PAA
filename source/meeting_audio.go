package main

import (
	"context"
	"encoding/binary"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Input is mono 16 kHz signed little-endian PCM. Never trust a client file name.
func meetingWAV(pcm []byte) []byte {
	data := make([]byte, 44+len(pcm))
	copy(data, "RIFF")
	copy(data[8:], "WAVEfmt ")
	copy(data[36:], "data")
	for i, v := range map[int]int{4: 36 + len(pcm), 16: 16, 24: 16000, 28: 32000, 40: len(pcm)} {
		binary.LittleEndian.PutUint32(data[i:], uint32(v))
	}
	data[20] = 1
	data[22] = 1
	data[32] = 2
	data[34] = 16
	copy(data[44:], pcm)
	return data
}

var meetingMicSlot = make(chan struct{}, 1)

func (a *App) meetingTranscribe(w http.ResponseWriter, r *http.Request, u *User) {
	w.Header().Set("Cache-Control", "no-store")
	lang := r.URL.Query().Get("lang")
	if (lang != "fa" && lang != "en") || r.Header.Get("Content-Type") != "application/octet-stream" || !a.assistantScopeCurrent(bearerToken(r), *u) {
		jsonError(w, 400, "ورودی صدا نامعتبر است")
		return
	}
	bin, model := os.Getenv("PAA_WHISPER_BIN"), os.Getenv("PAA_WHISPER_MODEL")
	if !filepath.IsAbs(bin) || !filepath.IsAbs(model) {
		jsonError(w, 503, "موتور محلی نصب نشده است")
		return
	}
	pcm, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32000*45))
	if err != nil || len(pcm) < 6400 || len(pcm)%2 != 0 {
		jsonError(w, 400, "طول صدا نامعتبر است")
		return
	}
	select {
	case meetingMicSlot <- struct{}{}:
		defer func() { <-meetingMicSlot }()
	default:
		jsonError(w, 429, "پردازش صدا در حال انجام است")
		return
	}
	dir, err := os.MkdirTemp("", "paa-stt-")
	if err != nil {
		jsonError(w, 500, "خطای صدا")
		return
	}
	defer os.RemoveAll(dir)
	input, out := filepath.Join(dir, "input.wav"), filepath.Join(dir, "result")
	if os.WriteFile(input, meetingWAV(pcm), 0600) != nil {
		jsonError(w, 500, "خطای صدا")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-m", model, "-f", input, "-l", lang, "-otxt", "-of", out, "-nt", "-t", "2")
	cmd.Dir = dir
	if cmd.Run() != nil || !a.assistantScopeCurrent(bearerToken(r), *u) {
		jsonError(w, 503, "تبدیل گفتار انجام نشد")
		return
	}
	result, err := os.ReadFile(out + ".txt")
	if err != nil || len(result) > 32000 {
		jsonError(w, 500, "خطای متن")
		return
	}
	jsonWrite(w, 200, map[string]string{"text": assistantLimitText(strings.Join(strings.Fields(string(result)), " "), 4000)})
}

// Renderer operates only on the synthetic role key and the locally synthesized speech.
func renderMeetingClip(parent context.Context, role, dir, input string) string {
	bin := os.Getenv("PAA_AVATAR_RENDERER")
	if !filepath.IsAbs(bin) || meetingNames[role][0] == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	output := filepath.Join(dir, "reply.webm")
	cmd := exec.CommandContext(ctx, bin, role, input, output)
	cmd.Dir = dir
	if cmd.Run() != nil {
		return ""
	}
	st, err := os.Lstat(output)
	if err != nil || !st.Mode().IsRegular() || st.Size() < 128 || st.Size() > 24<<20 {
		return ""
	}
	f, err := os.Open(output)
	if err != nil {
		return ""
	}
	defer f.Close()
	var header [4]byte
	if _, e := io.ReadFull(f, header[:]); e != nil || header != [4]byte{0x1a, 0x45, 0xdf, 0xa3} {
		return ""
	}
	return output
}
