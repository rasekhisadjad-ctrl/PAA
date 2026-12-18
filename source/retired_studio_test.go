package main

import (
 "net/http/httptest"
 "os"
 "strings"
 "testing"
)

func TestRetiredStudioHTTP(t *testing.T) {
 a := testApp(t, false)
 h := a.routes()
 for _, p := range []string{"/api/studio", "/api/studio/v2", "/api/studio/v2/settings", "/api/studio/v2/jobs", "/api/studio/generate"} {
  for _, method := range []string{"GET","PUT","POST","PATCH"} {
   w := httptest.NewRecorder()
   h.ServeHTTP(w, httptest.NewRequest(method,p,nil))
   if w.Code != 404 { t.Fatalf("%s %s still registered: %d",method,p,w.Code) }
  }
 }
}
func TestRetiredStudioUI(t *testing.T) {
 for _, file := range []string{"web/app.js","web/index.html","web/analysis_floating.js"} {
  b, err := os.ReadFile(file)
  if err != nil { t.Fatal(err) }
  for _, marker := range []string{"/studio", "dsStartPolling(", "studioHandoffPrompt", "paaProceedDevelopment"} {
   if strings.Contains(string(b),marker) { t.Fatalf("retired %s in %s",marker,file) }
  }
 }
}
func TestRetiredStudioAssistant(t *testing.T) {
 for _, op := range assistantCapabilities() {
  if path, _ := op["path"].(string); strings.Contains(path,"/studio") { t.Fatal(op) }
 }
 for _, p := range []string{"/api/studio/v2/jobs", "/api/studio/generate"} {
  if assistantReadPath.MatchString(p) || assistantWritePath.MatchString(p) { t.Fatal(p) }
  for _, rule := range assistantActionRules {
   if rule.path.MatchString(p) { t.Fatal(p) }
  }
 }
}
