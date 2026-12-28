package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/api"
)

func TestResolveHealthcheckURL(t *testing.T) {
	cases := []struct {
		addr string
		want string
	}{
		{"", "http://127.0.0.1:3000/healthz"},
		{":3000", "http://127.0.0.1:3000/healthz"},
		{"0.0.0.0:8080", "http://127.0.0.1:8080/healthz"},
		{"[::]:3000", "http://127.0.0.1:3000/healthz"},
		{"127.0.0.1:9090", "http://127.0.0.1:9090/healthz"},
		{"[::1]:9090", "http://[::1]:9090/healthz"},
		{"localhost:3000", "http://localhost:3000/healthz"},
	}

	for _, tc := range cases {
		if got := resolveHealthcheckURL(tc.addr); got != tc.want {
			t.Errorf("resolveHealthcheckURL(%q) = %q, want %q", tc.addr, got, tc.want)
		}
	}
}

func TestRunHealthcheckFlag(t *testing.T) {
	t.Run("exits 0 against healthy server", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/healthz" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(api.HealthResponse{
				Status:    api.HealthResponseStatusOk,
				Timestamp: time.Now().UTC(),
			})
		}))
		defer srv.Close()

		addr := strings.TrimPrefix(srv.URL, "http://")
		var stdout, stderr bytes.Buffer
		code := run(context.Background(), []string{"--healthcheck"}, func(k string) (string, bool) {
			if k == "CLOCKTOWER_ADDR" {
				return addr, true
			}
			return "", false
		}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("run(--healthcheck) = %d, want 0 (stderr=%s)", code, stderr.String())
		}
	})

	t.Run("exits 1 against unhealthy status or bad body", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			status int
			body   string
		}{
			{"non-200", http.StatusServiceUnavailable, `{"status":"ok"}`},
			{"invalid json", http.StatusOK, `{bad`},
			{"wrong status field", http.StatusOK, `{"status":"degraded"}`},
		} {
			t.Run(tc.name, func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
				}))
				defer srv.Close()

				addr := strings.TrimPrefix(srv.URL, "http://")
				var stdout, stderr bytes.Buffer
				code := run(context.Background(), []string{"--healthcheck"}, func(k string) (string, bool) {
					if k == "CLOCKTOWER_ADDR" {
						return addr, true
					}
					return "", false
				}, &stdout, &stderr)
				if code != 1 {
					t.Fatalf("%s: run(--healthcheck) = %d, want 1", tc.name, code)
				}
			})
		}
	})

	t.Run("exits 1 when unreachable", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		addr := strings.TrimPrefix(srv.URL, "http://")
		srv.Close()

		var stdout, stderr bytes.Buffer
		code := run(context.Background(), []string{"--healthcheck"}, func(k string) (string, bool) {
			if k == "CLOCKTOWER_ADDR" {
				return addr, true
			}
			return "", false
		}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("unreachable run(--healthcheck) = %d, want 1", code)
		}
	})

	t.Run("invalid flag exits 2", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run(context.Background(), []string{"--unknown-flag"}, func(string) (string, bool) {
			return "", false
		}, &stdout, &stderr)
		if code != 2 {
			t.Fatalf("invalid flag exit = %d, want 2", code)
		}
	})
}

func TestServerTimeoutsAndLifecycle(t *testing.T) {
	srv := newHTTPServer(":3000", http.NewServeMux())
	if srv.ReadHeaderTimeout != 5*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want 5s", srv.ReadHeaderTimeout)
	}
	if srv.ReadTimeout != 15*time.Second {
		t.Errorf("ReadTimeout = %v, want 15s", srv.ReadTimeout)
	}
	if srv.WriteTimeout != 30*time.Second {
		t.Errorf("WriteTimeout = %v, want 30s", srv.WriteTimeout)
	}
	if srv.IdleTimeout != 60*time.Second {
		t.Errorf("IdleTimeout = %v, want 60s", srv.IdleTimeout)
	}

	// Invalid config fails cleanly with exit code 1.
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), nil, func(k string) (string, bool) {
		if k == "CLOCKTOWER_AUTH_MODE" {
			return "unsupported-mode", true
		}
		return "", false
	}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("invalid config exit = %d, want 1", code)
	}

	// Live run with ephemeral port + --healthcheck + graceful shutdown on context cancel.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan int, 1)
	go func() {
		var out, errBuf bytes.Buffer
		done <- run(ctx, nil, func(k string) (string, bool) {
			if k == "CLOCKTOWER_ADDR" {
				return addr, true
			}
			return "", false
		}, &out, &errBuf)
	}()

	// Poll /healthz briefly until server is listening, then verify --healthcheck returns 0.
	deadline := time.Now().Add(3 * time.Second)
	hcCode := 1
	for time.Now().Before(deadline) {
		var out, errBuf bytes.Buffer
		hcCode = run(context.Background(), []string{"--healthcheck"}, func(k string) (string, bool) {
			if k == "CLOCKTOWER_ADDR" {
				return addr, true
			}
			return "", false
		}, &out, &errBuf)
		if hcCode == 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if hcCode != 0 {
		cancel()
		t.Fatalf("live server never passed --healthcheck")
	}

	cancel()
	select {
	case exitCode := <-done:
		if exitCode != 0 {
			t.Fatalf("graceful shutdown exit = %d, want 0", exitCode)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for graceful shutdown")
	}

	// Direct serveWithGracefulShutdown test with discard logger and immediate cancel.
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx2, cancel2 := context.WithCancel(context.Background())
	cancel2()
	code2 := serveWithGracefulShutdown(ctx2, newHTTPServer("127.0.0.1:0", http.NewServeMux()), logger, time.Second)
	if code2 != 0 {
		t.Fatalf("serveWithGracefulShutdown canceled exit = %d, want 0", code2)
	}
}
