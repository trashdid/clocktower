package widgets

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/catalog"
)

const (
	maxWidgetFileBytes = 1 << 20 // 1 MiB
	maxUsernameLen     = 240
)

var safeSegmentPattern = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

type fileProvider struct {
	dir               string
	defaultStaleAfter time.Duration
	mediaProxy        *MediaProxy
	logger            *slog.Logger
	now               func() time.Time
}

type rawFileWidgetPayload struct {
	Username       string                `json:"username"`
	UpdatedAt      string                `json:"updatedAt"`
	SourceState    string                `json:"sourceState"`
	DegradedReason *string               `json:"degradedReason"`
	Badge          *rawFileWidgetBadge   `json:"badge"`
	Metrics        []rawFileWidgetMetric `json:"metrics"`
	Progress       []rawFileProgress     `json:"progress"`
	Items          []rawFileListItem     `json:"items"`
}

type rawFileWidgetBadge struct {
	Label        string   `json:"label"`
	Value        string   `json:"value"`
	NumericValue *float64 `json:"numericValue"`
	Format       string   `json:"format"`
	Currency     *string  `json:"currency"`
	Tone         string   `json:"tone"`
}

type rawFileWidgetMetric struct {
	ID           *string  `json:"id"`
	Label        string   `json:"label"`
	Value        string   `json:"value"`
	NumericValue *float64 `json:"numericValue"`
	Format       string   `json:"format"`
	Currency     *string  `json:"currency"`
	Unit         *string  `json:"unit"`
	Tone         string   `json:"tone"`
	URL          *string  `json:"url"`
}

type rawFileProgress struct {
	Label        string  `json:"label"`
	Current      float64 `json:"current"`
	Max          float64 `json:"max"`
	Percent      float64 `json:"percent"`
	DisplayValue *string `json:"displayValue"`
	Format       string  `json:"format"`
	Tone         string  `json:"tone"`
}

type rawFileListItem struct {
	ID              *string  `json:"id"`
	Title           string   `json:"title"`
	Subtitle        *string  `json:"subtitle"`
	Meta            *string  `json:"meta"`
	URL             *string  `json:"url"`
	ImageURL        *string  `json:"imageUrl"`
	ProgressPercent *float64 `json:"progressPercent"`
	Tone            string   `json:"tone"`
}

