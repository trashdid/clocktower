import { useCallback, useEffect, useRef, useState } from 'react';
import {
  ApiError,
  getAdminActions,
  getAdminBackups,
  getAdminSecurity,
  getAdminShortcuts,
  getAdminUpdates,
  getMe,
  getMediaHighlights,
  getPreferences,
  getServices,
  getTelemetry,
  getWeather,
  getWidgets,
  patchPreferences,
  triggerAdminAction as triggerAdminActionRequest,
  triggerAdminUpdatesRefresh,
} from '../api/client';
import type {
  AdminActionsResponse,
  AdminActionTriggerResponse,
  AdminShortcutsResponse,
  BackupStatusResponse,
  MeResponse,
  MediaHighlightsResponse,
  SecurityStatusResponse,
  ServicesResponse,
  TelemetryResponse,
  UpdateRefreshResponse,
  UpdatesStatusResponse,
  UserPreferencesResponse,
  UserPreferencesUpdateRequest,
  WeatherResponse,
  WidgetsResponse,
} from '../api/types';
import { clearAuthLoopGuard, handleUnauthorized, type AuthResolution } from '../auth/authSession';
import type { WorkspaceView } from '../utils/routes';
import { usePollingQuery, type UsePollingQueryResult } from './usePollingQuery';

export const SERVICES_POLL_INTERVAL_MS = 15_000;
export const TELEMETRY_POLL_INTERVAL_MS = 5_000;
export const WEATHER_POLL_INTERVAL_MS = 300_000;
export const MEDIA_HIGHLIGHTS_POLL_INTERVAL_MS = 60_000;
export const WIDGETS_POLL_INTERVAL_MS = 30_000;
export const ADMIN_SECURITY_POLL_INTERVAL_MS = 30_000;
export const ADMIN_BACKUPS_POLL_INTERVAL_MS = 60_000;
export const ADMIN_UPDATES_POLL_INTERVAL_MS = 120_000;
export const ADMIN_SHORTCUTS_POLL_INTERVAL_MS = 300_000;
export const ADMIN_ACTIONS_POLL_INTERVAL_MS = 300_000;
/** Post-trigger burst polling (ADR-007): every 2.5s for at most 30s, stopping once lastUpdated advances. */
export const BURST_POLL_INTERVAL_MS = 2_500;
export const BURST_POLL_MAX_MS = 30_000;

export type AuthStatus = 'loading' | 'authenticated' | 'unauthenticated';

export interface DashboardDataResult {
  authStatus: AuthStatus;
  authResolution: AuthResolution | null;
  me: UsePollingQueryResult<MeResponse>;
  preferences: UsePollingQueryResult<UserPreferencesResponse>;
  updatePreferences: (patch: UserPreferencesUpdateRequest) => Promise<UserPreferencesResponse>;
  services: UsePollingQueryResult<ServicesResponse>;
  telemetry: UsePollingQueryResult<TelemetryResponse>;
  weather: UsePollingQueryResult<WeatherResponse>;
  mediaHighlights: UsePollingQueryResult<MediaHighlightsResponse>;
  widgets: UsePollingQueryResult<WidgetsResponse>;
  adminSecurity: UsePollingQueryResult<SecurityStatusResponse>;
  adminBackups: UsePollingQueryResult<BackupStatusResponse>;
  adminUpdates: UsePollingQueryResult<UpdatesStatusResponse>;
  adminShortcuts: UsePollingQueryResult<AdminShortcutsResponse>;
  adminActions: UsePollingQueryResult<AdminActionsResponse>;
  triggerAdminAction: (id: string) => Promise<AdminActionTriggerResponse>;
  /** True while a post-trigger burst poll is waiting for host status output to advance. */
  isBurstPolling: boolean;
  /** Action id (or null for the updates refresh) being burst-polled. */
  burstActionId: string | null;
  triggerUpdatesRefresh: () => Promise<UpdateRefreshResponse>;
  refreshAll: () => Promise<void>;
  retryAuth: () => Promise<void>;
}

export interface UseDashboardDataOptions {
  weatherCoords?: { lat: number; lon: number } | null;
  activeView?: WorkspaceView;
}

