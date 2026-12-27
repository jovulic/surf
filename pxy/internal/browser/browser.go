// Package browser provides abstraction for browser management.
package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
	slogctx "github.com/veqryn/slog-context"
)

//go:generate stringer -type=BrowserType -linecomment browser.go
type BrowserType int

const (
	BrowserUNSPECIFIED BrowserType = iota // UNSPECIFIED
	BrowserCHROME                         // CHROME
)

// ParseBrowserType converts a string into a Browser enum.
func ParseBrowserType(s string) BrowserType {
	switch strings.ToLower(s) {
	case "chrome":
		return BrowserCHROME
	default:
		return BrowserUNSPECIFIED
	}
}

type BrowserConfig struct {
	BrowserType BrowserType
	Port        int
	Args        []string
	ProxyServer string
}

func DefaultConfig(browserType BrowserType, port int) (BrowserConfig, error) {
	if port == 0 {
		port = 9222
	}

	var args []string
	switch browserType {
	case BrowserCHROME:
		args = []string{
			"--class=surf-browser",
			"--ozone-platform=wayland",
			"--disable-gpu",
			"--disable-extensions",
			"--disable-background-networking",
			"--disable-default-apps",
			"--disable-renderer-backgrounding",
			"--start-fullscreen",
			"--no-first-run",
			"--no-default-browser-check",
			fmt.Sprintf("--remote-debugging-port=%d", port),
			"--remote-allow-origins=*",
			"--disable-dev-shm-usage",
			"--no-sandbox",
			"--enable-blink-features=BidiBridge",
		}
	case BrowserUNSPECIFIED:
		fallthrough
	default:
		return BrowserConfig{}, fmt.Errorf("unsupported browser type: %v", browserType)
	}

	return BrowserConfig{
		BrowserType: browserType,
		Port:        port,
		Args:        args,
	}, nil
}

func (c BrowserConfig) WithArgs(args ...string) BrowserConfig {
	c.Args = append(c.Args, args...)
	return c
}

func (c BrowserConfig) WithHeadless() (BrowserConfig, error) {
	switch c.BrowserType {
	case BrowserCHROME:
		return c.WithArgs("--headless=new"), nil
	case BrowserUNSPECIFIED:
		fallthrough
	default:
		return BrowserConfig{}, fmt.Errorf("unsupported browser type: %v", c.BrowserType)
	}
}

type Browser struct {
	cmd         *exec.Cmd
	port        int
	browserType BrowserType
	exitCh      chan error
	shutdownMu  sync.Mutex
	shutDown    bool
}

