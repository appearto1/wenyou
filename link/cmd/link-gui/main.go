package main

import (
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"

	"github.com/egoist/mygo"
	"mtsec/link/internal/daemon"
)

// OwlayAI Link native desktop client built purely in Go with github.com/egoist/mygo (CGO_ENABLED=0).
// No WebUI, no browser, no WebView — GPU-drawn native UI with full system tray hide/restore support.
func main() {
	startHidden := flag.Bool("hidden", false, "start minimized to system tray")
	dataDir := flag.String("data", "", "override local link data directory (defaults to ~/.mtsec-link)")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	mygo.App.SetName("OwlayAI Link")
	if !mygo.App.RequestSingleInstanceLock() {
		// Another OwlayAI Link instance is already running (possibly hidden in tray);
		// its OnSecondInstance handler will bring the window to front.
		return
	}

	d, err := daemon.New(*dataDir, os.Getenv("MTSEC_PLUGIN_HOST_URL"), os.Getenv("MTSEC_PLUGIN_HOST_TOKEN"), logger)
	if err != nil {
		logger.Error("failed to initialize OwlayAI Link daemon", "err", err)
		os.Exit(1)
	}

	// Run the headless local AI gateway in the background (NO /ui static WebUI mounted!).
	addr := d.Store.Snapshot().ListenAddr
	go func() {
		if srvErr := d.ListenAndServe(addr); srvErr != nil && !errors.Is(srvErr, http.ErrServerClosed) {
			logger.Error("local link gateway exited with error", "addr", addr, "err", srvErr)
		}
	}()

	app := newLinkApp(d)
	mygo.App.WhenReady(func() {
		app.ready()
		if *startHidden && app.win != nil {
			app.win.Hide()
			app.refreshTray()
		}
	})

	if err := mygo.App.Run(); err != nil {
		logger.Error("OwlayAI Link UI exited with error", "err", err)
		app.shutdownClean()
		os.Exit(1)
	}
	app.shutdownClean()
}
