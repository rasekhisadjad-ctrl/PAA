package main

import (
	"bytes"
	"context"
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
		if err := installSpeech(ctx, dir, dir, lang); err != nil {
			t.Fatal(lang, err)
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
