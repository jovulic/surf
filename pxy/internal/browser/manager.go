package browser

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	slogctx "github.com/veqryn/slog-context"
)

// ProfileConfig represents the custom browser launch and proxy configuration.
// It maps to an isolated browser profile workspace.
type ProfileConfig struct {
	ID          string   `json:"id"`
	ProxyServer string   `json:"proxy_server"`
	Headless    bool     `json:"headless"`
	UserAgent   string   `json:"user_agent"`
	ExtraArgs   []string `json:"extra_args"`
}

// BrowserInstance holds metadata and state for an active, running browser process.
type BrowserInstance struct {
	ID         string
	Browser    *Browser
	Port       int
	ProfileDir string
	RefCount   int32
}

// BrowserManager manages a dynamic, thread-safe set of active browser instances.
// It handles on-demand lazy-loading and reference-counted cleanup of browser
// processes associated with unique isolated profiles.
type BrowserManager struct {
	mu        sync.RWMutex
	instances map[string]*BrowserInstance
}

// NewBrowserManager creates a new instance of BrowserManager.
func NewBrowserManager() *BrowserManager {
	return &BrowserManager{
		instances: make(map[string]*BrowserInstance),
	}
}

// GetOrCreate retrieves an active browser instance or launches a new one if not running.
func (bm *BrowserManager) GetOrCreate(ctx context.Context, cfg ProfileConfig) (*BrowserInstance, error) {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	if inst, ok := bm.instances[cfg.ID]; ok {
		atomic.AddInt32(&inst.RefCount, 1)
		slogctx.Info(ctx, "reusing active browser instance", slog.String("id", cfg.ID), slog.Int("ref_count", int(atomic.LoadInt32(&inst.RefCount))))
		return inst, nil
	}

	// Not running, let's find a free port.
	port, err := findFreePort()
	if err != nil {
		return nil, fmt.Errorf("failed to find free port for browser: %w", err)
	}

	// Prepare isolated profile directory.
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.TempDir()
	}
	profileDir := filepath.Join(home, ".config", "surf", "profiles", cfg.ID)
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return nil, fmt.Errorf("failed to create profile directory: %w", err)
	}

	// Construct browser config.
	bCfg, err := DefaultConfig(BrowserCHROME, port)
	if err != nil {
		return nil, err
	}
	if cfg.Headless {
		bCfg, err = bCfg.WithHeadless()
		if err != nil {
			return nil, err
		}
	}
	bCfg.ProxyServer = cfg.ProxyServer

	// Add profile dir parameter to CLI arguments.
	bCfg.Args = append(bCfg.Args, fmt.Sprintf("--user-data-dir=%s", profileDir))
	if cfg.UserAgent != "" {
		bCfg.Args = append(bCfg.Args, fmt.Sprintf("--user-agent=%s", cfg.UserAgent))
	}
	bCfg.Args = append(bCfg.Args, cfg.ExtraArgs...)

	browser, err := NewBrowser(bCfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create browser instance: %w", err)
	}

	slogctx.Info(ctx, "starting browser instance", slog.String("id", cfg.ID), slog.Int("port", port), slog.String("profile_dir", profileDir))
	if err := browser.Start(ctx); err != nil {
		return nil, fmt.Errorf("failed to start browser: %w", err)
	}

	inst := &BrowserInstance{
		ID:         cfg.ID,
		Browser:    browser,
		Port:       port,
		ProfileDir: profileDir,
		RefCount:   1,
	}

	bm.instances[cfg.ID] = inst
	return inst, nil
}

// Release decrements a connection reference. If it reaches 0, the browser is terminated.
func (bm *BrowserManager) Release(ctx context.Context, id string) {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	inst, ok := bm.instances[id]
	if !ok {
		return
	}

	newRef := atomic.AddInt32(&inst.RefCount, -1)
	slogctx.Info(ctx, "released browser instance connection", slog.String("id", id), slog.Int("ref_count", int(newRef)))
	if newRef <= 0 {
		slogctx.Info(ctx, "ref_count hit 0, shutting down browser instance", slog.String("id", id))
		inst.Browser.Shutdown(ctx)
		delete(bm.instances, id)
	}
}

// ShutdownAll gracefully terminates all active browser profiles.
func (bm *BrowserManager) ShutdownAll(ctx context.Context) {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	for id, inst := range bm.instances {
		slogctx.Info(ctx, "shutting down browser instance on exit", slog.String("id", id))
		inst.Browser.Shutdown(ctx)
	}
	bm.instances = make(map[string]*BrowserInstance)
}

// ListActive returns metadata about all currently active profiles.
func (bm *BrowserManager) ListActive() []ProfileConfig {
	bm.mu.RLock()
	defer bm.mu.RUnlock()

	list := make([]ProfileConfig, 0, len(bm.instances))
	for _, inst := range bm.instances {
		list = append(list, ProfileConfig{
			ID: inst.ID,
		})
	}
	return list
}

func findFreePort() (int, error) {
	addr, err := net.ResolveTCPAddr("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	l, err := net.ListenTCP("tcp", addr)
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
