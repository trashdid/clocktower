package statusfiles

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/api"
)

func fixtureStatusPath(parts ...string) string {
	elems := append([]string{"..", "..", "..", "fixtures", "status"}, parts...)
	return filepath.Join(elems...)
}

func fixedClock(t time.Time) func() time.Time {
	return func() time.Time {
		return t
	}
}

func TestMediaHighlightsAdapter_FixturesAndValidation(t *testing.T) {
	t.Parallel()

	mediaDir := fixtureStatusPath("media")
	withinWindow := time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)

	t.Run("happy path alice fixture", func(t *testing.T) {
		t.Parallel()
		adapter := NewMediaHighlightsAdapter(MediaHighlightsOptions{
			Dir:        mediaDir,
			StaleAfter: 24 * time.Hour,
			Now:        fixedClock(withinWindow),
		})

		resp := adapter.GetForUser(context.Background(), "alice")
		if resp.SourceState != api.SourceStateOk {
			t.Fatalf("expected sourceState ok, got %q (reason=%v)", resp.SourceState, resp.DegradedReason)
		}
		if resp.Username != "alice" {
			t.Fatalf("expected username alice, got %q", resp.Username)
		}
		if resp.HoursWatched == nil || *resp.HoursWatched != 42.5 {
			t.Fatalf("expected hoursWatched 42.5, got %v", resp.HoursWatched)
		}
		if resp.TotalPlays == nil || *resp.TotalPlays != 67 {
			t.Fatalf("expected totalPlays 67, got %v", resp.TotalPlays)
		}
		if resp.MoviesCompleted == nil || *resp.MoviesCompleted != 11 {
			t.Fatalf("expected moviesCompleted 11, got %v", resp.MoviesCompleted)
		}
		if resp.EpisodesCompleted == nil || *resp.EpisodesCompleted != 56 {
			t.Fatalf("expected episodesCompleted 56, got %v", resp.EpisodesCompleted)
		}
		if resp.TopTitle == nil || *resp.TopTitle != "Severance" {
			t.Fatalf("expected topTitle Severance, got %v", resp.TopTitle)
		}
		if resp.LastWatchedTitle == nil || *resp.LastWatchedTitle != "Dune: Part Two" {
			t.Fatalf("expected lastWatchedTitle Dune: Part Two, got %v", resp.LastWatchedTitle)
		}
		if resp.StatsUrl == nil || *resp.StatsUrl != "https://stats.home.example.test" {
			t.Fatalf("unexpected statsUrl: %v", resp.StatsUrl)
		}
		if resp.WrappedUrl == nil || *resp.WrappedUrl != "https://stats.home.example.test/wrapped/alice" {
			t.Fatalf("unexpected wrappedUrl: %v", resp.WrappedUrl)
		}
		if resp.DegradedReason != nil {
			t.Fatalf("expected nil degradedReason, got %q", *resp.DegradedReason)
		}
	})

	t.Run("configured URLs override payload URLs", func(t *testing.T) {
		t.Parallel()
		adapter := NewMediaHighlightsAdapter(MediaHighlightsOptions{
			Dir:        mediaDir,
			StatsURL:   "https://override.example.test/stats",
			WrappedURL: "https://override.example.test/wrapped",
			Now:        fixedClock(withinWindow),
		})
		resp := adapter.GetForUser(context.Background(), "alice")
		if resp.SourceState != api.SourceStateOk {
			t.Fatalf("expected sourceState ok, got %q", resp.SourceState)
		}
		if resp.StatsUrl == nil || *resp.StatsUrl != "https://override.example.test/stats" {
			t.Fatalf("expected overridden statsUrl, got %v", resp.StatsUrl)
		}
		if resp.WrappedUrl == nil || *resp.WrappedUrl != "https://override.example.test/wrapped" {
			t.Fatalf("expected overridden wrappedUrl, got %v", resp.WrappedUrl)
		}
	})

	t.Run("missing user bob returns missing state", func(t *testing.T) {
		t.Parallel()
		adapter := NewMediaHighlightsAdapter(MediaHighlightsOptions{
			Dir:        mediaDir,
			StatsURL:   "https://stats.example.test",
			WrappedURL: "https://wrapped.example.test",
			Now:        fixedClock(withinWindow),
		})
		resp := adapter.GetForUser(context.Background(), "bob")
		if resp.SourceState != api.SourceStateMissing {
			t.Fatalf("expected missing, got %q", resp.SourceState)
		}
		if resp.Username != "bob" {
			t.Fatalf("expected username bob, got %q", resp.Username)
		}
		if resp.DegradedReason == nil || *resp.DegradedReason == "" {
			t.Fatal("expected non-empty degradedReason")
		}
		if resp.StatsUrl == nil || *resp.StatsUrl != "https://stats.example.test" {
			t.Fatalf("expected configured statsUrl on missing, got %v", resp.StatsUrl)
		}
	})

	t.Run("stale media highlights preserves metrics", func(t *testing.T) {
		t.Parallel()
		staleNow := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
		adapter := NewMediaHighlightsAdapter(MediaHighlightsOptions{
			Dir:        mediaDir,
			StaleAfter: 24 * time.Hour,
			Now:        fixedClock(staleNow),
		})
		resp := adapter.GetForUser(context.Background(), "alice")
		if resp.SourceState != api.SourceStateStale {
			t.Fatalf("expected stale, got %q", resp.SourceState)
		}
		if resp.DegradedReason == nil {
			t.Fatal("expected degradedReason for stale state")
		}
		if resp.HoursWatched == nil || *resp.HoursWatched != 42.5 {
			t.Fatalf("expected summary fields preserved on stale, got %v", resp.HoursWatched)
		}
	})

	t.Run("rejects unsafe and traversal usernames without leaking paths", func(t *testing.T) {
		t.Parallel()
		tmpDir := t.TempDir()
		adapter := NewMediaHighlightsAdapter(MediaHighlightsOptions{Dir: tmpDir})
		badUsers := []string{"", ".", "..", "../alice", "a/b", `a\b`, "alice\x00", "alice..bob", "alice bob"}
		for _, u := range badUsers {
			resp := adapter.GetForUser(context.Background(), u)
			if resp.SourceState != api.SourceStateError {
				t.Fatalf("username %q: expected error state, got %q", u, resp.SourceState)
			}
			if resp.DegradedReason == nil || strings.Contains(*resp.DegradedReason, tmpDir) {
				t.Fatalf("username %q: invalid degradedReason %v", u, resp.DegradedReason)
			}
		}
	})

	t.Run("rejects symlink escape and non-regular files", func(t *testing.T) {
		t.Parallel()
		baseDir := t.TempDir()
		outsideDir := t.TempDir()
		outsideFile := filepath.Join(outsideDir, "secret.json")
		if err := os.WriteFile(outsideFile, []byte(`{"username":"eve","hoursWatched":99}`), 0o600); err != nil {
			t.Fatalf("write outside file: %v", err)
		}
		if err := os.Symlink(outsideFile, filepath.Join(baseDir, "eve.json")); err != nil {
			t.Fatalf("create symlink: %v", err)
		}
		if err := os.Mkdir(filepath.Join(baseDir, "diruser.json"), 0o750); err != nil {
			t.Fatalf("create directory entry: %v", err)
		}

		adapter := NewMediaHighlightsAdapter(MediaHighlightsOptions{Dir: baseDir})

		eveResp := adapter.GetForUser(context.Background(), "eve")
		if eveResp.SourceState != api.SourceStateError {
			t.Fatalf("expected error on symlink escape, got %q", eveResp.SourceState)
		}
		if eveResp.HoursWatched != nil {
			t.Fatalf("expected no leaked data from symlink target, got %v", *eveResp.HoursWatched)
		}
		if eveResp.DegradedReason == nil || strings.Contains(*eveResp.DegradedReason, baseDir) || strings.Contains(*eveResp.DegradedReason, outsideDir) {
			t.Fatalf("degradedReason leaked path: %v", eveResp.DegradedReason)
		}

		dirResp := adapter.GetForUser(context.Background(), "diruser")
		if dirResp.SourceState != api.SourceStateError {
			t.Fatalf("expected error on non-regular directory entry, got %q", dirResp.SourceState)
		}
	})

	t.Run("rejects mismatched non-empty username in payload", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "mallory.json"), []byte(`{"username":"alice","hoursWatched":42.5}`), 0o600); err != nil {
			t.Fatalf("write file: %v", err)
		}
		adapter := NewMediaHighlightsAdapter(MediaHighlightsOptions{Dir: dir})
		resp := adapter.GetForUser(context.Background(), "mallory")
		if resp.SourceState != api.SourceStateError {
			t.Fatalf("expected error on username mismatch, got %q", resp.SourceState)
		}
		if resp.HoursWatched != nil {
			t.Fatal("expected mismatched user's metrics not to be returned")
		}

		// Also verify adapter-level guard when a custom decoder forgets to check username.
		customAdapter := NewMediaHighlightsAdapter(MediaHighlightsOptions{
			Dir: dir,
			Decoder: MediaHighlightsDecoderFunc(func(_ []byte, _ string) (MediaHighlightsData, error) {
				hw := 12.0
				return MediaHighlightsData{Username: "alice", HoursWatched: &hw}, nil
			}),
		})
		customResp := customAdapter.GetForUser(context.Background(), "mallory")
		if customResp.SourceState != api.SourceStateError || customResp.HoursWatched != nil {
			t.Fatalf("expected adapter-level username mismatch rejection, got %+v", customResp)
		}
	})

	t.Run("pluggable custom decoder and error cases", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "charlie.json"), []byte(`{"custom":true}`), 0o600); err != nil {
			t.Fatalf("write custom file: %v", err)
		}

		custom := NewMediaHighlightsAdapter(MediaHighlightsOptions{
			Dir: dir,
			Decoder: MediaHighlightsDecoderFunc(func(_ []byte, expected string) (MediaHighlightsData, error) {
				plays := 19
				top := "Andor"
				return MediaHighlightsData{
					Username:   expected,
					TotalPlays: &plays,
					TopTitle:   &top,
				}, nil
			}),
		})
		resp := custom.GetForUser(context.Background(), "charlie")
		if resp.SourceState != api.SourceStateOk || resp.TotalPlays == nil || *resp.TotalPlays != 19 {
			t.Fatalf("unexpected custom decoder response: %+v", resp)
		}

		cancelledCtx, cancel := context.WithCancel(context.Background())
		cancel()
		if cResp := custom.GetForUser(cancelledCtx, "charlie"); cResp.SourceState != api.SourceStateError {
			t.Fatalf("expected error on cancelled ctx, got %q", cResp.SourceState)
		}

		unconfigured := NewMediaHighlightsAdapter(MediaHighlightsOptions{})
		if uResp := unconfigured.GetForUser(context.Background(), "charlie"); uResp.SourceState != api.SourceStateMissing {
			t.Fatalf("expected missing when dir unconfigured, got %q", uResp.SourceState)
		}
	})
}

