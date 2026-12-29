package dockerhealth

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/api"
)

func TestChallengerDockerHealthSingleflightAndCancelBoundaries(t *testing.T) {
	t.Parallel()

	t.Run("waiter cancels while leader and sibling waiters continue cleanly", func(t *testing.T) {
		t.Parallel()

		var calls atomic.Int32
		entered := make(chan struct{})
		release := make(chan struct{})

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == 1 {
				close(entered)
				<-release
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `[
				{"Names": ["/jellyfin"], "State": "running", "Status": "Up 1m (healthy)"},
				{"Names": ["/audiobookshelf"], "State": "running", "Status": "Up 1m (unhealthy)"}
			]`)
		}))
		defer srv.Close()

		p := NewProvider(Options{
			BaseURL:  srv.URL,
			CacheTTL: 15 * time.Second,
			Logger:   discardLogger(),
		})

		leaderDone := make(chan api.ContainerStatus, 1)
		go func() {
			leaderDone <- p.StatusFor(context.Background(), "jellyfin")
		}()
		<-entered

		waiterCtx, cancelWaiter := context.WithCancel(context.Background())
		cancelledWaiterDone := make(chan api.ContainerStatus, 1)
		go func() {
			cancelledWaiterDone <- p.StatusFor(waiterCtx, "audiobookshelf")
		}()

		siblingDone := make(chan api.ContainerStatus, 1)
		go func() {
			siblingDone <- p.StatusFor(context.Background(), "audiobookshelf")
		}()

		// Cancel only waiter1 before releasing upstream.
		cancelWaiter()
		if got := <-cancelledWaiterDone; got != api.ContainerStatusUnknown {
			t.Fatalf("cancelled waiter = %q, want unknown", got)
		}

		close(release)
		if got := <-leaderDone; got != api.ContainerStatusHealthy {
			t.Fatalf("leader = %q, want healthy", got)
		}
		if got := <-siblingDone; got != api.ContainerStatusUnhealthy {
			t.Fatalf("sibling waiter = %q, want unhealthy", got)
		}
		if calls.Load() != 1 {
			t.Fatalf("expected 1 coalesced upstream call, got %d", calls.Load())
		}
	})

	t.Run("multiple waiters coalesce retry when leader cancels", func(t *testing.T) {
		t.Parallel()

		var calls atomic.Int32
		firstEntered := make(chan struct{})
		secondEntered := make(chan struct{})
		releaseSecond := make(chan struct{})

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := calls.Add(1)
			if n == 1 {
				close(firstEntered)
				<-r.Context().Done()
				return
			}
			if n == 2 {
				close(secondEntered)
				<-releaseSecond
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

		const numWaiters = 10
		results := make(chan api.ContainerStatus, numWaiters)
		var wg sync.WaitGroup
		for range numWaiters {
			wg.Add(1)
			go func() {
				defer wg.Done()
				results <- p.StatusFor(context.Background(), "jellyfin")
			}()
		}

		// Cancel leader deterministically only after server entered call #1.
		cancelLeader()
		if got := <-leaderDone; got != api.ContainerStatusUnknown {
			t.Fatalf("cancelled leader = %q, want unknown", got)
		}

		<-secondEntered
		close(releaseSecond)
		wg.Wait()
		close(results)

		for got := range results {
			if got != api.ContainerStatusHealthy {
				t.Fatalf("waiter after leader cancel = %q, want healthy", got)
			}
		}
		if calls.Load() != 2 {
			t.Fatalf("expected 2 total calls (1 cancelled + 1 coalesced retry), got %d", calls.Load())
		}
	})

	t.Run("synchronized in-flight cancellation not negative-cached", func(t *testing.T) {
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

		inFlightCtx, cancelInFlight := context.WithCancel(context.Background())
		done := make(chan api.ContainerStatus, 1)
		go func() {
			done <- p.StatusFor(inFlightCtx, "jellyfin")
		}()
		<-firstEntered
		cancelInFlight()

		if got := <-done; got != api.ContainerStatusUnknown {
			t.Fatalf("cancelled StatusFor = %q, want unknown", got)
		}
		if got := p.StatusFor(context.Background(), "jellyfin"); got != api.ContainerStatusHealthy {
			t.Fatalf("follow-up StatusFor = %q, want healthy", got)
		}
		if calls.Load() != 2 {
			t.Fatalf("expected 2 calls, got %d", calls.Load())
		}
	})

	t.Run("caller deadline exceeded is not negative-cached", func(t *testing.T) {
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

		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		if got := p.StatusFor(ctx, "jellyfin"); got != api.ContainerStatusUnknown {
			t.Fatalf("deadline-exceeded StatusFor = %q, want unknown", got)
		}
		<-firstEntered

		if got := p.StatusFor(context.Background(), "jellyfin"); got != api.ContainerStatusHealthy {
			t.Fatalf("follow-up after caller deadline = %q, want healthy", got)
		}
	})
}
