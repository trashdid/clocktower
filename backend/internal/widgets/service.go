package widgets

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/auth"
	"github.com/clocktower/clocktower/internal/catalog"
	"github.com/clocktower/clocktower/internal/config"
)

const maxConcurrentWidgetEvaluations = 8

// Options configures the pluggable widget engine and hardened media proxy.
type Options struct {
	WidgetsDir        string
	DefaultStaleAfter time.Duration
	DefaultTTL        time.Duration
	HTTPTimeout       time.Duration
	MaxBodyBytes      int64
	MediaMaxBytes     int64
	MediaCacheBytes   int64
	MediaRefSecret    string
	HTTPClient        *http.Client
	Logger            *slog.Logger
	Now               func() time.Time
}

// Engine evaluates RBAC-filtered file and HTTP widgets and serves hardened raster media.
type Engine struct {
	file   *fileProvider
	http   *httpProvider
	media  *MediaProxy
	logger *slog.Logger
	now    func() time.Time
}

// NewEngine constructs a widget Engine with safe defaults.
func NewEngine(opts Options) (*Engine, error) {
	if opts.DefaultStaleAfter <= 0 {
		opts.DefaultStaleAfter = config.DefaultWidgetStaleAfter
	}
	if opts.DefaultTTL <= 0 {
		opts.DefaultTTL = config.DefaultWidgetTTL
	}
	if opts.HTTPTimeout <= 0 {
		opts.HTTPTimeout = config.DefaultWidgetHTTPTimeout
	}
	if opts.MaxBodyBytes <= 0 {
		opts.MaxBodyBytes = config.DefaultWidgetMaxBodyBytes
	}
	if opts.MediaMaxBytes <= 0 {
		opts.MediaMaxBytes = config.DefaultWidgetMediaMaxBytes
	}
	if opts.MediaCacheBytes <= 0 {
		opts.MediaCacheBytes = config.DefaultWidgetMediaCacheBytes
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Now == nil {
		opts.Now = func() time.Time { return time.Now().UTC() }
	}

	mediaProxy, err := NewMediaProxy(
		opts.MediaRefSecret,
		opts.HTTPTimeout,
		opts.MediaMaxBytes,
		opts.MediaCacheBytes,
		opts.HTTPClient,
		opts.Logger,
		opts.Now,
	)
	if err != nil {
		return nil, err
	}

	return &Engine{
		file: &fileProvider{
			dir:               opts.WidgetsDir,
			defaultStaleAfter: opts.DefaultStaleAfter,
			mediaProxy:        mediaProxy,
			logger:            opts.Logger,
			now:               opts.Now,
		},
		http: newHTTPProvider(
			opts.DefaultTTL,
			opts.HTTPTimeout,
			opts.MaxBodyBytes,
			opts.HTTPClient,
			mediaProxy,
			opts.Logger,
			opts.Now,
		),
		media:  mediaProxy,
		logger: opts.Logger,
		now:    opts.Now,
	}, nil
}

// MediaProxy exposes the underlying media proxy (useful for tests).
func (e *Engine) MediaProxy() *MediaProxy {
	return e.media
}

// ListForUser filters widgets server-side using id before evaluating any widget
// and returns all authorized widgets in declaration order.
func (e *Engine) ListForUser(ctx context.Context, snap *catalog.Snapshot, id auth.Identity) api.WidgetsResponse {
	now := e.now().UTC()
	if snap == nil || len(snap.Widgets) == 0 {
		return api.WidgetsResponse{
			Widgets:   []api.WidgetData{},
			UpdatedAt: now,
		}
	}

	visible := make([]catalog.Widget, 0, len(snap.Widgets))
	for _, w := range snap.Widgets {
		if w.IsVisibleTo(id.Groups, id.IsAdmin) {
			visible = append(visible, w)
		}
	}
	if len(visible) == 0 {
		return api.WidgetsResponse{
			Widgets:   []api.WidgetData{},
			UpdatedAt: now,
		}
	}

	results := make([]api.WidgetData, len(visible))
	sem := make(chan struct{}, maxConcurrentWidgetEvaluations)
	var wg sync.WaitGroup
	for i, w := range visible {
		wg.Add(1)
		go func(idx int, widget catalog.Widget) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[idx] = e.evaluate(ctx, widget, id.Username)
		}(i, w)
	}
	wg.Wait()

	return api.WidgetsResponse{
		Widgets:   results,
		UpdatedAt: now,
	}
}

// GetForUser enforces widget ID validation, existence, and RBAC before evaluating a single widget.
func (e *Engine) GetForUser(
	ctx context.Context,
	snap *catalog.Snapshot,
	id auth.Identity,
	widgetID string,
) (api.WidgetData, int, *api.ErrorResponse) {
	if !catalog.ValidateWidgetID(widgetID) {
		return api.WidgetData{}, http.StatusBadRequest, &api.ErrorResponse{
			Code:    "invalid_widget_id",
			Message: "Invalid widget identifier",
		}
	}
	if snap == nil {
		return api.WidgetData{}, http.StatusNotFound, &api.ErrorResponse{
			Code:    "widget_not_found",
			Message: "Widget not found",
		}
	}
	w, ok := snap.WidgetsByID[widgetID]
	if !ok {
		return api.WidgetData{}, http.StatusNotFound, &api.ErrorResponse{
			Code:    "widget_not_found",
			Message: "Widget not found",
		}
	}
	if !w.IsVisibleTo(id.Groups, id.IsAdmin) {
		return api.WidgetData{}, http.StatusForbidden, &api.ErrorResponse{
			Code:    "forbidden",
			Message: "Widget access denied",
		}
	}
	return e.evaluate(ctx, w, id.Username), http.StatusOK, nil
}

// ServeMedia enforces widget ID validation, existence, RBAC, and AEAD ref validation
// before serving cached or fetched raster bytes with nosniff and CSP sandbox headers.
func (e *Engine) ServeMedia(
	w http.ResponseWriter,
	r *http.Request,
	snap *catalog.Snapshot,
	id auth.Identity,
	widgetID string,
	ref string,
) {
	if !catalog.ValidateWidgetID(widgetID) {
		auth.WriteError(w, http.StatusBadRequest, "invalid_widget_id", "Invalid widget identifier")
		return
	}
	if snap == nil {
		auth.WriteError(w, http.StatusNotFound, "widget_not_found", "Widget not found")
		return
	}
	widget, ok := snap.WidgetsByID[widgetID]
	if !ok {
		auth.WriteError(w, http.StatusNotFound, "widget_not_found", "Widget not found")
		return
	}
	if !widget.IsVisibleTo(id.Groups, id.IsAdmin) {
		auth.WriteError(w, http.StatusForbidden, "forbidden", "Widget access denied")
		return
	}

	body, contentType, status, errResp := e.media.Fetch(r.Context(), widget, id.Username, ref)
	if errResp != nil {
		auth.WriteError(w, status, errResp.Code, errResp.Message)
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", mediaCacheControlHeader)
	w.Header().Set("Content-Security-Policy", mediaCSPHeader)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(body)
}

func (e *Engine) evaluate(ctx context.Context, w catalog.Widget, username string) api.WidgetData {
	switch w.Type {
	case api.WidgetType("file"):
		return e.file.Evaluate(ctx, w, username)
	case api.WidgetType("http"):
		return e.http.Evaluate(ctx, w, username)
	default:
		return emptyWidgetData(w, api.SourceStateError, "unsupported widget type")
	}
}
