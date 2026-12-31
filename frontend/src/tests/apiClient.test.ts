import { describe, expect, it, vi } from 'vitest';
import {
  ApiError,
  apiGet,
  apiPatch,
  apiPost,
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
  patchPreferences,
  triggerAdminUpdatesRefresh,
} from '../api/client';
import {
  formatBytes,
  formatDateTime,
  formatPercent,
  formatTemperature,
  formatThroughput,
  formatUptime,
  getFirstName,
  getGreeting,
  tempBandToStatus,
} from '../utils/formatters';
import { safeUrl } from '../utils/url';

function jsonResponse(body: unknown, status = 200, statusText = 'OK'): Response {
  return new Response(JSON.stringify(body), {
    status,
    statusText,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('api/client', () => {
  it('fetches typed 200 responses with credentials and Accept header', async () => {
    const fetchMock = vi.fn<typeof fetch>().mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      switch (url) {
        case '/api/v1/me':
          return jsonResponse({
            username: 'alex',
            displayName: 'Alex',
            initials: 'AL',
            isAdmin: false,
            canViewTelemetry: false,
            groups: ['users'],
            signOutUrl: '/auth/logout',
          });
        case '/api/v1/services':
          return jsonResponse({ title: 'Clocktower', groups: [] });
        case '/api/v1/telemetry':
          return jsonResponse({
            sourceState: 'ok',
            cpuPercent: 12.5,
            memoryPercent: 40,
            memoryUsedBytes: 4_000_000_000,
            memoryTotalBytes: 10_000_000_000,
            rootDisk: { mount: '/', usedPercent: 30, usedBytes: 30, totalBytes: 100 },
            uptimeSeconds: 3600,
            cpuTempBand: 'cool',
            degradedReasons: [],
          });
        case '/api/v1/weather':
          return jsonResponse({
            sourceState: 'ok',
            locationName: 'Home',
            temperatureCelsius: 21,
            conditionLabel: 'Clear',
            isDay: true,
          });
        case '/api/v1/media/highlights':
          return jsonResponse({
            sourceState: 'ok',
            username: 'alex',
            hoursWatched: 12.5,
            totalPlays: 8,
            moviesCompleted: 3,
            episodesCompleted: 5,
          });
        default:
          return jsonResponse({ code: 'not_found', message: 'not found' }, 404);
      }
    });

    const controller = new AbortController();
    const me = await getMe({ fetchImpl: fetchMock, signal: controller.signal });
    const services = await getServices({ fetchImpl: fetchMock });
    const telemetry = await getTelemetry({ fetchImpl: fetchMock });
    const weather = await getWeather({ fetchImpl: fetchMock });
    const media = await getMediaHighlights({ fetchImpl: fetchMock });

    expect(me.username).toBe('alex');
    expect(services.title).toBe('Clocktower');
    expect(telemetry.cpuTempBand).toBe('cool');
    expect(weather.locationName).toBe('Home');
    expect(media.totalPlays).toBe(8);

    const browserWeatherFetch = vi.fn<typeof fetch>().mockResolvedValue(
      jsonResponse({
        sourceState: 'ok',
        locationName: 'Current Location',
        temperatureCelsius: 19,
      }),
    );
    const browserWeather = await getWeather({
      fetchImpl: browserWeatherFetch,
      lat: 42.33,
      lon: -83.05,
    });
    expect(browserWeather.locationName).toBe('Current Location');
    expect(browserWeatherFetch).toHaveBeenCalledWith(
      '/api/v1/weather?lat=42.33&lon=-83.05',
      expect.objectContaining({ method: 'GET' }),
    );

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/me',
      expect.objectContaining({
        method: 'GET',
        credentials: 'same-origin',
        headers: { Accept: 'application/json' },
        signal: controller.signal,
      }),
    );
  });

  it.each([
    [403, 'forbidden', 'Admin access required', 'missing admin group'],
    [500, 'internal_error', 'Unexpected backend failure', null],
    [503, 'catalog_unavailable', 'Catalog could not be loaded', 'syntax error'],
  ] as const)(
    'parses ErrorResponse on HTTP %i without invoking onUnauthorized',
    async (status, code, message, details) => {
      const onUnauthorized = vi.fn();
      const fetchMock = vi
        .fn<typeof fetch>()
        .mockResolvedValue(jsonResponse({ code, message, details }, status));

      await expect(
        apiGet('/api/v1/services', { fetchImpl: fetchMock, onUnauthorized }),
      ).rejects.toMatchObject({
        name: 'ApiError',
        status,
        code,
        message,
        details,
      });

      expect(onUnauthorized).not.toHaveBeenCalled();
    },
  );

  it('falls back to http_<status> when non-2xx body is not valid ErrorResponse JSON', async () => {
    const fetchMock = vi
      .fn<typeof fetch>()
      .mockResolvedValue(new Response('Bad Gateway', { status: 502, statusText: 'Bad Gateway' }));

    await expect(apiGet('/api/v1/telemetry', { fetchImpl: fetchMock })).rejects.toEqual(
      new ApiError(502, 'http_502', 'Bad Gateway'),
    );

    const emptyFetch = vi
      .fn<typeof fetch>()
      .mockResolvedValue(new Response('', { status: 504, statusText: '' }));

    await expect(apiGet('/api/v1/telemetry', { fetchImpl: emptyFetch })).rejects.toEqual(
      new ApiError(504, 'http_504', 'HTTP 504'),
    );
  });

  it('invokes onUnauthorized and throws ApiError on 401', async () => {
    const onUnauthorized = vi.fn();
    const fetchMock = vi
      .fn<typeof fetch>()
      .mockResolvedValue(jsonResponse({ code: 'unauthorized', message: 'Session expired' }, 401));

    await expect(getMe({ fetchImpl: fetchMock, onUnauthorized })).rejects.toMatchObject({
      name: 'ApiError',
      status: 401,
      code: 'unauthorized',
      message: 'Session expired',
    });

    expect(onUnauthorized).toHaveBeenCalledTimes(1);
  });

  it('fetches typed admin endpoints and posts updates refresh (202, 429, 401)', async () => {
    const fetchMock = vi.fn<typeof fetch>().mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      switch (url) {
        case '/api/v1/admin/security':
          return jsonResponse({
            sourceState: 'ok',
            threatLevel: 'low',
            activeBans: 0,
            totalBans24h: 2,
            flaggedProbes24h: 0,
            geoIpDrops24h: 118,
            jails: [],
            recentEvents: [],
            crowdsecStatus: 'connected',
            crowdsecDecisions: 0,
          });
        case '/api/v1/admin/backups':
          return jsonResponse({
            sourceState: 'ok',
            overallStatus: 'ok',
            verifyStatus: 'ok',
            repositories: [],
            errors: [],
          });
        case '/api/v1/admin/updates':
          return jsonResponse({
            sourceState: 'ok',
            pendingCount: 2,
            items: [],
          });
        case '/api/v1/admin/shortcuts':
          return jsonResponse({
            shortcuts: [{ id: 'metrics', label: 'Host Metrics', url: 'https://metrics.test' }],
          });
        case '/api/v1/admin/updates/refresh':
          expect(init?.method).toBe('POST');
          return jsonResponse(
            {
              status: 'accepted',
              requestedAt: '2026-12-29T05:00:00Z',
              message: 'Update check trigger written',
            },
            202,
          );
        default:
          return jsonResponse({ code: 'not_found', message: 'not found' }, 404);
      }
    });

    const security = await getAdminSecurity({ fetchImpl: fetchMock });
    const backups = await getAdminBackups({ fetchImpl: fetchMock });
    const updates = await getAdminUpdates({ fetchImpl: fetchMock });
    const shortcuts = await getAdminShortcuts({ fetchImpl: fetchMock });
    const refresh = await triggerAdminUpdatesRefresh({ fetchImpl: fetchMock });

    expect(security.geoIpDrops24h).toBe(118);
    expect(backups.verifyStatus).toBe('ok');
    expect(updates.pendingCount).toBe(2);
    expect(shortcuts.shortcuts).toHaveLength(1);
    expect(refresh.status).toBe('accepted');

    // 429 cooldown error
    const fetch429 = vi.fn<typeof fetch>().mockResolvedValue(
      jsonResponse(
        {
          code: 'cooldown_active',
          message: 'Update check refresh cooldown is active; please wait before retrying',
        },
        429,
      ),
    );
    await expect(triggerAdminUpdatesRefresh({ fetchImpl: fetch429 })).rejects.toMatchObject({
      name: 'ApiError',
      status: 429,
      code: 'cooldown_active',
    });

    // 401 on POST triggers onUnauthorized
    const onUnauthorized = vi.fn();
    const fetch401 = vi
      .fn<typeof fetch>()
      .mockResolvedValue(jsonResponse({ code: 'unauthorized', message: 'Expired' }, 401));
    await expect(
      apiPost('/api/v1/admin/updates/refresh', { fetchImpl: fetch401, onUnauthorized }),
    ).rejects.toMatchObject({ status: 401 });
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
  });

  it('fetches and patches user preferences via GET/PATCH /api/v1/preferences', async () => {
    const fetchMock = vi.fn<typeof fetch>().mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url === '/api/v1/preferences' && init?.method === 'GET') {
        return jsonResponse({
          favorites: [],
          collapsedGroups: {},
          privacyMode: false,
          landingPreference: 'auto',
          updatedAt: null,
        });
      }
      if (url === '/api/v1/preferences' && init?.method === 'PATCH') {
        const headers = init.headers as Record<string, string>;
        expect(headers['Content-Type']).toBe('application/json');
        expect(JSON.parse(String(init.body))).toEqual({ favorites: ['jellyfin'] });
        return jsonResponse({
          favorites: ['jellyfin'],
          collapsedGroups: {},
          privacyMode: false,
          landingPreference: 'auto',
          updatedAt: '2026-12-31T18:00:00Z',
        });
      }
      return jsonResponse({ code: 'not_found', message: 'not found' }, 404);
    });

    const initial = await getPreferences({ fetchImpl: fetchMock });
    expect(initial.favorites).toEqual([]);
    const updated = await patchPreferences({ favorites: ['jellyfin'] }, { fetchImpl: fetchMock });
    expect(updated.favorites).toEqual(['jellyfin']);
    const direct = await apiPatch<{ favorites: string[] }>(
      '/api/v1/preferences',
      { favorites: ['jellyfin'] },
      { fetchImpl: fetchMock },
    );
    expect(direct.favorites).toEqual(['jellyfin']);
  });
});

