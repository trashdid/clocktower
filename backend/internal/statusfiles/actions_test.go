package statusfiles

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAdminActionsAdapter_TriggerAndCooldown(t *testing.T) {
	dir := t.TempDir()
	clock := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	a := NewAdminActionsAdapter(ActionsOptions{
		TriggersDir: dir,
		Now:         func() time.Time { return clock },
	})

	if a.LastTriggeredAt("rescan") != nil {
		t.Fatal("expected nil LastTriggeredAt before first trigger")
	}

	resp, status, errResp := a.TriggerAction(context.Background(), "rescan", "rescan.trigger", 30*time.Second, "alice")
	if errResp != nil || status != http.StatusAccepted || resp == nil {
		t.Fatalf("expected 202, got status=%d err=%+v", status, errResp)
	}
	if resp.ActionId != "rescan" || resp.CooldownSeconds != 30 {
		t.Errorf("unexpected response: %+v", resp)
	}

	target := filepath.Join(dir, "rescan.trigger")
	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("trigger file missing: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
	raw, _ := os.ReadFile(target) // #nosec G304 -- temp test file under t.TempDir()
	if !strings.Contains(string(raw), `"actionId":"rescan"`) || !strings.Contains(string(raw), `"requestedBy":"alice"`) {
		t.Errorf("unexpected payload: %s", raw)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("expected only the trigger file (no temp leftovers), got %d entries", len(entries))
	}
	if last := a.LastTriggeredAt("rescan"); last == nil || !last.Equal(clock) {
		t.Errorf("LastTriggeredAt = %v", last)
	}

	// Same action within cooldown -> 429; a different action is independent.
	if _, st, e := a.TriggerAction(context.Background(), "rescan", "rescan.trigger", 30*time.Second, "alice"); st != http.StatusTooManyRequests || e == nil || e.Code != "cooldown_active" {
		t.Errorf("expected 429 cooldown_active, got %d %+v", st, e)
	}
	if _, st, _ := a.TriggerAction(context.Background(), "verify", "verify.trigger", 30*time.Second, "alice"); st != http.StatusAccepted {
		t.Errorf("independent action should be accepted, got %d", st)
	}

	clock = clock.Add(31 * time.Second)
	if _, st, _ := a.TriggerAction(context.Background(), "rescan", "rescan.trigger", 30*time.Second, "alice"); st != http.StatusAccepted {
		t.Errorf("expected 202 after cooldown, got %d", st)
	}
}

func TestAdminActionsAdapter_RejectsUnsafeAndEscapes(t *testing.T) {
	dir := t.TempDir()
	a := NewAdminActionsAdapter(ActionsOptions{TriggersDir: dir})

	for _, name := range []string{"../evil", "a/b", "..", "", "a\\b"} {
		if _, st, e := a.TriggerAction(context.Background(), "x", name, time.Second, "alice"); st != http.StatusInternalServerError || e == nil {
			t.Errorf("trigger_file %q should be rejected, got %d", name, st)
		}
	}
	if _, st, _ := a.TriggerAction(context.Background(), "../x", "ok.trigger", time.Second, "alice"); st != http.StatusInternalServerError {
		t.Errorf("unsafe action id should be rejected, got %d", st)
	}

	// Symlinked target pointing outside the triggers dir must not be replaced/followed.
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link.trigger")); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}
	if _, st, e := a.TriggerAction(context.Background(), "link", "link.trigger", time.Second, "alice"); st != http.StatusInternalServerError || e == nil {
		t.Errorf("symlink target should be rejected, got %d", st)
	}
	if raw, _ := os.ReadFile(outside); string(raw) != "secret" { // #nosec G304 -- temp test file under t.TempDir()
		t.Errorf("outside file was modified: %q", raw)
	}
}

func TestAdminActionsAdapter_SymlinkedTriggersDirResolved(t *testing.T) {
	real := t.TempDir()
	linkParent := t.TempDir()
	link := filepath.Join(linkParent, "triggers")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}
	a := NewAdminActionsAdapter(ActionsOptions{TriggersDir: link})
	if _, st, e := a.TriggerAction(context.Background(), "a", "a.trigger", time.Second, "alice"); st != http.StatusAccepted {
		t.Fatalf("expected 202 via symlinked dir, got %d %+v", st, e)
	}
	if _, err := os.Stat(filepath.Join(real, "a.trigger")); err != nil {
		t.Errorf("trigger not written to resolved dir: %v", err)
	}
}

func TestAdminActionsAdapter_Unwritable500(t *testing.T) {
	parent := t.TempDir()
	file := filepath.Join(parent, "iam-a-file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := NewAdminActionsAdapter(ActionsOptions{TriggersDir: filepath.Join(file, "sub")})
	if _, st, e := a.TriggerAction(context.Background(), "a", "a.trigger", time.Second, "alice"); st != http.StatusInternalServerError || e == nil || e.Code != "trigger_write_failed" {
		t.Errorf("expected 500 trigger_write_failed, got %d %+v", st, e)
	}
	if _, st, _ := NewAdminActionsAdapter(ActionsOptions{}).TriggerAction(context.Background(), "a", "a.trigger", time.Second, "alice"); st != http.StatusInternalServerError {
		t.Errorf("unset dir should 500, got %d", st)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, st, _ := a.TriggerAction(ctx, "a", "a.trigger", time.Second, "alice"); st != http.StatusInternalServerError {
		t.Errorf("cancelled ctx should 500, got %d", st)
	}
}

func TestAdminActionsAdapter_ConcurrentSingleWinner(t *testing.T) {
	dir := t.TempDir()
	a := NewAdminActionsAdapter(ActionsOptions{TriggersDir: dir})
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted := 0
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, st, _ := a.TriggerAction(context.Background(), "a", "a.trigger", time.Minute, "alice"); st == http.StatusAccepted {
				mu.Lock()
				accepted++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if accepted != 1 {
		t.Errorf("accepted = %d, want exactly 1 within cooldown", accepted)
	}
}

func TestUpdatesTrigger_Mode0600AndSymlinkRejected(t *testing.T) {
	dir := t.TempDir()
	trigger := filepath.Join(dir, "updates-refresh.trigger")
	a := NewUpdatesAdapter(UpdatesOptions{TriggerPath: trigger, TriggerCooldown: time.Second})
	if _, st, e := a.TriggerRefresh(context.Background(), "alice"); st != http.StatusAccepted {
		t.Fatalf("expected 202, got %d %+v", st, e)
	}
	info, err := os.Stat(trigger)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 trigger, got %v %v", info, err)
	}

	dir2 := t.TempDir()
	outside := filepath.Join(t.TempDir(), "o.txt")
	_ = os.WriteFile(outside, []byte("secret"), 0o600)
	link := filepath.Join(dir2, "updates-refresh.trigger")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}
	b := NewUpdatesAdapter(UpdatesOptions{TriggerPath: link})
	if _, st, _ := b.TriggerRefresh(context.Background(), "alice"); st != http.StatusInternalServerError {
		t.Errorf("symlink trigger target should 500, got %d", st)
	}
}
