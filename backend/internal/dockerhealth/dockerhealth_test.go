package dockerhealth

import (
	"context"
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
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestStatusForNormalizationAndStates(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != "/containers/json" || r.URL.RawQuery != "all=true" {
			t.Errorf("unexpected request: %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[
			{"Names": ["/jellyfin"], "State": "running", "Status": "Up 6 days (healthy)"},
			{"Names": ["/audiobookshelf"], "State": "running", "Status": "Up 2 hours (unhealthy)"},
			{"Names": ["/streamystats"], "State": "running", "Status": "Up 4 days"},
			{"Names": ["/comfyui"], "State": "exited", "Status": "Exited (0) 3 hours ago"},
			{"Names": ["/dead-svc"], "State": "dead", "Status": "Dead"},
			{"Names": ["/created-svc"], "State": "created", "Status": "Created"},
			{"Names": ["/paused-svc"], "State": "paused", "Status": "Up 1 day (Paused)"},
			{"Names": ["/restarting-svc"], "State": "restarting", "Status": "Restarting"},
			{"Names": ["/alias-one", "/alias-two"], "State": "running", "Status": "Up 1 hour (healthy)"}
		]`)
	}))
	defer srv.Close()

	p := NewProvider(Options{
		BaseURL:  srv.URL,
		CacheTTL: 15 * time.Second,
		Logger:   discardLogger(),
	})

	ctx := context.Background()

	// Empty/whitespace names must return ContainerStatusNone without hitting upstream.
	if got := p.StatusFor(ctx, ""); got != api.ContainerStatusNone {
		t.Fatalf("StatusFor(\"\") = %q, want %q", got, api.ContainerStatusNone)
	}
	if got := p.StatusFor(ctx, "   \t "); got != api.ContainerStatusNone {
		t.Fatalf("StatusFor(whitespace) = %q, want %q", got, api.ContainerStatusNone)
	}
	if calls.Load() != 0 {
		t.Fatalf("expected 0 upstream calls for empty names, got %d", calls.Load())
	}

	cases := []struct {
		name string
		want api.ContainerStatus
	}{
		{"jellyfin", api.ContainerStatusHealthy},
		{"audiobookshelf", api.ContainerStatusUnhealthy},
		{"streamystats", api.ContainerStatusRunning},
		{"comfyui", api.ContainerStatusExited},
		{"dead-svc", api.ContainerStatusExited},
		{"created-svc", api.ContainerStatusExited},
		{"paused-svc", api.ContainerStatusExited},
		{"restarting-svc", api.ContainerStatusUnknown},
		{"alias-one", api.ContainerStatusHealthy},
		{"alias-two", api.ContainerStatusHealthy},
		{"not-present", api.ContainerStatusUnknown},
	}

	for _, tc := range cases {
		if got := p.StatusFor(ctx, tc.name); got != tc.want {
			t.Errorf("StatusFor(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}

	if calls.Load() != 1 {
		t.Errorf("expected 1 cached upstream call across lookups, got %d", calls.Load())
	}
}

func TestStatusForFixtureContainers(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "fixtures", "docker", "containers.json"))
	if err != nil {
		t.Fatalf("read containers fixture: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	}))
	defer srv.Close()

	p := NewProvider(Options{
		BaseURL: srv.URL,
		Logger:  discardLogger(),
	})

	ctx := context.Background()
	expectations := map[string]api.ContainerStatus{
		"jellyfin":            api.ContainerStatusHealthy,
		"audiobookshelf":      api.ContainerStatusUnhealthy,
		"streamystats":        api.ContainerStatusRunning,
		"artcraft-comfyui":    api.ContainerStatusExited,
		"artcraft-flamenco":   api.ContainerStatusUnhealthy,
		"artcraft-fonts":      api.ContainerStatusExited,
		"artcraft-excalidraw": api.ContainerStatusRunning,
		"missing-container":   api.ContainerStatusUnknown,
		"":                    api.ContainerStatusNone,
	}

	for name, want := range expectations {
		if got := p.StatusFor(ctx, name); got != want {
			t.Errorf("StatusFor(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestStatusForCacheTTLExpiry(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		mu.Lock()
		now = now.Add(d)
		mu.Unlock()
	}

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			_, _ = io.WriteString(w, `[{"Names": ["/jellyfin"], "State": "running", "Status": "Up 1m (healthy)"}]`)
			return
		}
		_, _ = io.WriteString(w, `[{"Names": ["/jellyfin"], "State": "running", "Status": "Up 2m (unhealthy)"}]`)
	}))
	defer srv.Close()

	p := NewProvider(Options{
		BaseURL:  srv.URL,
		CacheTTL: 15 * time.Second,
		Now:      nowFn,
		Logger:   discardLogger(),
	})

	ctx := context.Background()
	if got := p.StatusFor(ctx, "jellyfin"); got != api.ContainerStatusHealthy {
		t.Fatalf("first call = %q, want healthy", got)
	}
	advance(10 * time.Second)
	if got := p.StatusFor(ctx, "jellyfin"); got != api.ContainerStatusHealthy {
		t.Fatalf("within TTL call = %q, want healthy", got)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 upstream call before TTL expiry, got %d", calls.Load())
	}

	advance(6 * time.Second) // 16s total > 15s TTL
	if got := p.StatusFor(ctx, "jellyfin"); got != api.ContainerStatusUnhealthy {
		t.Fatalf("after TTL call = %q, want unhealthy", got)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected 2 upstream calls after TTL expiry, got %d", calls.Load())
	}
}

func TestStatusForConcurrentSingleflight(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	release := make(chan struct{})
	entered := make(chan struct{}, 1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			select {
			case entered <- struct{}{}:
			default:
			}
		}
		<-release
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[{"Names": ["/jellyfin"], "State": "running", "Status": "Up 1m (healthy)"}]`)
	}))
	defer srv.Close()

	p := NewProvider(Options{
		BaseURL:  srv.URL,
		CacheTTL: 15 * time.Second,
		Logger:   discardLogger(),
	})

	const workers = 30
	results := make(chan api.ContainerStatus, workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- p.StatusFor(context.Background(), "jellyfin")
		}()
	}

	<-entered
	close(release)
	wg.Wait()
	close(results)

	for got := range results {
		if got != api.ContainerStatusHealthy {
			t.Errorf("concurrent StatusFor = %q, want healthy", got)
		}
	}
	if calls.Load() != 1 {
		t.Errorf("expected singleflight to coalesce into 1 upstream call, got %d", calls.Load())
	}
}