export function useDashboardData(options?: UseDashboardDataOptions): DashboardDataResult {
  const isOpsView = options?.activeView === 'ops';
  const weatherLat = options?.weatherCoords?.lat;
  const weatherLon = options?.weatherCoords?.lon;
  const hasWeatherCoords =
    typeof weatherLat === 'number' &&
    Number.isFinite(weatherLat) &&
    typeof weatherLon === 'number' &&
    Number.isFinite(weatherLon);
  const weatherCoordKey = hasWeatherCoords
    ? `${weatherLat.toFixed(2)},${weatherLon.toFixed(2)}`
    : 'server';
  const weatherCoordsRef = useRef<{ lat: number; lon: number } | null>(
    hasWeatherCoords ? { lat: weatherLat, lon: weatherLon } : null,
  );
  weatherCoordsRef.current = hasWeatherCoords ? { lat: weatherLat, lon: weatherLon } : null;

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
  const canViewTelemetry =
    authenticated && (me.data?.canViewTelemetry === true || me.data?.isAdmin === true);
  const canViewTelemetryRef = useRef<boolean>(canViewTelemetry);
  canViewTelemetryRef.current = canViewTelemetry;
  const isAdminAuthenticated = authenticated && me.data?.isAdmin === true;
  const isAdminRef = useRef<boolean>(isAdminAuthenticated);
  isAdminRef.current = isAdminAuthenticated;

  const fetchPreferences = useCallback((signal: AbortSignal) => getPreferences({ signal }), []);
  const fetchServices = useCallback((signal: AbortSignal) => getServices({ signal }), []);
  const fetchTelemetry = useCallback((signal: AbortSignal) => getTelemetry({ signal }), []);
  const fetchWeather = useCallback((signal: AbortSignal) => {
    const coords = weatherCoordsRef.current;
    return getWeather(coords ? { signal, lat: coords.lat, lon: coords.lon } : { signal });
  }, []);
  const fetchMediaHighlights = useCallback(
    (signal: AbortSignal) => getMediaHighlights({ signal }),
    [],
  );
  const fetchWidgets = useCallback((signal: AbortSignal) => getWidgets({ signal }), []);

  const fetchAdminSecurity = useCallback((signal: AbortSignal) => getAdminSecurity({ signal }), []);
  const fetchAdminBackups = useCallback((signal: AbortSignal) => getAdminBackups({ signal }), []);
  const fetchAdminUpdates = useCallback((signal: AbortSignal) => getAdminUpdates({ signal }), []);
  const fetchAdminActions = useCallback((signal: AbortSignal) => getAdminActions({ signal }), []);
  const fetchAdminShortcuts = useCallback(
    (signal: AbortSignal) => getAdminShortcuts({ signal }),
    [],
  );

  const preferences = usePollingQuery<UserPreferencesResponse>({
    fetcher: fetchPreferences,
    intervalMs: null,
    enabled: authenticated,
    onUnauthorized,
  });

  const services = usePollingQuery<ServicesResponse>({
    fetcher: fetchServices,
    intervalMs: SERVICES_POLL_INTERVAL_MS,
    enabled: authenticated,
    onUnauthorized,
  });

  const telemetry = usePollingQuery<TelemetryResponse>({
    fetcher: fetchTelemetry,
    intervalMs: TELEMETRY_POLL_INTERVAL_MS,
    enabled: canViewTelemetry && isOpsView,
    onUnauthorized,
  });

  const weather = usePollingQuery<WeatherResponse>({
    fetcher: fetchWeather,
    intervalMs: WEATHER_POLL_INTERVAL_MS,
    enabled: authenticated,
    onUnauthorized,
  });

  const prevWeatherCoordKeyRef = useRef<string>(weatherCoordKey);
  useEffect(() => {
    if (prevWeatherCoordKeyRef.current !== weatherCoordKey) {
      prevWeatherCoordKeyRef.current = weatherCoordKey;
      if (authStatusRef.current === 'authenticated') {
        void weather.refetch();
      }
    }
  }, [weatherCoordKey, weather]);

  const mediaHighlights = usePollingQuery<MediaHighlightsResponse>({
    fetcher: fetchMediaHighlights,
    intervalMs: MEDIA_HIGHLIGHTS_POLL_INTERVAL_MS,
    enabled: authenticated,
    onUnauthorized,
  });

  const widgets = usePollingQuery<WidgetsResponse>({
    fetcher: fetchWidgets,
    intervalMs: WIDGETS_POLL_INTERVAL_MS,
    enabled: authenticated,
    onUnauthorized,
  });

  const adminSecurity = usePollingQuery<SecurityStatusResponse>({
    fetcher: fetchAdminSecurity,
    intervalMs: isOpsView ? ADMIN_SECURITY_POLL_INTERVAL_MS : null,
    enabled: isAdminAuthenticated,
    onUnauthorized,
  });

  const adminBackups = usePollingQuery<BackupStatusResponse>({
    fetcher: fetchAdminBackups,
    intervalMs: isOpsView ? ADMIN_BACKUPS_POLL_INTERVAL_MS : null,
    enabled: isAdminAuthenticated,
    onUnauthorized,
  });

  const adminUpdates = usePollingQuery<UpdatesStatusResponse>({
    fetcher: fetchAdminUpdates,
    intervalMs: isOpsView ? ADMIN_UPDATES_POLL_INTERVAL_MS : null,
    enabled: isAdminAuthenticated,
    onUnauthorized,
  });

  const adminShortcuts = usePollingQuery<AdminShortcutsResponse>({
    fetcher: fetchAdminShortcuts,
    intervalMs: isOpsView ? ADMIN_SHORTCUTS_POLL_INTERVAL_MS : null,
    enabled: isAdminAuthenticated,
    onUnauthorized,
  });

  const adminActions = usePollingQuery<AdminActionsResponse>({
    fetcher: fetchAdminActions,
    intervalMs: isOpsView ? ADMIN_ACTIONS_POLL_INTERVAL_MS : null,
    enabled: isAdminAuthenticated,
    onUnauthorized,
  });

  const [burst, setBurst] = useState<{
    kind: 'updates' | 'action';
    actionId: string | null;
  } | null>(null);
  const burstBaselineRef = useRef<{
    updates: string | null;
    backups: string | null;
    security: string | null;
  }>({ updates: null, backups: null, security: null });
  const adminUpdatesRef = useRef(adminUpdates);
  adminUpdatesRef.current = adminUpdates;
  const adminBackupsRef = useRef(adminBackups);
  adminBackupsRef.current = adminBackups;
  const adminSecurityRef = useRef(adminSecurity);
  adminSecurityRef.current = adminSecurity;

  const startBurst = useCallback((kind: 'updates' | 'action', actionId: string | null) => {
    burstBaselineRef.current = {
      updates: adminUpdatesRef.current.data?.lastUpdated ?? null,
      backups: adminBackupsRef.current.data?.lastUpdated ?? null,
      security: adminSecurityRef.current.data?.lastUpdated ?? null,
    };
    setBurst({ kind, actionId });
  }, []);

  useEffect(() => {
    if (!burst) {
      return;
    }
    const intervalId = window.setInterval(() => {
      if (document.hidden) {
        return;
      }
      void adminUpdatesRef.current.refetch();
      if (burst.kind === 'action') {
        void adminBackupsRef.current.refetch();
        void adminSecurityRef.current.refetch();
      }
    }, BURST_POLL_INTERVAL_MS);
    const timeoutId = window.setTimeout(() => setBurst(null), BURST_POLL_MAX_MS);
    return () => {
      window.clearInterval(intervalId);
      window.clearTimeout(timeoutId);
    };
  }, [burst]);

  const updatesStamp = adminUpdates.data?.lastUpdated ?? null;
  const backupsStamp = adminBackups.data?.lastUpdated ?? null;
  const securityStamp = adminSecurity.data?.lastUpdated ?? null;
  useEffect(() => {
    if (!burst) {
      return;
    }
    const base = burstBaselineRef.current;
    const changed =
      updatesStamp !== base.updates ||
      (burst.kind === 'action' &&
        (backupsStamp !== base.backups || securityStamp !== base.security));
    if (changed) {
      setBurst(null);
    }
  }, [burst, updatesStamp, backupsStamp, securityStamp]);

  const updatePreferences = useCallback(
    async (patch: UserPreferencesUpdateRequest): Promise<UserPreferencesResponse> => {
      if (authStatusRef.current !== 'authenticated') {
        throw new ApiError(401, 'unauthorized', 'Authentication required');
      }
      return patchPreferences(patch, { onUnauthorized });
    },
    [onUnauthorized],
  );

  const triggerUpdatesRefresh = useCallback(async (): Promise<UpdateRefreshResponse> => {
    if (authStatusRef.current !== 'authenticated' || !isAdminRef.current) {
      throw new ApiError(403, 'forbidden', 'Admin privileges required');
    }
    const response = await triggerAdminUpdatesRefresh({ onUnauthorized });
    startBurst('updates', null);
    void adminUpdates.refetch();
    return response;
  }, [onUnauthorized, adminUpdates, startBurst]);

  const triggerAdminAction = useCallback(
    async (id: string): Promise<AdminActionTriggerResponse> => {
      if (authStatusRef.current !== 'authenticated' || !isAdminRef.current) {
        throw new ApiError(403, 'forbidden', 'Admin privileges required');
      }
      const response = await triggerAdminActionRequest(id, { onUnauthorized });
      startBurst('action', id);
      void adminActions.refetch();
      return response;
    },
    [onUnauthorized, adminActions, startBurst],
  );

  const refreshAll = useCallback(async () => {
    if (authStatusRef.current !== 'authenticated') {
      await me.refetch();
      return;
    }
    const tasks: Array<Promise<void>> = [
      me.refetch(),
      preferences.refetch(),
      services.refetch(),
      weather.refetch(),
      mediaHighlights.refetch(),
      widgets.refetch(),
    ];
    if (canViewTelemetryRef.current) {
      tasks.push(telemetry.refetch());
    }
    if (isAdminRef.current) {
      tasks.push(
        adminSecurity.refetch(),
        adminBackups.refetch(),
        adminUpdates.refetch(),
        adminShortcuts.refetch(),
        adminActions.refetch(),
      );
    }
    await Promise.all(tasks);
  }, [
    me,
    preferences,
    services,
    telemetry,
    weather,
    mediaHighlights,
    widgets,
    adminSecurity,
    adminBackups,
    adminUpdates,
    adminShortcuts,
    adminActions,
  ]);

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
    preferences,
    updatePreferences,
    services,
    telemetry,
    weather,
    mediaHighlights,
    widgets,
    adminSecurity,
    adminBackups,
    adminUpdates,
    adminShortcuts,
    adminActions,
    triggerAdminAction,
    isBurstPolling: burst !== null,
    burstActionId: burst?.actionId ?? null,
    triggerUpdatesRefresh,
    refreshAll,
    retryAuth,
  };
}
