import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from '../App';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('App end-to-end dashboard', () => {
  beforeEach(() => {
    window.sessionStorage.clear();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('renders full dashboard for admin user with zero admin DOM hooks, zero /api/v1/admin/* calls, and Cmd/Ctrl+K listener cleanup', async () => {
    const requestedPaths: string[] = [];

    const fetchMock = vi.fn<typeof fetch>().mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      requestedPaths.push(url);

      switch (url) {
        case '/api/v1/me':
          return jsonResponse({
            username: 'rootadmin',
            displayName: 'Root Admin',
            email: 'admin@example.com',
            initials: 'RA',
            avatarUrl: null,
            isAdmin: true,
            groups: ['admins'],
            profileUrl: 'https://idp.example.com/user',
            signOutUrl: '/auth/logout',
          });
        case '/api/v1/services':
          return jsonResponse({
            title: 'Tower Ops',
            groups: [
              {
                id: 'core',
                name: 'Core',
                description: 'Core services',
                icon: 'core.svg',
                collapsed: false,
                services: [
                  {
                    id: 'grafana',
                    name: 'Grafana',
                    description: 'Metrics',
                    url: 'https://grafana.example.com',
                    icon: 'grafana.svg',
                    openInNewTab: true,
                    container: 'grafana',
                    containerStatus: 'healthy',
                  },
                ],
              },
            ],
          });
        case '/api/v1/telemetry':
          return jsonResponse({
            sourceState: 'ok',
            cpuPercent: 18.2,
            memoryPercent: 50,
            memoryUsedBytes: 8 * 1024 ** 3,
            memoryTotalBytes: 16 * 1024 ** 3,
            rootDisk: {
              mount: '/',
              usedPercent: 30,
              usedBytes: 30 * 1024 ** 3,
              totalBytes: 100 * 1024 ** 3,
            },
            storageDisk: null,
            networkRxBytesPerSec: 1024,
            networkTxBytesPerSec: 2048,
            cpuTempCelsius: 42,
            cpuTempBand: 'cool',
            uptimeSeconds: 7200,
            degradedReasons: [],
          });
        case '/api/v1/weather':
          return jsonResponse({
            sourceState: 'ok',
            locationName: 'Austin',
            temperatureCelsius: 24.5,
            conditionCode: 0,
            conditionLabel: 'Sunny',
            windSpeedKmh: 10,
            humidityPercent: 40,
            isDay: true,
          });
        case '/api/v1/media/highlights':
          return jsonResponse({
            sourceState: 'ok',
            username: 'rootadmin',
            hoursWatched: 14.5,
            totalPlays: 12,
            moviesCompleted: 4,
            episodesCompleted: 8,
            topTitle: 'Dune',
            lastWatchedTitle: 'Silo',
          });
        default:
          return jsonResponse({ code: 'not_found', message: 'Not found' }, 404);
      }
    });

    vi.stubGlobal('fetch', fetchMock);
    const removeListenerSpy = vi.spyOn(window, 'removeEventListener');

    const { unmount } = render(<App />);

    await screen.findByText(/Root Admin/);
    await screen.findByText('Grafana');
    await screen.findByText('Austin');
    await screen.findByText('14.5h');

    await waitFor(() => {
      expect(document.title).toBe('Tower Ops — Dashboard');
    });

    // Zero Phase 5 admin DOM hooks or /api/v1/admin/* API calls
    expect(document.querySelector('[data-ct-admin-bar]')).toBeNull();
    expect(document.querySelector('[data-ct-admin-pill]')).toBeNull();
    expect(document.querySelector('[data-ct-admin-modal]')).toBeNull();
    expect(requestedPaths.some((path) => path.startsWith('/api/v1/admin'))).toBe(false);

    // Global Cmd/Ctrl+K opens and closes palette
    fireEvent.keyDown(window, { key: 'k', ctrlKey: true });
    expect(document.querySelector('[data-ct-command-palette]')).not.toBeNull();

    fireEvent.keyDown(window, { key: 'k', metaKey: true });
    expect(document.querySelector('[data-ct-command-palette]')).toBeNull();

    unmount();
    expect(removeListenerSpy).toHaveBeenCalledWith('keydown', expect.any(Function));
  });

  it('renders forward_auth session-expired screen on 401 when /auth/login returns 404', async () => {
    const requestedPaths: string[] = [];
    const fetchMock = vi.fn<typeof fetch>().mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      requestedPaths.push(url);
      if (url === '/api/v1/me') {
        return jsonResponse({ code: 'unauthorized', message: 'Missing auth header' }, 401);
      }
      if (url === '/auth/login') {
        return new Response(null, { status: 404 });
      }
      return jsonResponse({ code: 'unexpected', message: 'Unexpected call' }, 500);
    });

    vi.stubGlobal('fetch', fetchMock);
    render(<App />);

    await screen.findByRole('heading', { name: 'Session expired' });
    expect(screen.getByRole('button', { name: 'Reload Page' })).toBeInTheDocument();
    expect(requestedPaths).not.toContain('/api/v1/services');
    expect(requestedPaths).not.toContain('/api/v1/telemetry');
  });

  it('renders OIDC unavailable and loop-blocked sign-in screens with return_to link', async () => {
    const fetch503 = vi.fn<typeof fetch>().mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url === '/api/v1/me') {
        return jsonResponse({ code: 'unauthorized', message: 'Unauthenticated' }, 401);
      }
      return new Response(null, { status: 503 });
    });

    vi.stubGlobal('fetch', fetch503);
    const { unmount } = render(<App />);

    await screen.findByRole('heading', { name: 'Identity provider unavailable' });
    expect(screen.getByRole('link', { name: 'Sign in' })).toHaveAttribute(
      'href',
      '/auth/login?return_to=%2F',
    );
    unmount();

    // OIDC loop guard blocked
    window.sessionStorage.setItem('clocktower:oidc_redirect_ts', String(Date.now()));
    const fetchOpaque = vi.fn<typeof fetch>().mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url === '/api/v1/me') {
        return jsonResponse({ code: 'unauthorized', message: 'Unauthenticated' }, 401);
      }
      return { type: 'opaqueredirect', status: 0 } as Response;
    });

    vi.stubGlobal('fetch', fetchOpaque);
    render(<App />);

    await screen.findByRole('heading', {
      name: 'Authentication required — sign-in did not complete',
    });
    expect(screen.getByRole('link', { name: 'Sign in' })).toHaveAttribute(
      'href',
      '/auth/login?return_to=%2F',
    );
  });
});
