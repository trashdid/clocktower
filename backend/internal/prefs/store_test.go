package prefs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/api"
)

func TestStoreDiskPersistenceAndPartialPatch(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "prefs")
	baseTime := time.Date(2026, 12, 31, 18, 0, 0, 0, time.UTC)

	store := NewStore(Options{
		Dir: dir,
		Now: func() time.Time { return baseTime },
	})

	// Fresh user gets defaults with UpdatedAt == nil
	got, err := store.Get(context.Background(), "alice")
	if err != nil {
		t.Fatalf("Get(alice) error: %v", err)
	}
	if len(got.Favorites) != 0 || len(got.CollapsedGroups) != 0 || got.PrivacyMode || got.LandingPreference != api.Auto || got.UpdatedAt != nil {
		t.Fatalf("unexpected defaults: %+v", got)
	}

	// First PATCH sets favorites (deduplicated) + privacyMode
	favs := []string{"jellyfin", "immich", "jellyfin"}
	priv := true
	updated, err := store.Patch(context.Background(), "alice", api.UserPreferencesUpdateRequest{
		Favorites:   &favs,
		PrivacyMode: &priv,
	})
	if err != nil {
		t.Fatalf("Patch(alice #1) error: %v", err)
	}
	if !slices.Equal(updated.Favorites, []string{"jellyfin", "immich"}) {
		t.Errorf("Favorites = %v, want [jellyfin immich]", updated.Favorites)
	}
	if !updated.PrivacyMode || updated.UpdatedAt == nil || !updated.UpdatedAt.Equal(baseTime) {
		t.Errorf("unexpected updated metadata: %+v", updated)
	}

	// Second PATCH updates landingPreference & widgetOrder without clobbering favorites/privacyMode
	landing := api.Apps
	widgetOrder := []string{"media", "weather"}
	enabledWidgets := map[string]bool{"weather": true, "media": false}
	collapsed := map[string]bool{"artcraft": true}
	later := baseTime.Add(time.Minute)
	store.now = func() time.Time { return later }

	merged, err := store.Patch(context.Background(), "alice", api.UserPreferencesUpdateRequest{
		LandingPreference: &landing,
		CollapsedGroups:   &collapsed,
		WidgetOrder:       &widgetOrder,
		EnabledWidgets:    &enabledWidgets,
	})
	if err != nil {
		t.Fatalf("Patch(alice #2) error: %v", err)
	}
	if !slices.Equal(merged.Favorites, []string{"jellyfin", "immich"}) || !merged.PrivacyMode {
		t.Errorf("partial PATCH clobbered existing fields: %+v", merged)
	}
	if merged.LandingPreference != api.Apps || !merged.CollapsedGroups["artcraft"] {
		t.Errorf("partial PATCH missed new fields: %+v", merged)
	}
	if merged.WidgetOrder == nil || !slices.Equal(*merged.WidgetOrder, widgetOrder) {
		t.Errorf("WidgetOrder = %v, want %v", merged.WidgetOrder, widgetOrder)
	}
	if merged.EnabledWidgets == nil || (*merged.EnabledWidgets)["media"] {
		t.Errorf("EnabledWidgets = %v, want media=false", merged.EnabledWidgets)
	}

	// File permissions must be 0600
	info, err := os.Stat(filepath.Join(dir, "alice.json"))
	if err != nil {
		t.Fatalf("stat alice.json: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("alice.json perm = %o, want 600", info.Mode().Perm())
	}

	// Re-instantiate store pointing at same dir -> data persists cleanly and bob is isolated
	reloaded := NewStore(Options{Dir: dir})
	aliceReloaded, err := reloaded.Get(context.Background(), "alice")
	if err != nil {
		t.Fatalf("reloaded Get(alice) error: %v", err)
	}
	if !slices.Equal(aliceReloaded.Favorites, []string{"jellyfin", "immich"}) || aliceReloaded.LandingPreference != api.Apps {
		t.Errorf("reloaded alice prefs mismatch: %+v", aliceReloaded)
	}

	bob, err := reloaded.Get(context.Background(), "bob")
	if err != nil {
		t.Fatalf("reloaded Get(bob) error: %v", err)
	}
	if len(bob.Favorites) != 0 || bob.UpdatedAt != nil {
		t.Errorf("expected empty isolated prefs for bob, got %+v", bob)
	}
}

func TestStoreInMemoryFallback(t *testing.T) {
	store := NewStore(Options{Dir: ""})
	favs := []string{"grafana"}
	if _, err := store.Patch(context.Background(), "alice", api.UserPreferencesUpdateRequest{Favorites: &favs}); err != nil {
		t.Fatalf("in-memory Patch error: %v", err)
	}
	got, err := store.Get(context.Background(), "alice")
	if err != nil {
		t.Fatalf("in-memory Get error: %v", err)
	}
	if !slices.Equal(got.Favorites, []string{"grafana"}) {
		t.Errorf("Favorites = %v, want [grafana]", got.Favorites)
	}
}

func TestStoreValidationAndSecurity(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(Options{Dir: dir})

	for _, badUser := range []string{"", ".", "..", "../alice", "alice/bob", "a\\b", "alice\x00"} {
		if _, err := store.Get(context.Background(), badUser); !errors.Is(err, ErrInvalidUsername) {
			t.Errorf("Get(%q) err = %v, want ErrInvalidUsername", badUser, err)
		}
		if _, err := store.Patch(context.Background(), badUser, api.UserPreferencesUpdateRequest{}); !errors.Is(err, ErrInvalidUsername) {
			t.Errorf("Patch(%q) err = %v, want ErrInvalidUsername", badUser, err)
		}
	}

	tooMany := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9"}
	if _, err := store.Patch(context.Background(), "alice", api.UserPreferencesUpdateRequest{Favorites: &tooMany}); !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation for >8 favorites, got %v", err)
	}

	emptyID := []string{"   "}
	if _, err := store.Patch(context.Background(), "alice", api.UserPreferencesUpdateRequest{Favorites: &emptyID}); !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation for empty favorite id, got %v", err)
	}

	badLanding := api.LandingPreference("invalid")
	if _, err := store.Patch(context.Background(), "alice", api.UserPreferencesUpdateRequest{LandingPreference: &badLanding}); !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation for invalid landingPreference, got %v", err)
	}

	// Corrupt JSON on disk degrades gracefully on Get
	if err := os.WriteFile(filepath.Join(dir, "corrupt.json"), []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	corrupt, err := store.Get(context.Background(), "corrupt")
	if err != nil {
		t.Fatalf("expected graceful defaults for corrupt JSON, got %v", err)
	}
	if len(corrupt.Favorites) != 0 || corrupt.UpdatedAt != nil {
		t.Errorf("unexpected corrupt fallback: %+v", corrupt)
	}

	// Symlink escape rejected
	outside := filepath.Join(t.TempDir(), "secret.json")
	if err := os.WriteFile(outside, []byte(`{"favorites":["leak"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "evil.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(context.Background(), "evil"); !errors.Is(err, ErrStorageUnavailable) {
		t.Errorf("expected ErrStorageUnavailable for symlink escape, got %v", err)
	}

	// Read-only dir path (using a regular file as dir) returns ErrStorageUnavailable
	notADir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	badStore := NewStore(Options{Dir: notADir})
	favs := []string{"jellyfin"}
	if _, err := badStore.Patch(context.Background(), "alice", api.UserPreferencesUpdateRequest{Favorites: &favs}); !errors.Is(err, ErrStorageUnavailable) {
		t.Errorf("expected ErrStorageUnavailable for invalid prefs dir, got %v", err)
	}
}
