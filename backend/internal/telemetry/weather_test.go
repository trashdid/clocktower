package telemetry

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/api"
)

func TestWeatherMissingConfig(t *testing.T) {
	p := NewWeatherProvider(WeatherOptions{
		URL: "https://example.invalid/v1/forecast",
		Lat: "",
		Lon: "",
	})
	resp := p.GetWeather(context.Background(), nil, nil)
	if resp.SourceState != api.SourceStateMissing {
		t.Fatalf("expected SourceStateMissing, got %q", resp.SourceState)
	}
	if resp.LocationName != "Home Server" {
		t.Fatalf("expected default LocationName 'Home Server', got %q", resp.LocationName)
	}
	if resp.DegradedReason == nil || *resp.DegradedReason == "" {
		t.Fatal("expected DegradedReason when coordinates missing")
	}
}

func TestWeatherLiveFixtureCacheAndStaleFallback(t *testing.T) {
	fixtureBytes, err := os.ReadFile(filepath.Join("..", "..", "..", "fixtures", "weather", "openmeteo-forecast.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	var calls atomic.Int32
	var failUpstream atomic.Bool
	var seenQuery string
	var qMu sync.Mutex

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		qMu.Lock()
		seenQuery = r.URL.RawQuery
		qMu.Unlock()
		if failUpstream.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixtureBytes)
	}))
	defer srv.Close()

	var clockMu sync.Mutex
	curNow := time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)

	p := NewWeatherProvider(WeatherOptions{
		URL:          srv.URL + "/v1/forecast",
		Lat:          "40.7128",
		Lon:          "-74.006",
		LocationName: "NYC Lab",
		CacheTTL:     15 * time.Minute,
		Now: func() time.Time {
			clockMu.Lock()
			defer clockMu.Unlock()
			return curNow
		},
	})

	// 1st call: fetches from upstream.
	r1 := p.GetWeather(context.Background(), nil, nil)
	if r1.SourceState != api.SourceStateOk {
		t.Fatalf("expected SourceStateOk, got %q (reason=%v)", r1.SourceState, r1.DegradedReason)
	}
	if r1.LocationName != "NYC Lab" {
		t.Fatalf("expected NYC Lab, got %q", r1.LocationName)
	}
	if r1.TemperatureCelsius == nil || *r1.TemperatureCelsius != 4.2 {
		t.Fatalf("unexpected temp: %v", r1.TemperatureCelsius)
	}
	if r1.HumidityPercent == nil || *r1.HumidityPercent != 62 {
		t.Fatalf("unexpected humidity: %v", r1.HumidityPercent)
	}
	if r1.WindSpeedKmh == nil || *r1.WindSpeedKmh != 14.8 {
		t.Fatalf("unexpected wind: %v", r1.WindSpeedKmh)
	}
	if r1.IsDay == nil || *r1.IsDay {
		t.Fatalf("expected IsDay false, got %v", r1.IsDay)
	}
	if r1.ConditionCode == nil || *r1.ConditionCode != 2 {
		t.Fatalf("expected ConditionCode 2, got %v", r1.ConditionCode)
	}
	if r1.ConditionLabel == nil || *r1.ConditionLabel != "Partly cloudy" {
		t.Fatalf("expected 'Partly cloudy', got %v", r1.ConditionLabel)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 upstream call, got %d", calls.Load())
	}
	qMu.Lock()
	if seenQuery == "" {
		t.Fatal("expected query parameters on request")
	}
	qMu.Unlock()

	// 2nd call within TTL: cache hit, no upstream call.
	clockMu.Lock()
	curNow = curNow.Add(5 * time.Minute)
	clockMu.Unlock()

	r2 := p.GetWeather(context.Background(), nil, nil)
	if r2.SourceState != api.SourceStateOk || calls.Load() != 1 {
		t.Fatalf("expected cached SourceStateOk with 1 call, got state=%q calls=%d", r2.SourceState, calls.Load())
	}

	// 3rd call after TTL expires and upstream fails: stale fallback preserves cached metrics.
	clockMu.Lock()
	curNow = curNow.Add(15 * time.Minute)
	clockMu.Unlock()
	failUpstream.Store(true)

	r3 := p.GetWeather(context.Background(), nil, nil)
	if r3.SourceState != api.SourceStateStale {
		t.Fatalf("expected SourceStateStale, got %q", r3.SourceState)
	}
	if r3.DegradedReason == nil || *r3.DegradedReason == "" {
		t.Fatal("expected DegradedReason on stale fallback")
	}
	if r3.TemperatureCelsius == nil || *r3.TemperatureCelsius != 4.2 {
		t.Fatalf("expected preserved cached temperature, got %v", r3.TemperatureCelsius)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected 2 upstream calls, got %d", calls.Load())
	}
	if _, err := json.Marshal(r3); err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
}

