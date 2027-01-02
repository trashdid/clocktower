package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/config"
	"github.com/clocktower/clocktower/internal/statusfiles"
)

type spyActionsAdapter struct {
	calls atomic.Int32
	fn    func() (*api.AdminActionTriggerResponse, int, *api.ErrorResponse)
}

func (s *spyActionsAdapter) LastTriggeredAt(string) *time.Time { return nil }

func (s *spyActionsAdapter) TriggerAction(_ context.Context, _, _ string, _ time.Duration, _ string) (*api.AdminActionTriggerResponse, int, *api.ErrorResponse) {
	s.calls.Add(1)
	return s.fn()
}

func actionReq(method, path, user, groups string) *http.Request {
	req := httptest.NewRequest(method, path, nil)
	if user != "" {
		req.Header.Set(config.DefaultAuthHeaderUser, user)
		req.Header.Set(config.DefaultAuthHeaderGroups, groups)
	}
	return req
}

func TestAdminActionsRBACAndListing(t *testing.T) {
	spy := &spyActionsAdapter{fn: func() (*api.AdminActionTriggerResponse, int, *api.ErrorResponse) {
		return nil, http.StatusInternalServerError, &api.ErrorResponse{Code: "trigger_write_failed", Message: "x"}
	}}
	router := newTestRouter(t, func(d *Dependencies) { d.AdminActions = spy })

	for _, r := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/admin/actions"},
		{http.MethodPost, "/api/v1/admin/actions/rescan-media"},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, actionReq(r.method, r.path, "", ""))
		assertJSONError(t, rec, http.StatusUnauthorized, "unauthorized")

		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, actionReq(r.method, r.path, "bob", "media-users"))
		assertJSONError(t, rec, http.StatusForbidden, "forbidden")
	}
	if spy.calls.Load() != 0 {
		t.Fatalf("adapter invoked for non-admin: %d", spy.calls.Load())
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, actionReq(http.MethodGet, "/api/v1/admin/actions", "alice", "admins"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp api.AdminActionsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Actions) != 2 {
		t.Fatalf("actions = %d, want 2", len(resp.Actions))
	}
	if resp.Actions[0].Id != "verify-backups" || !resp.Actions[0].Confirm || resp.Actions[0].CooldownSeconds != 30 || !resp.Actions[0].AdminOnly {
		t.Errorf("unexpected action: %+v", resp.Actions[0])
	}
	if body := rec.Body.String(); strings.Contains(body, ".trigger") {
		t.Errorf("trigger filenames must not be exposed: %s", body)
	}
}

func TestAdminActionTrigger404And500(t *testing.T) {
	spy := &spyActionsAdapter{fn: func() (*api.AdminActionTriggerResponse, int, *api.ErrorResponse) {
		return nil, http.StatusInternalServerError, &api.ErrorResponse{Code: "trigger_write_failed", Message: "boom"}
	}}
	router := newTestRouter(t, func(d *Dependencies) { d.AdminActions = spy })

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, actionReq(http.MethodPost, "/api/v1/admin/actions/nope", "alice", "admins"))
	assertJSONError(t, rec, http.StatusNotFound, "action_not_found")
	if spy.calls.Load() != 0 {
		t.Fatal("adapter must not be called for unknown action")
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, actionReq(http.MethodPost, "/api/v1/admin/actions/rescan-media", "alice", "admins"))
	assertJSONError(t, rec, http.StatusInternalServerError, "trigger_write_failed")

	// Traversal-looking ids never reach the filesystem layer.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, actionReq(http.MethodPost, "/api/v1/admin/actions/..%2Fetc", "alice", "admins"))
	if rec.Code == http.StatusAccepted {
		t.Errorf("traversal id must not be accepted")
	}
}

func TestAdminActionTrigger202And429WithRealAdapter(t *testing.T) {
	dir := t.TempDir()
	router := newTestRouter(t, func(d *Dependencies) {
		d.AdminActions = statusfiles.NewAdminActionsAdapter(statusfiles.ActionsOptions{TriggersDir: dir})
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, actionReq(http.MethodPost, "/api/v1/admin/actions/rescan-media", "alice", "admins"))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp api.AdminActionTriggerResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ActionId != "rescan-media" || resp.CooldownSeconds != 15 {
		t.Errorf("unexpected response: %+v", resp)
	}
	info, err := os.Stat(filepath.Join(dir, "media-rescan.trigger"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 trigger file, got %v %v", info, err)
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, actionReq(http.MethodPost, "/api/v1/admin/actions/rescan-media", "alice", "admins"))
	assertJSONError(t, rec, http.StatusTooManyRequests, "cooldown_active")

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, actionReq(http.MethodGet, "/api/v1/admin/actions", "alice", "admins"))
	var list api.AdminActionsResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	var last *time.Time
	for _, a := range list.Actions {
		if a.Id == "rescan-media" {
			last = a.LastTriggeredAt
		}
	}
	if last == nil {
		t.Errorf("expected lastTriggeredAt after trigger")
	}
}