func TestStatusForNegativeCacheAndRecovery(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		mu.Lock()
		now = now.Add(d)
		mu.Unlock()
	}

	var calls atomic.Int32
	var healthy atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if !healthy.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, "unavailable")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[{"Names": ["/jellyfin"], "State": "running", "Status": "Up 1m (healthy)"}]`)
	}))
	defer srv.Close()

	p := NewProvider(Options{
		BaseURL:  srv.URL,
		CacheTTL: 15 * time.Second,
		Now:      nowFn,
		Logger:   discardLogger(),
	})

	ctx := context.Background()
	// Simulate 25 sequential StatusFor calls while proxy returns 503.
	for range 25 {
		if got := p.StatusFor(ctx, "jellyfin"); got != api.ContainerStatusUnknown {
			t.Fatalf("got %q during 503, want unknown", got)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 upstream call during negative cache window, got %d", calls.Load())
	}

	// After 1s (< 2s negative cache), still negative-cached.
	advance(1 * time.Second)
	if got := p.StatusFor(ctx, "jellyfin"); got != api.ContainerStatusUnknown {
		t.Fatalf("got %q within negative cache, want unknown", got)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected still 1 call within 2s negative cache, got %d", calls.Load())
	}

	// After 2.5s (> 2s negative cache, well before 15s full TTL), recovery succeeds.
	healthy.Store(true)
	advance(1500 * time.Millisecond)
	if got := p.StatusFor(ctx, "jellyfin"); got != api.ContainerStatusHealthy {
		t.Fatalf("got %q after negative cache expiry, want healthy", got)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected retry after negative cache expiry (2 calls), got %d", calls.Load())
	}
}

func TestStatusForDegradedInputs(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	t.Run("empty base URL", func(t *testing.T) {
		t.Parallel()
		p := NewProvider(Options{BaseURL: "", Logger: discardLogger()})
		if got := p.StatusFor(ctx, "jellyfin"); got != api.ContainerStatusUnknown {
			t.Fatalf("got %q, want unknown", got)
		}
		if got := p.StatusFor(ctx, ""); got != api.ContainerStatusNone {
			t.Fatalf("got %q, want none", got)
		}
	})

	t.Run("invalid base URL", func(t *testing.T) {
		t.Parallel()
		p := NewProvider(Options{BaseURL: "ftp://docker-proxy:2375", Logger: discardLogger()})
		if got := p.StatusFor(ctx, "jellyfin"); got != api.ContainerStatusUnknown {
			t.Fatalf("got %q, want unknown", got)
		}
	})

	t.Run("unreachable proxy", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.NotFoundHandler())
		url := srv.URL
		srv.Close()

		p := NewProvider(Options{BaseURL: url, CacheTTL: 500 * time.Millisecond, Logger: discardLogger()})
		if got := p.StatusFor(ctx, "jellyfin"); got != api.ContainerStatusUnknown {
			t.Fatalf("got %q, want unknown", got)
		}
	})

	t.Run("malformed json", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, `{"not": "an array"`)
		}))
		defer srv.Close()

		p := NewProvider(Options{BaseURL: srv.URL, Logger: discardLogger()})
		if got := p.StatusFor(ctx, "jellyfin"); got != api.ContainerStatusUnknown {
			t.Fatalf("got %q, want unknown", got)
		}
	})

	t.Run("null json array", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, `null`)
		}))
		defer srv.Close()

		p := NewProvider(Options{BaseURL: srv.URL, Logger: discardLogger()})
		if got := p.StatusFor(ctx, "jellyfin"); got != api.ContainerStatusUnknown {
			t.Fatalf("got %q, want unknown", got)
		}
	})

	t.Run("oversized body", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, "[")
			chunk := strings.Repeat(" ", 1024*1024)
			for range 5 {
				_, _ = io.WriteString(w, chunk)
			}
			_, _ = io.WriteString(w, "]")
		}))
		defer srv.Close()

		p := NewProvider(Options{BaseURL: srv.URL, Logger: discardLogger()})
		if got := p.StatusFor(ctx, "jellyfin"); got != api.ContainerStatusUnknown {
			t.Fatalf("got %q, want unknown", got)
		}
	})

	t.Run("http client timeout triggers negative cache", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			select {
			case <-time.After(200 * time.Millisecond):
			case <-r.Context().Done():
			}
		}))
		defer srv.Close()

		p := NewProvider(Options{
			BaseURL:    srv.URL,
			CacheTTL:   15 * time.Second,
			HTTPClient: &http.Client{Timeout: 30 * time.Millisecond},
			Logger:     discardLogger(),
		})

		if got := p.StatusFor(ctx, "jellyfin"); got != api.ContainerStatusUnknown {
			t.Fatalf("got %q, want unknown", got)
		}
		if got := p.StatusFor(ctx, "navidrome"); got != api.ContainerStatusUnknown {
			t.Fatalf("got %q, want unknown", got)
		}
		if calls.Load() != 1 {
			t.Fatalf("expected 1 upstream call after client timeout negative cache, got %d", calls.Load())
		}
	})
}

func TestStatusForContextCancellationNotNegativeCached(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	firstEntered := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n == 1 {
			close(firstEntered)
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[{"Names": ["/jellyfin"], "State": "running", "Status": "Up 1m (healthy)"}]`)
	}))
	defer srv.Close()

	p := NewProvider(Options{
		BaseURL:  srv.URL,
		CacheTTL: 15 * time.Second,
		Logger:   discardLogger(),
	})

	// Pre-cancelled context must not call upstream or negative-cache.
	cancelledCtx, cancelPre := context.WithCancel(context.Background())
	cancelPre()
	if got := p.StatusFor(cancelledCtx, "jellyfin"); got != api.ContainerStatusUnknown {
		t.Fatalf("pre-cancelled StatusFor = %q, want unknown", got)
	}
	if calls.Load() != 0 {
		t.Fatalf("expected 0 calls for pre-cancelled ctx, got %d", calls.Load())
	}

	// In-flight cancelled context must not negative-cache.
	inFlightCtx, cancelInFlight := context.WithCancel(context.Background())
	go func() {
		<-firstEntered
		cancelInFlight()
	}()
	if got := p.StatusFor(inFlightCtx, "jellyfin"); got != api.ContainerStatusUnknown {
		t.Fatalf("in-flight cancelled StatusFor = %q, want unknown", got)
	}

	// Immediate follow-up with valid context must reach upstream and succeed.
	if got := p.StatusFor(context.Background(), "jellyfin"); got != api.ContainerStatusHealthy {
		t.Fatalf("follow-up StatusFor = %q, want healthy", got)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected 2 upstream calls (cancelled not cached), got %d", calls.Load())
	}
}

func TestStatusForConcurrentWaiterWhenLeaderCancels(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	firstEntered := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(firstEntered)
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[{"Names": ["/jellyfin"], "State": "running", "Status": "Up 1m (healthy)"}]`)
	}))
	defer srv.Close()

	p := NewProvider(Options{
		BaseURL:  srv.URL,
		CacheTTL: 15 * time.Second,
		Logger:   discardLogger(),
	})

	leaderCtx, cancelLeader := context.WithCancel(context.Background())
	leaderDone := make(chan api.ContainerStatus, 1)
	go func() {
		leaderDone <- p.StatusFor(leaderCtx, "jellyfin")
	}()

	<-firstEntered

	waiterDone := make(chan api.ContainerStatus, 1)
	go func() {
		waiterDone <- p.StatusFor(context.Background(), "jellyfin")
	}()

	time.Sleep(15 * time.Millisecond)
	cancelLeader()

	if got := <-leaderDone; got != api.ContainerStatusUnknown {
		t.Fatalf("cancelled leader = %q, want unknown", got)
	}
	if got := <-waiterDone; got != api.ContainerStatusHealthy {
		t.Fatalf("waiter after leader cancel = %q, want healthy", got)
	}
}