func TestWeatherColdCacheErrors(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{name: "http 500", status: http.StatusInternalServerError, body: "error"},
		{name: "malformed json", status: http.StatusOK, body: `{"current":`},
		{name: "missing current object", status: http.StatusOK, body: `{}`},
		{name: "incomplete fields", status: http.StatusOK, body: `{"current":{"temperature_2m":10.0}}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			p := NewWeatherProvider(WeatherOptions{
				URL: srv.URL,
				Lat: "40.7",
				Lon: "-74.0",
			})
			resp := p.GetWeather(context.Background(), nil, nil)
			if resp.SourceState != api.SourceStateError {
				t.Fatalf("expected SourceStateError, got %q", resp.SourceState)
			}
			if resp.TemperatureCelsius != nil || resp.ConditionLabel != nil {
				t.Fatal("expected nil weather fields on cold error")
			}
			if resp.DegradedReason == nil || *resp.DegradedReason == "" {
				t.Fatal("expected DegradedReason")
			}
		})
	}

	t.Run("invalid url scheme", func(t *testing.T) {
		p := NewWeatherProvider(WeatherOptions{
			URL: "ftp://example.invalid/forecast",
			Lat: "40.7",
			Lon: "-74.0",
		})
		resp := p.GetWeather(context.Background(), nil, nil)
		if resp.SourceState != api.SourceStateError {
			t.Fatalf("expected SourceStateError, got %q", resp.SourceState)
		}
	})

	t.Run("cancelled context on cold cache", func(t *testing.T) {
		p := NewWeatherProvider(WeatherOptions{
			URL: "http://127.0.0.1:1/forecast",
			Lat: "40.7",
			Lon: "-74.0",
		})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		resp := p.GetWeather(ctx, nil, nil)
		if resp.SourceState != api.SourceStateError {
			t.Fatalf("expected SourceStateError, got %q", resp.SourceState)
		}
	})
}

func TestWeatherIsDayTrueAndWMOLabels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"current": {
				"temperature_2m": 22.5,
				"relative_humidity_2m": 50,
				"is_day": 1,
				"weather_code": 95,
				"wind_speed_10m": 8.3
			}
		}`))
	}))
	defer srv.Close()

	p := NewWeatherProvider(WeatherOptions{
		URL: srv.URL,
		Lat: "40.7",
		Lon: "-74.0",
	})
	resp := p.GetWeather(context.Background(), nil, nil)
	if resp.SourceState != api.SourceStateOk {
		t.Fatalf("expected SourceStateOk, got %q", resp.SourceState)
	}
	if resp.IsDay == nil || !*resp.IsDay {
		t.Fatalf("expected IsDay true, got %v", resp.IsDay)
	}
	if resp.ConditionLabel == nil || *resp.ConditionLabel != "Thunderstorm" {
		t.Fatalf("expected Thunderstorm, got %v", resp.ConditionLabel)
	}

	wmoTests := map[int]string{
		0:   "Clear sky",
		1:   "Mainly clear",
		2:   "Partly cloudy",
		3:   "Overcast",
		45:  "Fog",
		48:  "Fog",
		51:  "Drizzle",
		53:  "Drizzle",
		55:  "Drizzle",
		56:  "Freezing drizzle",
		57:  "Freezing drizzle",
		61:  "Rain",
		63:  "Rain",
		65:  "Rain",
		66:  "Freezing rain",
		67:  "Freezing rain",
		71:  "Snow",
		73:  "Snow",
		75:  "Snow",
		77:  "Snow grains",
		80:  "Rain showers",
		81:  "Rain showers",
		82:  "Rain showers",
		85:  "Snow showers",
		86:  "Snow showers",
		95:  "Thunderstorm",
		96:  "Thunderstorm",
		99:  "Thunderstorm",
		404: "Unknown",
	}
	for code, want := range wmoTests {
		if got := WmoConditionLabel(code); got != want {
			t.Errorf("WmoConditionLabel(%d) = %q, want %q", code, got, want)
		}
	}
}

