import { useCallback, useRef, useState } from 'react';
import { getMe, getMediaHighlights, getServices, getTelemetry, getWeather } from '../api/client';
import type {
  MeResponse,
  MediaHighlightsResponse,
  ServicesResponse,
  TelemetryResponse,
  WeatherResponse,
} from '../api/types';
import { clearAuthLoopGuard, handleUnauthorized, type AuthResolution } from '../auth/authSession';
import { usePollingQuery, type UsePollingQueryResult } from './usePollingQuery';

export const SERVICES_POLL_INTERVAL_MS = 15_000;
export const TELEMETRY_POLL_INTERVAL_MS = 5_000;
export const WEATHER_POLL_INTERVAL_MS = 300_000;
export const MEDIA_HIGHLIGHTS_POLL_INTERVAL_MS = 60_000;

export type AuthStatus = 'loading' | 'authenticated' | 'unauthenticated';

export interface DashboardDataResult {
  authStatus: AuthStatus;
  authResolution: AuthResolution | null;
  me: UsePollingQueryResult<MeResponse>;
  services: UsePollingQueryResult<ServicesResponse>;
  telemetry: UsePollingQueryResult<TelemetryResponse>;
  weather: UsePollingQueryResult<WeatherResponse>;
  mediaHighlights: UsePollingQueryResult<MediaHighlightsResponse>;
  refreshAll: () => Promise<void>;
  retryAuth: () => Promise<void>;
}

export function useDashboardData(): DashboardDataResult {
  const [authStatus, setAuthStatus] = useState<AuthStatus>('loading');
  const [authResolution, setAuthResolution] = useState<AuthResolution | null>(null);
  const authStatusRef = useRef<AuthStatus>(authStatus);
  authStatusRef.current = authStatus;
  const unauthorizedHandledRef = useRef(false);

  const onUnauthorized = useCallback(() => {
    setAuthStatus('unauthenticated');
    if (unauthorizedHandledRef.current) {
      return;
    }
    unauthorizedHandledRef.current = true;
    void handleUnauthorized().then((resolution) => {
      if (unauthorizedHandledRef.current) {
        setAuthResolution(resolution);
      }
    });
  }, []);

  const fetchMe = useCallback(async (signal: AbortSignal): Promise<MeResponse> => {
    const response = await getMe({ signal });
    if (!signal.aborted) {
      unauthorizedHandledRef.current = false;
      clearAuthLoopGuard();
      setAuthStatus('authenticated');
      setAuthResolution(null);
    }
    return response;
  }, []);

  const me = usePollingQuery<MeResponse>({
    fetcher: fetchMe,
    intervalMs: null,
    enabled: true,
    onUnauthorized,
  });

  const authenticated = authStatus === 'authenticated';

  const fetchServices = useCallback((signal: AbortSignal) => getServices({ signal }), []);
  const fetchTelemetry = useCallback((signal: AbortSignal) => getTelemetry({ signal }), []);
  const fetchWeather = useCallback((signal: AbortSignal) => getWeather({ signal }), []);
  const fetchMediaHighlights = useCallback(
    (signal: AbortSignal) => getMediaHighlights({ signal }),
    [],
  );

  const services = usePollingQuery<ServicesResponse>({
    fetcher: fetchServices,
    intervalMs: SERVICES_POLL_INTERVAL_MS,
    enabled: authenticated,
    onUnauthorized,
  });

  const telemetry = usePollingQuery<TelemetryResponse>({
    fetcher: fetchTelemetry,
    intervalMs: TELEMETRY_POLL_INTERVAL_MS,
    enabled: authenticated,
    onUnauthorized,
  });

  const weather = usePollingQuery<WeatherResponse>({
    fetcher: fetchWeather,
    intervalMs: WEATHER_POLL_INTERVAL_MS,
    enabled: authenticated,
    onUnauthorized,
  });

  const mediaHighlights = usePollingQuery<MediaHighlightsResponse>({
    fetcher: fetchMediaHighlights,
    intervalMs: MEDIA_HIGHLIGHTS_POLL_INTERVAL_MS,
    enabled: authenticated,
    onUnauthorized,
  });

  const refreshAll = useCallback(async () => {
    if (authStatusRef.current !== 'authenticated') {
      await me.refetch();
      return;
    }
    await Promise.all([
      me.refetch(),
      services.refetch(),
      telemetry.refetch(),
      weather.refetch(),
      mediaHighlights.refetch(),
    ]);
  }, [me, services, telemetry, weather, mediaHighlights]);

  const retryAuth = useCallback(async () => {
    unauthorizedHandledRef.current = false;
    setAuthResolution(null);
    setAuthStatus('loading');
    await me.refetch();
  }, [me]);

  return {
    authStatus,
    authResolution,
    me,
    services,
    telemetry,
    weather,
    mediaHighlights,
    refreshAll,
    retryAuth,
  };
}
