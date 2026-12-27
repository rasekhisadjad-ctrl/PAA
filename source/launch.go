package main

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"sync"
	"time"
)

// The listener remains owned by this process from startup through normal service.
type launchGate struct {
	mu      sync.RWMutex
	handler http.Handler
	label   string
	started time.Time
	once    sync.Once
	visited chan struct{}
}

func newLaunchGate() *launchGate {
	return &launchGate{started: time.Now(), visited: make(chan struct{}), label: "شروع برنامه / Starting"}
}

func (g *launchGate) stage(label string) {
	if g != nil {
		g.mu.Lock()
		g.label = label
		g.mu.Unlock()
		log.Printf("startup +%s %s", time.Since(g.started).Round(time.Millisecond), label)
	}
}

func (g *launchGate) ready(h http.Handler) {
	g.mu.Lock()
	g.handler = h
	g.mu.Unlock()
}

func (g *launchGate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	home := r.Method == http.MethodGet && r.URL.Path == "/"
	if home {
		g.once.Do(func() { close(g.visited) })
	}
	g.mu.RLock()
	h, label := g.handler, g.label
	g.mu.RUnlock()
	if h != nil {
		h.ServeHTTP(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if !home {
		w.Header().Set("Retry-After", "2")
		if r.Method == http.MethodGet && r.URL.Path == "/api/health" {
			jsonWrite(w, 503, map[string]any{"app": "Product Analysis Agent", "version": appVersion, "status": "starting"})
		} else {
			http.Error(w, "Starting", 503)
		}
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	elapsed := int(time.Since(g.started).Seconds())
	fmt.Fprintf(w, `<!doctype html><html lang="fa" dir="rtl"><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><meta http-equiv="refresh" content="2">
<title>PAA %s</title><style>body{background:#082939;color:white;font:18px/1.8 Tahoma,sans-serif;text-align:center;margin:15vh auto;padding:1rem}progress{width:min(90%%,24rem);accent-color:#58d4ad}</style>
<h1>PAA %s</h1><p>%s</p><progress aria-label="راه‌اندازی"></progress>
<p>%d ثانیه گذشته است / Elapsed time in seconds</p>`, appVersion, appVersion, html.EscapeString(label), elapsed)
	if elapsed >= 30 {
		fmt.Fprint(w, `<p>راه‌اندازی طول کشیده است. برنامه را دوباره اجرا نکنید. برای پیگیری، نام مرحله را یادداشت کنید.</p>
<p lang="en" dir="ltr">Startup is taking longer than usual. Note the stage above and avoid starting a second copy.</p>`)
	}
}

func matchingServer(base string) bool {
	client := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Get(base + "/api/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var health struct{ App, Version, Status string }
	if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&health) != nil ||
		health.App != "Product Analysis Agent" || health.Version != appVersion {
		return false
	}
	return (resp.StatusCode == 200 && health.Status == "ok") ||
		(resp.StatusCode == 503 && health.Status == "starting")
}

func browserAcknowledged(visited <-chan struct{}, open func() bool, timeout time.Duration) bool {
	result := make(chan bool, 1)
	go func() { result <- open() }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-visited:
		return true
	case ok := <-result:
		if !ok || visited == nil {
			return ok
		}
	case <-timer.C:
		return false
	}
	select {
	case <-visited:
		return true
	case <-timer.C:
		return false
	}
}

func launchBrowser(base string, visited <-chan struct{}) {
	if !browserAcknowledged(visited, func() bool { return openBrowser(base) }, 8*time.Second) {
		log.Print("startup: browser visit not confirmed")
		fatalUI("باز شدن مرورگر تأیید نشد. آدرس زیر را در مرورگر همین ویندوز باز کنید.\nOpen this address manually in your browser:\n\n" + base)
	}
}