func TestWeatherConcurrentRefreshSingleflight(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		time.Sleep(15 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"current": {
				"temperature_2m": 12.0,
				"relative_humidity_2m": 40,
				"is_day": 1,
				"weather_code": 0,
				"wind_speed_10m": 5.0
			}
		}`))
	}))
	defer srv.Close()

	p := NewWeatherProvider(WeatherOptions{
		URL:      srv.URL,
		Lat:      "40.7",
		Lon:      "-74.0",
		CacheTTL: time.Minute,
	})

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := p.GetWeather(context.Background(), nil, nil)
			if r.SourceState != api.SourceStateOk {
				t.Errorf("expected SourceStateOk, got %q", r.SourceState)
			}
		}()
	}
	wg.Wait()

	if calls.Load() != 1 {
		t.Fatalf("expected 1 coalesced upstream fetch, got %d", calls.Load())
	}
}

func TestWeatherBrowserCoordsRoundingCacheAndEviction(t *testing.T) {
	var calls atomic.Int32
	var mu sync.Mutex
	var lastQuery string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		mu.Lock()
		lastQuery = r.URL.RawQuery
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"current": {
				"temperature_2m": 10.0,
				"relative_humidity_2m": 50,
				"is_day": 1,
				"weather_code": 1,
				"wind_speed_10m": 7.0
			}
		}`))
	}))
	defer srv.Close()

	var clockMu sync.Mutex
	curNow := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

	// Server has no hardcoded lat/lon; browser coords must still succeed.
	p := NewWeatherProvider(WeatherOptions{
		URL:      srv.URL + "/v1/forecast",
		CacheTTL: 15 * time.Minute,
		Now: func() time.Time {
			clockMu.Lock()
			defer clockMu.Unlock()
			return curNow
		},
	})

	lat1, lon1 := 42.3314, -83.0458
	r1 := p.GetWeather(context.Background(), &lat1, &lon1)
	if r1.SourceState != api.SourceStateOk || r1.LocationName != "Current Location" {
		t.Fatalf("expected ok Current Location, got %+v", r1)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 upstream call, got %d", calls.Load())
	}
	mu.Lock()
	q := lastQuery
	mu.Unlock()
	if q == "" || !containsAll(q, "latitude=42.33", "longitude=-83.05") {
		t.Fatalf("expected rounded coords in query, got %q", q)
	}

	// Slightly different coordinates rounding to the same 2-decimal cell -> cache hit!
	lat2, lon2 := 42.3349, -83.0461
	r2 := p.GetWeather(context.Background(), &lat2, &lon2)
	if r2.SourceState != api.SourceStateOk || calls.Load() != 1 {
		t.Fatalf("expected cache hit for same rounded cell, got state=%q calls=%d", r2.SourceState, calls.Load())
	}

	// Out-of-range coords rejected gracefully.
	badLat, badLon := 91.0, 0.0
	rBad := p.GetWeather(context.Background(), &badLat, &badLon)
	if rBad.SourceState != api.SourceStateError {
		t.Fatalf("expected error for invalid lat, got %+v", rBad)
	}

	// Bounded cache eviction: insert maxWeatherCacheEntries + 5 distinct cells.
	for i := 0; i < maxWeatherCacheEntries+5; i++ {
		clockMu.Lock()
		curNow = curNow.Add(time.Second)
		clockMu.Unlock()
		la := float64(i)
		lo := float64(-i)
		r := p.GetWeather(context.Background(), &la, &lo)
		if r.SourceState != api.SourceStateOk {
			t.Fatalf("cell %d failed: %+v", i, r)
		}
	}
	p.mu.RLock()
	cacheLen := len(p.cache)
	p.mu.RUnlock()
	if cacheLen > maxWeatherCacheEntries {
		t.Fatalf("cache exceeded bound: got %d > %d", cacheLen, maxWeatherCacheEntries)
	}
}

func containsAll(haystack string, needles ...string) bool {
	for _, n := range needles {
		found := false
		for i := 0; i+len(n) <= len(haystack); i++ {
			if haystack[i:i+len(n)] == n {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
