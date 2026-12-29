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

const STORAGE_KEY = 'clocktower:weather-prefs:v2';
const LEGACY_STORAGE_KEY = 'clocktower:weather-prefs:v1';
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
    locationMode: 'browser',
    coords: null,
  };
  try {
    if (typeof window === 'undefined' || !window.localStorage) {
      return fallback;
    }
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (raw) {
      const parsed: unknown = JSON.parse(raw);
      if (typeof parsed !== 'object' || parsed === null) {
        return fallback;
      }
      const obj = parsed as Record<string, unknown>;
      const unit: WeatherUnit = obj.unit === 'F' || obj.unit === 'C' ? obj.unit : fallback.unit;
      const locationMode: WeatherLocationMode =
        obj.locationMode === 'browser' || obj.locationMode === 'server'
          ? obj.locationMode
          : 'browser';
      const coords = isValidCoords(obj.coords) ? obj.coords : null;
      return {
        unit,
        locationMode,
        coords: locationMode === 'browser' ? coords : null,
      };
    }

    const legacyRaw = window.localStorage.getItem(LEGACY_STORAGE_KEY);
    if (!legacyRaw) {
      return fallback;
    }
    const legacyParsed: unknown = JSON.parse(legacyRaw);
    if (typeof legacyParsed !== 'object' || legacyParsed === null) {
      return fallback;
    }
    const obj = legacyParsed as Record<string, unknown>;
    const unit: WeatherUnit = obj.unit === 'F' || obj.unit === 'C' ? obj.unit : fallback.unit;
    const coords = isValidCoords(obj.coords) ? obj.coords : null;
    return {
      unit,
      locationMode: 'browser',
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
  hasBrowserCoords: boolean;
  isLocating: boolean;
  locationError: string | null;
  requestBrowserLocation: () => void;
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

  const fetchGeolocation = useCallback(
    (mode: 'explicit' | 'auto' | 'silent') => {
      if (typeof navigator === 'undefined' || !navigator.geolocation) {
        if (mode === 'explicit') {
          setLocationError('Browser geolocation is unavailable.');
        } else if (mode === 'auto') {
          setIsLocating(false);
        }
        return;
      }

      if (mode !== 'silent') {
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
          if (mode === 'silent') {
            return;
          }
          setIsLocating(false);
          if (err.code === 1) {
            if (mode === 'explicit') {
              setLocationError('Location permission denied.');
            }
            persist((prev) => ({
              ...prev,
              locationMode: 'server',
              coords: null,
            }));
            return;
          }
          if (mode === 'explicit') {
            setLocationError('Unable to determine browser location.');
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
    fetchGeolocation('explicit');
  }, [fetchGeolocation]);

  useEffect(() => {
    if (prefs.locationMode === 'browser' && !prefs.coords) {
      fetchGeolocation('auto');
    } else if (
      prefs.locationMode === 'browser' &&
      prefs.coords &&
      Date.now() - prefs.coords.updatedAt > COORDS_REFRESH_INTERVAL_MS
    ) {
      fetchGeolocation('silent');
    }
    // Run only once on mount to auto-locate or silently refresh stale cached browser coordinates.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const hasBrowserCoords = prefs.locationMode === 'browser' && prefs.coords !== null;

  return {
    unit: prefs.unit,
    toggleUnit,
    locationMode: prefs.locationMode,
    coords: hasBrowserCoords ? prefs.coords : null,
    hasBrowserCoords,
    isLocating,
    locationError,
    requestBrowserLocation,
  };
}
