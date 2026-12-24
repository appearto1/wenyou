package ingress

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// mountStandaloneWebUI detects optional prebuilt Portal/Admin static bundles next to the server binary
// (or via MTSEC_PORTAL_DIR / MTSEC_ADMIN_DIR) so standalone release packages work out-of-the-box without Nginx.
func (g *GinServerPlugin) mountStandaloneWebUI(r *gin.Engine) {
	portalDir := resolveStaticDir("MTSEC_PORTAL_DIR", "web-portal")
	if portalDir != "" {
		g.svc.Logger.Info("serving standalone Developer Portal SPA", "dir", portalDir)
		mountSPAFallback(r, portalDir)
	}
}

func (g *GinServerPlugin) startStandaloneAdminUI() {
	if g.svc.Addr == "" {
		return
	}
	adminDir := resolveStaticDir("MTSEC_ADMIN_DIR", "web-admin")
	if adminDir == "" {
		return
	}
	adminAddr := strings.TrimSpace(os.Getenv("MTSEC_ADMIN_UI_ADDR"))
	if adminAddr == "" {
		adminAddr = ":8081"
	}
	// Physically isolated Admin HTTP server sharing the in-process API router for /api/* and /healthz
	handler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/api/") || req.URL.Path == "/healthz" {
			g.engine.ServeHTTP(w, req)
			return
		}
		serveSPAFile(w, req, adminDir)
	})
	g.adminUISrv = &http.Server{
		Addr:              adminAddr,
		Handler:           handler,
		ReadHeaderTimeout: 15 * time.Second,
		WriteTimeout:      0,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		g.svc.Logger.Info("serving standalone Operations Admin SPA", "addr", adminAddr, "dir", adminDir)
		if err := g.adminUISrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			g.svc.Logger.Error("admin UI server error", "err", err)
		}
	}()
}

func (g *GinServerPlugin) stopStandaloneAdminUI(ctx context.Context) {
	if g.adminUISrv != nil {
		_ = g.adminUISrv.Shutdown(ctx)
	}
}

func resolveStaticDir(envKey, defaultRel string) string {
	candidates := []string{}
	if v := strings.TrimSpace(os.Getenv(envKey)); v != "" {
		candidates = append(candidates, v)
	}
	candidates = append(candidates, defaultRel)
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), defaultRel))
	}
	for _, dir := range candidates {
		if info, err := os.Stat(filepath.Join(dir, "index.html")); err == nil && !info.IsDir() {
			return dir
		}
	}
	return ""
}

func mountSPAFallback(r *gin.Engine, dir string) {
	r.NoRoute(func(c *gin.Context) {
		p := c.Request.URL.Path
		if strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/v1/") || strings.HasPrefix(p, "/edge/") || strings.HasPrefix(p, "/debug/") {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		serveSPAFile(c.Writer, c.Request, dir)
	})
}

func serveSPAFile(w http.ResponseWriter, r *http.Request, dir string) {
	clean := filepath.Clean("/" + r.URL.Path)
	clean = strings.TrimPrefix(clean, string(filepath.Separator))
	if clean == "" || clean == "." {
		http.ServeFile(w, r, filepath.Join(dir, "index.html"))
		return
	}
	full := filepath.Join(dir, clean)
	if info, err := os.Stat(full); err == nil && !info.IsDir() {
		http.ServeFile(w, r, full)
		return
	}
	http.ServeFile(w, r, filepath.Join(dir, "index.html"))
}