func TestSecurityAdapter_FixturesAndCustomDecoder(t *testing.T) {
	t.Parallel()

	withinWindow := time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)

	t.Run("security-ok fixture", func(t *testing.T) {
		t.Parallel()
		adapter := NewSecurityAdapter(SecurityOptions{
			Path:       fixtureStatusPath("security-ok.json"),
			StaleAfter: 2 * time.Hour,
			Now:        fixedClock(withinWindow),
		})
		resp := adapter.GetStatus(context.Background())
		if resp.SourceState != api.SourceStateOk {
			t.Fatalf("expected ok, got %q (reason=%v)", resp.SourceState, resp.DegradedReason)
		}
		if resp.ThreatLevel != api.SecurityStatusResponseThreatLevelLow {
			t.Fatalf("expected low threatLevel, got %q", resp.ThreatLevel)
		}
		if resp.ActiveBans != 0 || resp.TotalBans24h != 20 || resp.GeoIpDrops24h != 118 || resp.FlaggedProbes24h != 0 {
			t.Fatalf("unexpected counts: %+v", resp)
		}
		if resp.CrowdsecStatus == nil || *resp.CrowdsecStatus != "connected" {
			t.Fatalf("expected crowdsecStatus connected, got %v", resp.CrowdsecStatus)
		}
		if len(resp.Jails) != 2 || resp.Jails[0].Status != "ok" {
			t.Fatalf("unexpected jails: %+v", resp.Jails)
		}
		if len(resp.RecentEvents) != 1 || resp.RecentEvents[0].Summary != "sshd unban 198.51.100.42" {
			t.Fatalf("unexpected recentEvents: %+v", resp.RecentEvents)
		}
	})

	t.Run("security-active-bans fixture", func(t *testing.T) {
		t.Parallel()
		adapter := NewSecurityAdapter(SecurityOptions{
			Path:       fixtureStatusPath("degraded", "security-active-bans.json"),
			StaleAfter: 2 * time.Hour,
			Now:        fixedClock(withinWindow),
		})
		resp := adapter.GetStatus(context.Background())
		if resp.SourceState != api.SourceStateOk {
			t.Fatalf("expected ok, got %q", resp.SourceState)
		}
		if resp.ThreatLevel != api.SecurityStatusResponseThreatLevelElevated {
			t.Fatalf("expected elevated threatLevel, got %q", resp.ThreatLevel)
		}
		if resp.ActiveBans != 3 || resp.TotalBans24h != 40 || resp.FlaggedProbes24h != 7 || resp.GeoIpDrops24h != 942 || resp.CrowdsecDecisions != 4 {
			t.Fatalf("unexpected active-bans counts: %+v", resp)
		}
		if len(resp.Jails) != 2 || resp.Jails[0].Status != "alert" || resp.Jails[1].Status != "alert" {
			t.Fatalf("expected alert jail statuses, got %+v", resp.Jails)
		}
	})

	t.Run("security-malformed fixture", func(t *testing.T) {
		t.Parallel()
		adapter := NewSecurityAdapter(SecurityOptions{
			Path: fixtureStatusPath("degraded", "security-malformed.json"),
			Now:  fixedClock(withinWindow),
		})
		resp := adapter.GetStatus(context.Background())
		if resp.SourceState != api.SourceStateError {
			t.Fatalf("expected error, got %q", resp.SourceState)
		}
		if resp.ThreatLevel != api.SecurityStatusResponseThreatLevelUnknown {
			t.Fatalf("expected unknown threatLevel, got %q", resp.ThreatLevel)
		}
		if resp.Jails == nil || resp.RecentEvents == nil {
			t.Fatal("expected non-nil empty Jails and RecentEvents slices")
		}
	})

	t.Run("stale missing and custom decoder", func(t *testing.T) {
		t.Parallel()
		staleAdapter := NewSecurityAdapter(SecurityOptions{
			Path:       fixtureStatusPath("security-ok.json"),
			StaleAfter: 2 * time.Hour,
			Now:        fixedClock(time.Date(2026, 12, 29, 2, 0, 0, 0, time.UTC)),
		})
		if resp := staleAdapter.GetStatus(context.Background()); resp.SourceState != api.SourceStateStale || resp.DegradedReason == nil {
			t.Fatalf("expected stale security state, got %+v", resp)
		}

		missingAdapter := NewSecurityAdapter(SecurityOptions{
			Path: filepath.Join(t.TempDir(), "does-not-exist.json"),
		})
		if resp := missingAdapter.GetStatus(context.Background()); resp.SourceState != api.SourceStateMissing || resp.Jails == nil || resp.RecentEvents == nil {
			t.Fatalf("expected missing with non-nil slices, got %+v", resp)
		}

		tmpFile := filepath.Join(t.TempDir(), "custom-sec.json")
		if err := os.WriteFile(tmpFile, []byte(`{"vendor":"custom"}`), 0o600); err != nil {
			t.Fatalf("write custom security file: %v", err)
		}
		custom := NewSecurityAdapter(SecurityOptions{
			Path: tmpFile,
			Decoder: SecurityDecoderFunc(func(_ []byte) (SecurityData, error) {
				return SecurityData{
					Status:            "error",
					ActiveBans:        6,
					CrowdsecDecisions: 2,
				}, nil
			}),
		})
		cResp := custom.GetStatus(context.Background())
		if cResp.SourceState != api.SourceStateOk || cResp.ThreatLevel != api.SecurityStatusResponseThreatLevelHigh {
			t.Fatalf("expected high threatLevel from custom decoder, got %+v", cResp)
		}

		cancelledCtx, cancel := context.WithCancel(context.Background())
		cancel()
		if resp := custom.GetStatus(cancelledCtx); resp.SourceState != api.SourceStateError {
			t.Fatalf("expected error on cancelled ctx, got %q", resp.SourceState)
		}
	})
}