func (p *fileProvider) Evaluate(ctx context.Context, w catalog.Widget, username string) api.WidgetData {
	if ctx != nil && ctx.Err() != nil {
		return emptyWidgetData(w, api.SourceStateError, "widget request cancelled")
	}

	if !catalog.ValidateWidgetID(w.ID) {
		p.logger.Warn("rejected unsafe widget id", slog.String("widget_id", sanitizeLogText(w.ID)))
		return emptyWidgetData(w, api.SourceStateError, "invalid widget identifier")
	}

	if w.PerUser && !isSafePathSegment(username) {
		p.logger.Warn("rejected unsafe username for per-user widget",
			slog.String("widget_id", w.ID),
			slog.String("username", sanitizeLogText(username)),
		)
		return emptyWidgetData(w, api.SourceStateError, "invalid username for widget lookup")
	}

	if strings.TrimSpace(p.dir) == "" {
		return emptyWidgetData(w, api.SourceStateMissing, "widgets directory is not configured")
	}

	baseDir, err := filepath.EvalSymlinks(filepath.Clean(p.dir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return emptyWidgetData(w, api.SourceStateMissing, "widget data not found")
		}
		p.logger.Warn("failed to resolve widgets directory", slog.String("widget_id", w.ID), slog.String("error", err.Error()))
		return emptyWidgetData(w, api.SourceStateError, "widgets directory is unavailable")
	}

	baseInfo, err := os.Stat(baseDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return emptyWidgetData(w, api.SourceStateMissing, "widget data not found")
		}
		p.logger.Warn("failed to stat widgets directory", slog.String("widget_id", w.ID), slog.String("error", err.Error()))
		return emptyWidgetData(w, api.SourceStateError, "widgets directory is unavailable")
	}
	if !baseInfo.IsDir() {
		p.logger.Warn("widgets path is not a directory", slog.String("widget_id", w.ID))
		return emptyWidgetData(w, api.SourceStateError, "widgets path is not a directory")
	}

	relTarget := w.ID + ".json"
	if w.PerUser {
		relTarget = filepath.Join(w.ID, username+".json")
	}

	candidate := filepath.Join(baseDir, relTarget)
	if _, err := os.Lstat(candidate); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return emptyWidgetData(w, api.SourceStateMissing, "widget data not available")
		}
		p.logger.Warn("failed to lstat widget file", slog.String("widget_id", w.ID))
		return emptyWidgetData(w, api.SourceStateError, "widget file is unavailable")
	}

	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		p.logger.Warn("failed to resolve widget file symlink", slog.String("widget_id", w.ID))
		return emptyWidgetData(w, api.SourceStateError, "widget file is unavailable")
	}

	rel, err := filepath.Rel(baseDir, resolved)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		p.logger.Warn("rejected widget symlink escape attempt", slog.String("widget_id", w.ID))
		return emptyWidgetData(w, api.SourceStateError, "widget file rejected by path containment")
	}

	info, err := os.Stat(resolved)
	if err != nil {
		p.logger.Warn("failed to stat resolved widget file", slog.String("widget_id", w.ID))
		return emptyWidgetData(w, api.SourceStateError, "widget file is unavailable")
	}
	if !info.Mode().IsRegular() {
		p.logger.Warn("rejected non-regular widget file", slog.String("widget_id", w.ID))
		return emptyWidgetData(w, api.SourceStateError, "widget entry is not a regular file")
	}
	if info.Size() > maxWidgetFileBytes {
		p.logger.Warn("widget file exceeds size limit", slog.String("widget_id", w.ID), slog.Int64("size", info.Size()))
		return emptyWidgetData(w, api.SourceStateError, "widget file exceeds maximum size")
	}

	f, err := os.OpenInRoot(baseDir, rel)
	if err != nil {
		p.logger.Warn("failed to open widget file in root", slog.String("widget_id", w.ID))
		return emptyWidgetData(w, api.SourceStateError, "failed to open widget file")
	}
	defer func() {
		_ = f.Close()
	}()

	raw, err := io.ReadAll(io.LimitReader(f, maxWidgetFileBytes+1))
	if err != nil {
		p.logger.Warn("failed to read widget file", slog.String("widget_id", w.ID))
		return emptyWidgetData(w, api.SourceStateError, "failed to read widget file")
	}
	if int64(len(raw)) > maxWidgetFileBytes {
		p.logger.Warn("widget file exceeded size limit while reading", slog.String("widget_id", w.ID))
		return emptyWidgetData(w, api.SourceStateError, "widget file exceeds maximum size")
	}

	var payload rawFileWidgetPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		p.logger.Warn("failed to decode widget json", slog.String("widget_id", w.ID))
		return emptyWidgetData(w, api.SourceStateError, "widget data could not be parsed")
	}

	if w.PerUser && payload.Username != "" && payload.Username != username {
		p.logger.Warn("rejected mismatched username in per-user widget payload",
			slog.String("widget_id", w.ID),
			slog.String("expected", username),
			slog.String("actual", sanitizeLogText(payload.Username)),
		)
		return emptyWidgetData(w, api.SourceStateError, "widget payload username mismatch")
	}

	updatedAt, err := parseRFC3339(payload.UpdatedAt)
	if err != nil {
		return emptyWidgetData(w, api.SourceStateError, "widget payload missing valid updatedAt timestamp")
	}

	state := api.SourceStateOk
	switch strings.ToLower(strings.TrimSpace(payload.SourceState)) {
	case "", "ok":
		state = api.SourceStateOk
	case "stale":
		state = api.SourceStateStale
	case "missing":
		state = api.SourceStateMissing
	case "error":
		state = api.SourceStateError
	case "unconfigured":
		state = api.SourceStateUnconfigured
	}

	var degradedReason *string
	if payload.DegradedReason != nil && strings.TrimSpace(*payload.DegradedReason) != "" {
		degradedReason = nonEmptyPtr(*payload.DegradedReason)
	}

	staleAfter := w.StaleAfter
	if staleAfter <= 0 {
		staleAfter = p.defaultStaleAfter
	}
	if state == api.SourceStateOk && p.now().UTC().Sub(*updatedAt) > staleAfter {
		state = api.SourceStateStale
		degradedReason = strPtr("widget data is stale")
	}

	out := emptyWidgetData(w, state, "")
	out.UpdatedAt = updatedAt
	out.DegradedReason = degradedReason

	if payload.Badge != nil {
		num := sanitizeFloatPtr(payload.Badge.NumericValue)
		out.Badge = &api.WidgetBadge{
			Label:        payload.Badge.Label,
			Value:        payload.Badge.Value,
			NumericValue: num,
			Format:       normalizeFormat(payload.Badge.Format),
			Currency:     payload.Badge.Currency,
			Tone:         normalizeTone(payload.Badge.Tone, num),
		}
	}

	out.Metrics = make([]api.WidgetMetric, 0, len(payload.Metrics))
	for _, m := range payload.Metrics {
		num := sanitizeFloatPtr(m.NumericValue)
		var linkURL *string
		if m.URL != nil {
			linkURL = sanitizeHTTPURL(*m.URL)
		}
		out.Metrics = append(out.Metrics, api.WidgetMetric{
			Id:           m.ID,
			Label:        m.Label,
			Value:        m.Value,
			NumericValue: num,
			Format:       normalizeFormat(m.Format),
			Currency:     m.Currency,
			Unit:         m.Unit,
			Tone:         normalizeTone(m.Tone, num),
			Url:          linkURL,
		})
	}

	out.Progress = make([]api.WidgetProgress, 0, len(payload.Progress))
	for _, pr := range payload.Progress {
		cur := sanitizeFloatVal(pr.Current)
		mx := sanitizeFloatVal(pr.Max)
		pct := sanitizeFloatVal(pr.Percent)
		out.Progress = append(out.Progress, api.WidgetProgress{
			Label:        pr.Label,
			Current:      cur,
			Max:          mx,
			Percent:      pct,
			DisplayValue: pr.DisplayValue,
			Format:       normalizeFormat(pr.Format),
			Tone:         normalizeTone(pr.Tone, &pct),
		})
	}

	out.Items = make([]api.WidgetListItem, 0, len(payload.Items))
	for _, it := range payload.Items {
		var linkURL *string
		if it.URL != nil {
			linkURL = sanitizeHTTPURL(*it.URL)
		}
		var imageURL *string
		if it.ImageURL != nil && p.mediaProxy != nil {
			if proxied, ok := p.mediaProxy.MintRefURL(w, username, *it.ImageURL); ok {
				imageURL = strPtr(proxied)
			}
		}
		out.Items = append(out.Items, api.WidgetListItem{
			Id:              it.ID,
			Title:           it.Title,
			Subtitle:        it.Subtitle,
			Meta:            it.Meta,
			Url:             linkURL,
			ImageUrl:        imageURL,
			ProgressPercent: sanitizeFloatPtr(it.ProgressPercent),
			Tone:            normalizeTone(it.Tone, sanitizeFloatPtr(it.ProgressPercent)),
		})
	}

	return out
}

func isSafePathSegment(s string) bool {
	if len(s) < 1 || len(s) > maxUsernameLen {
		return false
	}
	if s == "." || s == ".." || strings.Contains(s, "..") {
		return false
	}
	if strings.ContainsAny(s, "/\\\x00") {
		return false
	}
	return safeSegmentPattern.MatchString(s)
}

func sanitizeFloatVal(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func sanitizeFloatPtr(p *float64) *float64 {
	if p == nil || math.IsNaN(*p) || math.IsInf(*p, 0) {
		return nil
	}
	v := *p
	return &v
}
