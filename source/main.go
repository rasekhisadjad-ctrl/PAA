package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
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
	// If an instance is already listening, do not initialize SQLite twice.
	existing := http.Client{Timeout: 600 * time.Millisecond}
	if response, pingErr := existing.Get("http://127.0.0.1:8765/api/health"); pingErr == nil {
		defer response.Body.Close()
		if response.StatusCode == 200 {
			// Do not open a stale or unrelated backend when upgrading.
			var health map[string]any
			if json.NewDecoder(response.Body).Decode(&health) == nil && health["app"] == "Product Analysis Agent" && health["version"] == appVersion {
				openBrowser("http://127.0.0.1:8765")
				return
			}
			fatalUI("An older PAA server is running on port 8765. Stop it before opening this release.")
			return
		}
	}
	exe, err := os.Executable()
	if err != nil {
		fatalUI(err.Error())
		return
	}
	root := filepath.Dir(exe)
	dataDir, err := preparePersistentData(root)
	if err != nil {
		fatalUI("Data migration failed: " + err.Error())
		return
	}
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
	ensureLocalVazirmatnFont(dataDir, root)
	_ = os.Setenv("PAA_DATA_HOME", dataDir)
	_ = os.Setenv("PAA_SQLITE", "1")
	_ = os.MkdirAll(filepath.Join(dataDir, "logs"), 0700)
	lf, _ := os.OpenFile(filepath.Join(dataDir, "logs", "app.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if lf != nil {
		log.SetOutput(lf)
		defer lf.Close()
	}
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
	background := len(os.Args) > 1 && os.Args[1] == "--background"
	if background {
		client := http.Client{Timeout: 1500 * time.Millisecond}
		if resp, e := client.Get("http://127.0.0.1:8765/api/health"); e == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return
			}
		}
	}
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
	addr := "127.0.0.1:8765"
	if bind := strings.TrimSpace(os.Getenv("PAA_BIND")); bind != "" {
		addr = bind
	}
	log.Printf("Product Analysis Agent %s starting at http://%s", appVersion, addr)
	if !background {
		go func() {
			for i := 0; i < 30; i++ {
				time.Sleep(250 * time.Millisecond)
				resp, err := http.Get("http://127.0.0.1:8765/api/health")
				if err == nil {
					resp.Body.Close()
					openBrowser("http://127.0.0.1:8765")
					return
				}
			}
		}()
	}
	if err := app.start(addr); err != nil {
		log.Printf("server stopped: %v", err)
		fatalUI(fmt.Sprintf("Product Analysis Agent could not start:\n%v\n\nSee application data logs app.log", err))
	}
}
