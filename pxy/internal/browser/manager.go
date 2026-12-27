package browser

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	slogctx "github.com/veqryn/slog-context"
)

var (
	// ErrInvalidID indicates a Session or Profile identifier failed allowlist validation.
	ErrInvalidID = errors.New("invalid identifier")
	// ErrNotFound indicates the requested Session or durable Profile does not exist.
	ErrNotFound = errors.New("not found")
	// ErrProfileInUse indicates a durable Profile is currently held by another Session operation.
	ErrProfileInUse = errors.New("profile is already in use")
	// ErrSessionConflict indicates an attach request disagrees with an active or starting Session.
	ErrSessionConflict = errors.New("session parameters conflict with existing instance")

	idPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
)

// ValidateID enforces the safe allowlist for Session and Profile identifiers.
func ValidateID(id string) error {
	if id == "" || strings.Contains(id, "..") || !idPattern.MatchString(id) {
		return fmt.Errorf("%w: %q", ErrInvalidID, id)
	}
	return nil
}

// ProfileConfig represents public metadata for an active browser Session.
type ProfileConfig struct {
	ID        string `json:"id"`
	ProfileID string `json:"profile_id,omitempty"`
	Headless  bool   `json:"headless"`
}

// AcquireOptions describes a Session acquisition request with explicit pointer presence semantics.
// Nil pointer fields are treated as omitted (using Gateway defaults on creation and matching any
// value on attach to an existing Session).
type AcquireOptions struct {
	ID                 string
	ProfileID          *string
	ProxyServer        *string
	Headless           *bool
	UserAgent          *string
	DefaultHeadless    bool
	DefaultProxyServer string
}

// BrowserInstance holds metadata and state for an active, running browser process.
type BrowserInstance struct {
	ID          string
	ProfileID   string
	ProxyServer string
	UserAgent   string
	Browser     *Browser
	Port        int
	ProfileDir  string
	RefCount    int32
	Pinned      bool
	Ephemeral   bool
	Headless    bool
}

type resolvedConfig struct {
	id          string
	profileID   string
	proxyServer string
	userAgent   string
	headless    bool
}

type pendingStart struct {
	cfg           resolvedConfig
	done          chan struct{}
	cancel        context.CancelFunc
	waiters       int
	nonPinWaiters int
	pin           bool
	canceled      bool
	finished      bool
	inst          *BrowserInstance
	err           error
}

// BrowserManager manages a dynamic, thread-safe set of active browser instances.
// It coordinates singleflight non-blocking startups, reference-counted teardown,
// exclusive durable Profile ownership, and safe Profile deletion.
type BrowserManager struct {
	mu          sync.RWMutex
	instances   map[string]*BrowserInstance
	starting    map[string]*pendingStart
	terminating map[string]chan struct{}
	termProf    map[string]chan struct{}
	deleting    map[string]struct{}
	profilesDir string
}

