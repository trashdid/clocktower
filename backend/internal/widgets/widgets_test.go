package widgets

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/auth"
	"github.com/clocktower/clocktower/internal/catalog"
)

func makeValidPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.SetRGBA(0, 0, color.RGBA{R: 12, G: 34, B: 56, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func TestJSONPathExtraction(t *testing.T) {
	raw := []byte(`{
		"count": 4,
		"stats": {"total.docs": 1248, "nested": {"ratio": 0.75}},
		"items": [
			{"id": "a", "name": "Alpha", "status": "pending"},
			{"id": "b", "name": "Beta", "status": "done"}
		]
	}`)
	doc, err := DecodeJSONNumber(raw)
	if err != nil {
		t.Fatalf("DecodeJSONNumber: %v", err)
	}

	tests := []struct {
		expr string
		want string
	}{
		{"$.count", "4"},
		{"count", "4"},
		{`$.stats["total.docs"]`, "1248"},
		{`stats.total\.docs`, "1248"},
		{"$.stats.nested.ratio", "0.75"},
		{"$.items[0].name", "Alpha"},
		{"items.1.name", "Beta"},
		{"items[-1].id", "b"},
		{"items.#", "2"},
		{"items.length", "2"},
		{"items.#(status==done).name", "Beta"},
		{"items[?(@.status=='pending')].name", "Alpha"},
		{"items.#(status!=pending).id", "b"},
	}
	for _, tc := range tests {
		got, ok := ExtractString(doc, tc.expr)
		if !ok || got != tc.want {
			t.Errorf("ExtractString(%q) = (%q, %v), want (%q, true)", tc.expr, got, ok, tc.want)
		}
	}

	objs, ok := ExtractObjectSlice(doc, "$.items")
	if !ok || len(objs) != 2 {
		t.Fatalf("ExtractObjectSlice = (%d, %v), want (2, true)", len(objs), ok)
	}
}

func TestFileWidgetIsolationStalenessAndSymlinkEscape(t *testing.T) {
	tmp := t.TempDir()
	outside := t.TempDir()
	secretFile := filepath.Join(outside, "secret.json")
	if err := os.WriteFile(secretFile, []byte(`{"updatedAt":"2026-12-31T05:00:00Z","metrics":[{"label":"Secret","value":"leaked"}]}`), 0o600); err != nil {
		t.Fatalf("write secret: %v", err)
	}

	widgetsDir := filepath.Join(tmp, "widgets")
	perUserDir := filepath.Join(widgetsDir, "finance")
	if err := os.MkdirAll(perUserDir, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	now := time.Date(2026, 12, 31, 6, 0, 0, 0, time.UTC)
	eng, err := NewEngine(Options{
		WidgetsDir:        widgetsDir,
		DefaultStaleAfter: 24 * time.Hour,
		Logger:            discardLogger(),
		Now:               func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	// Happy per-user file for alice.
	aliceJSON := `{"username":"alice","updatedAt":"2026-12-31T05:00:00Z","metrics":[{"label":"Balance","value":"100","numericValue":100,"format":"currency","currency":"USD","tone":"ok"}]}`
	if err := os.WriteFile(filepath.Join(perUserDir, "alice.json"), []byte(aliceJSON), 0o600); err != nil {
		t.Fatalf("write alice: %v", err)
	}
	// Mismatched username inside payload for carol.
	carolJSON := `{"username":"alice","updatedAt":"2026-12-31T05:00:00Z","metrics":[{"label":"Balance","value":"100"}]}`
	if err := os.WriteFile(filepath.Join(perUserDir, "carol.json"), []byte(carolJSON), 0o600); err != nil {
		t.Fatalf("write carol: %v", err)
	}
	// Symlink escape for eve.
	if err := os.Symlink(secretFile, filepath.Join(perUserDir, "eve.json")); err != nil {
		t.Fatalf("symlink eve: %v", err)
	}
	// Stale global widget.
	staleJSON := `{"updatedAt":"2026-12-20T00:00:00Z","metrics":[{"label":"Old","value":"1"}]}`
	if err := os.WriteFile(filepath.Join(widgetsDir, "stale-w.json"), []byte(staleJSON), 0o600); err != nil {
		t.Fatalf("write stale: %v", err)
	}
	// Malformed global widget.
	if err := os.WriteFile(filepath.Join(widgetsDir, "bad-w.json"), []byte(`{broken`), 0o600); err != nil {
		t.Fatalf("write bad: %v", err)
	}
	// Oversized file.
	if err := os.WriteFile(filepath.Join(widgetsDir, "big-w.json"), bytes.Repeat([]byte("a"), maxWidgetFileBytes+10), 0o600); err != nil {
		t.Fatalf("write big: %v", err)
	}

	finWidget := catalog.Widget{ID: "finance", Title: "Finance", Type: "file", Template: "kv", Placement: "sidebar", PerUser: true, Sensitive: true}
	if d := eng.file.Evaluate(context.Background(), finWidget, "alice"); d.SourceState != api.SourceStateOk || len(d.Metrics) != 1 || !d.Sensitive {
		t.Errorf("alice finance = %+v, want ok with 1 sensitive metric", d)
	}
	if d := eng.file.Evaluate(context.Background(), finWidget, "bob"); d.SourceState != api.SourceStateMissing {
		t.Errorf("bob finance = %q, want missing", d.SourceState)
	}
	if d := eng.file.Evaluate(context.Background(), finWidget, "carol"); d.SourceState != api.SourceStateError {
		t.Errorf("carol finance = %q, want error on username mismatch", d.SourceState)
	}
	if d := eng.file.Evaluate(context.Background(), finWidget, "eve"); d.SourceState != api.SourceStateError {
		t.Errorf("eve finance = %q, want error on symlink escape", d.SourceState)
	}
	for _, badUser := range []string{"../alice", "alice/bob", "alice\\bob", "..", "alice\x00"} {
		if d := eng.file.Evaluate(context.Background(), finWidget, badUser); d.SourceState != api.SourceStateError {
			t.Errorf("badUser %q = %q, want error", badUser, d.SourceState)
		}
	}

	staleWidget := catalog.Widget{ID: "stale-w", Title: "Stale", Type: "file", Template: "stat-badges", Placement: "sidebar", StaleAfter: 24 * time.Hour}
	if d := eng.file.Evaluate(context.Background(), staleWidget, "alice"); d.SourceState != api.SourceStateStale {
		t.Errorf("stale-w = %q, want stale", d.SourceState)
	}
	badWidget := catalog.Widget{ID: "bad-w", Title: "Bad", Type: "file", Template: "stat-badges", Placement: "sidebar"}
	if d := eng.file.Evaluate(context.Background(), badWidget, "alice"); d.SourceState != api.SourceStateError {
		t.Errorf("bad-w = %q, want error", d.SourceState)
	}
	bigWidget := catalog.Widget{ID: "big-w", Title: "Big", Type: "file", Template: "stat-badges", Placement: "sidebar"}
	if d := eng.file.Evaluate(context.Background(), bigWidget, "alice"); d.SourceState != api.SourceStateError {
		t.Errorf("big-w = %q, want error", d.SourceState)
	}
}

func TestHTTPWidgetUnconfiguredSingleflightAndSecretNonLeakage(t *testing.T) {
	const secretToken = "super-secret-widget-token-98765"
	const querySecret = "query-secret-token-43210"

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("Authorization") != "Bearer "+secretToken {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		time.Sleep(40 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"count": 3,
			"items": []map[string]string{
				{"title": "Doc A", "url": "https://docs.example.test/a", "thumb": r.Host + "/nope"},
			},
		})
	}))
	defer srv.Close()

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	eng, err := NewEngine(Options{
		DefaultTTL:   30 * time.Second,
		HTTPTimeout:  500 * time.Millisecond,
		MaxBodyBytes: 1024,
		Logger:       logger,
	})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	// Unconfigured widget makes zero upstream calls.
	unconf := catalog.Widget{
		ID:                 "unconf",
		Title:              "Unconfigured",
		Type:               "http",
		Template:           "stat-badges",
		Placement:          "service-card",
		Unconfigured:       true,
		UnconfiguredReason: catalog.UnconfiguredWidgetReason,
	}
	if d := eng.http.Evaluate(context.Background(), unconf, "alice"); d.SourceState != api.SourceStateUnconfigured {
		t.Fatalf("unconf state = %q, want unconfigured", d.SourceState)
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 upstream hits for unconfigured widget, got %d", hits.Load())
	}

	// Singleflight coalesces concurrent calls into a single upstream request.
	w := catalog.Widget{
		ID:                "inbox",
		Title:             "Inbox",
		Type:              "http",
		Template:          "stat-badges",
		Placement:         "service-card",
		TTL:               30 * time.Second,
		ConfigFingerprint: "fp1",
		HTTP: &catalog.WidgetHTTPConfig{
			URL:     srv.URL + "/stats?api_key=" + querySecret,
			Headers: map[string]string{"Authorization": "Bearer " + secretToken},
			Fields: []catalog.WidgetHTTPField{
				{ID: "count", Label: "Inbox", Path: "$.count", Format: "number", Tone: catalog.ToneWarningIfGt0},
			},
		},
	}

	const goroutines = 8
	var wg sync.WaitGroup
	results := make([]api.WidgetData, goroutines)
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx] = eng.http.Evaluate(context.Background(), w, "alice")
		}(i)
	}
	wg.Wait()

	if gotHits := hits.Load(); gotHits != 1 {
		t.Fatalf("singleflight upstream hits = %d, want 1", gotHits)
	}
	for i, res := range results {
		if res.SourceState != api.SourceStateOk || res.Badge == nil || res.Badge.Tone == nil || *res.Badge.Tone != api.WidgetTone("warn") {
			t.Errorf("result[%d] unexpected: %+v", i, res)
		}
		raw, _ := json.Marshal(res)
		if strings.Contains(string(raw), secretToken) || strings.Contains(string(raw), querySecret) {
			t.Errorf("result[%d] leaked secret!", i)
		}
	}

	// Force a failure on a secret-bearing URL and confirm logs never leak tokens.
	failW := w
	failW.ID = "fail-secret"
	failW.ConfigFingerprint = "fp-fail"
	failW.HTTP = &catalog.WidgetHTTPConfig{
		URL:     "http://127.0.0.1:1/fail?api_key=" + querySecret,
		Headers: map[string]string{"Authorization": "Bearer " + secretToken},
		Fields:  w.HTTP.Fields,
	}
	failRes := eng.http.Evaluate(context.Background(), failW, "alice")
	if failRes.SourceState != api.SourceStateError {
		t.Fatalf("failRes state = %q, want error", failRes.SourceState)
	}
	failRaw, _ := json.Marshal(failRes)
	if strings.Contains(string(failRaw), secretToken) || strings.Contains(string(failRaw), querySecret) {
		t.Fatalf("failRes leaked secret in response: %s", string(failRaw))
	}
	if strings.Contains(logBuf.String(), secretToken) || strings.Contains(logBuf.String(), querySecret) {
		t.Fatalf("logs leaked secret: %s", logBuf.String())
	}
}