func TestBackupAdapter_FixturesAndCustomDecoder(t *testing.T) {
	t.Parallel()

	withinWindow := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

	t.Run("backups-ok fixture", func(t *testing.T) {
		t.Parallel()
		adapter := NewBackupAdapter(BackupOptions{
			Path:       fixtureStatusPath("backups-ok.json"),
			StaleAfter: 26 * time.Hour,
			Now:        fixedClock(withinWindow),
		})
		resp := adapter.GetStatus(context.Background())
		if resp.SourceState != api.SourceStateOk || resp.OverallStatus != api.BackupStatusResponseOverallStatusOk {
			t.Fatalf("expected ok/ok, got %q/%q (reason=%v)", resp.SourceState, resp.OverallStatus, resp.DegradedReason)
		}
		if resp.VerifyStatus != api.BackupStatusResponseVerifyStatusOk {
			t.Fatalf("expected verifyStatus ok, got %q", resp.VerifyStatus)
		}
		if len(resp.Repositories) != 2 || resp.Repositories[0].Name != "hdd-archive" || resp.Repositories[0].SizeBytes != 4294967296000 {
			t.Fatalf("unexpected repositories: %+v", resp.Repositories)
		}
		if len(resp.Errors) != 0 {
			t.Fatalf("expected empty errors, got %v", resp.Errors)
		}
	})

	t.Run("backups-stale fixture", func(t *testing.T) {
		t.Parallel()
		adapter := NewBackupAdapter(BackupOptions{
			Path:       fixtureStatusPath("degraded", "backups-stale.json"),
			StaleAfter: 26 * time.Hour,
			Now:        fixedClock(withinWindow),
		})
		resp := adapter.GetStatus(context.Background())
		if resp.SourceState != api.SourceStateStale || resp.OverallStatus != api.BackupStatusResponseOverallStatusStale {
			t.Fatalf("expected stale/stale, got %q/%q", resp.SourceState, resp.OverallStatus)
		}
		if resp.DegradedReason == nil {
			t.Fatal("expected degradedReason for stale backup")
		}
	})

	t.Run("backups-error fixture maps verify error to failed", func(t *testing.T) {
		t.Parallel()
		adapter := NewBackupAdapter(BackupOptions{
			Path:       fixtureStatusPath("degraded", "backups-error.json"),
			StaleAfter: 26 * time.Hour,
			Now:        fixedClock(withinWindow),
		})
		resp := adapter.GetStatus(context.Background())
		if resp.SourceState != api.SourceStateError || resp.OverallStatus != api.BackupStatusResponseOverallStatusError {
			t.Fatalf("expected error/error, got %q/%q", resp.SourceState, resp.OverallStatus)
		}
		if resp.VerifyStatus != api.BackupStatusResponseVerifyStatusFailed {
			t.Fatalf("expected verifyStatus failed, got %q", resp.VerifyStatus)
		}
		if len(resp.Errors) != 2 {
			t.Fatalf("expected 2 errors, got %v", resp.Errors)
		}
		if len(resp.Repositories) != 2 || resp.Repositories[0].Status != api.BackupRepositoryStatusError || resp.Repositories[1].Status != api.BackupRepositoryStatusOk {
			t.Fatalf("unexpected repository statuses: %+v", resp.Repositories)
		}
	})

	t.Run("missing malformed and custom decoder", func(t *testing.T) {
		t.Parallel()
		missing := NewBackupAdapter(BackupOptions{Path: filepath.Join(t.TempDir(), "missing.json")})
		mResp := missing.GetStatus(context.Background())
		if mResp.SourceState != api.SourceStateMissing || mResp.OverallStatus != api.BackupStatusResponseOverallStatusMissing {
			t.Fatalf("expected missing/missing, got %+v", mResp)
		}
		if mResp.Repositories == nil || mResp.Errors == nil {
			t.Fatal("expected non-nil empty slices")
		}

		badFile := filepath.Join(t.TempDir(), "bad.json")
		if err := os.WriteFile(badFile, []byte("{bad"), 0o600); err != nil {
			t.Fatalf("write bad json: %v", err)
		}
		malformed := NewBackupAdapter(BackupOptions{Path: badFile})
		bResp := malformed.GetStatus(context.Background())
		if bResp.SourceState != api.SourceStateError || bResp.OverallStatus != api.BackupStatusResponseOverallStatusError {
			t.Fatalf("expected error/error, got %+v", bResp)
		}

		customFile := filepath.Join(t.TempDir(), "custom.json")
		if err := os.WriteFile(customFile, []byte(`{"custom":1}`), 0o600); err != nil {
			t.Fatalf("write custom json: %v", err)
		}
		custom := NewBackupAdapter(BackupOptions{
			Path: customFile,
			Decoder: BackupDecoderFunc(func(_ []byte) (BackupData, error) {
				return BackupData{
					Status:       "ok",
					VerifyStatus: api.BackupStatusResponseVerifyStatusStale,
				}, nil
			}),
		})
		cResp := custom.GetStatus(context.Background())
		if cResp.SourceState != api.SourceStateOk || cResp.VerifyStatus != api.BackupStatusResponseVerifyStatusStale {
			t.Fatalf("unexpected custom backup response: %+v", cResp)
		}

		cancelledCtx, cancel := context.WithCancel(context.Background())
		cancel()
		if resp := custom.GetStatus(cancelledCtx); resp.SourceState != api.SourceStateError {
			t.Fatalf("expected error on cancelled ctx, got %q", resp.SourceState)
		}
	})
}

