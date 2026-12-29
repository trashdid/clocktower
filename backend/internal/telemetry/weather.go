package telemetry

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
)

const (
	defaultWeatherLocationName = "Home Server"
	defaultWeatherCacheTTL     = 15 * time.Minute
	defaultWeatherHTTPTimeout  = 5 * time.Second
	maxWeatherResponseBytes    = 1 << 20 // 1 MiB
)

// WeatherOptions configures OpenMeteoWeatherProvider.
type WeatherOptions struct {
	URL          string
	Lat          string
	Lon          string
	LocationName string
	CacheTTL     time.Duration
	HTTPClient   *http.Client
	Logger       *slog.Logger
	Now          func() time.Time
}

// OpenMeteoWeatherProvider implements adapters.WeatherProvider using the
// OpenMeteo forecast API with in-memory TTL caching and stale-on-error fallback.
type OpenMeteoWeatherProvider struct {
	baseURL      string
	lat          string
	lon          string
	locationName string
	cacheTTL     time.Duration
	client       *http.Client
	logger       *slog.Logger
	now          func() time.Time

	refreshMu sync.Mutex
	mu        sync.RWMutex
	hasCached bool
	cachedAt  time.Time
	cached    api.WeatherResponse
}

var _ adapters.WeatherProvider = (*OpenMeteoWeatherProvider)(nil)

// NewWeatherProvider constructs an OpenMeteoWeatherProvider with safe defaults.
func NewWeatherProvider(opts WeatherOptions) *OpenMeteoWeatherProvider {
	loc := strings.TrimSpace(opts.LocationName)
	if loc == "" {
		loc = defaultWeatherLocationName
	}
	ttl := opts.CacheTTL
	if ttl <= 0 {
		ttl = defaultWeatherCacheTTL
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: defaultWeatherHTTPTimeout}
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}

	return &OpenMeteoWeatherProvider{
		baseURL:      strings.TrimRight(strings.TrimSpace(opts.URL), "/"),
		lat:          strings.TrimSpace(opts.Lat),
		lon:          strings.TrimSpace(opts.Lon),
		locationName: loc,
		cacheTTL:     ttl,
		client:       client,
		logger:       logger,
		now:          nowFn,
	}
}

// GetWeather returns cached or freshly fetched local weather conditions.
func (p *OpenMeteoWeatherProvider) GetWeather(ctx context.Context) api.WeatherResponse {
	if p.baseURL == "" || p.lat == "" || p.lon == "" {
		return api.WeatherResponse{
			SourceState:    api.SourceStateMissing,
			LocationName:   p.locationName,
			DegradedReason: strPtr("weather coordinates not configured"),
		}
	}

	now := p.now().UTC()
	p.mu.RLock()
	if p.hasCached && now.Sub(p.cachedAt) < p.cacheTTL {
		resp := cloneWeatherResponse(p.cached)
		p.mu.RUnlock()
		return resp
	}
	p.mu.RUnlock()

	p.refreshMu.Lock()
	defer p.refreshMu.Unlock()

	now = p.now().UTC()
	p.mu.RLock()
	if p.hasCached && now.Sub(p.cachedAt) < p.cacheTTL {
		resp := cloneWeatherResponse(p.cached)
		p.mu.RUnlock()
		return resp
	}
	p.mu.RUnlock()

	if ctx != nil && ctx.Err() != nil {
		return p.fallbackOnFailure("weather request cancelled")
	}

	fresh, err := p.fetch(ctx, now)
	if err != nil {
		p.logger.Warn("weather fetch failed", slog.String("error", err.Error()))
		return p.fallbackOnFailure("weather upstream unavailable")
	}

	p.mu.Lock()
	p.cached = fresh
	p.cachedAt = now
	p.hasCached = true
	p.mu.Unlock()

	return cloneWeatherResponse(fresh)
}

func (p *OpenMeteoWeatherProvider) fallbackOnFailure(reason string) api.WeatherResponse {
	p.mu.RLock()
	defer p.mu.RUnlock()

	if p.hasCached {
		stale := cloneWeatherResponse(p.cached)
		stale.SourceState = api.SourceStateStale
		stale.DegradedReason = strPtr(reason + "; serving cached forecast")
		return stale
	}
	return api.WeatherResponse{
		SourceState:    api.SourceStateError,
		LocationName:   p.locationName,
		DegradedReason: strPtr(reason),
	}
}

type openMeteoPayload struct {
	Current *openMeteoCurrent `json:"current"`
}

type openMeteoCurrent struct {
	Temperature2m      *float64 `json:"temperature_2m"`
	RelativeHumidity2m *float64 `json:"relative_humidity_2m"`
	IsDay              *int     `json:"is_day"`
	WeatherCode        *int     `json:"weather_code"`
	WindSpeed10m       *float64 `json:"wind_speed_10m"`
}

