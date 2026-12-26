package browser

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	slogctx "github.com/veqryn/slog-context"
)

// ProfileConfig represents the custom browser launch and proxy configuration.
// ID identifies the active runtime session, while ProfileID represents the optional durable on-disk profile.
type ProfileConfig struct {
	ID          string   `json:"id"`
	ProfileID   string   `json:"profile_id,omitempty"`
	ProxyServer string   `json:"proxy_server,omitempty"`
	Headless    bool     `json:"headless,omitempty"`
	UserAgent   string   `json:"user_agent,omitempty"`
	ExtraArgs   []string `json:"extra_args,omitempty"`
}

// BrowserInstance holds metadata and state for an active, running browser process.
type BrowserInstance struct {
	ID         string
	ProfileID  string
	Browser    *Browser
	Port       int
	ProfileDir string
	RefCount   int32
	Pinned     bool
	Ephemeral  bool
	Headless   bool
}

// BrowserManager manages a dynamic, thread-safe set of active browser instances.
// It handles on-demand lazy-loading and reference-counted cleanup of browser
// processes associated with unique isolated profiles.
type BrowserManager struct {
	mu          sync.RWMutex
	instances   map[string]*BrowserInstance
	profilesDir string
}

// NewBrowserManager creates a new instance of BrowserManager.
// When profilesDir is empty, durable profiles default to $HOME/.config/surf/profiles.
func NewBrowserManager(profilesDir string) *BrowserManager {
	return &BrowserManager{
		instances:   make(map[string]*BrowserInstance),
		profilesDir: strings.TrimSpace(profilesDir),
	}
}

// ValidateProfilesDir verifies that an explicitly configured durable profiles directory
// is absolute, is a directory (creating it if absent), and is writable.
func (bm *BrowserManager) ValidateProfilesDir() error {
	if bm.profilesDir == "" {
		return nil
	}
	if !filepath.IsAbs(bm.profilesDir) {
		return fmt.Errorf("profiles directory must be an absolute path: %q", bm.profilesDir)
	}

	info, err := os.Stat(bm.profilesDir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("failed to stat profiles directory %q: %w", bm.profilesDir, err)
		}
		if err := os.MkdirAll(bm.profilesDir, 0o700); err != nil {
			return fmt.Errorf("failed to create profiles directory %q: %w", bm.profilesDir, err)
		}
	} else if !info.IsDir() {
		return fmt.Errorf("profiles directory path is not a directory: %q", bm.profilesDir)
	}

	probe, err := os.CreateTemp(bm.profilesDir, ".surf-write-test-*")
	if err != nil {
		return fmt.Errorf("profiles directory %q is not writable: %w", bm.profilesDir, err)
	}
	probeName := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probeName)
	return nil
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

	// Guard against active profile collisions: two concurrent sessions cannot bind to the same durable profile.
	if cfg.ProfileID != "" {
		for _, existing := range bm.instances {
			if existing.ProfileID == cfg.ProfileID && existing.ID != cfg.ID {
				return nil, fmt.Errorf("profile %q is already in use by active session %q", cfg.ProfileID, existing.ID)
			}
		}
	}

	// Not running, let's find a free port.
	port, err := findFreePort()
	if err != nil {
		return nil, fmt.Errorf("failed to find free port for browser: %w", err)
	}

	// Prepare profile directory:
	// - Ephemeral by default: placed under os.TempDir() (e.g. /tmp/surf-ephemeral-{session_id}) to avoid
	//   disk bloat and leverage tmpfs. Cleaned up immediately when the session ends.
	// - Durable by intention: when a ProfileID is explicitly specified, persistent state is preserved
	//   under profilesDir/{ProfileID} when configured, defaulting to ~/.config/surf/profiles/{ProfileID}.
	var profileDir string
	isEphemeral := cfg.ProfileID == ""
	if isEphemeral {
		profileDir = filepath.Join(os.TempDir(), "surf-ephemeral-"+cfg.ID)
	} else {
		baseDir, err := bm.durableProfilesDir()
		if err != nil {
			return nil, err
		}
		profileDir = filepath.Join(baseDir, cfg.ProfileID)
	}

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

	slogctx.Info(ctx, "starting browser instance", slog.String("id", cfg.ID), slog.String("profile_id", cfg.ProfileID), slog.Int("port", port), slog.String("profile_dir", profileDir), slog.Bool("ephemeral", isEphemeral))
	if err := browser.Start(ctx); err != nil {
		return nil, fmt.Errorf("failed to start browser: %w", err)
	}

	inst := &BrowserInstance{
		ID:         cfg.ID,
		ProfileID:  cfg.ProfileID,
		Browser:    browser,
		Port:       port,
		ProfileDir: profileDir,
		RefCount:   1,
		Ephemeral:  isEphemeral,
		Headless:   cfg.Headless,
	}

	bm.instances[cfg.ID] = inst
	return inst, nil
}

