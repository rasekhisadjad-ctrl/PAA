package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFullPipelineOnActualSourceWithMockAI(t *testing.T) {
	docPath := "/mnt/data/اصلاحیه-مستند درخواست المثنی(3).DOCX"
	swPath := "/mnt/data/CMS_OpenAPI_recovered(1).json"
	if _, err := os.Stat(docPath); err != nil {
		t.Skip("fixture unavailable")
	}
	requests := 0
	withMockResponses(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		var x map[string]any
		if err := json.NewDecoder(r.Body).Decode(&x); err != nil {
			t.Errorf("invalid request: %v", err)
			return
		}
		if _, ok := x["input"].([]any); !ok {
			http.Error(w, "input must be a list", 400)
			return
		}
		// Simulates a full semantic response in every independent chunk.
		writeSSE(w, `{"scenarios":[{"name":"بررسی انتخاب کارت","description":"کاربر کارت موردنظر را براساس شناسه انتخاب می‌کند.","serviceRefs":["SRV-001"],"confidence":0.9}],"businessRules":[{"ruleType":"CONFIG","statement":"تنظیمات تأییدیه در مسیر مربوط فعال باشد.","confidence":0.8}],"dependencies":[]}`)
	})
	root := t.TempDir()
	st, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{store: st, root: root}
	secret, err := a.encryptSecret("mock-API-key")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := parseSwaggerFile(swPath)
	if err != nil {
		t.Fatal(err)
	}
	st.mu.Lock()
	st.state.Swagger = append(st.state.Swagger, SwaggerVersion{ID: 1, TeamID: 1, VersionNo: 1, Filename: filepath.Base(swPath), Path: swPath, EndpointCount: len(snap.Endpoints), IsCurrent: true})
	st.state.Sources = append(st.state.Sources, BusinessSource{ID: 2, BusinessID: 1, SourceType: "API_DOC", VersionNo: 1, Filename: filepath.Base(docPath), Path: docPath, IsCurrent: true})
	st.state.AIConnections = append(st.state.AIConnections, AIConnection{ID: 3, UserID: 1, Mode: "API_KEY", Provider: "OpenAI", Model: "test-model", EncAccess: secret})
	st.state.Runs = append(st.state.Runs, AnalysisRun{ID: 4, BusinessID: 1, TeamID: 1, AIConnectionID: 3, SwaggerVersionID: 1, APIDocSourceID: 2, UserID: 1})
	_ = st.saveLocked()
	st.mu.Unlock()
	a.runAnalysis(4)
	st.mu.RLock()
	run := st.runByIDLocked(4)
	if run == nil {
		st.mu.RUnlock()
		t.Fatal("run disappeared")
	}
	status, stage, docDir := run.Status, run.Stage, run.DocumentationDir
	analysis := run.Analysis
	st.mu.RUnlock()
	if status == "FAILED" || status == "RUNNING" || docDir == "" {
		t.Fatalf("unexpected run %s / %s / %s", status, stage, docDir)
	}
	if requests < 3 {
		t.Fatalf("only %d AI calls; expected split analysis", requests)
	}
	if len(asSlice(analysis["services"])) != 10 {
		t.Fatalf("expected 10 services, got %d", len(asSlice(analysis["services"])))
	}
	if len(asSlice(analysis["scenarios"])) < 12 {
		t.Fatalf("business scenarios missing: %d", len(asSlice(analysis["scenarios"])))
	}
	for _, name := range []string{"00-overview.html", "01-service.html", "10-service.html", "Product_Analysis_Report_4.html", "Product_Analysis_Report_4.docx"} {
		raw, err := os.ReadFile(filepath.Join(docDir, name))
		if err != nil || len(raw) < 100 {
			t.Errorf("missing/empty page %s: %v", name, err)
		}
		if strings.HasSuffix(name, "service.html") && !strings.Contains(string(raw), "پارامترهای خروجی") {
			t.Errorf("service doc incomplete: %s", name)
		}
	}
}