func (p *OpenMeteoWeatherProvider) fetch(ctx context.Context, now time.Time) (api.WeatherResponse, error) {
	targetURL, err := p.buildRequestURL()
	if err != nil {
		return api.WeatherResponse{}, err
	}

	var req *http.Request
	if ctx != nil {
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	} else {
		req, err = http.NewRequest(http.MethodGet, targetURL, nil)
	}
	if err != nil {
		return api.WeatherResponse{}, fmt.Errorf("build weather request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req) // #nosec G704 -- configured OpenMeteo weather API URL
	if err != nil {
		return api.WeatherResponse{}, fmt.Errorf("execute weather request: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return api.WeatherResponse{}, fmt.Errorf("unexpected weather status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxWeatherResponseBytes+1))
	if err != nil {
		return api.WeatherResponse{}, fmt.Errorf("read weather response: %w", err)
	}
	if len(body) > maxWeatherResponseBytes {
		return api.WeatherResponse{}, errors.New("weather response exceeds size limit")
	}

	var payload openMeteoPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return api.WeatherResponse{}, fmt.Errorf("decode weather response: %w", err)
	}
	if payload.Current == nil {
		return api.WeatherResponse{}, errors.New("missing current weather object")
	}
	c := payload.Current
	if c.Temperature2m == nil || c.RelativeHumidity2m == nil || c.IsDay == nil || c.WeatherCode == nil || c.WindSpeed10m == nil {
		return api.WeatherResponse{}, errors.New("incomplete current weather fields")
	}
	if !isFinite(*c.Temperature2m) || !isFinite(*c.RelativeHumidity2m) || !isFinite(*c.WindSpeed10m) {
		return api.WeatherResponse{}, errors.New("non-finite weather metric")
	}

	temp := *c.Temperature2m
	humidity := clampFloat(*c.RelativeHumidity2m, 0, 100)
	wind := *c.WindSpeed10m
	if wind < 0 {
		wind = 0
	}
	isDay := *c.IsDay != 0
	code := *c.WeatherCode
	label := WmoConditionLabel(code)
	fetchedAt := now

	return api.WeatherResponse{
		SourceState:        api.SourceStateOk,
		LocationName:       p.locationName,
		FetchedAt:          &fetchedAt,
		TemperatureCelsius: &temp,
		HumidityPercent:    &humidity,
		WindSpeedKmh:       &wind,
		IsDay:              &isDay,
		ConditionCode:      &code,
		ConditionLabel:     &label,
		DegradedReason:     nil,
	}, nil
}

func (p *OpenMeteoWeatherProvider) buildRequestURL() (string, error) {
	parsed, err := url.Parse(p.baseURL)
	if err != nil {
		return "", fmt.Errorf("parse weather url: %w", err)
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", errors.New("invalid weather url scheme or host")
	}
	q := parsed.Query()
	q.Set("latitude", p.lat)
	q.Set("longitude", p.lon)
	q.Set("current", "temperature_2m,relative_humidity_2m,is_day,weather_code,wind_speed_10m")
	parsed.RawQuery = q.Encode()
	return parsed.String(), nil
}

// WmoConditionLabel maps an OpenMeteo WMO weather code to a human-readable label.
func WmoConditionLabel(code int) string {
	switch code {
	case 0:
		return "Clear sky"
	case 1:
		return "Mainly clear"
	case 2:
		return "Partly cloudy"
	case 3:
		return "Overcast"
	case 45, 48:
		return "Fog"
	case 51, 53, 55:
		return "Drizzle"
	case 56, 57:
		return "Freezing drizzle"
	case 61, 63, 65:
		return "Rain"
	case 66, 67:
		return "Freezing rain"
	case 71, 73, 75:
		return "Snow"
	case 77:
		return "Snow grains"
	case 80, 81, 82:
		return "Rain showers"
	case 85, 86:
		return "Snow showers"
	case 95, 96, 99:
		return "Thunderstorm"
	default:
		return "Unknown"
	}
}

func cloneWeatherResponse(in api.WeatherResponse) api.WeatherResponse {
	out := in
	out.ConditionCode = clonePtr(in.ConditionCode)
	out.ConditionLabel = clonePtr(in.ConditionLabel)
	out.DegradedReason = clonePtr(in.DegradedReason)
	out.FetchedAt = clonePtr(in.FetchedAt)
	out.HumidityPercent = clonePtr(in.HumidityPercent)
	out.IsDay = clonePtr(in.IsDay)
	out.TemperatureCelsius = clonePtr(in.TemperatureCelsius)
	out.WindSpeedKmh = clonePtr(in.WindSpeedKmh)
	return out
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func strPtr(s string) *string {
	return &s
}
