package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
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

// The optional CPU dictation pack is independent of the output voices.
// Extract only the pinned CLI and its companion libraries into a private workdir.
var dictationRuntime = speechFile{"https://github.com/ggml-org/whisper.cpp/releases/download/v1.8.4/whisper-bin-x64.zip", "74f973345cb52ef5ba3ec9e7e7af8e48cc8c71722d1528603b80588a11f82e3e", 4078768}
var dictationModel = speechFile{"https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-base-q5_1.bin", "422f1ae452ade6f30a004d7e5c6a43195e4433bc370bf23fac9cc591f01a8898", 59707625}

var persianDictationModel = speechFile{"https://huggingface.co/armantee/whisper-base-persian-ggml/resolve/main/ggml-base-persian-q8_0.bin", "a8bcb0746be5c9741ba8d1c87c89cccb6fa1452e7878275071f5165a7c43f4a7", 81768602}

func dictationPack(base, lang string) (string, speechFile) {
	dir := filepath.Join(base, "dictation")
	if lang == "fa" {
		return filepath.Join(dir, "fa"), persianDictationModel
	}
	return dir, dictationModel
}

func prepareDictation(root, dir, lang string) (string, string, error) {
	bin, model := os.Getenv("PAA_WHISPER_BIN"), os.Getenv("PAA_WHISPER_MODEL")
	if bin != "" || model != "" {
		if filepath.IsAbs(bin) && filepath.IsAbs(model) {
			return bin, model, nil
		}
		return "", "", badSpeechFile
	}
	if !filepath.IsAbs(root) {
		return "", "", badSpeechFile
	}
	pack, selected := dictationPack(root, lang)
	model = filepath.Join(pack, filepath.Base(selected.url))
	archive := filepath.Join(pack, filepath.Base(dictationRuntime.url))
	valid := false
	if cache, err := speechCache(); err == nil {
		local, _ := dictationPack(cache, lang)
		binPath := filepath.Join(local, filepath.Base(dictationRuntime.url))
		modelPath := filepath.Join(local, filepath.Base(selected.url))
		if dictationRuntime.valid(binPath) && selected.valid(modelPath) {
			archive, model, valid = binPath, modelPath, true
		}
	}
	if !valid && !selected.valid(model) {
		return "", "", badSpeechFile
	}
	f, err := os.Open(archive)
	if err != nil {
		return "", "", badSpeechFile
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, dictationRuntime.size+1))
	digest := sha256.Sum256(data)
	if err != nil || int64(len(data)) != dictationRuntime.size || hex.EncodeToString(digest[:]) != dictationRuntime.digest {
		return "", "", badSpeechFile
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", "", err
	}
	needed := map[string]bool{"whisper-cli.exe": true, "whisper.dll": true, "ggml.dll": true, "ggml-base.dll": true, "ggml-cpu.dll": true}
	for _, entry := range z.File {
		name := strings.TrimPrefix(entry.Name, "Release/")
		if !needed[name] {
			continue
		}
		if err := extractSpeechFile(entry, filepath.Join(dir, name)); err != nil {
			return "", "", err
		}
		delete(needed, name)
	}
	if len(needed) > 0 {
		return "", "", badSpeechFile
	}
	return filepath.Join(dir, "whisper-cli.exe"), model, nil
}

func (a *App) meetingTranscribe(w http.ResponseWriter, r *http.Request, u *User) {
	w.Header().Set("Cache-Control", "no-store")
	lang := r.URL.Query().Get("lang")
	if (lang != "fa" && lang != "en") || r.Header.Get("Content-Type") != "application/octet-stream" || !a.assistantScopeCurrent(bearerToken(r), *u) {
		jsonError(w, 400, "ورودی صدا نامعتبر است")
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
	bin, model, err := prepareDictation(a.root, dir, lang)
	if err != nil {
		jsonError(w, 503, "بستهٔ تشخیص گفتار در دسترس نیست")
		return
	}
	input, out := filepath.Join(dir, "input.wav"), filepath.Join(dir, "result")
	if os.WriteFile(input, meetingWAV(pcm), 0600) != nil {
		jsonError(w, 500, "خطای صدا")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-m", model, "-f", input, "-l", lang, "-otxt", "-of", out, "-nt", "-t", "2")
	cmd.Dir = dir
	quietSpeech(cmd)
	if cmd.Run() != nil || !a.assistantScopeCurrent(bearerToken(r), *u) {
		jsonError(w, 500, "تبدیل گفتار انجام نشد")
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
