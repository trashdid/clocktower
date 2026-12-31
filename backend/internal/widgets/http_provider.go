package widgets

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/catalog"
)

const maxNegativeCacheTTL = 2 * time.Second

type httpCacheEntry struct {
	data      api.WidgetData
	expiresAt time.Time
}

type httpFlight struct {
	done      chan struct{}
	data      api.WidgetData
	cancelled bool
}

type httpProvider struct {
	defaultTTL   time.Duration
	timeout      time.Duration
	maxBodyBytes int64
	baseClient   *http.Client
	mediaProxy   *MediaProxy
	logger       *slog.Logger
	now          func() time.Time

	mu       sync.RWMutex
	cache    map[string]httpCacheEntry
	inFlight map[string]*httpFlight
}

func newHTTPProvider(
	defaultTTL time.Duration,
	timeout time.Duration,
	maxBodyBytes int64,
	baseClient *http.Client,
	mediaProxy *MediaProxy,
	logger *slog.Logger,
	now func() time.Time,
) *httpProvider {
	return &httpProvider{
		defaultTTL:   defaultTTL,
		timeout:      timeout,
		maxBodyBytes: maxBodyBytes,
		baseClient:   baseClient,
		mediaProxy:   mediaProxy,
		logger:       logger,
		now:          now,
		cache:        make(map[string]httpCacheEntry),
		inFlight:     make(map[string]*httpFlight),
	}
}

func (p *httpProvider) Evaluate(ctx context.Context, w catalog.Widget, username string) api.WidgetData {
	if w.Unconfigured || w.HTTP == nil {
		reason := w.UnconfiguredReason
		if reason == "" {
			reason = catalog.UnconfiguredWidgetReason
		}
		return emptyWidgetData(w, api.SourceStateUnconfigured, reason)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return emptyWidgetData(w, api.SourceStateError, "widget request cancelled")
	}

	cacheKey := w.ID + ":" + w.ConfigFingerprint
	for {
		if ctx.Err() != nil {
			return emptyWidgetData(w, api.SourceStateError, "widget request cancelled")
		}

		now := p.now().UTC()
		p.mu.RLock()
		if entry, ok := p.cache[cacheKey]; ok && now.Before(entry.expiresAt) {
			data := entry.data
			p.mu.RUnlock()
			return p.localizeMediaRefs(data, w, username)
		}
		p.mu.RUnlock()

		p.mu.Lock()
		now = p.now().UTC()
		if entry, ok := p.cache[cacheKey]; ok && now.Before(entry.expiresAt) {
			data := entry.data
			p.mu.Unlock()
			return p.localizeMediaRefs(data, w, username)
		}
		if flight, ok := p.inFlight[cacheKey]; ok {
			p.mu.Unlock()
			select {
			case <-flight.done:
				if flight.cancelled {
					continue
				}
				return p.localizeMediaRefs(flight.data, w, username)
			case <-ctx.Done():
				return emptyWidgetData(w, api.SourceStateError, "widget request cancelled")
			}
		}

		flight := &httpFlight{done: make(chan struct{})}
		p.inFlight[cacheKey] = flight
		p.mu.Unlock()

		data, cancelled := p.runFetch(ctx, cacheKey, w, flight)
		if cancelled {
			return emptyWidgetData(w, api.SourceStateError, "widget request cancelled")
		}
		return p.localizeMediaRefs(data, w, username)
	}
}

func (p *httpProvider) runFetch(ctx context.Context, cacheKey string, w catalog.Widget, flight *httpFlight) (api.WidgetData, bool) {
	completed := false
	defer func() {
		if !completed {
			p.mu.Lock()
			if cur, ok := p.inFlight[cacheKey]; ok && cur == flight {
				delete(p.inFlight, cacheKey)
			}
			flight.cancelled = true
			close(flight.done)
			p.mu.Unlock()
		}
	}()

	data, ttl := p.fetchAndMap(ctx, w)
	if ctx.Err() != nil && data.SourceState == api.SourceStateError {
		return data, true
	}

	p.mu.Lock()
	p.cache[cacheKey] = httpCacheEntry{
		data:      data,
		expiresAt: p.now().UTC().Add(ttl),
	}
	flight.data = data
	if cur, ok := p.inFlight[cacheKey]; ok && cur == flight {
		delete(p.inFlight, cacheKey)
	}
	close(flight.done)
	completed = true
	p.mu.Unlock()

	return data, false
}

