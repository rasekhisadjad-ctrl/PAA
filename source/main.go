package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Automatic monitoring is a product feature and is enabled in normal startup.
// PAA_SWAGGER_AUTO=0 is an explicit diagnostic override, not the default.
func swaggerAutomaticMonitoringEnabled() bool {
	return strings.TrimSpace(os.Getenv("PAA_SWAGGER_AUTO")) != "0"
}

func main() {
	defer clearSpeechRuntime()
	background := len(os.Args) > 1 && os.Args[1] == "--background"
	addr := strings.TrimSpace(os.Getenv("PAA_BIND"))
	if addr == "" {
		addr = "127.0.0.1:8765"
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		fatalUI(err.Error())
		return
	}
	var gate *launchGate
	var stopped chan error
	// Team hosts still use app.start with its mandatory TLS checks.
	if host == "localhost" || net.ParseIP(host).IsLoopback() {
		listener, bindErr := net.Listen("tcp", addr)
		if bindErr != nil {
			base := "http://" + addr
			if matchingServer(base) {
				if !background {
					launchBrowser(base, nil)
				}
			} else {
				fatalUI("پورت برنامه در دسترس نیست. نسخهٔ قبلی یا برنامهٔ دیگری ممکن است فعال باشد.\nCannot start PAA on " + addr + ". Check for a running instance.\n" + bindErr.Error())
			}
			return
		}
		defer listener.Close()
		addr = listener.Addr().String()
		gate = newLaunchGate()
		stopped = make(chan error, 1)
		srv := &http.Server{Handler: gate, ReadHeaderTimeout: 15 * time.Second}
		go func() { stopped <- srv.Serve(listener) }()
		if !background {
			go launchBrowser("http://"+addr, gate.visited)
		}
	}
	exe, err := os.Executable()
	if err != nil {
		fatalUI(err.Error())
		return
	}
	root := filepath.Dir(exe)
	gate.stage("بررسی و انتقال داده‌ها / Checking local data")
	dataDir, err := preparePersistentData(root)
	if err != nil {
		fatalUI("Data migration failed: " + err.Error())
		return
	}
	gate.stage("بازیابی اطلاعات / Checking pending imports and backups")
	if err := applyPendingLegacyImport(dataDir); err != nil {
		fatalUI("Legacy import stopped safely: " + err.Error())
		return
	}
	pending := filepath.Join(dataDir, ".pending-restore.paabackup")
	if _, readErr := os.Stat(pending); readErr == nil {
		archive, cleanup, e := openBackupArchive(dataDir, pending)
		if e == nil {
			e = restoreBackupZip(dataDir, archive)
		}
		cleanup()
		if e != nil {
			fatalUI("Restore stopped safely: " + e.Error())
			return
		}
		_ = os.Remove(filepath.Join(dataDir, ".pending-restore.paabackup"))
	}
	_ = os.Setenv("PAA_DATA_HOME", dataDir)
	_ = os.Setenv("PAA_SQLITE", "1")
	_ = os.MkdirAll(filepath.Join(dataDir, "logs"), 0700)
	lf, _ := os.OpenFile(filepath.Join(dataDir, "logs", "app.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if lf != nil {
		log.SetOutput(lf)
		defer lf.Close()
	}
	gate.stage("بارگذاری پایگاه داده / Loading SQLite and saved files")
	store, err := NewStore(root)
	if err != nil {
		log.Printf("store init failed: %v", err)
		fatalUI("Data initialization failed: " + err.Error())
		return
	}
	// Each new backend run must request an explicit login. Prior sessions are revoked
	// once at startup; no periodic inactivity expiry is reintroduced.
	store.mu.Lock()
	if len(store.state.Sessions) > 0 {
		store.state.Sessions = nil
		// Only the in-process session table matters; do not rewrite an entire
		// potentially large SQLite snapshot just to revoke previous sessions.
	}
	store.mu.Unlock()
	app := &App{store: store, root: root}
	if gate != nil {
		gate.stage("آماده‌سازی رابط / Preparing interface")
		gate.ready(app.routes())
		gate.stage("آماده / Ready")
	}
	go ensureLocalVazirmatnFont(dataDir, root)
	// Respect the user's per-team monitor Enabled and IntervalSeconds settings.
	// Monitoring is ON by default; only an explicit diagnostic opt-out may pause it.
	if swaggerAutomaticMonitoringEnabled() {
		go app.swaggerMonitorLoop(context.Background())
		log.Print("Swagger automatic monitoring active (per-team schedule; one background check at a time)")
	} else {
		log.Print("Swagger automatic monitoring temporarily paused by explicit PAA_SWAGGER_AUTO=0")
	}
	go app.meetingScheduleLoop()
	go app.autoBackupLoop()
	log.Printf("Product Analysis Agent %s listening on %s", appVersion, addr)
	if gate != nil {
		err = <-stopped
	} else {
		err = app.start(addr)
	}
	if err != nil {
		log.Printf("server stopped: %v", err)
		fatalUI(fmt.Sprintf("Product Analysis Agent could not start:\n%v\n\nSee application data logs app.log", err))
	}
}