func TestHTTPWidgetRedirectBlockingAndHeaderStripping(t *testing.T) {
	const secret = "redir-secret-header-val"
	var otherHostSawAuth atomic.Bool
	otherHost := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("X-Custom-Token") != "" {
			otherHostSawAuth.Store(true)
		}
		_, _ = io.WriteString(w, `{"count":99}`)
	}))
	defer otherHost.Close()

	var sameHostSawAuth atomic.Bool
	var sameHost *httptest.Server
	sameHost = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cross":
			http.Redirect(w, r, otherHost.URL+"/target", http.StatusFound)
		case "/same":
			http.Redirect(w, r, sameHost.URL+"/final", http.StatusFound)
		case "/final":
			if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("X-Custom-Token") != "" {
				sameHostSawAuth.Store(true)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"count":7}`)
		}
	}))
	defer sameHost.Close()

	eng, err := NewEngine(Options{DefaultTTL: 5 * time.Second, HTTPTimeout: 2 * time.Second, Logger: discardLogger()})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	crossW := catalog.Widget{
		ID:                "cross",
		Title:             "Cross",
		Type:              "http",
		Template:          "stat-badges",
		Placement:         "sidebar",
		ConfigFingerprint: "c1",
		HTTP: &catalog.WidgetHTTPConfig{
			URL: sameHost.URL + "/cross",
			Headers: map[string]string{
				"Authorization":  "Bearer " + secret,
				"Cookie":         "sid=" + secret,
				"X-Custom-Token": secret,
			},
			Fields: []catalog.WidgetHTTPField{{Label: "Count", Path: "$.count"}},
		},
	}
	res := eng.http.Evaluate(context.Background(), crossW, "alice")
	if res.SourceState != api.SourceStateError {
		t.Errorf("cross-host redirect state = %q, want error", res.SourceState)
	}
	if otherHostSawAuth.Load() {
		t.Errorf("cross-host redirect leaked sensitive headers!")
	}

	sameW := crossW
	sameW.ID = "same"
	sameW.ConfigFingerprint = "s1"
	sameW.HTTP = &catalog.WidgetHTTPConfig{
		URL:     sameHost.URL + "/same",
		Headers: crossW.HTTP.Headers,
		Fields:  crossW.HTTP.Fields,
	}
	sameRes := eng.http.Evaluate(context.Background(), sameW, "alice")
	if sameRes.SourceState != api.SourceStateOk {
		t.Fatalf("same-host redirect state = %q, want ok (reason=%v)", sameRes.SourceState, sameRes.DegradedReason)
	}
	if sameHostSawAuth.Load() {
		t.Errorf("same-host redirect failed to strip sensitive headers!")
	}
}

func TestHTTPWidgetTimeoutAndBodyCap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/slow":
			time.Sleep(250 * time.Millisecond)
			_, _ = io.WriteString(w, `{"count":1}`)
		case "/huge":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"data":"`+strings.Repeat("x", 2048)+`"}`)
		}
	}))
	defer srv.Close()

	eng, err := NewEngine(Options{
		DefaultTTL:   5 * time.Second,
		HTTPTimeout:  50 * time.Millisecond,
		MaxBodyBytes: 512,
		Logger:       discardLogger(),
	})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	slowW := catalog.Widget{
		ID: "slow", Title: "Slow", Type: "http", Template: "stat-badges", Placement: "sidebar", ConfigFingerprint: "sl1",
		HTTP: &catalog.WidgetHTTPConfig{URL: srv.URL + "/slow", Fields: []catalog.WidgetHTTPField{{Label: "C", Path: "$.count"}}},
	}
	if d := eng.http.Evaluate(context.Background(), slowW, "alice"); d.SourceState != api.SourceStateError {
		t.Errorf("slow state = %q, want error", d.SourceState)
	}

	hugeW := catalog.Widget{
		ID: "huge", Title: "Huge", Type: "http", Template: "stat-badges", Placement: "sidebar", ConfigFingerprint: "hg1",
		HTTP: &catalog.WidgetHTTPConfig{URL: srv.URL + "/huge", Fields: []catalog.WidgetHTTPField{{Label: "D", Path: "$.data"}}},
	}
	if d := eng.http.Evaluate(context.Background(), hugeW, "alice"); d.SourceState != api.SourceStateError {
		t.Errorf("huge state = %q, want error", d.SourceState)
	}
}

