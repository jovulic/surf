package browser

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	slogctx "github.com/veqryn/slog-context"
)

func TestBrowserManager_Lifecycle(t *testing.T) {
	bm := NewBrowserManager(t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cfg := ProfileConfig{
		ID:       "test-profile-1",
		Headless: true,
	}

	// 1. GetOrCreate - Launch new instance
	inst, err := bm.GetOrCreate(ctx, cfg)
	if err != nil {
		t.Fatalf("failed to create browser instance: %v", err)
	}
	if inst.RefCount != 1 {
		t.Errorf("expected RefCount to be 1, got %d", inst.RefCount)
	}

	// Ensure profile directory was created
	if _, err := os.Stat(inst.ProfileDir); os.IsNotExist(err) {
		t.Errorf("expected profile directory to exist at %s", inst.ProfileDir)
	}
	// Cleanup profile dir at the end of the test
	defer func() { _ = os.RemoveAll(inst.ProfileDir) }()

	// Verify it is listed in active profiles
	active := bm.ListActive()
	if len(active) != 1 || active[0].ID != "test-profile-1" {
		t.Errorf("expected active profiles to contain 'test-profile-1', got %v", active)
	}

	// 2. GetOrCreate - Reuse existing instance
	inst2, err := bm.GetOrCreate(ctx, cfg)
	if err != nil {
		t.Fatalf("failed to retrieve existing browser instance: %v", err)
	}
	if inst2 != inst {
		t.Error("expected second GetOrCreate to return the same exact instance")
	}
	if inst.RefCount != 2 {
		t.Errorf("expected RefCount to be 2, got %d", inst.RefCount)
	}

	// 3. Release - Decrement RefCount
	bm.Release(ctx, "test-profile-1")
	if inst.RefCount != 1 {
		t.Errorf("expected RefCount to be 1 after release, got %d", inst.RefCount)
	}

	// 4. Release - Terminate on 0 RefCount
	bm.Release(ctx, "test-profile-1")
	// Wait a moment for process termination to settle
	time.Sleep(100 * time.Millisecond)

	// Active list should now be empty
	active = bm.ListActive()
	if len(active) != 0 {
		t.Errorf("expected active profiles to be empty, got %v", active)
	}
}

func TestBrowserManager_ShutdownAll(t *testing.T) {
	bm := NewBrowserManager(t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cfg1 := ProfileConfig{ID: "test-shutdown-1", Headless: true}
	cfg2 := ProfileConfig{ID: "test-shutdown-2", Headless: true}

	inst1, err := bm.GetOrCreate(ctx, cfg1)
	if err != nil {
		t.Fatalf("failed to create browser 1: %v", err)
	}
	defer func() { _ = os.RemoveAll(inst1.ProfileDir) }()

	inst2, err := bm.GetOrCreate(ctx, cfg2)
	if err != nil {
		t.Fatalf("failed to create browser 2: %v", err)
	}
	defer func() { _ = os.RemoveAll(inst2.ProfileDir) }()

	if len(bm.ListActive()) != 2 {
		t.Errorf("expected 2 active browsers, got %d", len(bm.ListActive()))
	}

	// Shutdown all
	bm.ShutdownAll(ctx)

	if len(bm.ListActive()) != 0 {
		t.Errorf("expected 0 active browsers after ShutdownAll, got %d", len(bm.ListActive()))
	}
}

func TestBrowserManager_Terminate(t *testing.T) {
	ctx := context.Background()
	bm := NewBrowserManager(t.TempDir())

	cfg := ProfileConfig{
		ID:       "test-terminate-profile",
		Headless: true,
	}

	inst, err := bm.GetOrCreate(ctx, cfg)
	if err != nil {
		t.Fatalf("failed to create browser instance: %v", err)
	}
	defer func() { _ = os.RemoveAll(inst.ProfileDir) }()

	if len(bm.ListActive()) != 1 {
		t.Fatalf("expected 1 active browser, got %d", len(bm.ListActive()))
	}

	bm.Terminate(ctx, "test-terminate-profile")

	if len(bm.ListActive()) != 0 {
		t.Errorf("expected 0 active browsers after Terminate, got %d", len(bm.ListActive()))
	}
}

func TestBrowserManager_Launch_Pinned(t *testing.T) {
	ctx := context.Background()
	bm := NewBrowserManager(t.TempDir())

	cfg := ProfileConfig{
		ID:       "test-pinned-profile",
		Headless: true,
	}

	inst, err := bm.Launch(ctx, cfg)
	if err != nil {
		t.Fatalf("failed to launch pinned browser instance: %v", err)
	}
	defer func() { _ = os.RemoveAll(inst.ProfileDir) }()

	if !inst.Pinned {
		t.Errorf("expected instance to be pinned")
	}

	// Release should not shut down pinned instance
	bm.Release(ctx, "test-pinned-profile")

	if len(bm.ListActive()) != 1 {
		t.Errorf("expected pinned browser to stay active after Release, got %d", len(bm.ListActive()))
	}

	// Terminate should shut it down
	bm.Terminate(ctx, "test-pinned-profile")

	if len(bm.ListActive()) != 0 {
		t.Errorf("expected 0 active browsers after Terminate, got %d", len(bm.ListActive()))
	}
}

func TestBrowserManager_DurableAndAnonymousProfiles(t *testing.T) {
	ctx := context.Background()
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	customDir := t.TempDir()
	bm := NewBrowserManager(customDir)

	// 1. Launch a durable profile session
	cfgDurable := ProfileConfig{
		ID:        "session-durable-1",
		ProfileID: "my-persistent-profile",
		Headless:  true,
	}
	instDurable, err := bm.GetOrCreate(ctx, cfgDurable)
	if err != nil {
		t.Fatalf("failed to create durable session: %v", err)
	}
	defer func() { _ = os.RemoveAll(instDurable.ProfileDir) }()

	if instDurable.Ephemeral {
		t.Errorf("expected durable session to not be ephemeral")
	}
	wantDurableDir := filepath.Join(customDir, "my-persistent-profile")
	if instDurable.ProfileDir != wantDurableDir {
		t.Errorf("durable ProfileDir = %q, want %q", instDurable.ProfileDir, wantDurableDir)
	}

	profiles := bm.ListDurableProfiles(ctx)
	if len(profiles) != 1 || profiles[0] != "my-persistent-profile" {
		t.Errorf("ListDurableProfiles = %v, want [my-persistent-profile]", profiles)
	}
	defaultDir := filepath.Join(fakeHome, ".config", "surf", "profiles")
	if _, err := os.Stat(defaultDir); !os.IsNotExist(err) {
		t.Errorf("expected default profiles dir %s to remain untouched, err=%v", defaultDir, err)
	}

	// Verify collision detection: another session cannot claim the same profile simultaneously
	cfgCollision := ProfileConfig{
		ID:        "session-durable-2",
		ProfileID: "my-persistent-profile",
		Headless:  true,
	}
	_, err = bm.GetOrCreate(ctx, cfgCollision)
	if err == nil {
		t.Errorf("expected collision error when second session claims active profile")
	}

	// 2. Launch an ephemeral session (default when ProfileID is omitted)
	cfgEphemeral := ProfileConfig{
		ID:       "session-ephemeral-1",
		Headless: true,
	}
	instEphemeral, err := bm.GetOrCreate(ctx, cfgEphemeral)
	if err != nil {
		t.Fatalf("failed to create ephemeral session: %v", err)
	}
	if !instEphemeral.Ephemeral {
		t.Errorf("expected session without ProfileID to be ephemeral")
	}
	if !strings.HasPrefix(instEphemeral.ProfileDir, os.TempDir()) {
		t.Errorf("expected ephemeral profile dir to reside in os.TempDir(), got %s", instEphemeral.ProfileDir)
	}
	ephemeralDir := instEphemeral.ProfileDir

	// Terminate ephemeral session: should clean up directory in os.TempDir()
	bm.Terminate(ctx, "session-ephemeral-1")
	if _, err := os.Stat(ephemeralDir); !os.IsNotExist(err) {
		t.Errorf("expected ephemeral profile dir to be removed on terminate")
	}

	// Terminate durable session: should NOT remove directory
	durableDir := instDurable.ProfileDir
	bm.Terminate(ctx, "session-durable-1")
	if _, err := os.Stat(durableDir); os.IsNotExist(err) {
		t.Errorf("expected durable profile dir to persist on terminate")
	}
}

func TestBrowserManager_ProfilesDirValidationAndErrors(t *testing.T) {
	t.Run("relative path rejected", func(t *testing.T) {
		bm := NewBrowserManager("relative/profiles")
		if err := bm.ValidateProfilesDir(); err == nil {
			t.Fatal("expected error for relative profiles directory")
		}
	})

	t.Run("file path rejected", func(t *testing.T) {
		filePath := filepath.Join(t.TempDir(), "not-a-dir")
		if err := os.WriteFile(filePath, []byte("x"), 0o600); err != nil {
			t.Fatalf("write file: %v", err)
		}
		bm := NewBrowserManager(filePath)
		if err := bm.ValidateProfilesDir(); err == nil {
			t.Fatal("expected error when profiles directory path is a regular file")
		}
	})

	t.Run("missing directory created and writable", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "nested", "profiles")
		bm := NewBrowserManager(target)
		if err := bm.ValidateProfilesDir(); err != nil {
			t.Fatalf("ValidateProfilesDir failed: %v", err)
		}
		info, err := os.Stat(target)
		if err != nil || !info.IsDir() {
			t.Fatalf("expected directory %s to exist, err=%v", target, err)
		}
	})

	t.Run("ListDurableProfiles logs non-ErrNotExist errors", func(t *testing.T) {
		filePath := filepath.Join(t.TempDir(), "not-a-dir")
		if err := os.WriteFile(filePath, []byte("x"), 0o600); err != nil {
			t.Fatalf("write file: %v", err)
		}
		var buf bytes.Buffer
		logger := slog.New(slog.NewTextHandler(&buf, nil))
		ctx := slogctx.NewCtx(context.Background(), logger)

		bm := NewBrowserManager(filePath)
		profiles := bm.ListDurableProfiles(ctx)
		if len(profiles) != 0 {
			t.Errorf("expected empty profiles slice, got %v", profiles)
		}
		if !strings.Contains(buf.String(), "failed to read durable profiles directory") {
			t.Errorf("expected warning log for ReadDir error, got %q", buf.String())
		}
	})

	t.Run("read-only directory rejected", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignores directory write mode checks")
		}
		dir := filepath.Join(t.TempDir(), "readonly")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatalf("chmod 0500: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

		bm := NewBrowserManager(dir)
		if err := bm.ValidateProfilesDir(); err == nil {
			t.Fatal("expected ValidateProfilesDir to reject read-only directory")
		}
	})

	t.Run("missing HOME fails instead of falling back to TempDir", func(t *testing.T) {
		t.Setenv("HOME", "")
		var buf bytes.Buffer
		logger := slog.New(slog.NewTextHandler(&buf, nil))
		ctx := slogctx.NewCtx(context.Background(), logger)

		bm := NewBrowserManager("")
		if _, err := bm.durableProfilesDir(); err == nil {
			t.Fatal("expected error when profilesDir is empty and HOME is unset")
		}
		if _, err := bm.GetOrCreate(ctx, ProfileConfig{ID: "no-home", ProfileID: "p1", Headless: true}); err == nil {
			t.Fatal("expected GetOrCreate to fail when profilesDir is empty and HOME is unset")
		}
		if profiles := bm.ListDurableProfiles(ctx); len(profiles) != 0 {
			t.Errorf("expected empty profiles slice, got %v", profiles)
		}
		if !strings.Contains(buf.String(), "failed to resolve durable profiles directory") {
			t.Errorf("expected warning log for missing HOME, got %q", buf.String())
		}
	})
}
