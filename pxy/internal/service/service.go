// Package service defines HTTP and WebSocket handlers for the Portal Proxy.
package service

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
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

type browserResource struct {
	Name      string `json:"name"`
	ID        string `json:"id"`
	ProfileID string `json:"profile_id,omitempty"`
	Headless  bool   `json:"headless"`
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

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func generateSessionID(profileID string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	suffix := fmt.Sprintf("-%x", b)
	prefix := profileID
	if prefix == "" {
		prefix = "session"
	}
	maxPrefix := 64 - len(suffix)
	if len(prefix) > maxPrefix {
		prefix = strings.TrimRight(prefix[:maxPrefix], "._-")
	}
	if prefix == "" {
		prefix = "session"
	}
	return prefix + suffix
}

func writeBrowserError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, browser.ErrInvalidID):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, browser.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, browser.ErrProfileInUse), errors.Is(err, browser.ErrSessionConflict):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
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

// DeleteProfile deletes an unused durable Profile directory.
func (h *Service) DeleteProfile(c *gin.Context) {
	profileID := c.Param("profile_id")
	if err := browser.ValidateID(profileID); err != nil {
		writeBrowserError(c, err)
		return
	}
	if err := h.browserMgr.DeleteProfile(c.Request.Context(), profileID); err != nil {
		writeBrowserError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted", "id": profileID})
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

// CreateBrowser creates or pins a Session via POST /v1/browsers and always returns JSON.
func (h *Service) CreateBrowser(c *gin.Context) {
	ctx := c.Request.Context()
	var req struct {
		ID          *string `json:"id"`
		ProfileID   *string `json:"profile_id"`
		ProxyServer *string `json:"proxy_server"`
		UserAgent   *string `json:"user_agent"`
		Headless    *bool   `json:"headless"`
	}
	if c.Request.Body != nil {
		if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("invalid JSON body: %v", err)})
			return
		}
	}

	var profileVal string
	if req.ProfileID != nil && *req.ProfileID != "" {
		if err := browser.ValidateID(*req.ProfileID); err != nil {
			writeBrowserError(c, err)
			return
		}
		profileVal = *req.ProfileID
	}

	var sessionID string
	if req.ID != nil && *req.ID != "" {
		if err := browser.ValidateID(*req.ID); err != nil {
			writeBrowserError(c, err)
			return
		}
		sessionID = *req.ID
	} else {
		sessionID = generateSessionID(profileVal)
	}

	opts := browser.AcquireOptions{
		ID:                 sessionID,
		ProfileID:          req.ProfileID,
		ProxyServer:        req.ProxyServer,
		Headless:           req.Headless,
		UserAgent:          req.UserAgent,
		DefaultHeadless:    h.defaultHeadless,
		DefaultProxyServer: h.defaultProxyServer,
	}

	inst, created, err := h.browserMgr.Launch(ctx, opts)
	if err != nil {
		slogctx.Error(ctx, "failed to create browser session", slog.String("id", sessionID), slogctx.Err(err))
		writeBrowserError(c, err)
		return
	}

	c.Header("X-Session-ID", inst.ID)
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	c.JSON(status, browserResource{
		Name:      "browsers/" + inst.ID,
		ID:        inst.ID,
		ProfileID: inst.ProfileID,
		Headless:  inst.Headless,
	})
}

// GetBrowser returns metadata for one active Session via GET /v1/browsers/:browser_id.
func (h *Service) GetBrowser(c *gin.Context) {
	browserID := c.Param("browser_id")
	if err := browser.ValidateID(browserID); err != nil {
		writeBrowserError(c, err)
		return
	}
	info, ok := h.browserMgr.Get(browserID)
	if !ok {
		writeBrowserError(c, fmt.Errorf("%w: session %q", browser.ErrNotFound, browserID))
		return
	}
	c.JSON(http.StatusOK, browserResource{
		Name:      "browsers/" + info.ID,
		ID:        info.ID,
		ProfileID: info.ProfileID,
		Headless:  info.Headless,
	})
}

// DeleteBrowser terminates an active or starting Session via DELETE /v1/browsers/:browser_id.
// It always returns JSON and returns 404 when the Session does not exist.
func (h *Service) DeleteBrowser(c *gin.Context) {
	browserID := c.Param("browser_id")
	if err := browser.ValidateID(browserID); err != nil {
		writeBrowserError(c, err)
		return
	}
	if err := h.browserMgr.Terminate(c.Request.Context(), browserID); err != nil {
		writeBrowserError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "terminated", "id": browserID})
}

