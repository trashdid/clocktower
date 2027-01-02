package statusfiles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/clocktower/clocktower/internal/adapters"
	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/catalog"
)

// ActionsOptions configures AdminActionsAdapter.
type ActionsOptions struct {
	// TriggersDir is the scoped :rw directory (CLOCKTOWER_TRIGGERS_DIR) holding trigger files.
	TriggersDir string
	Logger      *slog.Logger
	Now         func() time.Time
}

// AdminActionsAdapter writes config-driven admin trigger files atomically with
// per-action in-memory cooldown debounce. It never executes shell commands.
type AdminActionsAdapter struct {
	dir    string
	logger *slog.Logger
	now    func() time.Time

	mu        sync.Mutex
	lastFired map[string]time.Time
}

var _ adapters.AdminActionsAdapter = (*AdminActionsAdapter)(nil)

// NewAdminActionsAdapter creates an AdminActionsAdapter.
func NewAdminActionsAdapter(opts ActionsOptions) *AdminActionsAdapter {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = defaultNow
	}
	return &AdminActionsAdapter{
		dir:       strings.TrimSpace(opts.TriggersDir),
		logger:    logger,
		now:       nowFn,
		lastFired: make(map[string]time.Time),
	}
}

// LastTriggeredAt returns the last successful trigger time for actionID, if any.
func (a *AdminActionsAdapter) LastTriggeredAt(actionID string) *time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	t, ok := a.lastFired[actionID]
	if !ok {
		return nil
	}
	cp := t
	return &cp
}

// TriggerAction atomically writes triggerFile inside the triggers directory after
// enforcing the per-action cooldown.
func (a *AdminActionsAdapter) TriggerAction(
	ctx context.Context,
	actionID, triggerFile string,
	cooldown time.Duration,
	requestedBy string,
) (*api.AdminActionTriggerResponse, int, *api.ErrorResponse) {
	fail := func(status int, code, msg string) (*api.AdminActionTriggerResponse, int, *api.ErrorResponse) {
		return nil, status, &api.ErrorResponse{Code: code, Message: msg}
	}

	if ctx != nil && ctx.Err() != nil {
		return fail(http.StatusInternalServerError, "request_cancelled", "Action trigger request cancelled")
	}
	if !catalog.IsSafeTriggerName(actionID) || !catalog.IsSafeTriggerName(triggerFile) {
		return fail(http.StatusInternalServerError, "trigger_write_failed", "Action trigger configuration is invalid")
	}
	if a.dir == "" {
		return fail(http.StatusInternalServerError, "trigger_write_failed", "Triggers directory is not configured")
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	now := a.now().UTC()
	if last, ok := a.lastFired[actionID]; ok && now.Sub(last) < cooldown {
		return fail(http.StatusTooManyRequests, "cooldown_active", "Action cooldown is active; please wait before retrying")
	}

	payload, err := json.Marshal(struct {
		ActionID    string `json:"actionId"`
		RequestedAt string `json:"requestedAt"`
		RequestedBy string `json:"requestedBy"`
	}{
		ActionID:    actionID,
		RequestedAt: now.Format(time.RFC3339Nano),
		RequestedBy: sanitizeRequester(requestedBy),
	})
	if err != nil {
		return fail(http.StatusInternalServerError, "trigger_write_failed", "Failed to prepare action trigger")
	}
	payload = append(payload, '\n')

	if err := atomicWriteContained(a.dir, triggerFile, payload); err != nil {
		a.logger.Warn("failed to write admin action trigger", slog.String("action", actionID), slog.String("error", err.Error()))
		return fail(http.StatusInternalServerError, "trigger_write_failed", "Failed to write action trigger")
	}

	a.lastFired[actionID] = now
	return &api.AdminActionTriggerResponse{
		ActionId:        actionID,
		Status:          api.AdminActionTriggerResponseStatusAccepted,
		RequestedAt:     now,
		CooldownSeconds: int(cooldown / time.Second),
		Message:         "Action trigger written",
	}, http.StatusAccepted, nil
}

// atomicWriteContained writes payload to dir/name using a 0600 temp file + fsync +
// rename, after resolving dir symlinks, checking path containment, and refusing
// to replace an existing symlink or non-regular target.
func atomicWriteContained(dir, name string, payload []byte) error {
	if !catalog.IsSafeTriggerName(name) {
		return errors.New("unsafe trigger filename")
	}
	cleanDir := filepath.Clean(dir)
	if err := os.MkdirAll(cleanDir, 0o700); err != nil {
		return fmt.Errorf("create triggers dir: %w", err)
	}
	baseDir, err := filepath.EvalSymlinks(cleanDir)
	if err != nil {
		return fmt.Errorf("resolve triggers dir: %w", err)
	}
	target := filepath.Join(baseDir, name)
	rel, err := filepath.Rel(baseDir, target)
	if err != nil || rel != name {
		return errors.New("trigger path containment violation")
	}
	if info, err := os.Lstat(target); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return errors.New("refusing to replace non-regular or symlink trigger target")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("lstat trigger target: %w", err)
	}

	f, err := os.CreateTemp(baseDir, ".trigger-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp trigger: %w", err)
	}
	tmpPath := f.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }

	if _, err := f.Write(payload); err != nil {
		_ = f.Close()
		cleanup()
		return fmt.Errorf("write temp trigger: %w", err)
	}
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		cleanup()
		return fmt.Errorf("chmod temp trigger: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		cleanup()
		return fmt.Errorf("sync temp trigger: %w", err)
	}
	if err := f.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close temp trigger: %w", err)
	}
	if err := os.Rename(tmpPath, target); err != nil {
		cleanup()
		return fmt.Errorf("commit trigger: %w", err)
	}
	return nil
}
