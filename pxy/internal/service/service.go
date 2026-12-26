// Package service defines HTTP and WebSocket handlers for the Portal Proxy.
package service

import (
	"crypto/rand"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/jovulic/surf/pxy/internal/browser"
	"github.com/jovulic/surf/pxy/internal/config"
	"github.com/jovulic/surf/pxy/internal/metrics"
	"github.com/jovulic/surf/pxy/internal/portal"
	slogctx "github.com/veqryn/slog-context"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type Service struct {
	browserMgr         *browser.BrowserManager
	portal             *portal.Portal
	secret             string
	defaultHeadless    bool
	defaultProxyServer string
}

// NewService initializes a new Service instance.
func NewService(b *browser.BrowserManager, p *portal.Portal, conf config.Config) *Service {
	return &Service{
		browserMgr:         b,
		portal:             p,
		secret:             conf.Service.Secret,
		defaultHeadless:    conf.Service.Headless,
		defaultProxyServer: conf.Service.ProxyServer,
	}
}

func hasNonEmptyValue(values []string) bool {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return true
		}
	}
	return false
}

func parseOptionalBool(values []string, fallback bool) (bool, error) {
	for i := len(values) - 1; i >= 0; i-- {
		v := strings.TrimSpace(values[i])
		if v == "" {
			continue
		}
		if strings.EqualFold(v, "on") {
			return true, nil
		}
		return strconv.ParseBool(v)
	}
	return fallback, nil
}

// ServeDashboard serves the main interactive Cockpit dashboard by querying
// active sessions and durable profiles, then delegating rendering to the portal package.
func (h *Service) ServeDashboard(c *gin.Context) {
	active := h.browserMgr.ListActive()
	durable := h.browserMgr.ListDurableProfiles(c.Request.Context())
	h.portal.ServeDashboard(c, active, durable)
}