func TestMediaProxySVGBlockAEADCapAndLRUEviction(t *testing.T) {
	pngBytes := makeValidPNG(t, 16, 16)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/ok.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		case "/svg.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = io.WriteString(w, `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
		case "/disguised.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = io.WriteString(w, `<svg xmlns="http://www.w3.org/2000/svg"><rect/></svg>`)
		case "/huge.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
			_, _ = w.Write(bytes.Repeat([]byte{0}, 1024))
		case "/missing.png":
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	origin, _ := catalog.NormalizeOrigin(srv.URL)
	now := time.Date(2026, 12, 31, 6, 0, 0, 0, time.UTC)
	eng, err := NewEngine(Options{
		HTTPTimeout:     2 * time.Second,
		MediaMaxBytes:   int64(len(pngBytes) + 100),
		MediaCacheBytes: int64(len(pngBytes)*2 + 10),
		MediaRefSecret:  "test-media-secret", // #nosec G101 -- deterministic test fixture value
		Logger:          discardLogger(),
		Now:             func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	w := catalog.Widget{
		ID:                "media-w",
		Title:             "Media",
		Type:              "file",
		Template:          "media-row",
		Placement:         "above-groups",
		PerUser:           true,
		ConfigFingerprint: "m1",
		MediaProxy:        &catalog.WidgetMediaProxyConfig{AllowedOrigins: []string{origin}},
	}

	// Disallowed origin fails MintRefURL.
	if _, ok := eng.MediaProxy().MintRefURL(w, "alice", "https://evil.example.test/img.png"); ok {
		t.Fatalf("expected disallowed origin to fail MintRefURL")
	}

	// Valid ref works and sets nosniff + CSP sandbox.
	okRef, err := eng.MediaProxy().encodeRef(w, "alice", srv.URL+"/ok.png")
	if err != nil {
		t.Fatalf("encodeRef: %v", err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/widgets/media-w/media", nil)
	snap := &catalog.Snapshot{Widgets: []catalog.Widget{w}, WidgetsByID: map[string]catalog.Widget{w.ID: w}}
	eng.ServeMedia(rec, req, snap, auth.Identity{Username: "alice"}, w.ID, okRef)
	if rec.Code != http.StatusOK {
		t.Fatalf("ServeMedia ok = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("missing nosniff header")
	}
	if rec.Header().Get("Content-Type") != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", rec.Header().Get("Content-Type"))
	}

	// Cross-user replay must fail 403.
	if _, _, st, errResp := eng.MediaProxy().Fetch(context.Background(), w, "bob", okRef); st != http.StatusForbidden || errResp == nil {
		t.Errorf("cross-user replay = (%d, %v), want 403", st, errResp)
	}

	// Cross-widget replay must fail 403.
	otherW := w
	otherW.ID = "other-w"
	if _, _, st, errResp := eng.MediaProxy().Fetch(context.Background(), otherW, "alice", okRef); st != http.StatusForbidden || errResp == nil {
		t.Errorf("cross-widget replay = (%d, %v), want 403", st, errResp)
	}

	// Raw URL passed as ref must fail 400.
	if _, _, st, _ := eng.MediaProxy().Fetch(context.Background(), w, "alice", srv.URL+"/ok.png"); st != http.StatusBadRequest {
		t.Errorf("raw URL ref = %d, want 400", st)
	}

	// Explicit SVG and disguised SVG-as-PNG must both return 415.
	svgRef, _ := eng.MediaProxy().encodeRef(w, "alice", srv.URL+"/svg.svg")
	if _, _, st, _ := eng.MediaProxy().Fetch(context.Background(), w, "alice", svgRef); st != http.StatusUnsupportedMediaType {
		t.Errorf("svg ref = %d, want 415", st)
	}
	disguisedRef, _ := eng.MediaProxy().encodeRef(w, "alice", srv.URL+"/disguised.png")
	if _, _, st, _ := eng.MediaProxy().Fetch(context.Background(), w, "alice", disguisedRef); st != http.StatusUnsupportedMediaType {
		t.Errorf("disguised svg ref = %d, want 415", st)
	}

	// Oversized image returns 502.
	hugeRef, _ := eng.MediaProxy().encodeRef(w, "alice", srv.URL+"/huge.png")
	if _, _, st, _ := eng.MediaProxy().Fetch(context.Background(), w, "alice", hugeRef); st != http.StatusBadGateway {
		t.Errorf("huge ref = %d, want 502", st)
	}

	// Missing upstream returns 404.
	missingRef, _ := eng.MediaProxy().encodeRef(w, "alice", srv.URL+"/missing.png")
	if _, _, st, _ := eng.MediaProxy().Fetch(context.Background(), w, "alice", missingRef); st != http.StatusNotFound {
		t.Errorf("missing ref = %d, want 404", st)
	}

	// Byte-bounded LRU cache eviction check.
	lru := newMediaLRUCache(10)
	lru.Put("a", cachedMedia{body: []byte("1234"), contentType: "image/png", expiresAt: now.Add(time.Minute)})
	lru.Put("b", cachedMedia{body: []byte("5678"), contentType: "image/png", expiresAt: now.Add(time.Minute)})
	// Touch "a" so "b" becomes LRU.
	if _, ok := lru.Get("a", now); !ok {
		t.Fatalf("expected 'a' in cache")
	}
	lru.Put("c", cachedMedia{body: []byte("9012"), contentType: "image/png", expiresAt: now.Add(time.Minute)})
	if _, ok := lru.Get("b", now); ok {
		t.Errorf("expected 'b' to be evicted as LRU")
	}
	if _, ok := lru.Get("a", now); !ok {
		t.Errorf("expected 'a' to remain in cache")
	}
	if _, ok := lru.Get("c", now); !ok {
		t.Errorf("expected 'c' to remain in cache")
	}
	if lru.BytesUsed() > 10 {
		t.Errorf("BytesUsed = %d, want <= 10", lru.BytesUsed())
	}
}

func TestHTTPWidgetItemsAndMediaRefLocalization(t *testing.T) {
	pngBytes := makeValidPNG(t, 8, 8)
	var mediaHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/items.json":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{
					{
						"id":       "1",
						"title":    "Show One",
						"subtitle": "Ep 1",
						"meta":     "10m",
						"url":      "https://app.example.test/1",
						"thumb":    "http://" + r.Host + "/poster.png",
						"progress": 50,
						"tone":     "ok",
					},
					{
						"id":    "2",
						"title": "Show Two",
						"url":   "javascript:alert(1)",
						"thumb": "https://evil.example.test/x.png",
					},
				},
			})
		case "/poster.png":
			mediaHits.Add(1)
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		}
	}))
	defer srv.Close()

	origin, _ := catalog.NormalizeOrigin(srv.URL)
	now := time.Date(2026, 12, 31, 6, 0, 0, 0, time.UTC)
	eng, err := NewEngine(Options{
		DefaultTTL:      30 * time.Second,
		HTTPTimeout:     2 * time.Second,
		MediaRefSecret:  "items-secret",
		MediaMaxBytes:   1024 * 1024,
		MediaCacheBytes: 1024 * 1024,
		Logger:          discardLogger(),
		Now:             func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	w := catalog.Widget{
		ID:                "media-http",
		Title:             "Media HTTP",
		Type:              "http",
		Template:          "media-row",
		Placement:         "above-groups",
		ConfigFingerprint: "mh1",
		HTTP: &catalog.WidgetHTTPConfig{
			URL: srv.URL + "/items.json",
			Items: &catalog.WidgetHTTPItems{
				Path:            "$.items",
				ID:              "id",
				Title:           "title",
				Subtitle:        "subtitle",
				Meta:            "meta",
				URL:             "url",
				ImageURL:        "thumb",
				ProgressPercent: "progress",
				Tone:            "tone",
				Limit:           10,
			},
		},
		MediaProxy: &catalog.WidgetMediaProxyConfig{AllowedOrigins: []string{origin}},
	}

	data := eng.http.Evaluate(context.Background(), w, "alice")
	if data.SourceState != api.SourceStateOk || len(data.Items) != 2 {
		t.Fatalf("unexpected items response: %+v", data)
	}
	if data.Items[0].ImageUrl == nil || !strings.HasPrefix(*data.Items[0].ImageUrl, "/api/v1/widgets/media-http/media?ref=") {
		t.Fatalf("expected proxied ref URL for item 0, got %v", data.Items[0].ImageUrl)
	}
	if strings.Contains(*data.Items[0].ImageUrl, srv.URL) {
		t.Fatalf("proxied URL leaked upstream origin!")
	}
	if data.Items[1].Url != nil {
		t.Errorf("expected javascript: URL to be stripped, got %v", *data.Items[1].Url)
	}
	if data.Items[1].ImageUrl != nil {
		t.Errorf("expected disallowed origin imageUrl to be stripped, got %v", *data.Items[1].ImageUrl)
	}

	// Second call hits TTL cache and still serves opaque ref URL.
	cached := eng.http.Evaluate(context.Background(), w, "bob")
	if cached.Items[0].ImageUrl == nil || !strings.HasPrefix(*cached.Items[0].ImageUrl, "/api/v1/widgets/media-http/media?ref=") {
		t.Fatalf("cached response missing opaque ref URL")
	}

	// Expired ref rejected.
	expiredRef, _ := eng.MediaProxy().encodeRef(w, "alice", srv.URL+"/poster.png")
	now = now.Add(2 * time.Hour)
	if _, _, st, _ := eng.MediaProxy().Fetch(context.Background(), w, "alice", expiredRef); st != http.StatusBadRequest {
		t.Errorf("expired ref = %d, want 400", st)
	}
	// Reset clock and verify origin removed after reload fails 403.
	now = time.Date(2026, 12, 31, 6, 0, 0, 0, time.UTC)
	removedOriginW := w
	removedOriginW.MediaProxy = &catalog.WidgetMediaProxyConfig{AllowedOrigins: []string{"https://other.example.test"}}
	if _, _, st, _ := eng.MediaProxy().Fetch(context.Background(), removedOriginW, "alice", expiredRef); st != http.StatusForbidden {
		t.Errorf("removed origin ref = %d, want 403", st)
	}

	// Check AVIF magic bytes detection and non-raster rejection.
	avifSample := append([]byte{0, 0, 0, 24}, []byte("ftypavif0000")...)
	if mt, ok := sniffAllowedRasterMIME(avifSample, "image/avif"); !ok || mt != "image/avif" {
		t.Errorf("AVIF sniff = (%q, %v), want (image/avif, true)", mt, ok)
	}
	if _, ok := sniffAllowedRasterMIME([]byte("<html>hi</html>"), "image/png"); ok {
		t.Errorf("expected HTML disguised as image/png to be rejected")
	}
	if _, ok := sniffAllowedRasterMIME([]byte("not-an-avif"), "image/avif"); ok {
		t.Errorf("expected fake image/avif without magic bytes to be rejected")
	}

	// HEAD media request returns headers and 0 body bytes.
	snap := &catalog.Snapshot{Widgets: []catalog.Widget{w}, WidgetsByID: map[string]catalog.Widget{w.ID: w}}
	rec := httptest.NewRecorder()
	eng.ServeMedia(rec, httptest.NewRequest(http.MethodHead, "/api/v1/widgets/media-http/media", nil), snap, auth.Identity{Username: "alice"}, w.ID, expiredRef)
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("HEAD ServeMedia = %d len=%d nosniff=%q", rec.Code, rec.Body.Len(), rec.Header().Get("X-Content-Type-Options"))
	}
	if mediaHits.Load() != 1 {
		t.Errorf("expected 1 upstream media fetch, got %d", mediaHits.Load())
	}
}

