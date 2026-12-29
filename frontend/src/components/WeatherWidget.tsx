import {
  Cloud,
  CloudFog,
  CloudLightning,
  CloudRain,
  CloudSnow,
  Droplets,
  Moon,
  Sun,
  Wind,
} from 'lucide-react';
import type { WeatherResponse } from '../api/types';
import { StatusBadge } from './StatusBadge';

export interface WeatherWidgetProps {
  weather: WeatherResponse | null;
  isLoading: boolean;
  isStale?: boolean;
  error?: Error | null;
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
}: WeatherWidgetProps) {
  if (isLoading && !weather) {
    return (
      <section
        data-ct-weather-widget=""
        aria-label="Weather"
        className="flex min-h-[48px] items-center justify-between gap-3 px-5 py-3"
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

  if (!weather) {
    return (
      <section
        data-ct-weather-widget=""
        aria-label="Weather"
        className="flex min-h-[48px] items-center justify-between gap-2 px-5 py-2.5 text-xs"
      >
        <span style={{ color: 'var(--ct-text-muted)' }}>Weather unavailable</span>
        <StatusBadge status={error ? 'error' : 'missing'} compact />
      </section>
    );
  }

  const effectiveState = weather.sourceState === 'ok' && isStale ? 'stale' : weather.sourceState;
  const hasMetrics = weather.temperatureCelsius != null;

  if (!hasMetrics && effectiveState !== 'ok') {
    return (
      <section
        data-ct-weather-widget=""
        aria-label="Weather"
        className="flex min-h-[48px] items-center justify-between gap-2 px-5 py-2.5 text-xs"
      >
        <span style={{ color: 'var(--ct-text-muted)' }} className="truncate">
          {weather.degradedReason ?? 'Weather unavailable'}
        </span>
        <StatusBadge status={effectiveState} compact />
      </section>
    );
  }

  return (
    <section
      data-ct-weather-widget=""
      aria-label="Weather"
      className="flex flex-col gap-1 px-5 py-3"
    >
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
                  ? `${weather.temperatureCelsius.toFixed(1)}°C`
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
                <span>{Math.round(weather.windSpeedKmh)} km/h</span>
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

      {weather.degradedReason && (
        <p style={{ color: 'var(--ct-status-warn)' }} className="truncate text-[11px]">
          {weather.degradedReason}
        </p>
      )}
    </section>
  );
}
