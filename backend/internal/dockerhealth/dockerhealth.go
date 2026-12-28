package dockerhealth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/clocktower/clocktower/internal/adapters"
	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/config"
)

const (
	defaultHTTPTimeout      = 3 * time.Second
	defaultNegativeCacheTTL = 2 * time.Second
	maxResponseBytes        = 4 << 20 // 4 MiB
)

var _ adapters.ContainerHealthProvider = (*Provider)(nil)

// Options configures a Docker Socket Proxy container health provider.
type Options struct {
	BaseURL    string
	CacheTTL   time.Duration
	HTTPClient *http.Client
	Logger     *slog.Logger
	Now        func() time.Time
}

type fetchFlight struct {
	done      chan struct{}
	entries   map[string]api.ContainerStatus
	cancelled bool
}

// Provider queries a read-only docker-socket-proxy over HTTP and caches
// normalized container statuses in memory with short negative-cache backoff.
type Provider struct {
	baseURL    string
	cacheTTL   time.Duration
	httpClient *http.Client
	logger     *slog.Logger
	now        func() time.Time

	mu        sync.RWMutex
	entries   map[string]api.ContainerStatus
	expiresAt time.Time
	hasCache  bool
	inFlight  *fetchFlight
}

// NewProvider constructs a ContainerHealthProvider backed by docker-socket-proxy.
func NewProvider(opts Options) *Provider {
	cacheTTL := opts.CacheTTL
	if cacheTTL <= 0 {
		cacheTTL = config.DefaultDockerCacheTTL
	}

	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultHTTPTimeout}
	}

	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}

	nowFn := opts.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}

	return &Provider{
		baseURL:    strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/"),
		cacheTTL:   cacheTTL,
		httpClient: httpClient,
		logger:     logger,
		now:        nowFn,
	}
}

// StatusFor returns the normalized ContainerStatus for containerName.
func (p *Provider) StatusFor(ctx context.Context, containerName string) api.ContainerStatus {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return api.ContainerStatusUnknown
	}

	name := strings.TrimSpace(containerName)
	if name == "" {
		return api.ContainerStatusNone
	}

	for {
		if ctx.Err() != nil {
			return api.ContainerStatusUnknown
		}

		now := p.now()
		p.mu.RLock()
		if p.hasCache && now.Before(p.expiresAt) {
			status := lookupStatus(p.entries, name)
			p.mu.RUnlock()
			return status
		}
		p.mu.RUnlock()

		p.mu.Lock()
		now = p.now()
		if p.hasCache && now.Before(p.expiresAt) {
			status := lookupStatus(p.entries, name)
			p.mu.Unlock()
			return status
		}
		if p.inFlight != nil {
			flight := p.inFlight
			p.mu.Unlock()
			select {
			case <-flight.done:
				if flight.cancelled {
					continue
				}
				return lookupStatus(flight.entries, name)
			case <-ctx.Done():
				return api.ContainerStatusUnknown
			}
		}

		flight := &fetchFlight{done: make(chan struct{})}
		p.inFlight = flight
		p.mu.Unlock()

		entries, cancelled := p.runFetch(ctx, flight)
		if cancelled {
			return api.ContainerStatusUnknown
		}
		return lookupStatus(entries, name)
	}
}

func (p *Provider) runFetch(ctx context.Context, flight *fetchFlight) (map[string]api.ContainerStatus, bool) {
	completed := false
	defer func() {
		if !completed {
			p.mu.Lock()
			if p.inFlight == flight {
				p.inFlight = nil
			}
			flight.cancelled = true
			close(flight.done)
			p.mu.Unlock()
		}
	}()

	entries, ttl, cancelled := p.fetchAndNormalize(ctx)

	p.mu.Lock()
	if p.inFlight == flight {
		p.inFlight = nil
	}
	if !cancelled {
		p.entries = entries
		p.expiresAt = p.now().Add(ttl)
		p.hasCache = true
	}
	flight.entries = entries
	flight.cancelled = cancelled
	close(flight.done)
	completed = true
	p.mu.Unlock()

	return entries, cancelled
}

