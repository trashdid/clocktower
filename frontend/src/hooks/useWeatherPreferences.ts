import { useCallback, useEffect, useState } from 'react';

export type WeatherUnit = 'F' | 'C';
export type WeatherLocationMode = 'server' | 'browser';

export interface WeatherCoords {
  lat: number;
  lon: number;
  updatedAt: number;
}

interface StoredWeatherPrefs {
  unit: WeatherUnit;
  locationMode: WeatherLocationMode;
  coords: WeatherCoords | null;
}

const STORAGE_KEY = 'clocktower:weather-prefs:v1';
const COORDS_REFRESH_INTERVAL_MS = 30 * 60 * 1000;

function defaultWeatherUnit(): WeatherUnit {
  if (typeof navigator !== 'undefined' && navigator.language?.startsWith('en-US')) {
    return 'F';
  }
  return 'C';
}

function roundCoord(value: number): number {
  const rounded = Math.round(value * 100) / 100;
  return rounded === 0 ? 0 : rounded;
}

function isValidCoords(value: unknown): value is WeatherCoords {
  if (typeof value !== 'object' || value === null) {
    return false;
  }
  const c = value as Record<string, unknown>;
  return (
    typeof c.lat === 'number' &&
    Number.isFinite(c.lat) &&
    c.lat >= -90 &&
    c.lat <= 90 &&
    typeof c.lon === 'number' &&
    Number.isFinite(c.lon) &&
    c.lon >= -180 &&
    c.lon <= 180 &&
    typeof c.updatedAt === 'number' &&
    Number.isFinite(c.updatedAt)
  );
}

function loadPrefs(): StoredWeatherPrefs {
  const fallback: StoredWeatherPrefs = {
    unit: defaultWeatherUnit(),
    locationMode: 'server',
    coords: null,
  };
  try {
    if (typeof window === 'undefined' || !window.localStorage) {
      return fallback;
    }
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) {
      return fallback;
    }
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== 'object' || parsed === null) {
      return fallback;
    }
    const obj = parsed as Record<string, unknown>;
    const unit: WeatherUnit = obj.unit === 'F' || obj.unit === 'C' ? obj.unit : fallback.unit;
    const locationMode: WeatherLocationMode =
      obj.locationMode === 'browser' || obj.locationMode === 'server' ? obj.locationMode : 'server';
    const coords = isValidCoords(obj.coords) ? obj.coords : null;
    return {
      unit,
      locationMode: locationMode === 'browser' && coords ? 'browser' : 'server',
      coords,
    };
  } catch {
    return fallback;
  }
}

function savePrefs(prefs: StoredWeatherPrefs): void {
  try {
    if (typeof window !== 'undefined' && window.localStorage) {
      window.localStorage.setItem(STORAGE_KEY, JSON.stringify(prefs));
    }
  } catch {
    // Ignore storage quota or privacy-mode failures.
  }
}

export interface UseWeatherPreferencesResult {
  unit: WeatherUnit;
  toggleUnit: () => void;
  locationMode: WeatherLocationMode;
  coords: WeatherCoords | null;
  isLocating: boolean;
  locationError: string | null;
  requestBrowserLocation: () => void;
  useServerLocation: () => void;
}

export function useWeatherPreferences(): UseWeatherPreferencesResult {
  const [prefs, setPrefs] = useState<StoredWeatherPrefs>(() => loadPrefs());
  const [isLocating, setIsLocating] = useState(false);
  const [locationError, setLocationError] = useState<string | null>(null);

  const persist = useCallback((updater: (prev: StoredWeatherPrefs) => StoredWeatherPrefs) => {
    setPrefs((prev) => {
      const next = updater(prev);
      savePrefs(next);
      return next;
    });
  }, []);

  const toggleUnit = useCallback(() => {
    persist((prev) => ({
      ...prev,
      unit: prev.unit === 'F' ? 'C' : 'F',
    }));
  }, [persist]);

  const useServerLocation = useCallback(() => {
    setLocationError(null);
    setIsLocating(false);
    persist((prev) => ({
      ...prev,
      locationMode: 'server',
      coords: null,
    }));
  }, [persist]);

  const fetchGeolocation = useCallback(
    (silent: boolean) => {
      if (typeof navigator === 'undefined' || !navigator.geolocation) {
        if (!silent) {
          setLocationError('Browser geolocation is unavailable.');
        }
        return;
      }

      if (!silent) {
        setIsLocating(true);
        setLocationError(null);
      }

      navigator.geolocation.getCurrentPosition(
        (pos) => {
          const nextCoords: WeatherCoords = {
            lat: roundCoord(pos.coords.latitude),
            lon: roundCoord(pos.coords.longitude),
            updatedAt: Date.now(),
          };
          setIsLocating(false);
          setLocationError(null);
          persist((prev) => ({
            ...prev,
            locationMode: 'browser',
            coords: nextCoords,
          }));
        },
        (err) => {
          if (!silent) {
            setIsLocating(false);
            setLocationError(
              err.code === 1
                ? 'Location permission denied; using server location.'
                : 'Unable to determine browser location.',
            );
            persist((prev) => ({
              ...prev,
              locationMode: 'server',
              coords: null,
            }));
          }
        },
        {
          enableHighAccuracy: false,
          timeout: 10_000,
          maximumAge: 10 * 60 * 1000,
        },
      );
    },
    [persist],
  );

  const requestBrowserLocation = useCallback(() => {
    fetchGeolocation(false);
  }, [fetchGeolocation]);

  useEffect(() => {
    if (
      prefs.locationMode === 'browser' &&
      prefs.coords &&
      Date.now() - prefs.coords.updatedAt > COORDS_REFRESH_INTERVAL_MS
    ) {
      fetchGeolocation(true);
    }
    // Run only once on mount to silently refresh stale cached browser coordinates.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return {
    unit: prefs.unit,
    toggleUnit,
    locationMode: prefs.locationMode,
    coords: prefs.locationMode === 'browser' ? prefs.coords : null,
    isLocating,
    locationError,
    requestBrowserLocation,
    useServerLocation,
  };
}
