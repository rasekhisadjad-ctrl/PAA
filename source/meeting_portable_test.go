package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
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

func TestOfflineVoiceSelection(t *testing.T) {
	root := t.TempDir()
	cache := t.TempDir()
	f := speechFile{"https://example.invalid/speech.onnx", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", 3}
	if os.Mkdir(filepath.Join(root, "voices"), 0700) != nil {
		t.Fatal("voices")
	}
	for _, dir := range []string{cache, filepath.Join(root, "voices")} {
		for _, name := range []string{"speech.onnx", "speech.onnx.json"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("abc"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	p := filepath.Join(root, "voices", "speech.onnx")
	if voicePair(cache, root, f, f) != p {
		t.Fatal("portable pair not selected")
	}
	if err := os.WriteFile(p+".json", []byte("xyz"), 0600); err != nil {
		t.Fatal(err)
	}
	if voicePair(cache, root, f, f) != filepath.Join(cache, "speech.onnx") {
		t.Fatal("damaged config not rejected")
	}
	if voicePair("", root, f, f) != "" {
		t.Fatal("unverified pair")
	}
}

func TestPortableWindowsVoices(t *testing.T) {
	if os.Getenv("PAA_TEST_PORTABLE_VOICES") != "1" {
		t.Skip("separate Windows voice job")
	}
	root := t.TempDir()
	a, tok := meetingFixture(t)
	a.root = root
	t.Setenv("LOCALAPPDATA", t.TempDir())
	for _, key := range []string{"PAA_PIPER_BIN", "PAA_VITS_PYTHON"} {
		t.Setenv(key, "")
	}
	out := os.Getenv("PAA_SPEECH_FIXTURE_OUT")
	if out != "" {
		if !filepath.IsAbs(out) {
			t.Fatal("absolute fixture directory required")
		}
		if err := os.MkdirAll(out, 0700); err != nil {
			t.Fatal(err)
		}
	}
	defer clearSpeechRuntime()
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Minute)
	defer cancel()
	t.Setenv("PAA_WHISPER_BIN", "")
	t.Setenv("PAA_WHISPER_MODEL", "")
	dir, err := speechCache()
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"fa", "en"} {
		for _, dictation := range []bool{false, true} {
			want := len(voiceSets[lang]) + 1
			if dictation {
				want = 2
			}
			for attempt := 0; attempt < 2; attempt++ {
				payload, _ := json.Marshal(map[string]any{"install": true, "locale": lang, "dictation": dictation})
				r := httptest.NewRequest("POST", "/api/meetings/voice/setup", bytes.NewReader(payload)).WithContext(ctx)
				r.RemoteAddr = "127.0.0.1:1234"
				r.Header.Set("Authorization", "Bearer "+tok)
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("Accept", "application/x-ndjson")
				w := httptest.NewRecorder()
				a.routes().ServeHTTP(w, r)
				if w.Code != 200 {
					t.Fatal("setup", lang, dictation, w.Code)
				}
				var last speechProgress
				streamed, cached := false, 0
				decoder := json.NewDecoder(w.Body)
				for {
					var p speechProgress
					if err := decoder.Decode(&p); err == io.EOF {
						break
					} else if err != nil {
						t.Fatal(err)
					}
					if p.Stage == "download" && p.Bytes > last.Bytes && p.Bytes < p.Total {
						streamed = true
					}
					if p.Stage == "cached" {
						cached++
					}
					last = p
				}
				if last.Stage != "ready" || last.Count != want || last.Bytes != last.Total || last.Total <= 0 || (attempt == 0 && !streamed) || (attempt == 1 && (streamed || cached != want)) {
					t.Fatal("setup progress", lang, dictation, attempt, last.Stage, last.Code, last.Status, cached)
				}
			}
			t.Log("verified installation and cached reuse", lang, "dictation", dictation)
		}
		for _, role := range []string{"chair", "arch"} {
			line := "سلام، روزتون بخیر. صدای جلسه رو می‌شنوید؟"
			if lang == "en" {
				line = "Hello, can you hear this meeting?"
			}
			input, _ := json.Marshal(map[string]string{"role": role, "locale": lang, "text": line})
			code, data := dsReq(t, a, "POST", "/api/meetings/voice", tok, string(input))
			if code != 200 {
				t.Fatal("voice endpoint", code, lang, role)
			}
			if out != "" {
				if err := os.WriteFile(filepath.Join(out, lang+"-"+role+".wav"), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if len(data) < 16000 || !bytes.HasPrefix(data, []byte("RIFF")) || bytes.Count(data, []byte{0}) > len(data)*95/100 {
				t.Fatal("invalid voice")
			}
			t.Log(lang, role, len(data))
			if role == "chair" {
				// Exercise recognition using only a synthetic mono 16-bit fixture.
				rate := int(binary.LittleEndian.Uint32(data[24:]))
				if rate < 8000 || rate > 48000 || data[34] != 16 || data[22] != 1 {
					t.Fatal("unexpected wav")
				}
				var pcm bytes.Buffer
				for i := 0; ; i++ {
					offset := 44 + 2*(i*rate/16000)
					if offset+2 > len(data) {
						break
					}
					pcm.Write(data[offset : offset+2])
				}
				r := httptest.NewRequest("POST", "/api/meetings/transcribe?lang="+lang, &pcm)
				r.Header.Set("Authorization", "Bearer "+tok)
				r.Header.Set("Content-Type", "application/octet-stream")
				w := httptest.NewRecorder()
				a.routes().ServeHTTP(w, r)
				var transcript struct{ Text string }
				if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &transcript) != nil || len(strings.Fields(transcript.Text)) < 2 {
					t.Error("synthetic dictation", lang, w.Code)
					continue
				}
				if lang == "fa" && (!strings.Contains(transcript.Text, "سلام") || !strings.Contains(transcript.Text, "جلسه")) || lang == "en" && !strings.Contains(strings.ToLower(transcript.Text), "hear") {
					t.Error("fixture keyword missing", lang, transcript.Text)
				}
			}
		}
		if out != "" {
			for _, f := range append([]speechFile{voiceRuntime}, voiceSets[lang]...) {
				name := filepath.Base(f.url)
				dst := filepath.Join(out, name)
				if f.valid(dst) {
					continue
				}
				b, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil || os.WriteFile(dst, b, 0600) != nil || !f.valid(dst) {
					t.Fatal("invalid fixture", name)
				}
			}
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

func TestDictationPack(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("PAA_WHISPER_BIN", "")
	t.Setenv("PAA_WHISPER_MODEL", "")
	root, dir := t.TempDir(), t.TempDir()
	if _, _, err := prepareDictation(root, dir, "fa"); err == nil {
		t.Fatal("missing pack accepted")
	}
	t.Setenv("PAA_WHISPER_BIN", filepath.Join(root, "engine"))
	if _, _, err := prepareDictation(root, dir, "fa"); err == nil {
		t.Fatal("partial override")
	}
	t.Setenv("PAA_WHISPER_MODEL", filepath.Join(root, "model"))
	if bin, model, err := prepareDictation(root, dir, "fa"); err != nil || bin != os.Getenv("PAA_WHISPER_BIN") || model != os.Getenv("PAA_WHISPER_MODEL") {
		t.Fatal("explicit configuration lost")
	}
}