describe('utils/url safeUrl', () => {
  it.each([
    ['https://plex.home.arpa/web', 'https://plex.home.arpa/web'],
    ['http://127.0.0.1:8080/status', 'http://127.0.0.1:8080/status'],
    ['  https://example.com/profile  ', 'https://example.com/profile'],
    ['/auth/logout', '/auth/logout'],
    ['/', '/'],
  ])('allows safe URL %s', (input, expected) => {
    expect(safeUrl(input)).toBe(expected);
  });

  it.each([
    'javascript:alert(1)',
    'JAVASCRIPT:alert(1)',
    'data:text/html,<script>alert(1)</script>',
    'vbscript:msgbox(1)',
    '//evil.com/phish',
    '/\\evil.com',
    'https://example.com/\u0000evil',
    '   ',
    'relative/no-leading-slash',
    null,
    undefined,
  ])('rejects unsafe or invalid URL %s', (input) => {
    expect(safeUrl(input)).toBeNull();
  });
});

describe('utils/formatters', () => {
  it('formats bytes and throughput across null, zero, and unit thresholds', () => {
    expect(formatBytes(null)).toBe('N/A');
    expect(formatBytes(undefined)).toBe('N/A');
    expect(formatBytes(-1)).toBe('N/A');
    expect(formatBytes(Number.NaN)).toBe('N/A');
    expect(formatBytes(0)).toBe('0 B');
    expect(formatBytes(512)).toBe('512 B');
    expect(formatBytes(1536)).toBe('1.5 KiB');
    expect(formatBytes(1024 ** 3)).toBe('1.0 GiB');

    expect(formatThroughput(null)).toBe('N/A');
    expect(formatThroughput(-10)).toBe('N/A');
    expect(formatThroughput(0)).toBe('0 B/s');
    expect(formatThroughput(500)).toBe('500 B/s');
    expect(formatThroughput(2048)).toBe('2.0 KiB/s');
    expect(formatThroughput(5 * 1024 * 1024)).toBe('5.0 MiB/s');
  });

  it('formats percent, uptime, temperature, tempBandToStatus, and greetings', () => {
    expect(formatPercent(null)).toBe('N/A');
    expect(formatPercent(42.34)).toBe('42.3%');
    expect(formatPercent(42.34, 0)).toBe('42%');

    expect(formatUptime(null)).toBe('N/A');
    expect(formatUptime(-5)).toBe('N/A');
    expect(formatUptime(0)).toBe('0m');
    expect(formatUptime(300)).toBe('5m');
    expect(formatUptime(3660)).toBe('1h 1m');
    expect(formatUptime(90060)).toBe('1d 1h 1m');

    expect(formatTemperature(null)).toBe('N/A');
    expect(formatTemperature(54.26)).toBe('54.3°C');

    expect(tempBandToStatus('cool')).toBe('ok');
    expect(tempBandToStatus('warm')).toBe('warn');
    expect(tempBandToStatus('hot')).toBe('error');
    expect(tempBandToStatus(null)).toBe('unknown');

    expect(getFirstName('Siddharth Karunakaran', 'sk')).toBe('Siddharth');
    expect(getFirstName('  Alice  Admin  ', 'alice')).toBe('Alice');
    expect(getFirstName('Madonna', 'm')).toBe('Madonna');
    expect(getFirstName('   ', 'bob')).toBe('bob');
    expect(getFirstName(null, 'bob')).toBe('bob');

    expect(getGreeting(new Date(2026, 0, 1, 8, 0))).toBe('Good morning');
    expect(getGreeting(new Date(2026, 0, 1, 14, 0))).toBe('Good afternoon');
    expect(getGreeting(new Date(2026, 0, 1, 19, 0))).toBe('Good evening');
    expect(getGreeting(new Date(2026, 0, 1, 2, 0))).toBe('Good night');
    expect(getGreeting(new Date(2026, 0, 1, 23, 0))).toBe('Good night');

    expect(formatDateTime(null)).toBe('N/A');
    expect(formatDateTime('not-a-date')).toBe('N/A');
    expect(formatDateTime('2026-12-29T05:00:00Z')).not.toBe('N/A');
  });
});