func TestUpdatesAdapter_StatusAndTriggerRefresh(t *testing.T) {
	t.Parallel()

	withinWindow := time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)

	t.Run("updates-ok and updates-pending fixtures", func(t *testing.T) {
		t.Parallel()
		okAdapter := NewUpdatesAdapter(UpdatesOptions{
			StatusPath: fixtureStatusPath("updates-ok.json"),
			StaleAfter: 24 * time.Hour,
			Now:        fixedClock(withinWindow),
		})
		okResp := okAdapter.GetStatus(context.Background())
		if okResp.SourceState != api.SourceStateOk || okResp.PendingCount != 0 || len(okResp.Items) != 0 {
			t.Fatalf("unexpected updates-ok response: %+v", okResp)
		}

		pendingAdapter := NewUpdatesAdapter(UpdatesOptions{
			StatusPath: fixtureStatusPath("degraded", "updates-pending.json"),
			StaleAfter: 24 * time.Hour,
			Now:        fixedClock(withinWindow),
		})
		pResp := pendingAdapter.GetStatus(context.Background())
		if pResp.SourceState != api.SourceStateOk || pResp.PendingCount != 3 || len(pResp.Items) != 3 {
			t.Fatalf("unexpected updates-pending response: %+v", pResp)
		}
		if pResp.Items[2].Name != "streamystats" || pResp.Items[2].Pinned {
			t.Fatalf("unexpected 3rd update item: %+v", pResp.Items[2])
		}
	})

	t.Run("stale missing malformed and custom decoder", func(t *testing.T) {
		t.Parallel()
		stale := NewUpdatesAdapter(UpdatesOptions{
			StatusPath: fixtureStatusPath("updates-ok.json"),
			StaleAfter: 24 * time.Hour,
			Now:        fixedClock(time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)),
		})
		if resp := stale.GetStatus(context.Background()); resp.SourceState != api.SourceStateStale {
			t.Fatalf("expected stale, got %q", resp.SourceState)
		}

		missing := NewUpdatesAdapter(UpdatesOptions{StatusPath: filepath.Join(t.TempDir(), "missing.json")})
		if resp := missing.GetStatus(context.Background()); resp.SourceState != api.SourceStateMissing || resp.Items == nil {
			t.Fatalf("expected missing with non-nil items, got %+v", resp)
		}

		customFile := filepath.Join(t.TempDir(), "custom-updates.json")
		if err := os.WriteFile(customFile, []byte(`{"x":1}`), 0o600); err != nil {
			t.Fatalf("write file: %v", err)
		}
		custom := NewUpdatesAdapter(UpdatesOptions{
			StatusPath: customFile,
			Decoder: UpdatesDecoderFunc(func(_ []byte) (UpdatesData, error) {
				return UpdatesData{
					PendingCount: 1,
					Items:        []api.UpdateItem{{Name: "caddy", CurrentVersion: "2.8", LatestVersion: "2.9", Pinned: true}},
				}, nil
			}),
		})
		if resp := custom.GetStatus(context.Background()); resp.SourceState != api.SourceStateOk || resp.PendingCount != 1 {
			t.Fatalf("unexpected custom updates response: %+v", resp)
		}

		badDecoder := NewUpdatesAdapter(UpdatesOptions{
			StatusPath: customFile,
			Decoder: UpdatesDecoderFunc(func(_ []byte) (UpdatesData, error) {
				return UpdatesData{}, errors.New("decode error")
			}),
		})
		if resp := badDecoder.GetStatus(context.Background()); resp.SourceState != api.SourceStateError {
			t.Fatalf("expected error on decode failure, got %q", resp.SourceState)
		}
	})

	t.Run("atomic trigger write, cooldown near epoch, and reset after cooldown", func(t *testing.T) {
		t.Parallel()
		triggerDir := t.TempDir()
		triggerPath := filepath.Join(triggerDir, "updates-refresh.trigger")
		now := time.Unix(5, 0).UTC() // Near epoch to verify hasTriggered flag behavior.

		adapter := NewUpdatesAdapter(UpdatesOptions{
			TriggerPath:     triggerPath,
			TriggerCooldown: 60 * time.Second,
			Now: func() time.Time {
				return now
			},
		})

		res, status, errResp := adapter.TriggerRefresh(context.Background(), "alice")
		if errResp != nil || status != http.StatusAccepted || res == nil || res.Status != api.Accepted {
			t.Fatalf("expected 202 accepted, got status=%d res=%+v err=%+v", status, res, errResp)
		}

		// Verify trigger file exists, has expected JSON, and no leftover temp files remain.
		// #nosec G304 -- test reads temporary trigger file created inside t.TempDir().
		content, err := os.ReadFile(triggerPath)
		if err != nil {
			t.Fatalf("read trigger file: %v", err)
		}
		var written struct {
			RequestedAt string `json:"requestedAt"`
			RequestedBy string `json:"requestedBy"`
		}
		if err := json.Unmarshal(content, &written); err != nil {
			t.Fatalf("decode trigger file: %v", err)
		}
		if written.RequestedBy != "alice" {
			t.Fatalf("expected requestedBy alice, got %q", written.RequestedBy)
		}
		entries, err := os.ReadDir(triggerDir)
		if err != nil || len(entries) != 1 || entries[0].Name() != "updates-refresh.trigger" {
			t.Fatalf("unexpected directory entries after atomic rename: %+v (err=%v)", entries, err)
		}

		// Second immediate call hits 429 cooldown without writing disk.
		now = now.Add(10 * time.Second)
		res2, status2, errResp2 := adapter.TriggerRefresh(context.Background(), "alice")
		if res2 != nil || status2 != http.StatusTooManyRequests || errResp2 == nil || errResp2.Code != "cooldown_active" {
			t.Fatalf("expected 429 cooldown_active, got status=%d res=%+v err=%+v", status2, res2, errResp2)
		}

		// Advance past cooldown -> succeeds again.
		now = now.Add(55 * time.Second)
		res3, status3, errResp3 := adapter.TriggerRefresh(context.Background(), "alice")
		if errResp3 != nil || status3 != http.StatusAccepted || res3 == nil {
			t.Fatalf("expected 202 after cooldown, got status=%d res=%+v err=%+v", status3, res3, errResp3)
		}
	})

	t.Run("missing or unwritable trigger dir returns 500 without advancing cooldown or leaking path", func(t *testing.T) {
		t.Parallel()
		parent := t.TempDir()
		missingSubdir := filepath.Join(parent, "not-created-yet")
		triggerPath := filepath.Join(missingSubdir, "updates-refresh.trigger")
		now := time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)

		adapter := NewUpdatesAdapter(UpdatesOptions{
			TriggerPath:     triggerPath,
			TriggerCooldown: 60 * time.Second,
			Now:             fixedClock(now),
		})

		res, status, errResp := adapter.TriggerRefresh(context.Background(), "alice")
		if res != nil || status != http.StatusInternalServerError || errResp == nil {
			t.Fatalf("expected 500 error, got status=%d res=%+v err=%+v", status, res, errResp)
		}
		if strings.Contains(errResp.Message, parent) || (errResp.Details != nil && strings.Contains(*errResp.Details, parent)) {
			t.Fatalf("error response leaked host path: %+v", errResp)
		}

		// Create the missing directory and retry immediately; cooldown must NOT have advanced.
		if err := os.Mkdir(missingSubdir, 0o750); err != nil {
			t.Fatalf("create trigger dir: %v", err)
		}
		res2, status2, errResp2 := adapter.TriggerRefresh(context.Background(), "alice")
		if errResp2 != nil || status2 != http.StatusAccepted || res2 == nil {
			t.Fatalf("expected 202 immediately after dir recovery (no false cooldown), got status=%d res=%+v err=%+v", status2, res2, errResp2)
		}
	})

	t.Run("cancelled context and concurrent trigger race check", func(t *testing.T) {
		t.Parallel()
		triggerPath := filepath.Join(t.TempDir(), "updates-refresh.trigger")
		adapter := NewUpdatesAdapter(UpdatesOptions{
			TriggerPath:     triggerPath,
			TriggerCooldown: 60 * time.Second,
			Now:             fixedClock(time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)),
		})

		cancelledCtx, cancel := context.WithCancel(context.Background())
		cancel()
		_, status, errResp := adapter.TriggerRefresh(cancelledCtx, "alice")
		if status != http.StatusInternalServerError || errResp == nil {
			t.Fatalf("expected 500 on cancelled context, got status=%d err=%+v", status, errResp)
		}

		var wg sync.WaitGroup
		accepted := 0
		cooldowns := 0
		var countMu sync.Mutex

		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, st, _ := adapter.TriggerRefresh(context.Background(), "alice")
				countMu.Lock()
				switch st {
				case http.StatusAccepted:
					accepted++
				case http.StatusTooManyRequests:
					cooldowns++
				}
				countMu.Unlock()
			}()
		}
		wg.Wait()

		if accepted != 1 || cooldowns != 7 {
			t.Fatalf("expected 1 accepted and 7 cooldowns under concurrency, got accepted=%d cooldowns=%d", accepted, cooldowns)
		}
	})
}
