// Package portal provides Wayland VNC desktop proxying, CDP single-page screencast view capabilities, and Templ UI components.
package portal

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/a-h/templ"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/jovulic/surf/pxy/internal/browser"
	"github.com/jovulic/surf/pxy/internal/config"
	"github.com/jovulic/surf/pxy/internal/portal/templates"
	"github.com/jovulic/surf/pxy/internal/portal/vnc"
)

const staticCacheControl = "public, max-age=3600"

//go:embed static
var staticFS embed.FS

// Portal orchestrates the VNC and CDP interactive web interfaces.
type Portal struct {
	conf config.Config
}

// NewPortal initializes a new Portal instance.
func NewPortal(conf config.Config) *Portal {
	return &Portal{
		conf: conf,
	}
}

// ServeDashboard renders the interactive Cockpit dashboard using Templ.
func (p *Portal) ServeDashboard(c *gin.Context, browsers []browser.ProfileConfig, durableProfiles []string) {
	Render(c, http.StatusOK, templates.DashboardPage(browsers, durableProfiles, p.conf.Service.Headless))
}

// ServeSessions renders the active session list fragment for HTMX polling.
func (p *Portal) ServeSessions(c *gin.Context, browsers []browser.ProfileConfig) {
	Render(c, http.StatusOK, templates.SessionsList(browsers))
}

// ServeLogin renders the master secret sign-in page using Templ.
func (p *Portal) ServeLogin(c *gin.Context, errorMsg string, status int) {
	Render(c, status, templates.LoginPage(errorMsg))
}

// ServeCDPViewer serves the standalone CDP viewport screencast viewer.
func (p *Portal) ServeCDPViewer(c *gin.Context) {
	p.serveHTML(c, "static/cdp_viewer.html")
}

// ServeVNCViewer serves the standalone full-desktop VNC viewer.
func (p *Portal) ServeVNCViewer(c *gin.Context) {
	p.serveHTML(c, "static/vnc_viewer.html")
}

// ServeFavicon serves the embedded SVG favicon at /favicon.ico.
func (p *Portal) ServeFavicon(c *gin.Context) {
	data, err := staticFS.ReadFile("static/favicon.svg")
	if err != nil {
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	c.Header("Cache-Control", staticCacheControl)
	c.Data(http.StatusOK, "image/svg+xml", data)
}

// RegisterStaticFS registers the static assets file server on the Gin engine.
func (p *Portal) RegisterStaticFS(router *gin.Engine) {
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	fileServer := http.StripPrefix("/portal/static", http.FileServer(http.FS(sub)))
	handler := func(c *gin.Context) {
		rel := strings.TrimPrefix(path.Clean("/"+c.Param("filepath")), "/")
		if rel != "" && rel != "." {
			if info, statErr := fs.Stat(sub, rel); statErr == nil && !info.IsDir() {
				c.Header("Cache-Control", staticCacheControl)
			}
		}
		fileServer.ServeHTTP(c.Writer, c.Request)
	}
	router.GET("/portal/static/*filepath", handler)
	router.HEAD("/portal/static/*filepath", handler)
}

// Proxy bridges a client WebSocket connection to the local wayvnc server.
func (p *Portal) Proxy(ctx context.Context, wsConn *websocket.Conn) {
	// Default local wayvnc port is 5900.
	vnc.ProxyBridge(ctx, wsConn, "127.0.0.1:5900")
}

// Render writes a Templ component to the Gin response with proper headers.
func Render(c *gin.Context, status int, cmp templ.Component) {
	c.Status(status)
	c.Header("Content-Type", "text/html; charset=utf-8")
	if err := cmp.Render(c.Request.Context(), c.Writer); err != nil {
		_ = c.AbortWithError(http.StatusInternalServerError, err)
	}
}

func (p *Portal) serveHTML(c *gin.Context, filepath string) {
	data, err := staticFS.ReadFile(filepath)
	if err != nil {
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", data)
}
