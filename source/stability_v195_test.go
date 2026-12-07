package main

import (
	"archive/zip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestV195LocalArchiveAutoFont(t *testing.T) {
	dir := t.TempDir()
	in, err := os.Create(filepath.Join(dir, "font-farsi-vazirmatn-ufont.ir_.zip"))
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(in)
	f, e := z.Create("Vazirmatn-VariableFont_wght.ttf")
	if e != nil {
		t.Fatal(e)
	}
	data := append([]byte{0, 1, 0, 0}, make([]byte, 2048)...)
	if _, e = f.Write(data); e != nil {
		t.Fatal(e)
	}
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	if e = in.Close(); e != nil {
		t.Fatal(e)
	}
	dataDir := filepath.Join(dir, "private")
	ensureLocalVazirmatnFont(dataDir, dir)
	if !goodLocalFont(filepath.Join(dataDir, "assets", "Vazirmatn-VariableFont_wght.ttf")) {
		t.Fatal("local font not copied")
	}
	if _, e := os.Stat(filepath.Join(dir, "font-farsi-vazirmatn-ufont.ir_.zip")); e != nil {
		t.Fatal("source archive removed", e)
	}
}

func TestV195WorkspaceChangeDoesNotRequireSQLiteSnapshot(t *testing.T) {
	st := testApp(t, false)
	st.store.mu.Lock()
	st.store.state.Users = append(st.store.state.Users, User{ID: 555, Email: "fast@localhost", Active: true, Role: "ADMIN"})
	token := st.store.createSessionLocked(555)
	st.store.mu.Unlock()
	// Simulate a broken persistent snapshot; selecting a workspace remains local/in-memory.
	if e := st.store.selectWorkspace(token, "personal", 0); e != nil {
		t.Fatal(e)
	}
	usr, ok := st.store.authenticateWorkspaceToken(token, false)
	if !ok || usr.WorkspaceMode != "personal" {
		t.Fatal("session not updated")
	}
}

func TestV195ImageOnlyPDFUsesLocalOCRWhenInstalled(t *testing.T) {
	for _, name := range []string{"pdftoppm", "tesseract"} {
		if _, e := exec.LookPath(name); e != nil {
			t.Skip(name + " unavailable")
		}
	}
	txt, err := extractAPIDocText(filepath.Join("testdata", "scanned-contract-v195.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if len(txt) < 40 || !strings.Contains(txt, "POST /api/v1/accounts") {
		t.Fatalf("OCR lost contract content: %q", txt)
	}
}
