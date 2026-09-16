package browser

import (
	"context"
	"os"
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
	if inst == nil {
		t.Fatal("expected non-nil browser instance")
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
