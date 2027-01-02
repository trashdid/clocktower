import type {
  AdminActionsResponse,
  AdminActionTriggerResponse,
  AdminShortcutsResponse,
  BackupStatusResponse,
  ErrorResponse,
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
  WidgetData,
  WidgetsResponse,
} from './types';

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details?: string | null;

  constructor(status: number, code: string, message: string, details?: string | null) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

export interface ApiRequestOptions {
  signal?: AbortSignal;
  onUnauthorized?: () => void;
  fetchImpl?: typeof fetch;
  body?: unknown;
}

export interface WeatherRequestOptions extends ApiRequestOptions {
  lat?: number;
  lon?: number;
}

function isErrorResponse(value: unknown): value is ErrorResponse {
  if (typeof value !== 'object' || value === null) {
    return false;
  }
  const candidate = value as Record<string, unknown>;
  return typeof candidate.code === 'string' && typeof candidate.message === 'string';
}

async function parseErrorBody(
  res: Response,
  fallbackCode: string,
  fallbackMessage: string,
): Promise<ErrorResponse> {
  try {
    const text = await res.text();
    if (!text) {
      return { code: fallbackCode, message: fallbackMessage };
    }
    const parsed: unknown = JSON.parse(text);
    if (isErrorResponse(parsed)) {
      return parsed;
    }
  } catch {
    // Fall back to HTTP status metadata when response body is not JSON.
  }
  return { code: fallbackCode, message: fallbackMessage };
}

async function apiRequest<T>(
  method: 'GET' | 'POST' | 'PATCH',
  path: string,
  options?: ApiRequestOptions,
): Promise<T> {
  const doFetch = options?.fetchImpl ?? fetch;
  const hasBody = options?.body !== undefined;
  const headers: Record<string, string> = {
    Accept: 'application/json',
  };
  if (hasBody) {
    headers['Content-Type'] = 'application/json';
  }
  const res = await doFetch(path, {
    method,
    credentials: 'same-origin',
    headers,
    body: hasBody ? JSON.stringify(options.body) : undefined,
    signal: options?.signal,
  });

  if (res.status === 401) {
    const errBody = await parseErrorBody(res, 'unauthorized', 'Authentication required');
    options?.onUnauthorized?.();
    throw new ApiError(res.status, errBody.code, errBody.message, errBody.details);
  }

  if (!res.ok) {
    const fallbackMessage = res.statusText || `HTTP ${res.status}`;
    const errBody = await parseErrorBody(res, `http_${res.status}`, fallbackMessage);
    throw new ApiError(res.status, errBody.code, errBody.message, errBody.details);
  }

  return (await res.json()) as T;
}

export async function apiGet<T>(path: string, options?: ApiRequestOptions): Promise<T> {
  return apiRequest<T>('GET', path, options);
}

export async function apiPost<T>(path: string, options?: ApiRequestOptions): Promise<T> {
  return apiRequest<T>('POST', path, options);
}

export async function apiPatch<T>(
  path: string,
  body: unknown,
  options?: Omit<ApiRequestOptions, 'body'>,
): Promise<T> {
  return apiRequest<T>('PATCH', path, { ...options, body });
}

export function getMe(options?: ApiRequestOptions): Promise<MeResponse> {
  return apiGet<MeResponse>('/api/v1/me', options);
}

export function getPreferences(options?: ApiRequestOptions): Promise<UserPreferencesResponse> {
  return apiGet<UserPreferencesResponse>('/api/v1/preferences', options);
}

export function patchPreferences(
  body: UserPreferencesUpdateRequest,
  options?: Omit<ApiRequestOptions, 'body'>,
): Promise<UserPreferencesResponse> {
  return apiPatch<UserPreferencesResponse>('/api/v1/preferences', body, options);
}

export function getServices(options?: ApiRequestOptions): Promise<ServicesResponse> {
  return apiGet<ServicesResponse>('/api/v1/services', options);
}

export function getTelemetry(options?: ApiRequestOptions): Promise<TelemetryResponse> {
  return apiGet<TelemetryResponse>('/api/v1/telemetry', options);
}

export function getWeather(options?: WeatherRequestOptions): Promise<WeatherResponse> {
  const hasLat = typeof options?.lat === 'number' && Number.isFinite(options.lat);
  const hasLon = typeof options?.lon === 'number' && Number.isFinite(options.lon);
  if (hasLat && hasLon) {
    const params = new URLSearchParams({
      lat: String(options.lat),
      lon: String(options.lon),
    });
    return apiGet<WeatherResponse>(`/api/v1/weather?${params.toString()}`, options);
  }
  return apiGet<WeatherResponse>('/api/v1/weather', options);
}

export function getMediaHighlights(options?: ApiRequestOptions): Promise<MediaHighlightsResponse> {
  return apiGet<MediaHighlightsResponse>('/api/v1/media/highlights', options);
}

export function getAdminSecurity(options?: ApiRequestOptions): Promise<SecurityStatusResponse> {
  return apiGet<SecurityStatusResponse>('/api/v1/admin/security', options);
}

export function getAdminBackups(options?: ApiRequestOptions): Promise<BackupStatusResponse> {
  return apiGet<BackupStatusResponse>('/api/v1/admin/backups', options);
}

export function getAdminUpdates(options?: ApiRequestOptions): Promise<UpdatesStatusResponse> {
  return apiGet<UpdatesStatusResponse>('/api/v1/admin/updates', options);
}

export function triggerAdminUpdatesRefresh(
  options?: ApiRequestOptions,
): Promise<UpdateRefreshResponse> {
  return apiPost<UpdateRefreshResponse>('/api/v1/admin/updates/refresh', options);
}

export function getAdminShortcuts(options?: ApiRequestOptions): Promise<AdminShortcutsResponse> {
  return apiGet<AdminShortcutsResponse>('/api/v1/admin/shortcuts', options);
}

export function getWidgets(options?: ApiRequestOptions): Promise<WidgetsResponse> {
  return apiGet<WidgetsResponse>('/api/v1/widgets', options);
}

export function getWidgetById(id: string, options?: ApiRequestOptions): Promise<WidgetData> {
  return apiGet<WidgetData>(`/api/v1/widgets/${encodeURIComponent(id)}`, options);
}

export function getAdminActions(options?: ApiRequestOptions): Promise<AdminActionsResponse> {
  return apiGet<AdminActionsResponse>('/api/v1/admin/actions', options);
}

export function triggerAdminAction(
  id: string,
  options?: ApiRequestOptions,
): Promise<AdminActionTriggerResponse> {
  return apiPost<AdminActionTriggerResponse>(
    `/api/v1/admin/actions/${encodeURIComponent(id)}`,
    options,
  );
}
