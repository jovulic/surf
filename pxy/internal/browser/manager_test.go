package browser

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBrowserManager_Lifecycle(t *testing.T) {
	bm := NewBrowserManager()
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
	defer os.RemoveAll(inst.ProfileDir)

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
	bm := NewBrowserManager()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cfg1 := ProfileConfig{ID: "test-shutdown-1", Headless: true}
	cfg2 := ProfileConfig{ID: "test-shutdown-2", Headless: true}

	inst1, err := bm.GetOrCreate(ctx, cfg1)
	if err != nil {
		t.Fatalf("failed to create browser 1: %v", err)
	}
	defer os.RemoveAll(inst1.ProfileDir)

	inst2, err := bm.GetOrCreate(ctx, cfg2)
	if err != nil {
		t.Fatalf("failed to create browser 2: %v", err)
	}
	defer os.RemoveAll(inst2.ProfileDir)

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
	bm := NewBrowserManager()

	cfg := ProfileConfig{
		ID:       "test-terminate-profile",
		Headless: true,
	}

	inst, err := bm.GetOrCreate(ctx, cfg)
	if err != nil {
		t.Fatalf("failed to create browser instance: %v", err)
	}
	defer os.RemoveAll(inst.ProfileDir)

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
	bm := NewBrowserManager()

	cfg := ProfileConfig{
		ID:       "test-pinned-profile",
		Headless: true,
	}

	inst, err := bm.Launch(ctx, cfg)
	if err != nil {
		t.Fatalf("failed to launch pinned browser instance: %v", err)
	}
	defer os.RemoveAll(inst.ProfileDir)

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
	bm := NewBrowserManager()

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
	defer os.RemoveAll(instDurable.ProfileDir)

	if instDurable.Ephemeral {
		t.Errorf("expected durable session to not be ephemeral")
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
