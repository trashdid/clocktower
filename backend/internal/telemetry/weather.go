package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/clocktower/clocktower/internal/adapters"
	"github.com/clocktower/clocktower/internal/api"
)

const (
	defaultWeatherLocationName = "Home Server"
	browserWeatherLocationName = "Current Location"
	defaultWeatherCacheTTL     = 15 * time.Minute
	defaultWeatherHTTPTimeout  = 5 * time.Second
	maxWeatherResponseBytes    = 1 << 20 // 1 MiB
	maxWeatherCacheEntries     = 32
)

type weatherCacheEntry struct {
	cachedAt time.Time
	lastUsed time.Time
	resp     api.WeatherResponse
}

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
// OpenMeteo forecast API with bounded in-memory TTL caching and stale-on-error fallback.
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
	cache     map[string]weatherCacheEntry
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
		cache:        make(map[string]weatherCacheEntry),
	}
}

// GetWeather returns cached or freshly fetched local weather conditions.
// When both lat and lon are provided, coordinates are rounded to 2 decimal places
// for privacy and cache reuse.
func (p *OpenMeteoWeatherProvider) GetWeather(ctx context.Context, lat, lon *float64) api.WeatherResponse {
	useBrowser := lat != nil && lon != nil
	cacheKey := "default"
	queryLat := p.lat
	queryLon := p.lon
	locationName := p.locationName

	if useBrowser {
		if !isFinite(*lat) || !isFinite(*lon) || *lat < -90 || *lat > 90 || *lon < -180 || *lon > 180 {
			return api.WeatherResponse{
				SourceState:    api.SourceStateError,
				LocationName:   browserWeatherLocationName,
				DegradedReason: strPtr("invalid weather coordinates"),
			}
		}
		rLat := math.Round(*lat*100) / 100
		rLon := math.Round(*lon*100) / 100
		if rLat == 0 {
			rLat = 0
		}
		if rLon == 0 {
			rLon = 0
		}
		cacheKey = fmt.Sprintf("%.2f,%.2f", rLat, rLon)
		queryLat = strconv.FormatFloat(rLat, 'f', 2, 64)
		queryLon = strconv.FormatFloat(rLon, 'f', 2, 64)
		locationName = browserWeatherLocationName
	}

	if p.baseURL == "" || queryLat == "" || queryLon == "" {
		return api.WeatherResponse{
			SourceState:    api.SourceStateMissing,
			LocationName:   locationName,
			DegradedReason: strPtr("weather coordinates not configured"),
		}
	}

	now := p.now().UTC()
	if resp, ok := p.getFreshCached(cacheKey, now); ok {
		return resp
	}

	p.refreshMu.Lock()
	defer p.refreshMu.Unlock()

	now = p.now().UTC()
	if resp, ok := p.getFreshCached(cacheKey, now); ok {
		return resp
	}

	if ctx != nil && ctx.Err() != nil {
		return p.fallbackOnFailure(cacheKey, locationName, "weather request cancelled")
	}

	fresh, err := p.fetch(ctx, now, queryLat, queryLon, locationName)
	if err != nil {
		p.logger.Warn("weather fetch failed", slog.String("error", err.Error()))
		return p.fallbackOnFailure(cacheKey, locationName, "weather upstream unavailable")
	}

	p.storeCache(cacheKey, fresh, now)
	return cloneWeatherResponse(fresh)
}

func (p *OpenMeteoWeatherProvider) getFreshCached(key string, now time.Time) (api.WeatherResponse, bool) {
	p.mu.RLock()
	entry, exists := p.cache[key]
	p.mu.RUnlock()
	if !exists || now.Sub(entry.cachedAt) >= p.cacheTTL {
		return api.WeatherResponse{}, false
	}
	p.mu.Lock()
	if cur, ok := p.cache[key]; ok {
		cur.lastUsed = now
		p.cache[key] = cur
	}
	p.mu.Unlock()
	return cloneWeatherResponse(entry.resp), true
}

func (p *OpenMeteoWeatherProvider) storeCache(key string, resp api.WeatherResponse, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cache == nil {
		p.cache = make(map[string]weatherCacheEntry)
	}
	if _, exists := p.cache[key]; !exists && len(p.cache) >= maxWeatherCacheEntries {
		var oldestKey string
		var oldestTime time.Time
		first := true
		for k, v := range p.cache {
			if first || v.lastUsed.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.lastUsed
				first = false
			}
		}
		if oldestKey != "" {
			delete(p.cache, oldestKey)
		}
	}
	p.cache[key] = weatherCacheEntry{
		cachedAt: now,
		lastUsed: now,
		resp:     resp,
	}
}

func (p *OpenMeteoWeatherProvider) fallbackOnFailure(key, locationName, reason string) api.WeatherResponse {
	p.mu.RLock()
	entry, exists := p.cache[key]
	p.mu.RUnlock()

	if exists {
		stale := cloneWeatherResponse(entry.resp)
		stale.SourceState = api.SourceStateStale
		stale.DegradedReason = strPtr(reason + "; serving cached forecast")
		return stale
	}
	return api.WeatherResponse{
		SourceState:    api.SourceStateError,
		LocationName:   locationName,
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

func (p *OpenMeteoWeatherProvider) fetch(ctx context.Context, now time.Time, lat, lon, locationName string) (api.WeatherResponse, error) {
	targetURL, err := p.buildRequestURL(lat, lon)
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
		LocationName:       locationName,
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

func (p *OpenMeteoWeatherProvider) buildRequestURL(lat, lon string) (string, error) {
	parsed, err := url.Parse(p.baseURL)
	if err != nil {
		return "", fmt.Errorf("parse weather url: %w", err)
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", errors.New("invalid weather url scheme or host")
	}
	q := parsed.Query()
	q.Set("latitude", lat)
	q.Set("longitude", lon)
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