// Launch starts a browser instance and marks it Pinned so it stays running for interactive dashboard control.
func (bm *BrowserManager) Launch(ctx context.Context, cfg ProfileConfig) (*BrowserInstance, error) {
	bm.mu.Lock()
	if inst, ok := bm.instances[cfg.ID]; ok {
		inst.Pinned = true
		bm.mu.Unlock()
		return inst, nil
	}
	bm.mu.Unlock()

	inst, err := bm.GetOrCreate(ctx, cfg)
	if err != nil {
		return nil, err
	}

	bm.mu.Lock()
	inst.Pinned = true
	atomic.AddInt32(&inst.RefCount, -1)
	bm.mu.Unlock()

	return inst, nil
}

// Release decrements a connection reference. If it reaches 0 and is not pinned, the browser is terminated.
func (bm *BrowserManager) Release(ctx context.Context, id string) {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	inst, ok := bm.instances[id]
	if !ok {
		return
	}

	newRef := atomic.AddInt32(&inst.RefCount, -1)
	slogctx.Info(ctx, "released browser instance connection", slog.String("id", id), slog.Int("ref_count", int(newRef)), slog.Bool("pinned", inst.Pinned))
	if newRef <= 0 && !inst.Pinned {
		slogctx.Info(ctx, "ref_count hit 0 on unpinned instance, shutting down", slog.String("id", id))
		inst.Browser.Shutdown(ctx)
		if inst.Ephemeral {
			_ = os.RemoveAll(inst.ProfileDir)
		}
		delete(bm.instances, id)
	}
}

// Terminate immediately shuts down and cleans up an active browser profile.
func (bm *BrowserManager) Terminate(ctx context.Context, id string) {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	inst, ok := bm.instances[id]
	if !ok {
		return
	}

	slogctx.Info(ctx, "explicitly terminating browser instance", slog.String("id", id))
	inst.Browser.Shutdown(ctx)
	if inst.Ephemeral {
		_ = os.RemoveAll(inst.ProfileDir)
	}
	delete(bm.instances, id)
}

// ShutdownAll gracefully terminates all active browser profiles.
func (bm *BrowserManager) ShutdownAll(ctx context.Context) {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	for id, inst := range bm.instances {
		slogctx.Info(ctx, "shutting down browser instance on exit", slog.String("id", id))
		inst.Browser.Shutdown(ctx)
		if inst.Ephemeral {
			_ = os.RemoveAll(inst.ProfileDir)
		}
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
			ID:        inst.ID,
			ProfileID: inst.ProfileID,
			Headless:  inst.Headless,
		})
	}
	return list
}

// ListDurableProfiles returns the names of all persistent profiles saved on disk.
func (bm *BrowserManager) ListDurableProfiles(ctx context.Context) []string {
	baseDir, err := bm.durableProfilesDir()
	if err != nil {
		slogctx.Warn(ctx, "failed to resolve durable profiles directory", slogctx.Err(err))
		return []string{}
	}
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			slogctx.Warn(ctx, "failed to read durable profiles directory", slog.String("dir", baseDir), slogctx.Err(err))
		}
		return []string{}
	}

	var profiles []string
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			profiles = append(profiles, entry.Name())
		}
	}
	sort.Strings(profiles)
	return profiles
}

func (bm *BrowserManager) durableProfilesDir() (string, error) {
	if bm.profilesDir != "" {
		return bm.profilesDir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to resolve home directory for durable profiles: %w", err)
	}
	if home == "" {
		return "", errors.New("home directory is empty for durable profiles")
	}
	return filepath.Join(home, ".config", "surf", "profiles"), nil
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
