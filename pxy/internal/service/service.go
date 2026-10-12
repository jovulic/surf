// Package service defines HTTP and WebSocket handlers for the Portal Proxy.
package service

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/jovulic/surf/pxy/internal/browser"
	"github.com/jovulic/surf/pxy/internal/metrics"
	"github.com/jovulic/surf/pxy/internal/portal"
	slogctx "github.com/veqryn/slog-context"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type Service struct {
	browserMgr *browser.BrowserManager
	portal     *portal.Portal
}

// NewService initializes a new Service instance.
func NewService(b *browser.BrowserManager, p *portal.Portal) *Service {
	return &Service{
		browserMgr: b,
		portal:     p,
	}
}

// ServeDashboard serves the main launcher and session control dashboard by
// delegating to the portal package.
func (h *Service) ServeDashboard(c *gin.Context) {
	h.portal.ServeDashboard(c)
}

// ServeCDPViewer serves the standalone CDP viewport screencast viewer by
// delegating to the portal package.
func (h *Service) ServeCDPViewer(c *gin.Context) {
	h.portal.ServeCDPViewer(c)
}

// ServeVNCViewer serves the standalone full-desktop VNC viewer by delegating
// to the portal package.
func (h *Service) ServeVNCViewer(c *gin.Context) {
	h.portal.ServeVNCViewer(c)
}

// Health is the liveness and readiness probe endpoint.
func (h *Service) Health(c *gin.Context) {
	c.String(http.StatusOK, "OK\n")
}

// ListBrowsers lists active browser profiles.
func (h *Service) ListBrowsers(c *gin.Context) {
	active := h.browserMgr.ListActive()
	c.JSON(http.StatusOK, gin.H{
		"browsers": active,
	})
}

// ConnectBrowser handles both dynamic browser initialization and WebSocket
// tunnel proxying.
func (h *Service) ConnectBrowser(c *gin.Context) {
	ctx := c.Request.Context()
	browserID := c.Param("browser_id")
	if browserID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "browser_id cannot be empty"})
		return
	}

	// Parse query configurations for dynamic on-demand initialization.
	headless := c.Query("headless") != "false"
	cfg := browser.ProfileConfig{
		ID:          browserID,
		ProxyServer: c.Query("proxy_server"),
		Headless:    headless,
		UserAgent:   c.Query("user_agent"),
	}
	if extraArgs := c.Query("extra_args"); extraArgs != "" {
		cfg.ExtraArgs = strings.Split(extraArgs, ",")
	}

	// Retrieve running browser or spin up a new isolated instance.
	inst, err := h.browserMgr.GetOrCreate(ctx, cfg)
	if err != nil {
		slogctx.Error(ctx, "failed to get or create browser instance", slogctx.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Ensure the release is triggered on client disconnect.
	defer h.browserMgr.Release(ctx, browserID)

	metrics.ActiveSessions.Inc()
	defer metrics.ActiveSessions.Dec()

	// Upgrade the client connection.
	clientConn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		slogctx.Error(ctx, "failed to upgrade client conn", slog.String("id", browserID), slogctx.Err(err))
		return
	}
	defer func() { _ = clientConn.Close() }()

	// Connect to the isolated browser's local WebSocket.
	browserWS := inst.Browser.Endpoint()
	slogctx.Info(ctx, "dialing browser WebSocket", slog.String("endpoint", browserWS), slog.String("id", browserID))
	chromeConn, _, err := websocket.DefaultDialer.Dial(browserWS, nil)
	if err != nil {
		slogctx.Error(ctx, "failed to dial browser for client", slog.String("id", browserID), slogctx.Err(err))
		return
	}
	defer func() { _ = chromeConn.Close() }()

	// Intercept and proxy.
	inst.Browser.ProxyWebSocket(ctx, clientConn, chromeConn)
}

// ConnectVNC upgrades the client connection and bridges to the container VNC server (wayvnc).
func (h *Service) ConnectVNC(c *gin.Context) {
	ctx := c.Request.Context()
	browserID := c.Param("browser_id")
	if browserID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "browser_id cannot be empty"})
		return
	}

	// Force headful execution for interactive VNC viewing.
	cfg := browser.ProfileConfig{
		ID:          browserID,
		ProxyServer: c.Query("proxy_server"),
		Headless:    false,
		UserAgent:   c.Query("user_agent"),
	}
	if extraArgs := c.Query("extra_args"); extraArgs != "" {
		cfg.ExtraArgs = strings.Split(extraArgs, ",")
	}

	// Spin up or fetch the running browser to ensure container desktop environments are active.
	_, err := h.browserMgr.GetOrCreate(ctx, cfg)
	if err != nil {
		slogctx.Error(ctx, "failed to get or create browser instance for VNC", slog.String("id", browserID), slogctx.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	defer h.browserMgr.Release(ctx, browserID)

	metrics.ActiveSessions.Inc()
	defer metrics.ActiveSessions.Dec()

	// Upgrade the connection.
	clientConn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		slogctx.Error(ctx, "failed to upgrade VNC client conn", slog.String("id", browserID), slogctx.Err(err))
		return
	}
	defer func() { _ = clientConn.Close() }()

	slogctx.Info(ctx, "proxying client VNC websocket to wayvnc", slog.String("id", browserID))
	h.portal.Proxy(ctx, clientConn)
}
