import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api/client';
import {
  SERVICES_POLL_INTERVAL_MS,
  TELEMETRY_POLL_INTERVAL_MS,
  useDashboardData,
} from '../hooks/useDashboardData';
import { usePollingQuery } from '../hooks/usePollingQuery';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('hooks/usePollingQuery', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    Object.defineProperty(document, 'hidden', { configurable: true, value: false });
  });

  it('fetches on mount and polls on interval without overlapping slow in-flight requests', async () => {
    let resolveSlow: ((value: number) => void) | null = null;
    const fetcher = vi
      .fn<(signal: AbortSignal) => Promise<number>>()
      .mockResolvedValueOnce(1)
      .mockImplementationOnce(
        () =>
          new Promise<number>((resolve) => {
            resolveSlow = resolve;
          }),
      )
      .mockResolvedValue(3);

    const { result } = renderHook(() =>
      usePollingQuery({
        fetcher,
        intervalMs: 5_000,
        enabled: true,
      }),
    );

    await act(async () => {
      await Promise.resolve();
    });

    expect(fetcher).toHaveBeenCalledTimes(1);
    expect(result.current.data).toBe(1);
    expect(result.current.isLoading).toBe(false);
    expect(result.current.lastUpdatedAt).not.toBeNull();

    // First interval starts slow request #2
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5_000);
    });
    expect(fetcher).toHaveBeenCalledTimes(2);

    // Next interval fires while #2 is still pending -> skipped due to inFlightRef
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5_000);
    });
    expect(fetcher).toHaveBeenCalledTimes(2);

    // Resolve slow request #2
    await act(async () => {
      resolveSlow?.(2);
      await Promise.resolve();
    });
    expect(result.current.data).toBe(2);

    // Subsequent interval now runs #3
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5_000);
    });
    expect(fetcher).toHaveBeenCalledTimes(3);
    expect(result.current.data).toBe(3);
  });

  it('aborts in-flight request on unmount and on enabled -> false, ignoring AbortError', async () => {
    const signals: AbortSignal[] = [];
    const fetcher = vi.fn<(signal: AbortSignal) => Promise<string>>().mockImplementation(
      (signal) =>
        new Promise<string>((_resolve, reject) => {
          signals.push(signal);
          signal.addEventListener('abort', () => {
            reject(new DOMException('The operation was aborted.', 'AbortError'));
          });
        }),
    );

    const { result, rerender, unmount } = renderHook(
      ({ enabled }: { enabled: boolean }) =>
        usePollingQuery({
          fetcher,
          intervalMs: 5_000,
          enabled,
        }),
      { initialProps: { enabled: true } },
    );

    expect(signals).toHaveLength(1);
    expect(signals[0]?.aborted).toBe(false);

    rerender({ enabled: false });
    await act(async () => {
      await Promise.resolve();
    });

    expect(signals[0]?.aborted).toBe(true);
    expect(result.current.error).toBeNull();
    expect(result.current.isLoading).toBe(false);

    // Re-enable and unmount while request is pending
    rerender({ enabled: true });
    expect(signals).toHaveLength(2);
    expect(signals[1]?.aborted).toBe(false);

    unmount();
    expect(signals[1]?.aborted).toBe(true);
  });

  it('preserves stale data on background poll failure and clears stale state on recovery', async () => {
    const fetcher = vi
      .fn<(signal: AbortSignal) => Promise<string>>()
      .mockResolvedValueOnce('initial-ok')
      .mockRejectedValueOnce(new Error('backend blip'))
      .mockResolvedValueOnce('recovered-ok');

    const { result } = renderHook(() =>
      usePollingQuery({
        fetcher,
        intervalMs: 5_000,
        enabled: true,
      }),
    );

    await act(async () => {
      await Promise.resolve();
    });
    expect(result.current.data).toBe('initial-ok');
    expect(result.current.isStale).toBe(false);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(5_000);
    });
    expect(result.current.data).toBe('initial-ok');
    expect(result.current.error).toBeNull();
    expect(result.current.refreshError?.message).toBe('backend blip');
    expect(result.current.isStale).toBe(true);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(5_000);
    });
    expect(result.current.data).toBe('recovered-ok');
    expect(result.current.refreshError).toBeNull();
    expect(result.current.isStale).toBe(false);
  });

  it('invokes onUnauthorized on 401 ApiError', async () => {
    const onUnauthorized = vi.fn();
    const fetcher = vi
      .fn<(signal: AbortSignal) => Promise<string>>()
      .mockRejectedValue(new ApiError(401, 'unauthorized', 'Session expired'));

    const { result } = renderHook(() =>
      usePollingQuery({
        fetcher,
        intervalMs: null,
        enabled: true,
        onUnauthorized,
      }),
    );

    await act(async () => {
      await Promise.resolve();
    });

    expect(onUnauthorized).toHaveBeenCalledTimes(1);
    expect(result.current.error).toBeInstanceOf(ApiError);
  });

  it('pauses polling when document.hidden is true and catches up on visibilitychange', async () => {
    Object.defineProperty(document, 'hidden', { configurable: true, value: false });
    const fetcher = vi.fn<(signal: AbortSignal) => Promise<number>>().mockResolvedValue(42);

    renderHook(() =>
      usePollingQuery({
        fetcher,
        intervalMs: 5_000,
        enabled: true,
      }),
    );

    await act(async () => {
      await Promise.resolve();
    });
    expect(fetcher).toHaveBeenCalledTimes(1);

    // Hide the document -> interval ticks must not call fetcher
    Object.defineProperty(document, 'hidden', { configurable: true, value: true });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(15_000);
    });
    expect(fetcher).toHaveBeenCalledTimes(1);

    // Show the document again -> visibilitychange triggers immediate catch-up fetch
    Object.defineProperty(document, 'hidden', { configurable: true, value: false });
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'));
      await Promise.resolve();
    });
    expect(fetcher).toHaveBeenCalledTimes(2);
  });

  it('reports isLoading=true immediately on enabled false -> true transition (no 1-frame gap)', async () => {
    let resolveFetch: ((val: string) => void) | null = null;
    const fetcher = vi.fn<(signal: AbortSignal) => Promise<string>>().mockImplementation(
      () =>
        new Promise<string>((resolve) => {
          resolveFetch = resolve;
        }),
    );

    const { result, rerender } = renderHook(
      ({ enabled }: { enabled: boolean }) =>
        usePollingQuery({
          fetcher,
          intervalMs: null,
          enabled,
        }),
      { initialProps: { enabled: false } },
    );

    expect(result.current.isLoading).toBe(false);

    rerender({ enabled: true });
    expect(result.current.isLoading).toBe(true);
    expect(result.current.data).toBeNull();

    await act(async () => {
      resolveFetch?.('ready');
      await Promise.resolve();
    });

    expect(result.current.isLoading).toBe(false);
    expect(result.current.data).toBe('ready');
  });
});

