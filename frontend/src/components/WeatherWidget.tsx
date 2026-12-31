import {
  Cloud,
  CloudFog,
  CloudLightning,
  CloudRain,
  CloudSnow,
  Droplets,
  LocateFixed,
  Moon,
  Sun,
  Wind,
} from 'lucide-react';
import type { WeatherResponse } from '../api/types';
import type { WeatherLocationMode, WeatherUnit } from '../hooks/useWeatherPreferences';
import { StatusBadge } from './StatusBadge';

export interface WeatherWidgetProps {
  weather: WeatherResponse | null;
  isLoading: boolean;
  isStale?: boolean;
  error?: Error | null;
  unit?: WeatherUnit;
  onToggleUnit?: () => void;
  locationMode?: WeatherLocationMode;
  hasBrowserCoords?: boolean;
  isLocating?: boolean;
  locationError?: string | null;
  onRequestBrowserLocation?: () => void;
}

function formatTempValue(celsius: number, unit: WeatherUnit): string {
  if (unit === 'F') {
    return `${Math.round((celsius * 9) / 5 + 32)}°F`;
  }
  return `${celsius.toFixed(1)}°C`;
}

function formatWindValue(kmh: number, unit: WeatherUnit): string {
  if (unit === 'F') {
    return `${Math.round(kmh * 0.621371)} mph`;
  }
  return `${Math.round(kmh)} km/h`;
}

function WeatherControls({
  unit,
  onToggleUnit,
  locationMode,
  hasBrowserCoords,
  isLocating,
  onRequestBrowserLocation,
}: {
  unit: WeatherUnit;
  onToggleUnit?: () => void;
  locationMode: WeatherLocationMode;
  hasBrowserCoords: boolean;
  isLocating: boolean;
  onRequestBrowserLocation?: () => void;
}) {
  if (!onToggleUnit && !onRequestBrowserLocation) {
    return null;
  }

  const isActiveBrowserLocation = locationMode === 'browser' && hasBrowserCoords;

  return (
    <div className="flex shrink-0 items-center gap-1">
      {onRequestBrowserLocation && (
        <button
          type="button"
          onClick={onRequestBrowserLocation}
          disabled={isLocating}
          aria-label={isActiveBrowserLocation ? 'Refresh browser location' : 'Use browser location'}
          title={
            isActiveBrowserLocation ? 'Using your location (click to refresh)' : 'Use your location'
          }
          className="ct-btn-icon h-11 w-11 cursor-pointer lg:h-9 lg:w-9"
        >
          <LocateFixed
            className={`h-3.5 w-3.5 ${isLocating ? 'animate-pulse' : ''}`.trim()}
            style={isActiveBrowserLocation ? { color: 'var(--ct-accent-primary)' } : undefined}
            aria-hidden="true"
          />
        </button>
      )}
      {onToggleUnit && (
        <button
          type="button"
          onClick={onToggleUnit}
          aria-label="Toggle temperature unit"
          title={`Switch to °${unit === 'F' ? 'C' : 'F'}`}
          data-ct-mono=""
          style={{
            color: 'var(--ct-text-secondary)',
            borderColor: 'var(--ct-border-subtle)',
            borderRadius: 'var(--ct-radius-sm)',
          }}
          className="inline-flex min-h-11 min-w-11 cursor-pointer items-center justify-center border px-2 text-[11px] leading-none font-medium hover:opacity-90 lg:min-h-9 lg:min-w-9"
        >
          °{unit}
        </button>
      )}
    </div>
  );
}

function WeatherConditionIcon({
  code,
  isDay,
}: {
  code: number | null | undefined;
  isDay: boolean | null | undefined;
}) {
  const iconClass = 'h-4 w-4 shrink-0';
  const iconStyle = { color: 'var(--ct-accent-tertiary)' };

  if (code == null || code === 0) {
    return isDay === false ? (
      <Moon className={iconClass} style={iconStyle} aria-hidden="true" />
    ) : (
      <Sun className={iconClass} style={iconStyle} aria-hidden="true" />
    );
  }
  if (code === 45 || code === 48) {
    return <CloudFog className={iconClass} style={iconStyle} aria-hidden="true" />;
  }
  if ((code >= 51 && code <= 67) || (code >= 80 && code <= 82)) {
    return <CloudRain className={iconClass} style={iconStyle} aria-hidden="true" />;
  }
  if ((code >= 71 && code <= 77) || code === 85 || code === 86) {
    return <CloudSnow className={iconClass} style={iconStyle} aria-hidden="true" />;
  }
  if (code >= 95) {
    return <CloudLightning className={iconClass} style={iconStyle} aria-hidden="true" />;
  }
  return <Cloud className={iconClass} style={iconStyle} aria-hidden="true" />;
}

