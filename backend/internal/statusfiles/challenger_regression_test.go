package statusfiles

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/api"
)

func TestChallengerMediaSecurityAndFIFOBoundaries(t *testing.T) {
	t.Parallel()

	t.Run("rejects FIFO non-regular files without blocking in media, security, backups, updates", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		fifoMedia := filepath.Join(dir, "alice.json")
		fifoStatus := filepath.Join(dir, "status.json")
		if err := syscall.Mkfifo(fifoMedia, 0o600); err != nil {
			t.Fatalf("mkfifo media: %v", err)
		}
		if err := syscall.Mkfifo(fifoStatus, 0o600); err != nil {
			t.Fatalf("mkfifo status: %v", err)
		}

		m := NewMediaHighlightsAdapter(MediaHighlightsOptions{Dir: dir})
		if r := m.GetForUser(context.Background(), "alice"); r.SourceState != api.SourceStateError {
			t.Fatalf("media FIFO: expected error, got %q", r.SourceState)
		}

		s := NewSecurityAdapter(SecurityOptions{Path: fifoStatus})
		if r := s.GetStatus(context.Background()); r.SourceState != api.SourceStateError {
			t.Fatalf("security FIFO: expected error, got %q", r.SourceState)
		}

		b := NewBackupAdapter(BackupOptions{Path: fifoStatus})
		if r := b.GetStatus(context.Background()); r.SourceState != api.SourceStateError {
			t.Fatalf("backup FIFO: expected error, got %q", r.SourceState)
		}

		u := NewUpdatesAdapter(UpdatesOptions{StatusPath: fifoStatus})
		if r := u.GetStatus(context.Background()); r.SourceState != api.SourceStateError {
			t.Fatalf("updates FIFO: expected error, got %q", r.SourceState)
		}
	})

	t.Run("media rejects dangling symlink, encoded traversal, and oversized files without path leak", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		if err := os.Symlink(filepath.Join(dir, "nonexistent-target.json"), filepath.Join(dir, "dangling.json")); err != nil {
			t.Fatal(err)
		}
		oversizePath := filepath.Join(dir, "huge.json")
		if err := os.WriteFile(oversizePath, make([]byte, maxStatusFileBytes+16), 0o600); err != nil {
			t.Fatal(err)
		}

		m := NewMediaHighlightsAdapter(MediaHighlightsOptions{Dir: dir})

		for _, u := range []string{"%2e%2e", "%2e%2e%2f", "alice/../../etc/passwd", "dangling", "huge"} {
			resp := m.GetForUser(context.Background(), u)
			if resp.SourceState != api.SourceStateError {
				t.Errorf("user %q: expected SourceStateError, got %q", u, resp.SourceState)
			}
			if resp.DegradedReason == nil || strings.Contains(*resp.DegradedReason, dir) {
				t.Errorf("user %q: unsafe degradedReason %v", u, resp.DegradedReason)
			}
		}
	})

	t.Run("media allows empty username in file but strictly rejects mismatched username", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "alice.json"), []byte(`{"lastUpdated":"2026-12-28T22:00:00Z","hoursWatched": 10}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "bob.json"), []byte(`{"username":"alice","lastUpdated":"2026-12-28T22:00:00Z","hoursWatched": 99}`), 0o600); err != nil {
			t.Fatal(err)
		}

		m := NewMediaHighlightsAdapter(MediaHighlightsOptions{
			Dir: dir,
			Now: fixedClock(time.Date(2026, 12, 28, 22, 30, 0, 0, time.UTC)),
		})
		if r := m.GetForUser(context.Background(), "alice"); r.SourceState != api.SourceStateOk || r.HoursWatched == nil || *r.HoursWatched != 10 {
			t.Fatalf("alice empty-username payload failed: %+v", r)
		}
		if r := m.GetForUser(context.Background(), "bob"); r.SourceState != api.SourceStateError || r.HoursWatched != nil {
			t.Fatalf("bob mismatched-username payload was not rejected: %+v", r)
		}
	})
}

func TestChallengerBackupStaleClockAndVerifyStatusBoundaries(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	path := filepath.Join(tmp, "backups.json")
	genAt := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	if err := os.WriteFile(path, []byte(`{
		"generatedAt": "2026-12-28T00:00:00Z",
		"status": "ok",
		"lastNightlyRun": {"finishedAt": "2026-12-28T00:00:00Z", "result": "ok", "errors": []},
		"repositories": [],
		"weeklyVerifyDrill": {"lastRunAt": "2026-12-27T00:00:00Z", "result": "ok"}
	}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var curNow time.Time
	var mu sync.Mutex
	b := NewBackupAdapter(BackupOptions{
		Path:       path,
		StaleAfter: 26 * time.Hour,
		Now: func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return curNow
		},
	})

	// Exactly at 26h boundary -> still Ok (not strictly > staleAfter).
	mu.Lock()
	curNow = genAt.Add(26 * time.Hour)
	mu.Unlock()
	if r := b.GetStatus(context.Background()); r.SourceState != api.SourceStateOk || r.OverallStatus != api.BackupStatusResponseOverallStatusOk {
		t.Fatalf("at exact 26h boundary: expected ok/ok, got %q/%q", r.SourceState, r.OverallStatus)
	}

	// 1ns past 26h boundary -> Stale.
	mu.Lock()
	curNow = genAt.Add(26*time.Hour + time.Nanosecond)
	mu.Unlock()
	if r := b.GetStatus(context.Background()); r.SourceState != api.SourceStateStale || r.OverallStatus != api.BackupStatusResponseOverallStatusStale {
		t.Fatalf("at 26h+1ns: expected stale/stale, got %q/%q", r.SourceState, r.OverallStatus)
	}

	// Error takes precedence over stale when verifyStatus is "error" -> mapped to "failed".
	if err := os.WriteFile(path, []byte(`{
		"generatedAt": "2026-12-20T00:00:00Z",
		"status": "ok",
		"lastNightlyRun": {"finishedAt": "2026-12-20T00:00:00Z", "result": "ok", "errors": []},
		"repositories": [],
		"weeklyVerifyDrill": {"lastRunAt": "2026-12-20T00:00:00Z", "result": "error"}
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	rErr := b.GetStatus(context.Background())
	if rErr.VerifyStatus != api.BackupStatusResponseVerifyStatusFailed || rErr.SourceState != api.SourceStateError || rErr.OverallStatus != api.BackupStatusResponseOverallStatusError {
		t.Fatalf("expected failed verifyStatus & error/error precedence over stale, got %+v", rErr)
	}
}

func TestChallengerUpdatesCooldownConcurrencyAndFailedWrites(t *testing.T) {
	t.Parallel()

	t.Run("exact cooldown boundary and concurrent trigger storm under -race", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		triggerPath := filepath.Join(dir, "updates.trigger")

		var mu sync.Mutex
		curNow := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

		u := NewUpdatesAdapter(UpdatesOptions{
			TriggerPath:     triggerPath,
			TriggerCooldown: 60 * time.Second,
			Now: func() time.Time {
				mu.Lock()
				defer mu.Unlock()
				return curNow
			},
		})

		// Wave 1: 24 concurrent callers -> exactly 1 accepted, 23 429s.
		var accepted, throttled atomic.Int32
		var wg sync.WaitGroup
		for range 24 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, st, _ := u.TriggerRefresh(context.Background(), "alice\nadmin")
				switch st {
				case http.StatusAccepted:
					accepted.Add(1)
				case http.StatusTooManyRequests:
					throttled.Add(1)
				}
			}()
		}
		wg.Wait()
		if accepted.Load() != 1 || throttled.Load() != 23 {
			t.Fatalf("wave 1: expected 1 accepted / 23 throttled, got %d / %d", accepted.Load(), throttled.Load())
		}

		// 1ns before cooldown expires -> still 429.
		mu.Lock()
		curNow = curNow.Add(60*time.Second - time.Nanosecond)
		mu.Unlock()
		if _, st, _ := u.TriggerRefresh(context.Background(), "alice"); st != http.StatusTooManyRequests {
			t.Fatalf("at 60s-1ns: expected 429, got %d", st)
		}

		// At exact 60s -> allowed again.
		mu.Lock()
		curNow = curNow.Add(time.Nanosecond)
		mu.Unlock()
		if _, st, _ := u.TriggerRefresh(context.Background(), "alice"); st != http.StatusAccepted {
			t.Fatalf("at exact 60s: expected 202, got %d", st)
		}
	})

	t.Run("read-only dir failed write does not consume cooldown", func(t *testing.T) {
		t.Parallel()
		if os.Geteuid() == 0 {
			t.Skip("running as root bypasses chmod 0555 write restriction")
		}
		roDir := filepath.Join(t.TempDir(), "ro")
		if err := os.Mkdir(roDir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(roDir, 0o700) }) // #nosec G302 -- restore directory permissions for TempDir cleanup

		u := NewUpdatesAdapter(UpdatesOptions{
			TriggerPath:     filepath.Join(roDir, "updates.trigger"),
			TriggerCooldown: 60 * time.Second,
			Now:             fixedClock(time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)),
		})

		_, st1, err1 := u.TriggerRefresh(context.Background(), "alice")
		if st1 != http.StatusInternalServerError || err1 == nil {
			t.Fatalf("expected 500 on read-only dir, got %d (%+v)", st1, err1)
		}

		// Restore write permissions and retry at the exact same timestamp -> must succeed.
		if err := os.Chmod(roDir, 0o700); err != nil { // #nosec G302 -- restore directory write permissions for test retry
			t.Fatal(err)
		}
		res2, st2, err2 := u.TriggerRefresh(context.Background(), "alice")
		if st2 != http.StatusAccepted || err2 != nil || res2 == nil {
			t.Fatalf("expected 202 immediately after dir becomes writable, got %d (%+v)", st2, err2)
		}
	})
}