// ListProfiles returns all saved durable profiles on disk following lightweight Google AIP conventions.
func (h *Service) ListProfiles(c *gin.Context) {
	names := h.browserMgr.ListDurableProfiles(c.Request.Context())
	type ProfileResource struct {
		Name string `json:"name"`
		ID   string `json:"id"`
	}

	resources := make([]ProfileResource, 0, len(names))
	for _, n := range names {
		resources = append(resources, ProfileResource{
			Name: "profiles/" + n,
			ID:   n,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"profiles": resources,
	})
}

// ServeSessions serves the active session list fragment for HTMX polling.
func (h *Service) ServeSessions(c *gin.Context) {
	active := h.browserMgr.ListActive()
	h.portal.ServeSessions(c, active)
}

// ServeLogin serves the sign-in page, redirecting to the cockpit if already authenticated.
func (h *Service) ServeLogin(c *gin.Context) {
	if h.secret != "" {
		if cookie, err := c.Cookie("surf_token"); err == nil && secretMatches(cookie, h.secret) {
			c.Redirect(http.StatusSeeOther, "/")
			return
		}
	}
	h.portal.ServeLogin(c, "", http.StatusOK)
}

// HandleLogin authenticates form submissions and sets the session cookie.
func (h *Service) HandleLogin(c *gin.Context) {
	token := c.PostForm("token")
	if h.secret == "" || secretMatches(token, h.secret) {
		c.SetSameSite(http.SameSiteLaxMode)
		c.SetCookie("surf_token", token, 3600*24*7, "/", "", false, true)
		c.Redirect(http.StatusSeeOther, "/")
		return
	}
	h.portal.ServeLogin(c, "Invalid master secret token. Please check your credentials.", http.StatusUnauthorized)
}

// HandleLogout clears the authentication session cookie and redirects to /login.
func (h *Service) HandleLogout(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie("surf_token", "", -1, "/", "", false, true)
	c.Redirect(http.StatusSeeOther, "/login")
}

// TerminateBrowser terminates an active browser instance by ID.
func (h *Service) TerminateBrowser(c *gin.Context) {
	id := c.Query("id")
	if id == "" {
		id = c.Param("browser_id")
	}
	if id != "" {
		_ = h.browserMgr.Terminate(c.Request.Context(), id)
	}

	if c.GetHeader("HX-Request") != "" {
		active := h.browserMgr.ListActive()
		h.portal.ServeSessions(c, active)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "terminated", "id": id})
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// HandleLaunch explicitly starts a browser session and pins it for interactive dashboard control.
func (h *Service) HandleLaunch(c *gin.Context) {
	ctx := c.Request.Context()
	sessionID := c.PostForm("session_id")
	if sessionID == "" {
		sessionID = c.Query("session_id")
	}
	profileID := c.PostForm("profile_id")
	if profileID == "" {
		profileID = c.Query("profile_id")
	}

	if sessionID == "" {
		b := make([]byte, 2)
		_, _ = rand.Read(b)
		if profileID != "" {
			sessionID = fmt.Sprintf("%s-%x", profileID, b)
		} else {
			sessionID = fmt.Sprintf("session-%x", b)
		}
	}

	headlessValues := c.PostFormArray("headless")
	if !hasNonEmptyValue(headlessValues) {
		headlessValues = c.QueryArray("headless")
	}
	var headlessPtr *bool
	if hasNonEmptyValue(headlessValues) {
		parsed, err := parseOptionalBool(headlessValues, h.defaultHeadless)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("invalid headless value: %v", err)})
			return
		}
		headlessPtr = &parsed
	}

	proxyServer := c.PostForm("proxy_server")
	if proxyServer == "" {
		proxyServer = c.Query("proxy_server")
	}
	userAgent := c.PostForm("user_agent")
	if userAgent == "" {
		userAgent = c.Query("user_agent")
	}

	opts := browser.AcquireOptions{
		ID:                 sessionID,
		ProfileID:          optionalString(profileID),
		ProxyServer:        optionalString(proxyServer),
		Headless:           headlessPtr,
		UserAgent:          optionalString(userAgent),
		DefaultHeadless:    h.defaultHeadless,
		DefaultProxyServer: h.defaultProxyServer,
	}

	_, _, err := h.browserMgr.Launch(ctx, opts)
	if err != nil {
		slogctx.Error(ctx, "failed to launch pinned browser session", slog.String("id", sessionID), slogctx.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.Header("X-Session-ID", sessionID)

	if c.GetHeader("HX-Request") != "" {
		active := h.browserMgr.ListActive()
		h.portal.ServeSessions(c, active)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "launched", "id": sessionID, "profile_id": profileID})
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
	headlessValues := c.QueryArray("headless")
	var headlessPtr *bool
	if hasNonEmptyValue(headlessValues) {
		parsed, err := parseOptionalBool(headlessValues, h.defaultHeadless)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("invalid headless value: %v", err)})
			return
		}
		headlessPtr = &parsed
	}
	opts := browser.AcquireOptions{
		ID:                 browserID,
		ProfileID:          optionalString(c.Query("profile_id")),
		ProxyServer:        optionalString(c.Query("proxy_server")),
		Headless:           headlessPtr,
		UserAgent:          optionalString(c.Query("user_agent")),
		DefaultHeadless:    h.defaultHeadless,
		DefaultProxyServer: h.defaultProxyServer,
	}

	// Retrieve running browser or spin up a new isolated instance.
	inst, err := h.browserMgr.GetOrCreate(ctx, opts)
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
	headful := false
	opts := browser.AcquireOptions{
		ID:                 browserID,
		ProfileID:          optionalString(c.Query("profile_id")),
		ProxyServer:        optionalString(c.Query("proxy_server")),
		Headless:           &headful,
		UserAgent:          optionalString(c.Query("user_agent")),
		DefaultHeadless:    h.defaultHeadless,
		DefaultProxyServer: h.defaultProxyServer,
	}

	// Spin up or fetch the running browser to ensure container desktop environments are active.
	_, err := h.browserMgr.GetOrCreate(ctx, opts)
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
