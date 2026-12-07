package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestV2AttachmentInput(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("message", `{"text":"review"}`)
	file, _ := writer.CreateFormFile("files", "sample.txt")
	_, _ = file.Write([]byte("sample contents"))
	_ = writer.Close()
	r := httptest.NewRequest("POST", "/", &body)
	r.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	var message struct{ Text string }
	paths, cleanup, err := readAssistantSend(w, r, t.TempDir(), &message)
	defer cleanup()
	if err != nil || len(paths) != 1 || message.Text != "review" {
		t.Fatalf("%v %v", paths, err)
	}
	input, _ := json.Marshal(assistantTurnInput("review", filepath.Dir(paths[0].Path), paths))
	if !bytes.Contains(input, []byte("sample contents")) {
		t.Fatal("inline document missing")
	}
	if raw, _ := os.ReadFile(paths[0].Path); string(raw) != "sample contents" {
		t.Fatal("missing content")
	}
}

func TestV2BackupLargeRoundTrip(t *testing.T) {
	testV2BackupLarge(t)
}

func TestV2TeamScope(t *testing.T) {
	s, a, token := v190Fixture(t)
	if err := s.selectWorkspace(token, "team", 10); err != nil {
		t.Fatal(err)
	}
	status, _ := dsReq(t, a, "GET", "/api/teams/20", token, "")
	if status != 403 {
		t.Fatalf("cross team %d", status)
	}
	s.mu.Lock()
	s.state.Members = nil
	s.mu.Unlock()
	status, _ = dsReq(t, a, "GET", "/api/assistant/conversations", token, "")
	if status != 403 {
		t.Fatalf("revoked team %d", status)
	}
	status, _ = dsReq(t, a, "POST", "/api/workspaces/select", token, `{"mode":"personal"}`)
	if status != 200 {
		t.Fatalf("recovery to personal %d", status)
	}
}

func TestV2Composer(t *testing.T) {
	css, err := os.ReadFile("web/assistant.css")
	if err != nil || !strings.Contains(string(css), "resize: none") {
		t.Fatal("native resize handle enabled")
	}
}

func testV2BackupLarge(t *testing.T) {
	s, a, token := v190Fixture(t)
	if err := s.sqlite.exec("CREATE TABLE large_backup_fixture(x BLOB)"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 65; i++ {
		if err := s.sqlite.exec("INSERT INTO large_backup_fixture VALUES(zeroblob(8388608))"); err != nil {
			t.Fatal(err)
		}
	}
	type result struct {
		name string
		err  error
	}
	completed := make(chan result, 1)
	go func() { name, err := s.createBackup(); completed <- result{name, err} }()
	// Wait for snapshot creation, then verify a state-backed request during the large backup.
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		paths, _ := filepath.Glob(filepath.Join(s.dataDir, "backups", ".snapshot-*.db"))
		if len(paths) > 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	start := time.Now()
	status, _ := dsReq(t, a, "GET", "/api/teams", token, "")
	if status != 200 || time.Since(start) > 2*time.Second {
		t.Errorf("team HTTP request stalled during snapshot: %d, %v", status, time.Since(start))
	}
	backup := <-completed
	if backup.err != nil {
		t.Fatal(backup.err)
	}
	name := backup.name
	archive, closeArchive, err := openBackupArchive(s.dataDir, filepath.Join(s.dataDir, "backups", name))
	if err != nil {
		t.Fatal(err)
	}
	defer closeArchive()
	restored := filepath.Join(t.TempDir(), "restored")
	if err := os.Mkdir(restored, 0700); err != nil {
		t.Fatal(err)
	}
	for _, f := range archive.File {
		if f.Name != "database/paa.db" {
			continue
		}
		if f.UncompressedSize64 <= 512<<20 {
			t.Fatal("fixture below original limit")
		}
		db, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		read, err := io.Copy(io.Discard, db)
		db.Close()
		if err != nil || uint64(read) != f.UncompressedSize64 {
			t.Fatalf("backup integrity %d %v", read, err)
		}
		if err := restoreBackupZip(restored, archive); err != nil {
			t.Fatal(err)
		}
		dbRestored, err := sqliteOpen(filepath.Join(restored, "paa.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer dbRestored.close()
		if err = dbRestored.exec("SELECT count(*) FROM large_backup_fixture"); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatal("SQLite missing")
}
func TestV2BackupRejectsTampering(t *testing.T) {
	key := make([]byte, 32)
	var encrypted bytes.Buffer
	if err := writeBackupStream(&encrypted, strings.NewReader("backup payload"), key); err != nil {
		t.Fatal(err)
	}
	data := encrypted.Bytes()[len(backupStreamMagic):]
	for _, size := range []int{len(data) - 1, 0} {
		if err := readBackupStream(io.Discard, bytes.NewReader(data[:size]), key); err == nil {
			t.Fatal("truncation accepted")
		}
	}
	data[0] ^= 1
	if err := readBackupStream(io.Discard, bytes.NewReader(data), key); err == nil {
		t.Fatal("modified archive ID accepted")
	}
}

func TestV2NativeImage(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("message", `{"text":"image"}`)
	file, _ := writer.CreateFormFile("files", "shot.png")
	if err := png.Encode(file, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	_ = writer.Close()
	r := httptest.NewRequest("POST", "/", &body)
	r.Header.Set("Content-Type", writer.FormDataContentType())
	work := t.TempDir()
	var message struct{ Text string }
	files, cleanup, err := readAssistantSend(httptest.NewRecorder(), r, work, &message)
	defer cleanup()
	if err != nil || len(files) != 1 || !files[0].Image {
		t.Fatalf("image validation: %v", err)
	}
	input := assistantTurnInput("image", work, files)
	if anyMap(input[1])["type"] != "localImage" {
		t.Fatal("no native image input")
	}
	cleanup()
	if _, err = os.Stat(files[0].Path); !os.IsNotExist(err) {
		t.Fatal("temporary attachment retained")
	}
}