func (p *httpProvider) fetchAndMap(ctx context.Context, w catalog.Widget) (api.WidgetData, time.Duration) {
	ttl := w.TTL
	if ttl <= 0 {
		ttl = p.defaultTTL
	}
	negTTL := ttl
	if negTTL > maxNegativeCacheTTL {
		negTTL = maxNegativeCacheTTL
	}

	reqCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, w.HTTP.URL, nil)
	if err != nil {
		// Do not log raw error or URL to avoid leaking interpolated secrets.
		p.logger.Warn("failed to construct http widget request", slog.String("widget_id", w.ID))
		return emptyWidgetData(w, api.SourceStateError, "widget request could not be built"), negTTL
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range w.HTTP.Headers {
		req.Header.Set(k, v)
	}

	client := cloneClientWithSafeRedirect(p.baseClient, p.timeout, w.HTTP.Headers)
	resp, err := client.Do(req) // #nosec G704 -- URL comes strictly from operator-configured services.yaml
	if err != nil {
		if ctx.Err() != nil {
			return emptyWidgetData(w, api.SourceStateError, "widget request cancelled"), negTTL
		}
		reason := classifyUpstreamError(err)
		// Never log err.Error() directly since *url.Error includes the full URL/query string.
		p.logger.Warn("http widget upstream request failed", slog.String("widget_id", w.ID), slog.String("reason", reason))
		return emptyWidgetData(w, api.SourceStateError, reason), negTTL
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		p.logger.Warn("http widget upstream returned non-2xx", slog.String("widget_id", w.ID), slog.Int("status", resp.StatusCode))
		return emptyWidgetData(w, api.SourceStateError, "upstream returned HTTP "+strconv.Itoa(resp.StatusCode)), negTTL
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, p.maxBodyBytes+1))
	if err != nil {
		p.logger.Warn("http widget failed reading response body", slog.String("widget_id", w.ID))
		return emptyWidgetData(w, api.SourceStateError, "upstream response could not be read"), negTTL
	}
	if int64(len(body)) > p.maxBodyBytes {
		p.logger.Warn("http widget response exceeded body cap", slog.String("widget_id", w.ID), slog.Int64("cap_bytes", p.maxBodyBytes))
		return emptyWidgetData(w, api.SourceStateError, "upstream response exceeded size limit"), negTTL
	}

	doc, err := DecodeJSONNumber(body)
	if err != nil {
		p.logger.Warn("http widget returned invalid json", slog.String("widget_id", w.ID))
		return emptyWidgetData(w, api.SourceStateError, "upstream returned invalid JSON"), negTTL
	}

	now := p.now().UTC()
	out := emptyWidgetData(w, api.SourceStateOk, "")
	out.UpdatedAt = &now

	out.Metrics = make([]api.WidgetMetric, 0, len(w.HTTP.Fields))
	for _, f := range w.HTTP.Fields {
		rawVal, found := ExtractPath(doc, f.Path)
		if !found || rawVal == nil {
			continue
		}
		var numPtr *float64
		if n, ok := asFiniteFloat64(rawVal); ok {
			nc := n
			numPtr = &nc
		}
		valStr := formatMetricValue(rawVal, numPtr, f.Format, f.Currency, f.Unit)
		var idPtr *string
		if f.ID != "" {
			idCopy := f.ID
			idPtr = &idCopy
		}
		var currencyPtr *string
		if f.Currency != "" {
			cCopy := strings.ToUpper(f.Currency)
			currencyPtr = &cCopy
		}
		var unitPtr *string
		if f.Unit != "" {
			uCopy := f.Unit
			unitPtr = &uCopy
		}
		out.Metrics = append(out.Metrics, api.WidgetMetric{
			Id:           idPtr,
			Label:        f.Label,
			Value:        valStr,
			NumericValue: numPtr,
			Format:       normalizeFormat(f.Format),
			Currency:     currencyPtr,
			Unit:         unitPtr,
			Tone:         normalizeTone(f.Tone, numPtr),
			Url:          sanitizeHTTPURL(f.URL),
		})
	}

	if len(out.Metrics) > 0 && (w.Template == api.WidgetTemplate("stat-badges") || w.Placement == api.WidgetPlacement("service-card")) {
		first := out.Metrics[0]
		out.Badge = &api.WidgetBadge{
			Label:        first.Label,
			Value:        first.Value,
			NumericValue: first.NumericValue,
			Format:       first.Format,
			Currency:     first.Currency,
			Tone:         first.Tone,
		}
	}

	if w.HTTP.Items != nil {
		spec := w.HTTP.Items
		objs, ok := ExtractObjectSlice(doc, spec.Path)
		if ok {
			limit := spec.Limit
			if limit <= 0 {
				limit = catalog.DefaultWidgetItemLimit
			}
			if limit > len(objs) {
				limit = len(objs)
			}
			out.Items = make([]api.WidgetListItem, 0, limit)
			for i := 0; i < limit; i++ {
				obj := objs[i]
				title, hasTitle := ExtractString(obj, spec.Title)
				if !hasTitle || strings.TrimSpace(title) == "" {
					continue
				}
				var idPtr, subPtr, metaPtr, urlPtr, imgPtr *string
				if spec.ID != "" {
					if v, ok := ExtractString(obj, spec.ID); ok {
						idPtr = nonEmptyPtr(v)
					}
				}
				if spec.Subtitle != "" {
					if v, ok := ExtractString(obj, spec.Subtitle); ok {
						subPtr = nonEmptyPtr(v)
					}
				}
				if spec.Meta != "" {
					if v, ok := ExtractString(obj, spec.Meta); ok {
						metaPtr = nonEmptyPtr(v)
					}
				}
				if spec.URL != "" {
					if v, ok := ExtractString(obj, spec.URL); ok {
						urlPtr = sanitizeHTTPURL(v)
					}
				}
				// Store raw allowlisted image URL internally in cache; localizeMediaRefs mints per-request opaque ref.
				if spec.ImageURL != "" {
					if v, ok := ExtractString(obj, spec.ImageURL); ok && w.AllowsMediaOrigin(v) {
						imgPtr = sanitizeHTTPURL(v)
					}
				}
				var progPtr *float64
				if spec.ProgressPercent != "" {
					if n, ok := ExtractFloat64(obj, spec.ProgressPercent); ok {
						nc := n
						progPtr = &nc
					}
				}
				var toneRaw string
				if spec.Tone != "" {
					if v, ok := ExtractString(obj, spec.Tone); ok {
						toneRaw = v
					}
				}
				out.Items = append(out.Items, api.WidgetListItem{
					Id:              idPtr,
					Title:           title,
					Subtitle:        subPtr,
					Meta:            metaPtr,
					Url:             urlPtr,
					ImageUrl:        imgPtr,
					ProgressPercent: progPtr,
					Tone:            normalizeTone(toneRaw, progPtr),
				})
			}
		}
	}

	return out, ttl
}

// localizeMediaRefs clones items so raw upstream image URLs stored in the shared
// TTL cache are NEVER returned to clients; each item gets a fresh opaque ref URL.
func (p *httpProvider) localizeMediaRefs(data api.WidgetData, w catalog.Widget, username string) api.WidgetData {
	if len(data.Items) == 0 {
		return data
	}
	items := make([]api.WidgetListItem, len(data.Items))
	copy(items, data.Items)
	for i := range items {
		if items[i].ImageUrl == nil {
			continue
		}
		if p.mediaProxy != nil {
			if refURL, ok := p.mediaProxy.MintRefURL(w, username, *items[i].ImageUrl); ok {
				items[i].ImageUrl = strPtr(refURL)
				continue
			}
		}
		items[i].ImageUrl = nil
	}
	data.Items = items
	return data
}

func classifyUpstreamError(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "upstream request timed out"
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		if urlErr.Timeout() {
			return "upstream request timed out"
		}
		msg := urlErr.Err.Error()
		if strings.Contains(msg, "redirect") {
			return "upstream redirect blocked"
		}
	}
	return "upstream request failed"
}
