package widgets

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/catalog"
)

const maxWidgetRedirects = 3

func strPtr(s string) *string {
	v := s
	return &v
}

func nonEmptyPtr(s string) *string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func sanitizeHTTPURL(raw string) *string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Host == "" {
		return nil
	}
	clean := u.String()
	return &clean
}

func normalizeFormat(raw string) *api.WidgetValueFormat {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "number", "bytes", "currency", "percent", "duration", "text":
		f := api.WidgetValueFormat(strings.ToLower(strings.TrimSpace(raw)))
		return &f
	default:
		return nil
	}
}

func normalizeTone(raw string, numeric *float64) *api.WidgetTone {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "neutral", "ok", "warn", "error":
		t := api.WidgetTone(strings.ToLower(strings.TrimSpace(raw)))
		return &t
	case catalog.ToneWarningIfGt0:
		if numeric != nil && *numeric > 0 {
			t := api.WidgetTone("warn")
			return &t
		}
		t := api.WidgetTone("ok")
		return &t
	default:
		return nil
	}
}

func emptyWidgetData(w catalog.Widget, state api.SourceState, reason string) api.WidgetData {
	var serviceIDPtr *string
	if w.ServiceID != "" {
		sid := w.ServiceID
		serviceIDPtr = &sid
	}
	var reasonPtr *string
	if reason != "" {
		r := reason
		reasonPtr = &r
	}
	return api.WidgetData{
		Id:             w.ID,
		Title:          w.Title,
		Type:           w.Type,
		Template:       w.Template,
		Placement:      w.Placement,
		ServiceId:      serviceIDPtr,
		SourceState:    state,
		Sensitive:      w.Sensitive,
		DegradedReason: reasonPtr,
		Metrics:        []api.WidgetMetric{},
		Progress:       []api.WidgetProgress{},
		Items:          []api.WidgetListItem{},
	}
}

func formatMetricValue(val any, numeric *float64, format string, currency string, unit string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "percent":
		if numeric != nil {
			return strconv.FormatFloat(*numeric, 'f', trimDecimals(*numeric, 1), 64) + "%"
		}
	case "currency":
		if numeric != nil {
			code := strings.ToUpper(strings.TrimSpace(currency))
			if code == "" {
				return strconv.FormatFloat(*numeric, 'f', 2, 64)
			}
			return code + " " + strconv.FormatFloat(*numeric, 'f', 2, 64)
		}
	case "number":
		if numeric != nil {
			return strconv.FormatFloat(*numeric, 'f', trimDecimals(*numeric, 2), 64)
		}
	}

	var s string
	switch v := val.(type) {
	case string:
		s = v
	default:
		s = fmt.Sprint(v)
	}
	if u := strings.TrimSpace(unit); u != "" && s != "" {
		return s + " " + u
	}
	return s
}

func trimDecimals(v float64, maxDec int) int {
	if math.Abs(v-math.Round(v)) < 1e-9 {
		return 0
	}
	return maxDec
}

func parseRFC3339(raw string) (*time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("missing updatedAt timestamp")
	}
	if t, err := time.Parse(time.RFC3339Nano, trimmed); err == nil {
		u := t.UTC()
		return &u, nil
	}
	t, err := time.Parse(time.RFC3339, trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid updatedAt timestamp")
	}
	u := t.UTC()
	return &u, nil
}

func cloneClientWithSafeRedirect(base *http.Client, timeout time.Duration, stripHeaders map[string]string) *http.Client {
	if base == nil {
		base = &http.Client{}
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	headerKeys := make([]string, 0, len(stripHeaders)+3)
	headerKeys = append(headerKeys, "Authorization", "Proxy-Authorization", "Cookie")
	for k := range stripHeaders {
		headerKeys = append(headerKeys, k)
	}
	return &http.Client{
		Transport: base.Transport,
		Jar:       base.Jar,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// Always strip sensitive headers on redirects before returning or following.
			for _, k := range headerKeys {
				req.Header.Del(k)
			}
			if len(via) >= maxWidgetRedirects {
				return fmt.Errorf("stopped after %d redirects", maxWidgetRedirects)
			}
			if len(via) == 0 || via[0].URL == nil || req.URL == nil {
				return fmt.Errorf("redirect blocked")
			}
			orig := via[0].URL
			// Block HTTPS->HTTP downgrades and any cross-host redirect.
			if strings.EqualFold(orig.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
				return fmt.Errorf("redirect scheme downgrade blocked")
			}
			if !strings.EqualFold(orig.Scheme, req.URL.Scheme) || !strings.EqualFold(orig.Host, req.URL.Host) {
				return fmt.Errorf("cross-host redirect blocked")
			}
			return nil
		},
	}
}

func sanitizeLogText(s string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return '?'
		}
		return r
	}, s)
	if len(cleaned) > 64 {
		return cleaned[:64] + "..."
	}
	return cleaned
}