type rawContainer struct {
	Names  []string `json:"Names"`
	State  string   `json:"State"`
	Status string   `json:"Status"`
}

func (p *Provider) fetchAndNormalize(ctx context.Context) (map[string]api.ContainerStatus, time.Duration, bool) {
	if p.baseURL == "" {
		p.logger.Warn("dockerhealth: docker proxy base URL is empty")
		return map[string]api.ContainerStatus{}, p.negativeTTL(), false
	}

	parsed, err := url.Parse(p.baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		p.logger.Warn("dockerhealth: invalid docker proxy base URL", slog.String("base_url", p.baseURL))
		return map[string]api.ContainerStatus{}, p.negativeTTL(), false
	}

	endpoint := p.baseURL + "/containers/json?all=true"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, true
		}
		p.logger.Warn("dockerhealth: failed to build request", slog.String("error", err.Error()))
		return map[string]api.ContainerStatus{}, p.negativeTTL(), false
	}

	resp, err := p.httpClient.Do(req) // #nosec G704 -- URL is operator-configured CLOCKTOWER_DOCKER_PROXY_URL
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return nil, 0, true
		}
		p.logger.Warn("dockerhealth: upstream request failed", slog.String("error", err.Error()))
		return map[string]api.ContainerStatus{}, p.negativeTTL(), false
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		if ctx.Err() != nil {
			return nil, 0, true
		}
		p.logger.Warn("dockerhealth: unexpected upstream status", slog.Int("status_code", resp.StatusCode))
		return map[string]api.ContainerStatus{}, p.negativeTTL(), false
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return nil, 0, true
		}
		p.logger.Warn("dockerhealth: failed reading response body", slog.String("error", err.Error()))
		return map[string]api.ContainerStatus{}, p.negativeTTL(), false
	}
	if len(body) > maxResponseBytes {
		p.logger.Warn("dockerhealth: response body exceeds size limit", slog.Int("limit_bytes", maxResponseBytes))
		return map[string]api.ContainerStatus{}, p.negativeTTL(), false
	}

	entries, err := parseContainers(body)
	if err != nil {
		p.logger.Warn("dockerhealth: malformed upstream JSON", slog.String("error", err.Error()))
		return map[string]api.ContainerStatus{}, p.negativeTTL(), false
	}

	return entries, p.cacheTTL, false
}

func parseContainers(raw []byte) (map[string]api.ContainerStatus, error) {
	var containers []rawContainer
	if err := json.Unmarshal(raw, &containers); err != nil {
		return nil, err
	}
	if containers == nil {
		return nil, fmt.Errorf("expected JSON array, got null")
	}

	entries := make(map[string]api.ContainerStatus, len(containers))
	for _, c := range containers {
		normalized := normalizeStatus(c.State, c.Status)
		for _, rawName := range c.Names {
			name := strings.TrimPrefix(strings.TrimSpace(rawName), "/")
			if name == "" {
				continue
			}
			entries[name] = normalized
		}
	}
	return entries, nil
}

func normalizeStatus(state, status string) api.ContainerStatus {
	s := strings.ToLower(strings.TrimSpace(state))
	st := strings.ToLower(status)

	switch s {
	case "running":
		if strings.Contains(st, "(healthy)") {
			return api.ContainerStatusHealthy
		}
		if strings.Contains(st, "(unhealthy)") {
			return api.ContainerStatusUnhealthy
		}
		return api.ContainerStatusRunning
	case "exited", "dead", "created", "paused":
		return api.ContainerStatusExited
	default:
		return api.ContainerStatusUnknown
	}
}

func (p *Provider) negativeTTL() time.Duration {
	if p.cacheTTL < defaultNegativeCacheTTL {
		return p.cacheTTL
	}
	return defaultNegativeCacheTTL
}

func lookupStatus(entries map[string]api.ContainerStatus, name string) api.ContainerStatus {
	if entries == nil {
		return api.ContainerStatusUnknown
	}
	if status, ok := entries[name]; ok {
		return status
	}
	return api.ContainerStatusUnknown
}
