// Package portal provides Wayland VNC desktop proxying and CDP single-page screencast view capabilities.
package portal

import (
	"context"
	"embed"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/jovulic/surf/pxy/internal/config"
	"github.com/jovulic/surf/pxy/internal/portal/vnc"
)

//go:embed static/*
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

// ServeDashboard serves the main launcher and session control dashboard.
func (p *Portal) ServeDashboard(c *gin.Context) {
	p.serveHTML(c, "static/dashboard.html")
}

// ServeCDPViewer serves the standalone CDP viewport screencast viewer.
func (p *Portal) ServeCDPViewer(c *gin.Context) {
	p.serveHTML(c, "static/cdp_viewer.html")
}

// ServeVNCViewer serves the standalone full-desktop VNC viewer.
func (p *Portal) ServeVNCViewer(c *gin.Context) {
	p.serveHTML(c, "static/vnc_viewer.html")
}

// RegisterStaticFS registers the static assets file server on the Gin engine.
func (p *Portal) RegisterStaticFS(router *gin.Engine) {
	router.StaticFS("/portal/static", http.FS(staticFS))
}

// Proxy bridges a client WebSocket connection to the local wayvnc server.
func (p *Portal) Proxy(ctx context.Context, wsConn *websocket.Conn) {
	// Default local wayvnc port is 5900
	vnc.ProxyBridge(ctx, wsConn, "127.0.0.1:5900")
}

func (p *Portal) serveHTML(c *gin.Context, filepath string) {
	data, err := staticFS.ReadFile(filepath)
	if err != nil {
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", data)
}