// TerminateBrowser handles POST /portal/terminate idempotently for both HTMX and non-HTMX callers.
func (h *Service) TerminateBrowser(c *gin.Context) {
	id := c.Query("id")
	if id == "" {
		id = c.PostForm("id")
	}
	if id != "" {
		if err := browser.ValidateID(id); err != nil {
			writeBrowserError(c, err)
			return
		}
		if err := h.browserMgr.Terminate(c.Request.Context(), id); err != nil && !errors.Is(err, browser.ErrNotFound) {
			writeBrowserError(c, err)
			return
		}
	}

	if c.GetHeader("HX-Request") != "" {
		active := h.browserMgr.ListActive()
		h.portal.ServeSessions(c, active)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "terminated", "id": id})
}

// HandleLaunch explicitly starts a browser session and pins it for interactive dashboard control.
func (h *Service) HandleLaunch(c *gin.Context) {
	ctx := c.Request.Context()
	profileID := c.PostForm("profile_id")
	if profileID == "" {
		profileID = c.Query("profile_id")
	}
	if profileID != "" {
		if err := browser.ValidateID(profileID); err != nil {
			writeBrowserError(c, err)
			return
		}
	}

	sessionID := c.PostForm("session_id")
	if sessionID == "" {
		sessionID = c.Query("session_id")
	}
	if sessionID != "" {
		if err := browser.ValidateID(sessionID); err != nil {
			writeBrowserError(c, err)
			return
		}
	} else {
		sessionID = generateSessionID(profileID)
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
		writeBrowserError(c, err)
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

// ListBrowsers lists active browser Sessions.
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
	if err := browser.ValidateID(browserID); err != nil {
		writeBrowserError(c, err)
		return
	}
	profileID := c.Query("profile_id")
	if profileID != "" {
		if err := browser.ValidateID(profileID); err != nil {
			writeBrowserError(c, err)
			return
		}
	}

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
		ProfileID:          optionalString(profileID),
		ProxyServer:        optionalString(c.Query("proxy_server")),
		Headless:           headlessPtr,
		UserAgent:          optionalString(c.Query("user_agent")),
		DefaultHeadless:    h.defaultHeadless,
		DefaultProxyServer: h.defaultProxyServer,
	}

	inst, err := h.browserMgr.GetOrCreate(ctx, opts)
	if err != nil {
		slogctx.Error(ctx, "failed to get or create browser instance", slogctx.Err(err))
		writeBrowserError(c, err)
		return
	}

	defer h.browserMgr.Release(ctx, browserID)

	metrics.ActiveSessions.Inc()
	defer metrics.ActiveSessions.Dec()

	clientConn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		slogctx.Error(ctx, "failed to upgrade client conn", slog.String("id", browserID), slogctx.Err(err))
		return
	}
	defer func() { _ = clientConn.Close() }()

	browserWS := inst.Browser.Endpoint()
	slogctx.Info(ctx, "dialing browser WebSocket", slog.String("endpoint", browserWS), slog.String("id", browserID))
	chromeConn, _, err := websocket.DefaultDialer.Dial(browserWS, nil)
	if err != nil {
		slogctx.Error(ctx, "failed to dial browser for client", slog.String("id", browserID), slogctx.Err(err))
		return
	}
	defer func() { _ = chromeConn.Close() }()

	inst.Browser.ProxyWebSocket(ctx, clientConn, chromeConn)
}

// ConnectVNC upgrades the client connection and bridges to the container VNC server (wayvnc).
func (h *Service) ConnectVNC(c *gin.Context) {
	ctx := c.Request.Context()
	browserID := c.Param("browser_id")
	if err := browser.ValidateID(browserID); err != nil {
		writeBrowserError(c, err)
		return
	}
	profileID := c.Query("profile_id")
	if profileID != "" {
		if err := browser.ValidateID(profileID); err != nil {
			writeBrowserError(c, err)
			return
		}
	}

	headful := false
	opts := browser.AcquireOptions{
		ID:                 browserID,
		ProfileID:          optionalString(profileID),
		ProxyServer:        optionalString(c.Query("proxy_server")),
		Headless:           &headful,
		UserAgent:          optionalString(c.Query("user_agent")),
		DefaultHeadless:    h.defaultHeadless,
		DefaultProxyServer: h.defaultProxyServer,
	}

	_, err := h.browserMgr.GetOrCreate(ctx, opts)
	if err != nil {
		slogctx.Error(ctx, "failed to get or create browser instance for VNC", slog.String("id", browserID), slogctx.Err(err))
		writeBrowserError(c, err)
		return
	}

	defer h.browserMgr.Release(ctx, browserID)

	metrics.ActiveSessions.Inc()
	defer metrics.ActiveSessions.Dec()

	clientConn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		slogctx.Error(ctx, "failed to upgrade VNC client conn", slog.String("id", browserID), slogctx.Err(err))
		return
	}
	defer func() { _ = clientConn.Close() }()

	slogctx.Info(ctx, "proxying client VNC websocket to wayvnc", slog.String("id", browserID))
	h.portal.Proxy(ctx, clientConn)
}