// NewBrowserManager creates a new instance of BrowserManager.
// When profilesDir is empty, durable profiles default to $HOME/.config/surf/profiles.
func NewBrowserManager(profilesDir string) *BrowserManager {
	return &BrowserManager{
		instances:   make(map[string]*BrowserInstance),
		starting:    make(map[string]*pendingStart),
		terminating: make(map[string]chan struct{}),
		termProf:    make(map[string]chan struct{}),
		deleting:    make(map[string]struct{}),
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

// GetOrCreate retrieves a compatible active browser instance or launches a new one.
func (bm *BrowserManager) GetOrCreate(ctx context.Context, opts AcquireOptions) (*BrowserInstance, error) {
	inst, _, err := bm.acquire(ctx, opts, false)
	return inst, err
}

// Launch starts a browser instance and pins it atomically so it stays alive with zero clients.
// It returns created=false without incrementing RefCount when pinning an active or starting Session.
func (bm *BrowserManager) Launch(ctx context.Context, opts AcquireOptions) (*BrowserInstance, bool, error) {
	return bm.acquire(ctx, opts, true)
}

// Get returns metadata for one active Session by ID.
func (bm *BrowserManager) Get(id string) (ProfileConfig, bool) {
	bm.mu.RLock()
	defer bm.mu.RUnlock()

	inst, ok := bm.instances[id]
	if !ok {
		return ProfileConfig{}, false
	}
	return ProfileConfig{
		ID:        inst.ID,
		ProfileID: inst.ProfileID,
		Headless:  inst.Headless,
	}, true
}

// Release decrements a connection reference, clamping at zero on pinned Sessions.
// When an unpinned Session reaches zero, teardown runs outside bm.mu.
func (bm *BrowserManager) Release(ctx context.Context, id string) {
	bm.mu.Lock()
	inst, ok := bm.instances[id]
	if !ok {
		bm.mu.Unlock()
		return
	}

	cur := atomic.LoadInt32(&inst.RefCount)
	var newRef int32
	if cur > 0 {
		newRef = atomic.AddInt32(&inst.RefCount, -1)
	}
	slogctx.Info(ctx, "released browser instance connection", slog.String("id", id), slog.Int("ref_count", int(newRef)), slog.Bool("pinned", inst.Pinned))
	if newRef > 0 || inst.Pinned {
		bm.mu.Unlock()
		return
	}

	slogctx.Info(ctx, "ref_count hit 0 on unpinned instance, shutting down", slog.String("id", id))
	done := bm.detachInstanceLocked(inst)
	bm.mu.Unlock()

	bm.teardownInstance(ctx, inst, done)
}

// Terminate shuts down and cleans up an active or starting Session outside bm.mu.
func (bm *BrowserManager) Terminate(ctx context.Context, id string) error {
	if err := ValidateID(id); err != nil {
		return err
	}

	bm.mu.Lock()
	if pend, ok := bm.starting[id]; ok {
		pend.canceled = true
		pend.cancel()
		done := pend.done
		bm.mu.Unlock()
		<-done
		return nil
	}
	if done, ok := bm.terminating[id]; ok {
		bm.mu.Unlock()
		<-done
		return nil
	}
	inst, ok := bm.instances[id]
	if !ok {
		bm.mu.Unlock()
		return fmt.Errorf("%w: session %q", ErrNotFound, id)
	}

	slogctx.Info(ctx, "explicitly terminating browser instance", slog.String("id", id))
	done := bm.detachInstanceLocked(inst)
	bm.mu.Unlock()

	bm.teardownInstance(ctx, inst, done)
	return nil
}

// ShutdownAll cancels in-flight starts and tears down all active Sessions concurrently outside bm.mu.
func (bm *BrowserManager) ShutdownAll(ctx context.Context) {
	bm.mu.Lock()
	waitStart := make([]chan struct{}, 0, len(bm.starting))
	for _, pend := range bm.starting {
		pend.canceled = true
		pend.cancel()
		waitStart = append(waitStart, pend.done)
	}

	type detached struct {
		inst *BrowserInstance
		done chan struct{}
	}
	toStop := make([]detached, 0, len(bm.instances))
	for id, inst := range bm.instances {
		slogctx.Info(ctx, "shutting down browser instance on exit", slog.String("id", id))
		toStop = append(toStop, detached{inst: inst, done: bm.detachInstanceLocked(inst)})
	}

	waitTerm := make([]chan struct{}, 0, len(bm.terminating))
	for _, ch := range bm.terminating {
		waitTerm = append(waitTerm, ch)
	}
	bm.mu.Unlock()

	var wg sync.WaitGroup
	for _, d := range toStop {
		wg.Add(1)
		go func(item detached) {
			defer wg.Done()
			bm.teardownInstance(ctx, item.inst, item.done)
		}(d)
	}
	wg.Wait()

	for _, ch := range waitStart {
		<-ch
	}
	for _, ch := range waitTerm {
		<-ch
	}
}

// DeleteProfile removes an unused durable Profile directory outside bm.mu.
func (bm *BrowserManager) DeleteProfile(ctx context.Context, profileID string) error {
	if err := ValidateID(profileID); err != nil {
		return err
	}

	bm.mu.Lock()
	if bm.profileHeldLocked(profileID, "") {
		bm.mu.Unlock()
		return fmt.Errorf("%w: %q", ErrProfileInUse, profileID)
	}
	bm.deleting[profileID] = struct{}{}
	bm.mu.Unlock()

	defer func() {
		bm.mu.Lock()
		delete(bm.deleting, profileID)
		bm.mu.Unlock()
	}()

	baseDir, err := bm.durableProfilesDir()
	if err != nil {
		return err
	}
	target := filepath.Join(baseDir, profileID)

	info, err := os.Lstat(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: profile %q", ErrNotFound, profileID)
		}
		return fmt.Errorf("failed to stat profile %q: %w", profileID, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%w: profile %q", ErrNotFound, profileID)
	}
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("failed to delete profile %q: %w", profileID, err)
	}
	slogctx.Info(ctx, "deleted durable profile", slog.String("profile_id", profileID))
	return nil
}

// ListActive returns metadata about all currently active Sessions.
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

func (bm *BrowserManager) acquire(ctx context.Context, opts AcquireOptions, pin bool) (*BrowserInstance, bool, error) {
	if err := ValidateID(opts.ID); err != nil {
		return nil, false, err
	}
	if opts.ProfileID != nil && *opts.ProfileID != "" {
		if err := ValidateID(*opts.ProfileID); err != nil {
			return nil, false, err
		}
	}

	for {
		bm.mu.Lock()
		if termCh, ok := bm.terminating[opts.ID]; ok {
			bm.mu.Unlock()
			select {
			case <-termCh:
				continue
			case <-ctx.Done():
				return nil, false, ctx.Err()
			}
		}

		if inst, ok := bm.instances[opts.ID]; ok {
			if err := checkCompatibility(inst.ProfileID, inst.ProxyServer, inst.Headless, inst.UserAgent, opts); err != nil {
				bm.mu.Unlock()
				return nil, false, err
			}
			if pin {
				inst.Pinned = true
				bm.mu.Unlock()
				return inst, false, nil
			}
			newRef := atomic.AddInt32(&inst.RefCount, 1)
			slogctx.Info(ctx, "reusing active browser instance", slog.String("id", opts.ID), slog.Int("ref_count", int(newRef)))
			bm.mu.Unlock()
			return inst, false, nil
		}

		if pend, ok := bm.starting[opts.ID]; ok {
			if err := checkCompatibility(pend.cfg.profileID, pend.cfg.proxyServer, pend.cfg.headless, pend.cfg.userAgent, opts); err != nil {
				bm.mu.Unlock()
				return nil, false, err
			}
			if pend.canceled {
				done := pend.done
				bm.mu.Unlock()
				select {
				case <-done:
					continue
				case <-ctx.Done():
					return nil, false, ctx.Err()
				}
			}
			pend.waiters++
			if pin {
				pend.pin = true
			} else {
				pend.nonPinWaiters++
			}
			bm.mu.Unlock()
			return bm.waitForPending(ctx, pend, opts.ID, pin, false)
		}

		cfg := resolveAcquire(opts)
		if cfg.profileID != "" && bm.profileHeldLocked(cfg.profileID, opts.ID) {
			bm.mu.Unlock()
			return nil, false, fmt.Errorf("%w: %q", ErrProfileInUse, cfg.profileID)
		}

		startCtx, cancel := context.WithCancel(context.Background())
		pend := &pendingStart{
			cfg:     cfg,
			done:    make(chan struct{}),
			cancel:  cancel,
			waiters: 1,
			pin:     pin,
		}
		if !pin {
			pend.nonPinWaiters = 1
		}
		bm.starting[opts.ID] = pend
		bm.mu.Unlock()

		go bm.runStart(startCtx, pend)
		return bm.waitForPending(ctx, pend, opts.ID, pin, true)
	}
}

func (bm *BrowserManager) waitForPending(ctx context.Context, pend *pendingStart, id string, pin bool, isCreator bool) (*BrowserInstance, bool, error) {
	select {
	case <-pend.done:
		if pend.err != nil {
			return nil, false, pend.err
		}
		return pend.inst, isCreator, nil
	case <-ctx.Done():
		bm.mu.Lock()
		if pend.finished {
			err := pend.err
			bm.mu.Unlock()
			if err != nil {
				return nil, false, err
			}
			if !pin {
				bm.Release(context.Background(), id)
			}
			return nil, false, ctx.Err()
		}
		pend.waiters--
		if !pin {
			pend.nonPinWaiters--
		}
		if pend.waiters == 0 && !pend.pin {
			pend.canceled = true
			pend.cancel()
		}
		bm.mu.Unlock()
		return nil, false, ctx.Err()
	}
}

func (bm *BrowserManager) runStart(startCtx context.Context, pend *pendingStart) {
	cfg := pend.cfg
	defer pend.cancel()

	var (
		inst       *BrowserInstance
		b          *Browser
		profileDir string
		createdDir bool
		startErr   error
	)

	isEphemeral := cfg.profileID == ""
	if isEphemeral {
		profileDir = filepath.Join(os.TempDir(), "surf-ephemeral-"+cfg.id)
	} else {
		baseDir, err := bm.durableProfilesDir()
		if err != nil {
			startErr = err
		} else if err := os.MkdirAll(baseDir, 0o700); err != nil {
			startErr = fmt.Errorf("failed to create profiles base directory: %w", err)
		} else {
			profileDir = filepath.Join(baseDir, cfg.profileID)
		}
	}

	if startErr == nil {
		if err := os.Mkdir(profileDir, 0o700); err == nil {
			createdDir = true
		} else if !errors.Is(err, os.ErrExist) {
			startErr = fmt.Errorf("failed to create profile directory: %w", err)
		}
	}

	if startErr == nil {
		port, err := findFreePort()
		if err != nil {
			startErr = fmt.Errorf("failed to find free port for browser: %w", err)
		} else {
			bCfg, err := DefaultConfig(BrowserCHROME, port)
			if err == nil && cfg.headless {
				bCfg, err = bCfg.WithHeadless()
			}
			if err != nil {
				startErr = err
			} else {
				bCfg.ProxyServer = cfg.proxyServer
				bCfg.Args = append(bCfg.Args, fmt.Sprintf("--user-data-dir=%s", profileDir))
				if cfg.userAgent != "" {
					bCfg.Args = append(bCfg.Args, fmt.Sprintf("--user-agent=%s", cfg.userAgent))
				}

				b, err = NewBrowser(bCfg)
				if err != nil {
					startErr = fmt.Errorf("failed to create browser instance: %w", err)
				} else {
					slogctx.Info(startCtx, "starting browser instance",
						slog.String("id", cfg.id),
						slog.String("profile_id", cfg.profileID),
						slog.Int("port", port),
						slog.String("profile_dir", profileDir),
						slog.Bool("ephemeral", isEphemeral),
					)
					if err := b.Start(startCtx); err != nil {
						startErr = fmt.Errorf("failed to start browser: %w", err)
					} else {
						inst = &BrowserInstance{
							ID:          cfg.id,
							ProfileID:   cfg.profileID,
							ProxyServer: cfg.proxyServer,
							UserAgent:   cfg.userAgent,
							Browser:     b,
							Port:        port,
							ProfileDir:  profileDir,
							Ephemeral:   isEphemeral,
							Headless:    cfg.headless,
						}
					}
				}
			}
		}
	}

	bm.mu.Lock()
	shouldPublish := startErr == nil && !pend.canceled && (pend.pin || pend.nonPinWaiters > 0)
	if shouldPublish {
		inst.Pinned = pend.pin
		inst.RefCount = int32(pend.nonPinWaiters)
		bm.instances[cfg.id] = inst
		pend.inst = inst
		pend.err = nil
		pend.finished = true
		delete(bm.starting, cfg.id)
		close(pend.done)
		bm.mu.Unlock()
		return
	}
	pend.canceled = true
	bm.mu.Unlock()

	if b != nil {
		b.Shutdown(context.Background())
	}
	if createdDir && profileDir != "" {
		_ = os.RemoveAll(profileDir)
	}
	if startErr == nil {
		startErr = context.Canceled
	}

	bm.mu.Lock()
	pend.err = startErr
	pend.finished = true
	delete(bm.starting, cfg.id)
	close(pend.done)
	bm.mu.Unlock()
}

func (bm *BrowserManager) detachInstanceLocked(inst *BrowserInstance) chan struct{} {
	delete(bm.instances, inst.ID)
	done := make(chan struct{})
	bm.terminating[inst.ID] = done
	if inst.ProfileID != "" {
		bm.termProf[inst.ProfileID] = done
	}
	return done
}

func (bm *BrowserManager) teardownInstance(ctx context.Context, inst *BrowserInstance, done chan struct{}) {
	defer func() {
		bm.mu.Lock()
		delete(bm.terminating, inst.ID)
		if inst.ProfileID != "" {
			delete(bm.termProf, inst.ProfileID)
		}
		close(done)
		bm.mu.Unlock()
	}()

	inst.Browser.Shutdown(ctx)
	if inst.Ephemeral {
		_ = os.RemoveAll(inst.ProfileDir)
	}
}

func (bm *BrowserManager) profileHeldLocked(profileID string, ignoreID string) bool {
	if _, deleting := bm.deleting[profileID]; deleting {
		return true
	}
	if _, terminating := bm.termProf[profileID]; terminating {
		return true
	}
	for _, existing := range bm.instances {
		if existing.ProfileID == profileID && existing.ID != ignoreID {
			return true
		}
	}
	for _, pend := range bm.starting {
		if pend.cfg.profileID == profileID && pend.cfg.id != ignoreID {
			return true
		}
	}
	return false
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

func resolveAcquire(opts AcquireOptions) resolvedConfig {
	cfg := resolvedConfig{
		id:          opts.ID,
		proxyServer: opts.DefaultProxyServer,
		headless:    opts.DefaultHeadless,
	}
	if opts.ProfileID != nil {
		cfg.profileID = *opts.ProfileID
	}
	if opts.ProxyServer != nil {
		cfg.proxyServer = *opts.ProxyServer
	}
	if opts.UserAgent != nil {
		cfg.userAgent = *opts.UserAgent
	}
	if opts.Headless != nil {
		cfg.headless = *opts.Headless
	}
	return cfg
}

func checkCompatibility(profileID, proxyServer string, headless bool, userAgent string, opts AcquireOptions) error {
	if opts.ProfileID != nil && *opts.ProfileID != profileID {
		return fmt.Errorf("%w: profile_id mismatch (got %q, active %q)", ErrSessionConflict, *opts.ProfileID, profileID)
	}
	if opts.ProxyServer != nil && *opts.ProxyServer != proxyServer {
		return fmt.Errorf("%w: proxy_server mismatch", ErrSessionConflict)
	}
	if opts.Headless != nil && *opts.Headless != headless {
		return fmt.Errorf("%w: headless mismatch (got %v, active %v)", ErrSessionConflict, *opts.Headless, headless)
	}
	if opts.UserAgent != nil && *opts.UserAgent != userAgent {
		return fmt.Errorf("%w: user_agent mismatch", ErrSessionConflict)
	}
	return nil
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
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port, nil
}
