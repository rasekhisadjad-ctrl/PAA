package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVoiceIntegrity(t *testing.T) {
	dir := t.TempDir()
	f := speechFile{"https://example.invalid/test", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", 3}
	path := filepath.Join(dir, "test")
	if f.valid(path) {
		t.Fatal("missing")
	}
	if os.WriteFile(path, []byte("abc"), 0600) != nil || !f.valid(path) {
		t.Fatal("hash")
	}
	if os.WriteFile(path, []byte("xyz"), 0600) != nil || f.valid(path) {
		t.Fatal("changed bytes")
	}
	if installSpeech(context.Background(), "", dir, "../bad") == nil {
		t.Fatal("unknown language")
	}
}

func TestPortableWindowsVoices(t *testing.T) {
	if os.Getenv("PAA_TEST_PORTABLE_VOICES") != "1" {
		t.Skip("separate Windows voice job")
	}
	dir := t.TempDir()
	defer clearSpeechRuntime()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	for _, lang := range []string{"fa", "en"} {
		var last speechProgress
		streamed := false
		if err := receiveSpeech(ctx, dir, dir, append([]speechFile{voiceRuntime}, voiceSets[lang]...), func(p speechProgress) error {
			if p.Stage == "download" && p.Bytes > last.Bytes && p.Bytes < p.Total {
				streamed = true
			}
			last = p
			return nil
		}); err != nil {
			t.Fatal(lang, last.Code, last.Status)
		}
		if !streamed || last.Stage != "ready" || last.Bytes != last.Total {
			t.Fatal("missing measured speech progress")
		}
		for _, role := range []string{"chair", "arch"} {
			bin, model, err := portableSpeech(dir, lang, role)
			if err != nil {
				t.Fatal(err)
			}
			wav := filepath.Join(dir, lang+role+".wav")
			c := exec.CommandContext(ctx, bin, "--model", model, "--output_file", wav)
			c.Dir = filepath.Dir(bin)
			quietSpeech(c)
			line := "سلام، نتیجه بررسی آماده است."
			if lang == "en" {
				line = "Hello, the review is ready."
			}
			c.Stdin = strings.NewReader(line + "\n")
			if err = c.Run(); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(wav)
			if err != nil || len(data) < 16000 || !bytes.HasPrefix(data, []byte("RIFF")) || bytes.Count(data, []byte{0}) > len(data)*95/100 {
				t.Fatal("invalid voice")
			}
			t.Log(lang, role, len(data))
		}
	}
}

func TestSpeechTransferProgress(t *testing.T) {
	dir := t.TempDir()
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "" {
			t.Error("unexpected authorization")
		}
		io.WriteString(w, "abc")
	}))
	defer server.Close()
	f := speechFile{server.URL + "/sample", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", 3}
	var reports []speechProgress
	report := func(p speechProgress) error { reports = append(reports, p); return nil }
	for i := 0; i < 2; i++ {
		reports = nil
		if e := receiveSpeech(context.Background(), dir, dir, []speechFile{f}, report); e != nil {
			t.Fatal(e)
		}
		if len(reports) < 2 || reports[len(reports)-1].Stage != "ready" || reports[len(reports)-1].Bytes != 3 {
			t.Fatal(reports)
		}
		var last int64
		for _, p := range reports {
			if p.Bytes < last || p.Total != 3 || p.Bytes > p.Total {
				t.Fatal(p)
			}
			last = p.Bytes
		}
	}
	if calls != 1 {
		t.Fatal("verified file fetched twice")
	}
}
func TestSpeechTransferFailure(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		status     int
		body, code string
	}{{403, "secret", "http"}, {200, "ab", "incomplete"}, {200, "xyz", "integrity"}, {200, "abcd", "integrity"}} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); io.WriteString(w, tc.body) }))
		f := speechFile{server.URL + "/sample", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", 3}
		var last speechProgress
		e := receiveSpeech(context.Background(), dir, dir, []speechFile{f}, func(p speechProgress) error { last = p; return nil })
		server.Close()
		if e == nil || last.Stage != "error" || last.Code != tc.code || tc.status == 403 && last.Status != 403 {
			t.Fatal(last)
		}
		if files, _ := os.ReadDir(dir); len(files) > 0 {
			t.Fatal("retained invalid data")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if receiveSpeech(ctx, dir, dir, voiceSets["fa"], func(p speechProgress) error { return nil }) == nil {
		t.Fatal("cancel ignored")
	}
}
func TestSpeechTransferStream(t *testing.T) {
	w := httptest.NewRecorder()
	emit := speechStream(w)
	if emit(speechProgress{Stage: "download", Bytes: 3, Total: 6}) != nil || !w.Flushed {
		t.Fatal("buffered")
	}
	if emit(speechProgress{Stage: "ready", Bytes: 6, Total: 6}) != nil {
		t.Fatal("completion")
	}
	d := json.NewDecoder(w.Body)
	var v speechProgress
	if d.Decode(&v) != nil || v.Bytes != 3 || d.Decode(&v) != nil || v.Stage != "ready" {
		t.Fatal("bad stream")
	}
	if w.Header().Get("Content-Type") != "application/x-ndjson" {
		t.Fatal("content type")
	}
}
