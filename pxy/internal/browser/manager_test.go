package browser

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	slogctx "github.com/veqryn/slog-context"
)

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }

func TestValidateID(t *testing.T) {
	valid := []string{"a", "job-42", "work.profile_1", strings.Repeat("a", 64)}
	for _, id := range valid {
		if err := ValidateID(id); err != nil {
			t.Errorf("ValidateID(%q) unexpected error: %v", id, err)
		}
	}

	invalid := []string{"", "../etc", "foo/bar", "a..b", ".hidden", "id:withcolon", strings.Repeat("a", 65), "bad space"}
	for _, id := range invalid {
		err := ValidateID(id)
		if !errors.Is(err, ErrInvalidID) {
			t.Errorf("ValidateID(%q) = %v, want ErrInvalidID", id, err)
		}
	}
}

func TestBrowserManager_Lifecycle(t *testing.T) {
	bm := NewBrowserManager(t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	opts := AcquireOptions{
		ID:       "test-profile-1",
		Headless: boolPtr(true),
	}

	// 1. GetOrCreate - Launch new instance
	inst, err := bm.GetOrCreate(ctx, opts)
	if err != nil {
		t.Fatalf("failed to create browser instance: %v", err)
	}
	if atomic.LoadInt32(&inst.RefCount) != 1 {
		t.Errorf("expected RefCount to be 1, got %d", atomic.LoadInt32(&inst.RefCount))
	}

	// Ensure profile directory was created
	if _, err := os.Stat(inst.ProfileDir); os.IsNotExist(err) {
		t.Errorf("expected profile directory to exist at %s", inst.ProfileDir)
	}
	defer func() { _ = os.RemoveAll(inst.ProfileDir) }()

	// Verify it is listed in active profiles and returned by Get
	active := bm.ListActive()
	if len(active) != 1 || active[0].ID != "test-profile-1" {
		t.Errorf("expected active profiles to contain 'test-profile-1', got %v", active)
	}
	got, ok := bm.Get("test-profile-1")
	if !ok || got.ID != "test-profile-1" || !got.Headless {
		t.Errorf("Get(test-profile-1) = %+v, %v", got, ok)
	}

	// 2. GetOrCreate - Reuse existing instance
	inst2, err := bm.GetOrCreate(ctx, opts)
	if err != nil {
		t.Fatalf("failed to retrieve existing browser instance: %v", err)
	}
	if inst2 != inst {
		t.Error("expected second GetOrCreate to return the same exact instance")
	}
	if atomic.LoadInt32(&inst.RefCount) != 2 {
		t.Errorf("expected RefCount to be 2, got %d", atomic.LoadInt32(&inst.RefCount))
	}

	// 3. Release - Decrement RefCount
	bm.Release(ctx, "test-profile-1")
	if atomic.LoadInt32(&inst.RefCount) != 1 {
		t.Errorf("expected RefCount to be 1 after release, got %d", atomic.LoadInt32(&inst.RefCount))
	}

	// 4. Release - Terminate on 0 RefCount
	bm.Release(ctx, "test-profile-1")

	active = bm.ListActive()
	if len(active) != 0 {
		t.Errorf("expected active profiles to be empty, got %v", active)
	}
	if _, ok := bm.Get("test-profile-1"); ok {
		t.Error("expected Get to return false after release termination")
	}
}

func TestBrowserManager_ShutdownAll(t *testing.T) {
	bm := NewBrowserManager(t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	inst1, err := bm.GetOrCreate(ctx, AcquireOptions{ID: "test-shutdown-1", Headless: boolPtr(true)})
	if err != nil {
		t.Fatalf("failed to create browser 1: %v", err)
	}
	defer func() { _ = os.RemoveAll(inst1.ProfileDir) }()

	inst2, err := bm.GetOrCreate(ctx, AcquireOptions{ID: "test-shutdown-2", Headless: boolPtr(true)})
	if err != nil {
		t.Fatalf("failed to create browser 2: %v", err)
	}
	defer func() { _ = os.RemoveAll(inst2.ProfileDir) }()

	if len(bm.ListActive()) != 2 {
		t.Errorf("expected 2 active browsers, got %d", len(bm.ListActive()))
	}

	bm.ShutdownAll(ctx)

	if len(bm.ListActive()) != 0 {
		t.Errorf("expected 0 active browsers after ShutdownAll, got %d", len(bm.ListActive()))
	}
}

func TestBrowserManager_Terminate(t *testing.T) {
	ctx := context.Background()
	bm := NewBrowserManager(t.TempDir())

	if err := bm.Terminate(ctx, "missing-session"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Terminate(missing) = %v, want ErrNotFound", err)
	}

	inst, err := bm.GetOrCreate(ctx, AcquireOptions{ID: "test-terminate-profile", Headless: boolPtr(true)})
	if err != nil {
		t.Fatalf("failed to create browser instance: %v", err)
	}
	defer func() { _ = os.RemoveAll(inst.ProfileDir) }()

	if err := bm.Terminate(ctx, "test-terminate-profile"); err != nil {
		t.Fatalf("Terminate failed: %v", err)
	}
	if len(bm.ListActive()) != 0 {
		t.Errorf("expected 0 active browsers after Terminate, got %d", len(bm.ListActive()))
	}
}

func TestBrowserManager_LaunchPinnedClampAndCompatibility(t *testing.T) {
	installBrowserShim(t, "ready")
	ctx := context.Background()
	bm := NewBrowserManager(t.TempDir())
	defer bm.ShutdownAll(ctx)

	inst, created, err := bm.Launch(ctx, AcquireOptions{
		ID:          "pin-1",
		ProxyServer: strPtr("http://proxy.example:8080"),
		UserAgent:   strPtr("CustomUA/1.0"),
		Headless:    boolPtr(true),
	})
	if err != nil {
		t.Fatalf("Launch failed: %v", err)
	}
	if !created || !inst.Pinned || atomic.LoadInt32(&inst.RefCount) != 0 {
		t.Fatalf("unexpected Launch state: created=%v pinned=%v ref=%d", created, inst.Pinned, atomic.LoadInt32(&inst.RefCount))
	}

	// Pinning again with omitted optional fields returns created=false without bumping RefCount.
	_, created2, err := bm.Launch(ctx, AcquireOptions{ID: "pin-1"})
	if err != nil || created2 || atomic.LoadInt32(&inst.RefCount) != 0 {
		t.Fatalf("second Launch: created=%v ref=%d err=%v", created2, atomic.LoadInt32(&inst.RefCount), err)
	}

	// Release on zero-client pinned Session clamps RefCount at 0.
	bm.Release(ctx, "pin-1")
	if atomic.LoadInt32(&inst.RefCount) != 0 || len(bm.ListActive()) != 1 {
		t.Fatalf("Release did not clamp pinned Session: ref=%d active=%d", atomic.LoadInt32(&inst.RefCount), len(bm.ListActive()))
	}

	// Explicit mismatches return ErrSessionConflict.
	mismatches := []AcquireOptions{
		{ID: "pin-1", Headless: boolPtr(false)},
		{ID: "pin-1", ProxyServer: strPtr("http://other.example:8080")},
		{ID: "pin-1", UserAgent: strPtr("OtherUA/2.0")},
		{ID: "pin-1", ProfileID: strPtr("work")},
	}
	for _, opts := range mismatches {
		if _, err := bm.GetOrCreate(ctx, opts); !errors.Is(err, ErrSessionConflict) {
			t.Errorf("GetOrCreate(%+v) = %v, want ErrSessionConflict", opts, err)
		}
	}
}

func TestBrowserManager_DurableProfilesAndDeleteProfile(t *testing.T) {
	installBrowserShim(t, "ready")
	ctx := context.Background()
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	customDir := t.TempDir()
	bm := NewBrowserManager(customDir)
	defer bm.ShutdownAll(ctx)

	instDurable, err := bm.GetOrCreate(ctx, AcquireOptions{
		ID:        "session-durable-1",
		ProfileID: strPtr("my-persistent-profile"),
		Headless:  boolPtr(true),
	})
	if err != nil {
		t.Fatalf("failed to create durable session: %v", err)
	}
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

	// Collision detection: second Session and DeleteProfile fail with ErrProfileInUse.
	if _, err := bm.GetOrCreate(ctx, AcquireOptions{
		ID:        "session-durable-2",
		ProfileID: strPtr("my-persistent-profile"),
		Headless:  boolPtr(true),
	}); !errors.Is(err, ErrProfileInUse) {
		t.Errorf("expected ErrProfileInUse for second Session, got %v", err)
	}
	if err := bm.DeleteProfile(ctx, "my-persistent-profile"); !errors.Is(err, ErrProfileInUse) {
		t.Errorf("expected ErrProfileInUse for DeleteProfile on active Session, got %v", err)
	}

	// Ephemeral session cleans up scratch dir on terminate.
	instEphemeral, err := bm.GetOrCreate(ctx, AcquireOptions{
		ID:       "session-ephemeral-1",
		Headless: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("failed to create ephemeral session: %v", err)
	}
	if !instEphemeral.Ephemeral || !strings.HasPrefix(instEphemeral.ProfileDir, os.TempDir()) {
		t.Errorf("unexpected ephemeral session state: %+v", instEphemeral)
	}
	_ = bm.Terminate(ctx, "session-ephemeral-1")
	if _, err := os.Stat(instEphemeral.ProfileDir); !os.IsNotExist(err) {
		t.Errorf("expected ephemeral profile dir to be removed on terminate")
	}

	// Durable profile persists across Terminate, then DeleteProfile removes it, then ErrNotFound.
	_ = bm.Terminate(ctx, "session-durable-1")
	if _, err := os.Stat(wantDurableDir); os.IsNotExist(err) {
		t.Errorf("expected durable profile dir to persist on terminate")
	}
	if err := bm.DeleteProfile(ctx, "my-persistent-profile"); err != nil {
		t.Fatalf("DeleteProfile failed: %v", err)
	}
	if _, err := os.Stat(wantDurableDir); !os.IsNotExist(err) {
		t.Errorf("expected durable profile dir to be deleted")
	}
	if err := bm.DeleteProfile(ctx, "my-persistent-profile"); !errors.Is(err, ErrNotFound) {
		t.Errorf("second DeleteProfile = %v, want ErrNotFound", err)
	}

	// Regular file at profile path returns ErrNotFound instead of deleting it.
	strayFile := filepath.Join(customDir, "stray-file")
	if err := os.WriteFile(strayFile, []byte("keep"), 0o600); err != nil {
		t.Fatalf("write stray file: %v", err)
	}
	if err := bm.DeleteProfile(ctx, "stray-file"); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteProfile(stray-file) = %v, want ErrNotFound", err)
	}
	if _, err := os.Stat(strayFile); err != nil {
		t.Errorf("expected stray file to remain untouched, err=%v", err)
	}
}

func TestBrowserManager_ConcurrentStartupAndCleanup(t *testing.T) {
	t.Run("non-blocking startup and exclusivity across starting map", func(t *testing.T) {
		installBrowserShim(t, "slow")
		ctx := context.Background()
		customDir := t.TempDir()
		bm := NewBrowserManager(customDir)
		defer bm.ShutdownAll(ctx)

		var wg sync.WaitGroup
		startErr := make(chan error, 1)
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, err := bm.Launch(ctx, AcquireOptions{
				ID:        "slow-1",
				ProfileID: strPtr("work"),
				Headless:  boolPtr(true),
			})
			startErr <- err
		}()

		// Wait until slow-1 enters starting map.
		deadline := time.Now().Add(2 * time.Second)
		for {
			bm.mu.RLock()
			_, ok := bm.starting["slow-1"]
			bm.mu.RUnlock()
			if ok {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("slow-1 never entered starting map")
			}
			time.Sleep(10 * time.Millisecond)
		}

		// ListActive must return immediately without blocking on slow-1.
		doneList := make(chan struct{})
		go func() {
			_ = bm.ListActive()
			close(doneList)
		}()
		select {
		case <-doneList:
		case <-time.After(150 * time.Millisecond):
			t.Fatal("ListActive blocked on in-flight startup")
		}

		// Attach parameter mismatch against an in-flight starting Session returns ErrSessionConflict.
		if _, err := bm.GetOrCreate(ctx, AcquireOptions{ID: "slow-1", Headless: boolPtr(false)}); !errors.Is(err, ErrSessionConflict) {
			t.Errorf("mismatched attach to starting slow-1 expected ErrSessionConflict, got %v", err)
		}

		// Duplicate durable profile and DeleteProfile must fail immediately with ErrProfileInUse.
		if _, err := bm.GetOrCreate(ctx, AcquireOptions{ID: "dup-1", ProfileID: strPtr("work")}); !errors.Is(err, ErrProfileInUse) {
			t.Errorf("dup-1 expected ErrProfileInUse, got %v", err)
		}
		if err := bm.DeleteProfile(ctx, "work"); !errors.Is(err, ErrProfileInUse) {
			t.Errorf("DeleteProfile(work) expected ErrProfileInUse, got %v", err)
		}

		// Launching an unrelated Ephemeral Session (fast-2) starts concurrently without waiting on slow-1.
		fast2Done := make(chan error, 1)
		go func() {
			_, err := bm.GetOrCreate(ctx, AcquireOptions{ID: "fast-2", Headless: boolPtr(true)})
			fast2Done <- err
		}()
		deadlineFast := time.Now().Add(200 * time.Millisecond)
		for {
			bm.mu.RLock()
			_, ok := bm.starting["fast-2"]
			_, slowStillStarting := bm.starting["slow-1"]
			bm.mu.RUnlock()
			if ok && slowStillStarting {
				break
			}
			if time.Now().After(deadlineFast) {
				t.Fatal("fast-2 did not enter starting concurrently with slow-1")
			}
			time.Sleep(5 * time.Millisecond)
		}

		// Launch joining in-flight unpinned starting Session returns created=false, Pinned=true, RefCount=1.
		unpinnedStart := make(chan error, 1)
		go func() {
			_, err := bm.GetOrCreate(ctx, AcquireOptions{ID: "join-pin", Headless: boolPtr(true)})
			unpinnedStart <- err
		}()
		deadlineJoin := time.Now().Add(2 * time.Second)
		for {
			bm.mu.RLock()
			_, ok := bm.starting["join-pin"]
			bm.mu.RUnlock()
			if ok {
				break
			}
			if time.Now().After(deadlineJoin) {
				t.Fatal("join-pin never entered starting map")
			}
			time.Sleep(5 * time.Millisecond)
		}
		joinedInst, created, err := bm.Launch(ctx, AcquireOptions{ID: "join-pin", Headless: boolPtr(true)})
		if err != nil {
			t.Fatalf("Launch joining starting failed: %v", err)
		}
		if created || !joinedInst.Pinned || atomic.LoadInt32(&joinedInst.RefCount) != 1 {
			t.Errorf("Launch joining starting: created=%v pinned=%v ref=%d, want false/true/1", created, joinedInst.Pinned, atomic.LoadInt32(&joinedInst.RefCount))
		}
		if err := <-unpinnedStart; err != nil {
			t.Fatalf("join-pin unpinned starter failed: %v", err)
		}

		wg.Wait()
		if err := <-startErr; err != nil {
			t.Fatalf("slow-1 Launch failed: %v", err)
		}
		if err := <-fast2Done; err != nil {
			t.Fatalf("fast-2 failed: %v", err)
		}
	})

	t.Run("waiter cancel and pinned-vs-unpinned disconnect policy", func(t *testing.T) {
		// (a) Two unpinned waiters on slow start: canceling caller 1 leaves caller 2 alive with RefCount==1.
		installBrowserShim(t, "slow")
		ctx := context.Background()
		bm := NewBrowserManager(t.TempDir())
		defer bm.ShutdownAll(ctx)

		c1, cancel1 := context.WithCancel(ctx)
		err1 := make(chan error, 1)
		err2 := make(chan error, 1)
		var inst2 *BrowserInstance
		go func() {
			_, err := bm.GetOrCreate(c1, AcquireOptions{ID: "two-waiters", Headless: boolPtr(true)})
			err1 <- err
		}()
		deadline := time.Now().Add(2 * time.Second)
		for {
			bm.mu.RLock()
			_, ok := bm.starting["two-waiters"]
			bm.mu.RUnlock()
			if ok {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("two-waiters never entered starting map")
			}
			time.Sleep(5 * time.Millisecond)
		}
		go func() {
			var err error
			inst2, err = bm.GetOrCreate(ctx, AcquireOptions{ID: "two-waiters", Headless: boolPtr(true)})
			err2 <- err
		}()
		deadline = time.Now().Add(2 * time.Second)
		for {
			bm.mu.RLock()
			pend, ok := bm.starting["two-waiters"]
			ready := ok && pend.waiters == 2
			bm.mu.RUnlock()
			if ready {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("second waiter never joined two-waiters")
			}
			time.Sleep(5 * time.Millisecond)
		}
		cancel1()
		if err := <-err1; !errors.Is(err, context.Canceled) {
			t.Errorf("canceled caller 1 = %v, want context.Canceled", err)
		}
		if err := <-err2; err != nil {
			t.Fatalf("caller 2 failed: %v", err)
		}
		if atomic.LoadInt32(&inst2.RefCount) != 1 {
			t.Errorf("caller 2 RefCount = %d, want 1", atomic.LoadInt32(&inst2.RefCount))
		}

		// (b) Lone pinned Launch caller cancels early: startup still publishes pinned Session with RefCount==0.
		cPin, cancelPin := context.WithCancel(ctx)
		pinErr := make(chan error, 1)
		go func() {
			_, _, err := bm.Launch(cPin, AcquireOptions{ID: "pin-detach", Headless: boolPtr(true)})
			pinErr <- err
		}()
		deadline = time.Now().Add(2 * time.Second)
		for {
			bm.mu.RLock()
			_, ok := bm.starting["pin-detach"]
			bm.mu.RUnlock()
			if ok {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("pin-detach never entered starting map")
			}
			time.Sleep(5 * time.Millisecond)
		}
		cancelPin()
		if err := <-pinErr; !errors.Is(err, context.Canceled) {
			t.Errorf("canceled pinned caller = %v, want context.Canceled", err)
		}
		deadline = time.Now().Add(3 * time.Second)
		for {
			bm.mu.RLock()
			inst, ok := bm.instances["pin-detach"]
			_, stillStarting := bm.starting["pin-detach"]
			bm.mu.RUnlock()
			if ok {
				if !inst.Pinned || atomic.LoadInt32(&inst.RefCount) != 0 {
					t.Errorf("pin-detach state: pinned=%v ref=%d, want true/0", inst.Pinned, atomic.LoadInt32(&inst.RefCount))
				}
				break
			}
			if !stillStarting || time.Now().After(deadline) {
				t.Fatal("pin-detach was not published after pinned caller disconnect")
			}
			time.Sleep(10 * time.Millisecond)
		}
	})

	t.Run("failed start cleans newly created dirs, preserves existing durable dir and reaps stalled child", func(t *testing.T) {
		installBrowserShim(t, "exit")
		ctx := context.Background()
		customDir := t.TempDir()
		bm := NewBrowserManager(customDir)

		if _, err := bm.GetOrCreate(ctx, AcquireOptions{ID: "fail-ephem", Headless: boolPtr(true)}); err == nil {
			t.Fatal("expected fail-ephem to fail")
		}
		if _, err := os.Stat(filepath.Join(os.TempDir(), "surf-ephemeral-fail-ephem")); !os.IsNotExist(err) {
			t.Errorf("expected ephemeral scratch dir to be cleaned up on failed start, err=%v", err)
		}

		if _, err := bm.GetOrCreate(ctx, AcquireOptions{ID: "fail-dur", ProfileID: strPtr("brandnew"), Headless: boolPtr(true)}); err == nil {
			t.Fatal("expected fail-dur to fail")
		}
		if _, err := os.Stat(filepath.Join(customDir, "brandnew")); !os.IsNotExist(err) {
			t.Errorf("expected newly created durable profile dir to be removed on failed start, err=%v", err)
		}

		// Pre-existing durable Profile directory with sentinel file must be preserved on failed start.
		existingDir := filepath.Join(customDir, "existing-keep")
		if err := os.Mkdir(existingDir, 0o700); err != nil {
			t.Fatalf("mkdir existing: %v", err)
		}
		sentinel := filepath.Join(existingDir, "keep.txt")
		if err := os.WriteFile(sentinel, []byte("keep"), 0o600); err != nil {
			t.Fatalf("write sentinel: %v", err)
		}
		if _, err := bm.GetOrCreate(ctx, AcquireOptions{ID: "fail-existing", ProfileID: strPtr("existing-keep"), Headless: boolPtr(true)}); err == nil {
			t.Fatal("expected fail-existing to fail")
		}
		if _, err := os.Stat(sentinel); err != nil {
			t.Errorf("expected pre-existing durable dir and sentinel to be preserved, err=%v", err)
		}

		// Live stalled child with lone unpinned waiter disconnect is terminated, reaped and cleaned up.
		installBrowserShim(t, "stall")
		cStall, cancelStall := context.WithTimeout(ctx, 200*time.Millisecond)
		defer cancelStall()
		if _, err := bm.GetOrCreate(cStall, AcquireOptions{ID: "stall-ephem", Headless: boolPtr(true)}); err == nil {
			t.Fatal("expected stall-ephem to fail on canceled context")
		}
		deadline := time.Now().Add(3 * time.Second)
		for {
			bm.mu.RLock()
			_, stillStarting := bm.starting["stall-ephem"]
			bm.mu.RUnlock()
			if !stillStarting {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("stall-ephem stayed in starting map after cancellation")
			}
			time.Sleep(10 * time.Millisecond)
		}
		if _, err := os.Stat(filepath.Join(os.TempDir(), "surf-ephemeral-stall-ephem")); !os.IsNotExist(err) {
			t.Errorf("expected stalled ephemeral scratch dir to be removed, err=%v", err)
		}
	})

	t.Run("exclusivity across termProf and deleting guards", func(t *testing.T) {
		ctx := context.Background()
		bm := NewBrowserManager(t.TempDir())

		bm.mu.Lock()
		termCh := make(chan struct{})
		bm.termProf["term-prof"] = termCh
		bm.deleting["del-prof"] = struct{}{}
		bm.mu.Unlock()

		if _, err := bm.GetOrCreate(ctx, AcquireOptions{ID: "s-term", ProfileID: strPtr("term-prof")}); !errors.Is(err, ErrProfileInUse) {
			t.Errorf("expected ErrProfileInUse during termProf, got %v", err)
		}
		if err := bm.DeleteProfile(ctx, "term-prof"); !errors.Is(err, ErrProfileInUse) {
			t.Errorf("expected DeleteProfile ErrProfileInUse during termProf, got %v", err)
		}
		if _, err := bm.GetOrCreate(ctx, AcquireOptions{ID: "s-del", ProfileID: strPtr("del-prof")}); !errors.Is(err, ErrProfileInUse) {
			t.Errorf("expected ErrProfileInUse during deleting, got %v", err)
		}
		if err := bm.DeleteProfile(ctx, "del-prof"); !errors.Is(err, ErrProfileInUse) {
			t.Errorf("expected DeleteProfile ErrProfileInUse during deleting, got %v", err)
		}

		bm.mu.Lock()
		delete(bm.termProf, "term-prof")
		close(termCh)
		delete(bm.deleting, "del-prof")
		bm.mu.Unlock()
	})

	t.Run("Terminate cancels in-flight start and cleans up before returning", func(t *testing.T) {
		installBrowserShim(t, "slow")
		ctx := context.Background()
		customDir := t.TempDir()
		bm := NewBrowserManager(customDir)

		launchErr := make(chan error, 1)
		go func() {
			_, _, err := bm.Launch(ctx, AcquireOptions{ID: "cancel-me", ProfileID: strPtr("p-cancel"), Headless: boolPtr(true)})
			launchErr <- err
		}()

		deadline := time.Now().Add(2 * time.Second)
		for {
			bm.mu.RLock()
			_, ok := bm.starting["cancel-me"]
			bm.mu.RUnlock()
			if ok {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("cancel-me never entered starting map")
			}
			time.Sleep(10 * time.Millisecond)
		}

		if err := bm.Terminate(ctx, "cancel-me"); err != nil {
			t.Fatalf("Terminate(starting) failed: %v", err)
		}
		if err := <-launchErr; err == nil {
			t.Fatal("expected canceled Launch to return error")
		}
		if len(bm.ListActive()) != 0 {
			t.Errorf("expected no active Sessions after canceling start")
		}
		if _, err := os.Stat(filepath.Join(customDir, "p-cancel")); !os.IsNotExist(err) {
			t.Errorf("expected canceled newly created durable dir to be removed, err=%v", err)
		}
	})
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
		if _, err := bm.GetOrCreate(ctx, AcquireOptions{ID: "no-home", ProfileID: strPtr("p1"), Headless: boolPtr(true)}); err == nil {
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
