import { act, fireEvent, render, renderHook, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { TempBand, TelemetryResponse, WeatherResponse } from '../api/types';
import { TelemetryBar } from '../components/TelemetryBar';
import { WeatherWidget } from '../components/WeatherWidget';
import { useWeatherPreferences } from '../hooks/useWeatherPreferences';

function makeTelemetry(overrides: Partial<TelemetryResponse> = {}): TelemetryResponse {
  return {
    sourceState: 'ok',
    collectedAt: '2026-05-10T12:00:00Z',
    cpuPercent: 23.4,
    memoryPercent: 61.2,
    memoryUsedBytes: 16 * 1024 ** 3,
    memoryTotalBytes: 32 * 1024 ** 3,
    rootDisk: {
      mountPath: '/',
      usedPercent: 45,
      usedBytes: 90 * 1024 ** 3,
      freeBytes: 110 * 1024 ** 3,
      totalBytes: 200 * 1024 ** 3,
    },
    storageDisk: {
      mountPath: '/mnt/storage',
      usedPercent: 70,
      usedBytes: 7 * 1024 ** 4,
      freeBytes: 3 * 1024 ** 4,
      totalBytes: 10 * 1024 ** 4,
    },
    networkRxBytesPerSec: 2 * 1024 ** 2,
    networkTxBytesPerSec: 512 * 1024,
    cpuTempCelsius: 48.2,
    cpuTempBand: 'cool',
    uptimeSeconds: 2 * 86400 + 3 * 3600 + 4 * 60,
    degradedReasons: [],
    ...overrides,
  };
}

function makeWeather(overrides: Partial<WeatherResponse> = {}): WeatherResponse {
  return {
    sourceState: 'ok',
    locationName: 'Seattle',
    temperatureCelsius: 18.5,
    conditionCode: 0,
    conditionLabel: 'Clear sky',
    windSpeedKmh: 12.4,
    humidityPercent: 55,
    isDay: true,
    degradedReason: null,
    ...overrides,
  };
}

describe('components/TelemetryBar & WeatherWidget', () => {
  it('renders CPU/MEM sparklines without NaN, vernier disks, network flux, temperature, uptime, and mobile toggle', () => {
    const { rerender } = render(<TelemetryBar telemetry={makeTelemetry()} isLoading={false} />);

    const bar = document.querySelector('[data-ct-telemetry-bar]') as HTMLElement;
    expect(bar).not.toBeNull();
    expect(screen.getByText('23.4%')).toBeInTheDocument();
    expect(screen.getByText('61.2%')).toBeInTheDocument();
    expect(screen.getByText('16.0 GiB / 32.0 GiB')).toBeInTheDocument();
    expect(screen.getByText('45% · 90.0 GiB / 200.0 GiB')).toBeInTheDocument();
    expect(screen.getByText('70% · 7.0 TiB / 10.0 TiB')).toBeInTheDocument();
    expect(screen.getByText('2.0 MiB/s')).toBeInTheDocument();
    expect(screen.getByText('512.0 KiB/s')).toBeInTheDocument();
    expect(screen.getByText('48.2°C')).toBeInTheDocument();
    expect(screen.getByText('UP 2d 3h 4m')).toBeInTheDocument();
    expect(bar.querySelector('[data-ct-status="ok"]')).not.toBeNull();

    // Single-sample sparkline must draw a full-width baseline without NaN coordinates
    const svgs = bar.querySelectorAll('svg[viewBox^="0 0 240"]');
    expect(svgs).toHaveLength(2);
    for (const svg of svgs) {
      expect(svg.innerHTML).not.toContain('NaN');
      const traceLine = svg.querySelector('line[stroke-linecap="round"]');
      expect(traceLine).toHaveAttribute('x1', '4');
      expect(traceLine).toHaveAttribute('x2', '236');
    }

    // Second sample transitions cleanly to polyline + polygon without NaN
    rerender(
      <TelemetryBar
        telemetry={makeTelemetry({
          collectedAt: '2026-05-10T12:00:05Z',
          cpuPercent: 41.0,
          memoryPercent: 64.5,
        })}
        isLoading={false}
      />,
    );
    expect(bar.querySelectorAll('polyline')).toHaveLength(2);
    expect(bar.querySelectorAll('polygon')).toHaveLength(2);
    expect(bar.innerHTML).not.toContain('NaN');

    // Mobile vitals drawer button toggles aria-expanded
    const toggle = screen.getByRole('button', { name: /HOST VITALS/i });
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    fireEvent.click(toggle);
    expect(toggle).toHaveAttribute('aria-expanded', 'true');
  });

  it('shows neutral LOADING state instead of MISSING while initial telemetry fetch is in flight', () => {
    render(<TelemetryBar telemetry={null} isLoading layout="workspace" />);
    const bar = document.querySelector('[data-ct-telemetry-bar]') as HTMLElement;
    expect(bar.querySelector('[data-ct-status="loading"]')).not.toBeNull();
    expect(screen.getByText('LOADING')).toBeInTheDocument();
    expect(screen.queryByText('MISSING')).toBeNull();
  });

  it.each([
    ['cool', 'ok'],
    ['warm', 'warn'],
    ['hot', 'error'],
  ] as [TempBand, string][])(
    'maps cpuTempBand=%s to data-ct-temp-band and data-ct-status=%s',
    (band, expectedStatus) => {
      render(<TelemetryBar telemetry={makeTelemetry({ cpuTempBand: band })} isLoading={false} />);

      const tempEl = document.querySelector(`[data-ct-temp-band="${band}"]`);
      expect(tempEl).not.toBeNull();
      expect(tempEl).toHaveAttribute('data-ct-status', expectedStatus);
    },
  );

  it('renders N/A for nullable storageDisk, network throughput, and cpuTempCelsius plus degradedReasons', () => {
    render(
      <TelemetryBar
        telemetry={makeTelemetry({
          sourceState: 'stale',
          storageDisk: null,
          networkRxBytesPerSec: null,
          networkTxBytesPerSec: null,
          cpuTempCelsius: null,
          cpuTempBand: null,
          degradedReasons: ['lm-sensors unavailable', 'stale cache'],
        })}
        isLoading={false}
      />,
    );

    expect(screen.getByText('lm-sensors unavailable · stale cache')).toBeInTheDocument();
    expect(screen.getAllByText('N/A').length).toBeGreaterThanOrEqual(3);
    expect(
      document.querySelector('[data-ct-telemetry-bar] [data-ct-status="stale"]'),
    ).not.toBeNull();
  });

  it('treats network throughput baseline warmup as healthy LIVE state with neutral Warming up label', () => {
    const { rerender } = render(
      <TelemetryBar
        telemetry={makeTelemetry({
          sourceState: 'ok',
          networkRxBytesPerSec: null,
          networkTxBytesPerSec: null,
          degradedReasons: [],
        })}
        isLoading={false}
      />,
    );

    expect(screen.getByText('LIVE')).toBeInTheDocument();
    expect(screen.getByText('Warming up')).toBeInTheDocument();
    expect(document.querySelector('[data-ct-telemetry-bar] [data-ct-status="ok"]')).not.toBeNull();

    rerender(
      <TelemetryBar
        telemetry={makeTelemetry({
          sourceState: 'missing',
          networkRxBytesPerSec: null,
          networkTxBytesPerSec: null,
          degradedReasons: ['network throughput awaiting baseline'],
        })}
        isLoading={false}
      />,
    );

    expect(screen.getByText('LIVE')).toBeInTheDocument();
    expect(screen.getByText('Warming up')).toBeInTheDocument();
    expect(screen.queryByText('network throughput awaiting baseline')).toBeNull();
  });

  it('renders WeatherWidget across ok, stale, missing, and error states', () => {
    const { rerender } = render(<WeatherWidget weather={makeWeather()} isLoading={false} />);

    const widget = document.querySelector('[data-ct-weather-widget]');
    expect(widget).not.toBeNull();
    expect(screen.getByText('18.5°C')).toBeInTheDocument();
    expect(screen.getByText('Seattle')).toBeInTheDocument();
    expect(screen.getByText('Clear sky')).toBeInTheDocument();
    expect(screen.getByText('12 km/h')).toBeInTheDocument();
    expect(screen.getByText('55%')).toBeInTheDocument();

    rerender(
      <WeatherWidget
        weather={makeWeather({
          sourceState: 'stale',
          degradedReason: 'Cached 20m ago',
        })}
        isLoading={false}
      />,
    );
    expect(
      document.querySelector('[data-ct-weather-widget] [data-ct-status="stale"]'),
    ).not.toBeNull();
    expect(screen.getByText('Cached 20m ago')).toBeInTheDocument();

    rerender(
      <WeatherWidget
        weather={makeWeather({
          sourceState: 'missing',
          temperatureCelsius: null,
          conditionLabel: null,
          degradedReason: 'OpenMeteo not configured',
        })}
        isLoading={false}
      />,
    );
    expect(
      document.querySelector('[data-ct-weather-widget] [data-ct-status="missing"]'),
    ).not.toBeNull();
    expect(screen.getByText('OpenMeteo not configured')).toBeInTheDocument();

    rerender(
      <WeatherWidget
        weather={makeWeather({
          sourceState: 'error',
          temperatureCelsius: null,
          degradedReason: 'Weather upstream timeout',
        })}
        isLoading={false}
      />,
    );
    expect(
      document.querySelector('[data-ct-weather-widget] [data-ct-status="error"]'),
    ).not.toBeNull();
    expect(screen.getByText('Weather upstream timeout')).toBeInTheDocument();
  });

  it('supports °F/°C conversion and browser location controls including when server coords are missing', () => {
    let unit: 'F' | 'C' = 'F';
    const onToggleUnit = () => {
      unit = unit === 'F' ? 'C' : 'F';
    };
    const onRequestBrowserLocation = () => {
      /* noop */
    };

    const { rerender } = render(
      <WeatherWidget
        weather={makeWeather({ temperatureCelsius: 5.5, windSpeedKmh: 17 })}
        isLoading={false}
        unit={unit}
        onToggleUnit={onToggleUnit}
        locationMode="browser"
        hasBrowserCoords={false}
        onRequestBrowserLocation={onRequestBrowserLocation}
      />,
    );

    expect(screen.getByText('42°F')).toBeInTheDocument();
    expect(screen.getByText('11 mph')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Toggle temperature unit' })).toHaveTextContent('°F');
    expect(screen.getByRole('button', { name: 'Use browser location' })).toBeInTheDocument();

    rerender(
      <WeatherWidget
        weather={makeWeather({
          sourceState: 'missing',
          temperatureCelsius: null,
          conditionLabel: null,
          degradedReason: 'weather coordinates not configured',
        })}
        isLoading={false}
        unit="C"
        onToggleUnit={onToggleUnit}
        locationMode="browser"
        hasBrowserCoords={true}
        onRequestBrowserLocation={onRequestBrowserLocation}
      />,
    );

    expect(screen.getByRole('button', { name: 'Refresh browser location' })).toBeInTheDocument();
    expect(screen.getByText('Enable location for local weather')).toBeInTheDocument();

    rerender(
      <WeatherWidget
        weather={makeWeather({
          sourceState: 'missing',
          temperatureCelsius: null,
          conditionLabel: null,
          degradedReason: 'weather coordinates not configured',
        })}
        isLoading={false}
        unit="C"
        onToggleUnit={onToggleUnit}
        locationMode="browser"
        isLocating={true}
        onRequestBrowserLocation={onRequestBrowserLocation}
      />,
    );

    expect(screen.getByText('Locating…')).toBeInTheDocument();
  });
});

describe('hooks/useWeatherPreferences', () => {
  const originalGeolocation = navigator.geolocation;

  afterEach(() => {
    window.localStorage.clear();
    Object.defineProperty(navigator, 'geolocation', {
      value: originalGeolocation,
      configurable: true,
    });
    vi.restoreAllMocks();
  });

  function mockGeolocation(getCurrentPosition: Geolocation['getCurrentPosition']) {
    Object.defineProperty(navigator, 'geolocation', {
      value: { getCurrentPosition },
      configurable: true,
    });
  }

  it('defaults to browser location and auto-requests geolocation on mount, caching rounded coords', () => {
    const getCurrentPosition = vi.fn<Geolocation['getCurrentPosition']>((success) => {
      success({
        coords: { latitude: 37.7749, longitude: -122.4194 } as GeolocationCoordinates,
        timestamp: Date.now(),
        toJSON: () => ({}),
      });
    });
    mockGeolocation(getCurrentPosition);

    const { result } = renderHook(() => useWeatherPreferences());

    expect(getCurrentPosition).toHaveBeenCalledTimes(1);
    expect(result.current.locationMode).toBe('browser');
    expect(result.current.hasBrowserCoords).toBe(true);
    expect(result.current.coords).toMatchObject({ lat: 37.77, lon: -122.42 });
    expect(result.current.locationError).toBeNull();
    expect(window.localStorage.getItem('clocktower:weather-prefs:v2')).toContain('"lat":37.77');
  });

  it('migrates unit from legacy v1 prefs while defaulting locationMode to browser', () => {
    window.localStorage.setItem(
      'clocktower:weather-prefs:v1',
      JSON.stringify({ unit: 'C', locationMode: 'server', coords: null }),
    );
    const getCurrentPosition = vi.fn<Geolocation['getCurrentPosition']>();
    mockGeolocation(getCurrentPosition);

    const { result } = renderHook(() => useWeatherPreferences());

    expect(result.current.unit).toBe('C');
    expect(result.current.locationMode).toBe('browser');
    expect(getCurrentPosition).toHaveBeenCalledTimes(1);
  });

  it('falls back silently on auto permission denial and persists fallback so remount does not re-prompt', () => {
    const getCurrentPosition = vi.fn<Geolocation['getCurrentPosition']>((_, error) => {
      error?.({ code: 1, message: 'Permission denied' } as GeolocationPositionError);
    });
    mockGeolocation(getCurrentPosition);

    const first = renderHook(() => useWeatherPreferences());
    expect(getCurrentPosition).toHaveBeenCalledTimes(1);
    expect(first.result.current.locationMode).toBe('server');
    expect(first.result.current.hasBrowserCoords).toBe(false);
    expect(first.result.current.locationError).toBeNull();
    first.unmount();

    const second = renderHook(() => useWeatherPreferences());
    expect(getCurrentPosition).toHaveBeenCalledTimes(1);
    expect(second.result.current.locationMode).toBe('server');
  });

  it('surfaces locationError on explicit denial and updates coords on explicit success', () => {
    let deny = true;
    const getCurrentPosition = vi.fn<Geolocation['getCurrentPosition']>((success, error) => {
      if (deny) {
        error?.({ code: 1, message: 'Permission denied' } as GeolocationPositionError);
      } else {
        success({
          coords: { latitude: 47.6062, longitude: -122.3321 } as GeolocationCoordinates,
          timestamp: Date.now(),
          toJSON: () => ({}),
        });
      }
    });
    mockGeolocation(getCurrentPosition);

    const { result } = renderHook(() => useWeatherPreferences());
    expect(result.current.locationError).toBeNull();

    act(() => {
      result.current.requestBrowserLocation();
    });
    expect(result.current.locationError).toBe('Location permission denied.');
    expect(result.current.hasBrowserCoords).toBe(false);

    deny = false;
    act(() => {
      result.current.requestBrowserLocation();
    });
    expect(result.current.locationError).toBeNull();
    expect(result.current.hasBrowserCoords).toBe(true);
    expect(result.current.coords).toMatchObject({ lat: 47.61, lon: -122.33 });
  });
});
