import { beforeEach, describe, expect, it, vi } from 'vitest';
import { buildOidcLoginUrl, clearAuthLoopGuard, handleUnauthorized } from '../auth/authSession';

describe('auth/authSession', () => {
  beforeEach(() => {
    window.sessionStorage.clear();
  });

  it('builds encoded OIDC login return_to URLs', () => {
    expect(buildOidcLoginUrl('/?group=media')).toBe('/auth/login?return_to=%2F%3Fgroup%3Dmedia');
    expect(buildOidcLoginUrl('')).toBe('/auth/login?return_to=%2F');
  });

  it('deduplicates concurrent handleUnauthorized probes so HEAD /auth/login runs once', async () => {
    const deferred: { resolve?: (res: Response) => void } = {};
    const fetchMock = vi.fn<typeof fetch>().mockImplementation(
      () =>
        new Promise<Response>((resolve) => {
          deferred.resolve = resolve;
        }),
    );

    const p1 = handleUnauthorized({ fetchImpl: fetchMock, returnTo: '/dash' });
    const p2 = handleUnauthorized({ fetchImpl: fetchMock, returnTo: '/dash' });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledWith('/auth/login', {
      method: 'HEAD',
      redirect: 'manual',
      credentials: 'same-origin',
    });

    deferred.resolve?.(new Response(null, { status: 404 }));

    const [r1, r2] = await Promise.all([p1, p2]);
    expect(r1).toEqual({ mode: 'forward_auth_expired' });
    expect(r2).toEqual({ mode: 'forward_auth_expired' });
  });

  it('redirects to /auth/login?return_to=... on opaqueredirect or 3xx OIDC responses', async () => {
    const navigate = vi.fn();
    const opaqueFetch = vi
      .fn<typeof fetch>()
      .mockResolvedValue({ type: 'opaqueredirect', status: 0 } as Response);

    const res1 = await handleUnauthorized({
      fetchImpl: opaqueFetch,
      navigate,
      now: () => 100_000,
      returnTo: '/?search=plex',
    });

    expect(res1).toEqual({
      mode: 'oidc_redirecting',
      loginUrl: '/auth/login?return_to=%2F%3Fsearch%3Dplex',
    });
    expect(navigate).toHaveBeenCalledWith('/auth/login?return_to=%2F%3Fsearch%3Dplex');

    // Clear guard and verify 302 also triggers redirect
    clearAuthLoopGuard();
    const redirectFetch = vi.fn<typeof fetch>().mockResolvedValue({
      type: 'basic',
      status: 302,
    } as Response);

    const res2 = await handleUnauthorized({
      fetchImpl: redirectFetch,
      navigate,
      now: () => 101_000,
      returnTo: '/',
    });
    expect(res2).toEqual({
      mode: 'oidc_redirecting',
      loginUrl: '/auth/login?return_to=%2F',
    });
    expect(navigate).toHaveBeenCalledTimes(2);
  });

  it('blocks repeated OIDC redirect within 10s loop window and resets via clearAuthLoopGuard', async () => {
    const navigate = vi.fn();
    const oidcFetch = vi
      .fn<typeof fetch>()
      .mockResolvedValue({ type: 'opaqueredirect', status: 0 } as Response);

    const first = await handleUnauthorized({
      fetchImpl: oidcFetch,
      navigate,
      now: () => 100_000,
      returnTo: '/app',
    });
    expect(first.mode).toBe('oidc_redirecting');
    expect(navigate).toHaveBeenCalledTimes(1);

    const blocked = await handleUnauthorized({
      fetchImpl: oidcFetch,
      navigate,
      now: () => 105_000,
      returnTo: '/app',
    });
    expect(blocked).toEqual({
      mode: 'oidc_loop_blocked',
      loginUrl: '/auth/login?return_to=%2Fapp',
    });
    expect(navigate).toHaveBeenCalledTimes(1);

    // Clearing guard on 200 /api/v1/me allows immediate redirect again
    clearAuthLoopGuard();
    const afterClear = await handleUnauthorized({
      fetchImpl: oidcFetch,
      navigate,
      now: () => 106_000,
      returnTo: '/app',
    });
    expect(afterClear.mode).toBe('oidc_redirecting');
    expect(navigate).toHaveBeenCalledTimes(2);

    // After 10s window elapses without clear, redirect is allowed again
    const afterWindow = await handleUnauthorized({
      fetchImpl: oidcFetch,
      navigate,
      now: () => 116_000,
      returnTo: '/app',
    });
    expect(afterWindow.mode).toBe('oidc_redirecting');
    expect(navigate).toHaveBeenCalledTimes(3);
  });

  it('returns oidc_unavailable on 503 with manual loginUrl', async () => {
    const navigate = vi.fn();
    const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(new Response(null, { status: 503 }));

    const result = await handleUnauthorized({
      fetchImpl: fetchMock,
      navigate,
      returnTo: '/home',
    });

    expect(result).toEqual({
      mode: 'oidc_unavailable',
      loginUrl: '/auth/login?return_to=%2Fhome',
    });
    expect(navigate).not.toHaveBeenCalled();
  });

  it.each([404, 401, 403, 200])(
    'returns forward_auth_expired on HTTP %i probe response',
    async (status) => {
      const navigate = vi.fn();
      const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(new Response(null, { status }));

      const result = await handleUnauthorized({ fetchImpl: fetchMock, navigate });
      expect(result).toEqual({ mode: 'forward_auth_expired' });
      expect(navigate).not.toHaveBeenCalled();
    },
  );

  it('returns forward_auth_expired when probe network request rejects', async () => {
    const navigate = vi.fn();
    const fetchMock = vi.fn<typeof fetch>().mockRejectedValue(new TypeError('network down'));

    const result = await handleUnauthorized({ fetchImpl: fetchMock, navigate });
    expect(result).toEqual({ mode: 'forward_auth_expired' });
    expect(navigate).not.toHaveBeenCalled();
  });
});