func TestFileWidgetProgressItemsAndMediaProxy(t *testing.T) {
	tmp := t.TempDir()
	now := time.Date(2026, 12, 31, 6, 0, 0, 0, time.UTC)
	wDir := filepath.Join(tmp, "widgets")
	if err := os.MkdirAll(wDir, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	payload := `{
		"updatedAt":"2026-12-31T05:30:00Z",
		"badge":{"label":"Prog","value":"50%","numericValue":50,"format":"percent","tone":"ok"},
		"progress":[{"label":"Disk","current":5,"max":10,"percent":50,"format":"number","tone":"warning-if-gt-0"}],
		"items":[
			{"id":"i1","title":"Show","url":"https://app.example.test/show","imageUrl":"http://img.example.test/a.png","progressPercent":50},
			{"id":"i2","title":"Bad","url":"javascript:alert(1)","imageUrl":"http://evil.example.test/b.png"}
		]
	}`
	if err := os.WriteFile(filepath.Join(wDir, "full.json"), []byte(payload), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	eng, err := NewEngine(Options{
		WidgetsDir:     wDir,
		MediaRefSecret: "file-full-secret",
		Logger:         discardLogger(),
		Now:            func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	w := catalog.Widget{
		ID:         "full",
		Title:      "Full",
		Type:       "file",
		Template:   "media-row",
		Placement:  "above-groups",
		MediaProxy: &catalog.WidgetMediaProxyConfig{AllowedOrigins: []string{"http://img.example.test"}},
	}
	snap := &catalog.Snapshot{Widgets: []catalog.Widget{w}, WidgetsByID: map[string]catalog.Widget{w.ID: w}}
	list := eng.ListForUser(context.Background(), snap, auth.Identity{Username: "alice"})
	if len(list.Widgets) != 1 {
		t.Fatalf("len = %d, want 1", len(list.Widgets))
	}
	d := list.Widgets[0]
	if d.SourceState != api.SourceStateOk || len(d.Progress) != 1 || len(d.Items) != 2 {
		t.Fatalf("unexpected data: %+v", d)
	}
	if d.Progress[0].Tone == nil || *d.Progress[0].Tone != api.WidgetTone("warn") {
		t.Errorf("expected warning-if-gt-0 -> warn, got %v", d.Progress[0].Tone)
	}
	if d.Items[0].ImageUrl == nil || d.Items[1].ImageUrl != nil || d.Items[1].Url != nil {
		t.Errorf("unexpected item sanitization: %+v", d.Items)
	}
}