func NewBrowser(cfg BrowserConfig) (*Browser, error) {
	var bin string
	var args []string

	switch cfg.BrowserType {
	case BrowserCHROME:
		bin = "chromium"
	case BrowserUNSPECIFIED:
		fallthrough
	default:
		return nil, fmt.Errorf("unsupported browser type: %v", cfg.BrowserType)
	}

	// Delegate proxy configuration.
	configuredArgs, err := configureProxy(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to configure proxy: %w", err)
	}
	args = configuredArgs

	cmd := exec.Command(bin, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return &Browser{
		cmd:         cmd,
		port:        cfg.Port,
		browserType: cfg.BrowserType,
	}, nil
}

// configureProxy abstracts proxy configuration for Chrome.
func configureProxy(cfg BrowserConfig) ([]string, error) {
	if cfg.ProxyServer == "" {
		return cfg.Args, nil
	}

	_, err := url.Parse(cfg.ProxyServer)
	if err != nil {
		return nil, fmt.Errorf("invalid proxy URL '%s': %w", cfg.ProxyServer, err)
	}

	switch cfg.BrowserType {
	case BrowserCHROME:
		// Chrome expects the proxy server specified via command-line flags.
		return append(cfg.Args, fmt.Sprintf("--proxy-server=%s", cfg.ProxyServer)), nil

	case BrowserUNSPECIFIED:
		fallthrough
	default:
		return nil, fmt.Errorf("unsupported browser type for proxy: %v", cfg.BrowserType)
	}
}

func (m *Browser) Start(ctx context.Context) error {
	if err := m.cmd.Start(); err != nil {
		return fmt.Errorf("failed to start %s: %w", m.cmd.Path, err)
	}

	m.exitCh = make(chan error, 1)
	go func() {
		m.exitCh <- m.cmd.Wait()
		close(m.exitCh)
	}()

	if err := m.waitForReady(ctx); err != nil {
		m.Shutdown(context.Background())
		return err
	}

	return nil
}

func (m *Browser) Shutdown(ctx context.Context) {
	if m.cmd == nil || m.cmd.Process == nil {
		return
	}

	m.shutdownMu.Lock()
	if m.shutDown {
		m.shutdownMu.Unlock()
		return
	}
	m.shutDown = true
	m.shutdownMu.Unlock()

	if m.exitCh != nil {
		select {
		case <-m.exitCh:
			return
		default:
		}
	}

	// Kill the entire process group.
	if pgid, err := syscall.Getpgid(m.cmd.Process.Pid); err == nil {
		if err := syscall.Kill(-pgid, syscall.SIGTERM); err != nil && err != syscall.ESRCH {
			slogctx.Error(ctx, "failed to send SIGTERM to process group", slogctx.Err(err))
		}
	}

	if m.exitCh == nil {
		return
	}

	select {
	case err := <-m.exitCh:
		slogctx.Info(ctx, "browser exited", slogctx.Err(err))
		return
	case <-time.After(3 * time.Second):
	}

	slogctx.Warn(ctx, "browser did not exit gracefully, killing process group")
	if pgid, err := syscall.Getpgid(m.cmd.Process.Pid); err == nil {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
	}

	select {
	case err := <-m.exitCh:
		slogctx.Info(ctx, "browser killed", slogctx.Err(err))
	case <-time.After(2 * time.Second):
		slogctx.Warn(ctx, "timed out waiting for killed browser process group to exit")
	}
}

// Endpoint returns the browser-level WebSocket Debugger URL from /json/version.
func (m *Browser) Endpoint() string {
	switch m.browserType {
	case BrowserCHROME:
		client := &http.Client{Timeout: 5 * time.Second}
		resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/json/version", m.port))
		if err != nil {
			return fmt.Sprintf("ws://127.0.0.1:%d", m.port)
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode != http.StatusOK {
			return fmt.Sprintf("ws://127.0.0.1:%d", m.port)
		}

		var payload struct {
			WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
			return fmt.Sprintf("ws://127.0.0.1:%d", m.port)
		}
		if payload.WebSocketDebuggerURL != "" {
			return payload.WebSocketDebuggerURL
		}

		return fmt.Sprintf("ws://127.0.0.1:%d", m.port)
	case BrowserUNSPECIFIED:
		panic("Endpoint: unspecified browser type")
	default:
		panic(fmt.Sprintf("Endpoint: unsupported browser type: %v", m.browserType))
	}
}

// ProxyWebSocket acts as a transparent, bidirectional WebSocket proxy between
// the public client endpoint (on port 8080) and the browser's dynamic local
// debugging port.
//
// In addition to tunneling connection data, this proxy functions as a critical
// CDP (Chrome DevTools Protocol) middleware. It intercepts destructive
// commands (such as "Browser.close") to prevent client automation frameworks
// (like Playwright, Puppeteer, or Selenium) from killing the shared browser
// process on completion. This preserves the multi-tenant reference-counted
// design of the BrowserManager.
func (m *Browser) ProxyWebSocket(ctx context.Context, clientConn, browserConn *websocket.Conn) {
	errc := make(chan error, 2)
	var clientMu sync.Mutex

	// Client to Browser.
	go func() {
		for {
			mt, message, err := clientConn.ReadMessage()
			if err != nil {
				errc <- err
				return
			}

			// Intercept requests from the client.
			if mt == websocket.TextMessage {
				resp, forward := m.handleClientMessage(message)
				if resp != nil {
					clientMu.Lock()
					_ = clientConn.WriteMessage(mt, resp)
					clientMu.Unlock()
				}
				if !forward {
					continue
				}
			}

			if err := browserConn.WriteMessage(mt, message); err != nil {
				errc <- err
				return
			}
		}
	}()

	// Browser to Client.
	go func() {
		for {
			mt, message, err := browserConn.ReadMessage()
			if err != nil {
				errc <- err
				return
			}

			clientMu.Lock()
			err = clientConn.WriteMessage(mt, message)
			clientMu.Unlock()
			if err != nil {
				errc <- err
				return
			}
		}
	}()

	select {
	case err := <-errc:
		if err != nil && !websocket.IsCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure, websocket.CloseNoStatusReceived) {
			slogctx.Error(ctx, "proxy pipe error", slogctx.Err(err))
		}
	case <-ctx.Done():
		slogctx.Info(ctx, "proxy context canceled", slogctx.Err(ctx.Err()))
	}
}

// handleClientMessage parses client-to-browser text messages and handles CDP command overrides.
//
// Crucially, it intercepts "Browser.close" commands. Instead of forwarding the
// shutdown instruction to Chromium (which would crash the browser for any
// other active concurrent sessions), it blocks the request and replies
// directly to the client with a spoofed JSON-RPC success response. This allows
// the client library to gracefully teardown its connection while the actual
// browser process stays alive, governed solely by the reference counts in
// BrowserManager.
func (m *Browser) handleClientMessage(message []byte) (response []byte, forward bool) {
	var req map[string]any
	if err := json.Unmarshal(message, &req); err != nil {
		return nil, true // not json, just forward
	}

	method, _ := req["method"].(string)

	// Protect against clients shutting down the shared browser.
	if method == "Browser.close" || method == "browser.close" {
		if id, ok := req["id"]; ok {
			fakeResp := map[string]any{
				"id":     id,
				"result": map[string]any{},
			}
			respMsg, _ := json.Marshal(fakeResp)
			return respMsg, false
		}
		return nil, false // block without reply
	}

	return nil, true
}

func (m *Browser) waitForReady(ctx context.Context) error {
	client := &http.Client{Timeout: 2 * time.Second}
	versionURL := fmt.Sprintf("http://127.0.0.1:%d/json/version", m.port)

	checkReady := func() bool {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, versionURL, nil)
		if err != nil {
			return false
		}
		resp, err := client.Do(req)
		if err != nil {
			return false
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return false
		}
		var payload struct {
			WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
			return false
		}
		return payload.WebSocketDebuggerURL != ""
	}

	deadline := time.NewTimer(15 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err, ok := <-m.exitCh:
			if ok {
				return fmt.Errorf("browser exited before becoming ready: %w", err)
			}
			return fmt.Errorf("browser exited before becoming ready")
		default:
		}

		if checkReady() {
			slogctx.Info(ctx, "browser is ready")
			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case err, ok := <-m.exitCh:
			if ok {
				return fmt.Errorf("browser exited before becoming ready: %w", err)
			}
			return fmt.Errorf("browser exited before becoming ready")
		case <-deadline.C:
			return fmt.Errorf("browser timed out waiting to be ready")
		case <-ticker.C:
		}
	}
}
