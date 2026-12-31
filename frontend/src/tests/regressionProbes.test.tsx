import { act, fireEvent, render, renderHook, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from '../App';
import { usePollingQuery } from '../hooks/usePollingQuery';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('Gate 2 regression probes', () => {
  beforeEach(() => {
    window.sessionStorage.clear();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('does not leave authStatus stuck in loading or render stale dashboard when retryAuth fails with 500 after mid-session 401', async () => {
    vi.useFakeTimers();

    let servicesUnauthorized = false;
    let meShouldFail500 = false;

    const fetchMock = vi.fn<typeof fetch>().mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();

      if (url === '/auth/login') {
        return new Response(null, { status: 404 });
      }
      if (url === '/api/v1/me') {
        if (meShouldFail500) {
          return jsonResponse({ code: 'internal_error', message: 'Backend down' }, 500);
        }
        return jsonResponse({
          username: 'alex',
          displayName: 'Alex',
          initials: 'AL',
          avatarUrl: null,
          isAdmin: false,
          canViewTelemetry: true,
          groups: ['ops'],
          profileUrl: null,
          signOutUrl: '/auth/logout',
        });
      }
      if (url === '/api/v1/services') {
        if (servicesUnauthorized) {
          return jsonResponse({ code: 'unauthorized', message: 'Expired' }, 401);
        }
        return jsonResponse({ title: 'Clocktower', updatedAt: '2026-05-10T12:00:00Z', groups: [] });
      }
      if (url === '/api/v1/telemetry') {
        return jsonResponse({
          sourceState: 'ok',
          collectedAt: '2026-05-10T12:00:00Z',
          degradedReasons: [],
        });
      }
      if (url === '/api/v1/weather') {
        return jsonResponse({ sourceState: 'ok', locationName: 'Home' });
      }
      if (url === '/api/v1/media/highlights') {
        return jsonResponse({ sourceState: 'missing', username: 'alex' });
      }
      return jsonResponse({ code: 'not_found', message: 'Not found' }, 404);
    });

    vi.stubGlobal('fetch', fetchMock);

    render(<App />);

    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(screen.getByRole('heading', { name: /Alex/ })).toBeInTheDocument();

    // Simulate session expiration on background services poll (telemetry is paused outside System & Ops)
    servicesUnauthorized = true;
    await act(async () => {
      await vi.advanceTimersByTimeAsync(15_000);
    });

    expect(screen.getByRole('heading', { name: 'Session expired' })).toBeInTheDocument();

    // Now click Retry while /api/v1/me returns 500
    meShouldFail500 = true;
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
      await Promise.resolve();
      await Promise.resolve();
    });

    // Should surface a loading/error/retry UI rather than falling back to the stale dashboard
    expect(screen.queryByRole('heading', { name: /Alex/ })).toBeNull();
    expect(screen.getByRole('button', { name: 'Retry' })).toBeInTheDocument();
  });

  it('does not let an aborted earlier request clear inFlightRef for a newly started request', async () => {
    const resolvers: Array<(value: string) => void> = [];
    const rejecters: Array<(err: unknown) => void> = [];

    const fetcher = vi.fn<(signal: AbortSignal) => Promise<string>>().mockImplementation(
      () =>
        new Promise<string>((resolve, reject) => {
          resolvers.push(resolve);
          rejecters.push(reject);
        }),
    );

    const { result, rerender } = renderHook(
      ({ enabled }: { enabled: boolean }) =>
        usePollingQuery({
          fetcher,
          intervalMs: null,
          enabled,
        }),
      { initialProps: { enabled: true } },
    );

    expect(fetcher).toHaveBeenCalledTimes(1);

    // Disable then immediately re-enable before request #1 settles its finally block
    rerender({ enabled: false });
    rerender({ enabled: true });
    expect(fetcher).toHaveBeenCalledTimes(2);

    // Request #1 rejects (e.g., late abort rejection); its finally must NOT clear inFlightRef for request #2
    await act(async () => {
      rejecters[0]?.(new DOMException('Aborted', 'AbortError'));
      await Promise.resolve();
    });

    // A manual refetch while request #2 is still pending must be deduplicated, not start request #3
    await act(async () => {
      void result.current.refetch();
      await Promise.resolve();
    });

    expect(fetcher).toHaveBeenCalledTimes(2);
  });
});