describe('hooks/useDashboardData', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    window.sessionStorage.clear();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    Object.defineProperty(document, 'hidden', { configurable: true, value: false });
  });

  it('gates dependent and admin polls on 200 /api/v1/me (isAdmin=true), clears auth loop guard, and halts polling on 401', async () => {
    window.sessionStorage.setItem('clocktower:oidc_redirect_ts', String(Date.now()));

    let telemetry401 = false;
    const requestedPaths: string[] = [];

    const fetchMock = vi.fn<typeof fetch>().mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      requestedPaths.push(url);

      if (url === '/auth/login') {
        return new Response(null, { status: 404 });
      }
      if (url === '/api/v1/me') {
        return jsonResponse({
          username: 'admin',
          displayName: 'Admin User',
          initials: 'AU',
          isAdmin: true,
          canViewTelemetry: true,
          groups: ['admins'],
          signOutUrl: '/auth/logout',
        });
      }
      if (url === '/api/v1/services') {
        return jsonResponse({ title: 'Clocktower', groups: [] });
      }
      if (url === '/api/v1/telemetry') {
        if (telemetry401) {
          return jsonResponse({ code: 'unauthorized', message: 'Expired' }, 401);
        }
        return jsonResponse({
          sourceState: 'ok',
          cpuPercent: 10,
          memoryPercent: 25,
          memoryUsedBytes: 100,
          memoryTotalBytes: 400,
          rootDisk: {
            mountPath: '/',
            usedPercent: 20,
            usedBytes: 20,
            totalBytes: 100,
            freeBytes: 80,
          },
          uptimeSeconds: 120,
          cpuTempBand: 'cool',
          degradedReasons: [],
        });
      }
      if (url === '/api/v1/weather') {
        return jsonResponse({
          sourceState: 'ok',
          locationName: 'Home',
          temperatureCelsius: 19,
          conditionLabel: 'Clear',
          isDay: true,
        });
      }
      if (url === '/api/v1/media/highlights') {
        return jsonResponse({
          sourceState: 'missing',
          username: 'admin',
          hoursWatched: null,
          totalPlays: null,
          moviesCompleted: null,
          episodesCompleted: null,
        });
      }
      if (url === '/api/v1/admin/security') {
        return jsonResponse({
          sourceState: 'ok',
          threatLevel: 'low',
          activeBans: 0,
          totalBans24h: 0,
          flaggedProbes24h: 0,
          geoIpDrops24h: 0,
          jails: [],
          recentEvents: [],
          crowdsecDecisions: 0,
        });
      }
      if (url === '/api/v1/admin/backups') {
        return jsonResponse({
          sourceState: 'ok',
          overallStatus: 'ok',
          verifyStatus: 'ok',
          repositories: [],
          errors: [],
        });
      }
      if (url === '/api/v1/admin/updates') {
        return jsonResponse({
          sourceState: 'ok',
          pendingCount: 0,
          items: [],
        });
      }
      if (url === '/api/v1/admin/shortcuts') {
        return jsonResponse({ shortcuts: [] });
      }
      return jsonResponse({ code: 'not_found', message: 'Not found' }, 404);
    });

    vi.stubGlobal('fetch', fetchMock);

    const { result, rerender } = renderHook(
      ({ activeView }: { activeView: 'home' | 'apps' | 'ops' }) => useDashboardData({ activeView }),
      { initialProps: { activeView: 'home' } },
    );

    // Initial mount on dashboard: flush /api/v1/me -> triggers dependent + lightweight admin fetches,
    // but pauses 5s /api/v1/telemetry until switching to System & Ops.
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(result.current.authStatus).toBe('authenticated');
    expect(window.sessionStorage.getItem('clocktower:oidc_redirect_ts')).toBeNull();
    expect(requestedPaths).toContain('/api/v1/me');
    expect(requestedPaths).toContain('/api/v1/services');
    expect(requestedPaths).not.toContain('/api/v1/telemetry');
    expect(requestedPaths).toContain('/api/v1/weather');
    expect(requestedPaths).toContain('/api/v1/media/highlights');
    expect(requestedPaths).toContain('/api/v1/admin/security');
    expect(requestedPaths).toContain('/api/v1/admin/backups');
    expect(requestedPaths).toContain('/api/v1/admin/updates');
    expect(requestedPaths).toContain('/api/v1/admin/shortcuts');

    // Switch to System & Ops -> telemetry starts immediately and polls every 5s
    rerender({ activeView: 'ops' });
    await act(async () => {
      await Promise.resolve();
    });
    expect(requestedPaths).toContain('/api/v1/telemetry');

    // Next telemetry interval returns 401 -> stops all polling
    telemetry401 = true;
    await act(async () => {
      await vi.advanceTimersByTimeAsync(TELEMETRY_POLL_INTERVAL_MS);
    });

    expect(result.current.authStatus).toBe('unauthenticated');
    expect(result.current.authResolution).toEqual({ mode: 'forward_auth_expired' });

    const countAfterUnauthorized = requestedPaths.length;
    await act(async () => {
      await vi.advanceTimersByTimeAsync(SERVICES_POLL_INTERVAL_MS * 2);
    });

    expect(requestedPaths.length).toBe(countAfterUnauthorized);
  });

  it('never calls /api/v1/telemetry or /api/v1/admin/* for standard non-admin users across polling and refreshAll', async () => {
    const requestedPaths: string[] = [];

    const fetchMock = vi.fn<typeof fetch>().mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      requestedPaths.push(url);

      switch (url) {
        case '/api/v1/me':
          return jsonResponse({
            username: 'bob',
            displayName: 'Bob Member',
            initials: 'BM',
            isAdmin: false,
            canViewTelemetry: false,
            groups: ['media-users'],
            signOutUrl: '/logout',
          });
        case '/api/v1/services':
          return jsonResponse({ title: 'Clocktower', groups: [] });
        case '/api/v1/weather':
          return jsonResponse({ sourceState: 'ok', locationName: 'Home' });
        case '/api/v1/media/highlights':
          return jsonResponse({ sourceState: 'missing', username: 'bob' });
        default:
          return jsonResponse({ code: 'forbidden', message: 'Forbidden' }, 403);
      }
    });

    vi.stubGlobal('fetch', fetchMock);

    const { result } = renderHook(() => useDashboardData());

    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(result.current.authStatus).toBe('authenticated');

    await act(async () => {
      await result.current.refreshAll();
      await vi.advanceTimersByTimeAsync(SERVICES_POLL_INTERVAL_MS * 2);
    });

    await expect(result.current.triggerUpdatesRefresh()).rejects.toMatchObject({ status: 403 });
    expect(requestedPaths.some((path) => path.startsWith('/api/v1/telemetry'))).toBe(false);
    expect(requestedPaths.some((path) => path.startsWith('/api/v1/admin'))).toBe(false);
  });

  it('polls /api/v1/telemetry but never /api/v1/admin/* for telemetry-group non-admin users', async () => {
    const requestedPaths: string[] = [];

    const fetchMock = vi.fn<typeof fetch>().mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      requestedPaths.push(url);

      switch (url) {
        case '/api/v1/me':
          return jsonResponse({
            username: 'carol',
            displayName: 'Carol Ops',
            initials: 'CO',
            isAdmin: false,
            canViewTelemetry: true,
            groups: ['ops'],
            signOutUrl: '/logout',
          });
        case '/api/v1/services':
          return jsonResponse({ title: 'Clocktower', groups: [] });
        case '/api/v1/telemetry':
          return jsonResponse({
            sourceState: 'ok',
            collectedAt: '2026-12-29T05:00:00Z',
            degradedReasons: [],
          });
        case '/api/v1/weather':
          return jsonResponse({ sourceState: 'ok', locationName: 'Home' });
        case '/api/v1/media/highlights':
          return jsonResponse({ sourceState: 'missing', username: 'carol' });
        default:
          return jsonResponse({ code: 'forbidden', message: 'Forbidden' }, 403);
      }
    });

    vi.stubGlobal('fetch', fetchMock);

    const { result, rerender } = renderHook(
      ({ activeView }: { activeView: 'home' | 'apps' | 'ops' }) => useDashboardData({ activeView }),
      { initialProps: { activeView: 'home' } },
    );

    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(result.current.authStatus).toBe('authenticated');
    expect(requestedPaths).not.toContain('/api/v1/telemetry');

    rerender({ activeView: 'ops' });
    await act(async () => {
      await Promise.resolve();
    });
    expect(requestedPaths).toContain('/api/v1/telemetry');
    expect(requestedPaths.some((path) => path.startsWith('/api/v1/admin'))).toBe(false);
  });

  it('does not call dependent endpoints when initial /api/v1/me returns 401', async () => {
    const requestedPaths: string[] = [];
    const fetchMock = vi.fn<typeof fetch>().mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      requestedPaths.push(url);
      if (url === '/api/v1/me') {
        return jsonResponse({ code: 'unauthorized', message: 'Not signed in' }, 401);
      }
      if (url === '/auth/login') {
        return new Response(null, { status: 503 });
      }
      return jsonResponse({ code: 'unexpected', message: 'Should not be called' }, 500);
    });

    vi.stubGlobal('fetch', fetchMock);

    const { result } = renderHook(() => useDashboardData());

    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(result.current.authStatus).toBe('unauthenticated');
    expect(result.current.authResolution).toEqual({
      mode: 'oidc_unavailable',
      loginUrl: '/auth/login?return_to=%2F',
    });
    expect(requestedPaths).toContain('/api/v1/me');
    expect(requestedPaths).toContain('/auth/login');
    expect(
      requestedPaths.some(
        (path) =>
          path.startsWith('/api/v1/services') ||
          path.startsWith('/api/v1/telemetry') ||
          path.startsWith('/api/v1/weather') ||
          path.startsWith('/api/v1/media') ||
          path.startsWith('/api/v1/admin'),
      ),
    ).toBe(false);

    const countBeforeInterval = requestedPaths.length;
    await act(async () => {
      await vi.advanceTimersByTimeAsync(SERVICES_POLL_INTERVAL_MS);
    });

    expect(requestedPaths.length).toBe(countBeforeInterval);
  });
});