export function WeatherWidget({
  weather,
  isLoading,
  isStale = false,
  error = null,
  unit = 'C',
  onToggleUnit,
  locationMode = 'browser',
  hasBrowserCoords = false,
  isLocating = false,
  locationError = null,
  onRequestBrowserLocation,
}: WeatherWidgetProps) {
  if (isLoading && !weather) {
    return (
      <section
        data-ct-weather-widget=""
        aria-label="Weather"
        className="flex min-h-[48px] items-center justify-between gap-3"
      >
        <div className="flex items-center gap-2.5">
          <div className="ct-skeleton h-4 w-4" />
          <div className="ct-skeleton h-4 w-16" />
          <div className="ct-skeleton h-3 w-20" />
        </div>
        <div className="ct-skeleton h-3 w-14" />
      </section>
    );
  }

  const controls = (
    <WeatherControls
      unit={unit}
      onToggleUnit={onToggleUnit}
      locationMode={locationMode}
      hasBrowserCoords={hasBrowserCoords}
      isLocating={isLocating}
      onRequestBrowserLocation={onRequestBrowserLocation}
    />
  );

  if (!weather) {
    return (
      <section
        data-ct-weather-widget=""
        aria-label="Weather"
        className="flex min-h-[48px] flex-col justify-center gap-1 text-xs"
      >
        <div className="flex items-center justify-between gap-2">
          <span style={{ color: 'var(--ct-text-muted)' }}>Weather unavailable</span>
          <div className="flex shrink-0 items-center gap-1.5">
            {controls}
            <StatusBadge status={error ? 'error' : 'missing'} compact />
          </div>
        </div>
        {locationError && (
          <p style={{ color: 'var(--ct-status-warn)' }} className="truncate text-[11px]">
            {locationError}
          </p>
        )}
      </section>
    );
  }

  const effectiveState = weather.sourceState === 'ok' && isStale ? 'stale' : weather.sourceState;
  const hasMetrics = weather.temperatureCelsius != null;

  if (!hasMetrics && effectiveState !== 'ok') {
    const missingMessage = isLocating
      ? 'Locating…'
      : effectiveState === 'missing' &&
          weather.degradedReason === 'weather coordinates not configured' &&
          onRequestBrowserLocation
        ? 'Enable location for local weather'
        : (weather.degradedReason ?? 'Weather unavailable');

    return (
      <section
        data-ct-weather-widget=""
        aria-label="Weather"
        className="flex min-h-[48px] flex-col justify-center gap-1 text-xs"
      >
        <div className="flex items-center justify-between gap-2">
          <span style={{ color: 'var(--ct-text-muted)' }} className="truncate">
            {missingMessage}
          </span>
          <div className="flex shrink-0 items-center gap-1.5">
            {controls}
            <StatusBadge status={effectiveState} compact />
          </div>
        </div>
        {locationError && (
          <p style={{ color: 'var(--ct-status-warn)' }} className="truncate text-[11px]">
            {locationError}
          </p>
        )}
      </section>
    );
  }

  return (
    <section data-ct-weather-widget="" aria-label="Weather" className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-2.5">
          <WeatherConditionIcon code={weather.conditionCode} isDay={weather.isDay} />
          <div className="min-w-0">
            <div className="flex items-baseline gap-2">
              <span
                data-ct-mono=""
                style={{ color: 'var(--ct-text-primary)' }}
                className="text-[18px] leading-none font-medium"
              >
                {hasMetrics && weather.temperatureCelsius != null
                  ? formatTempValue(weather.temperatureCelsius, unit)
                  : 'N/A'}
              </span>
              <span
                style={{ color: 'var(--ct-text-secondary)' }}
                className="truncate text-xs font-medium"
              >
                {weather.conditionLabel ?? 'Conditions unknown'}
              </span>
            </div>
            <div className="mt-0.5 flex items-center gap-1.5">
              <span style={{ color: 'var(--ct-text-muted)' }} className="truncate text-[11.5px]">
                {weather.locationName}
              </span>
              {effectiveState === 'stale' && (
                <span
                  data-ct-status="stale"
                  title={weather.degradedReason ?? 'Cached weather data'}
                  aria-label="Stale weather data"
                  style={{ backgroundColor: 'var(--ct-status-warn)' }}
                  className="inline-block h-1.5 w-1.5 shrink-0 rounded-full"
                />
              )}
              {effectiveState !== 'ok' && effectiveState !== 'stale' && (
                <StatusBadge status={effectiveState} compact />
              )}
            </div>
          </div>
        </div>

        <div className="flex shrink-0 flex-col items-end gap-1">
          {controls}
          {hasMetrics && (
            <div
              data-ct-mono=""
              style={{ color: 'var(--ct-text-muted)' }}
              className="flex shrink-0 flex-col items-end gap-0.5 text-[11px]"
            >
              {weather.windSpeedKmh != null && (
                <span className="inline-flex items-center gap-1">
                  <Wind
                    className="h-3 w-3"
                    style={{ color: 'var(--ct-accent-tertiary)' }}
                    aria-hidden="true"
                  />
                  <span>{formatWindValue(weather.windSpeedKmh, unit)}</span>
                </span>
              )}
              {weather.humidityPercent != null && (
                <span className="inline-flex items-center gap-1">
                  <Droplets
                    className="h-3 w-3"
                    style={{ color: 'var(--ct-accent-tertiary)' }}
                    aria-hidden="true"
                  />
                  <span>{Math.round(weather.humidityPercent)}%</span>
                </span>
              )}
            </div>
          )}
        </div>
      </div>

      {locationError && (
        <p style={{ color: 'var(--ct-status-warn)' }} className="truncate text-[11px]">
          {locationError}
        </p>
      )}
      {weather.degradedReason && (
        <p style={{ color: 'var(--ct-status-warn)' }} className="truncate text-[11px]">
          {weather.degradedReason}
        </p>
      )}
    </section>
  );
}
