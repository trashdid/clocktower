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
    window.localStorage.clear();
    window.history.replaceState(null, '', '/');
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('renders Home workspace by default for admin with widgets, navigates to Apps & Ops, and updates document.title per route', async () => {
    const requestedPaths: string[] = [];

    const fetchMock = vi.fn<typeof fetch>().mockImplementation(async (input, init) => {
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
            canViewTelemetry: true,
            groups: ['admins'],
            profileUrl: 'https://idp.example.com/user',
            signOutUrl: '/auth/logout',
          });
        case '/api/v1/preferences':
          if (init?.method === 'PATCH') {
            const body = JSON.parse(String(init.body ?? '{}')) as Record<string, unknown>;
            return jsonResponse({
              favorites: [],
              collapsedGroups: {},
              privacyMode: false,
              landingPreference: 'auto',
              ...body,
              updatedAt: '2026-12-31T18:00:00Z',
            });
          }
          return jsonResponse({
            favorites: [],
            collapsedGroups: {},
            privacyMode: false,
            landingPreference: 'auto',
            updatedAt: null,
          });
        case '/api/v1/services':
          return jsonResponse({
            title: 'Tower Ops',
            updatedAt: '2026-12-29T05:00:00Z',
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
            collectedAt: '2026-12-29T05:00:00Z',
            cpuPercent: 18.2,
            memoryPercent: 50,
            memoryUsedBytes: 8 * 1024 ** 3,
            memoryTotalBytes: 16 * 1024 ** 3,
            rootDisk: {
              mountPath: '/',
              usedPercent: 30,
              usedBytes: 30 * 1024 ** 3,
              totalBytes: 100 * 1024 ** 3,
              freeBytes: 70 * 1024 ** 3,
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
        case '/api/v1/widgets':
          return jsonResponse({
            updatedAt: '2026-12-31T05:00:00Z',
            widgets: [
              {
                id: 'homelab-storage',
                title: 'Storage Overview',
                type: 'file',
                template: 'progress',
                placement: 'sidebar',
                sourceState: 'ok',
                sensitive: false,
                metrics: [],
                progress: [
                  {
                    label: 'Media Array',
                    current: 13.6,
                    max: 20,
                    percent: 68,
                    displayValue: '13.6 / 20 TB',
                    tone: 'ok',
                  },
                ],
                items: [],
              },
              {
                id: 'finance-snapshot',
                title: 'Finance Snapshot',
                type: 'file',
                template: 'kv',
                placement: 'sidebar',
                sourceState: 'ok',
                sensitive: true,
                metrics: [
                  {
                    id: 'checking',
                    label: 'Checking',
                    value: '3420.50',
                    numericValue: 3420.5,
                    format: 'currency',
                    currency: 'USD',
                    tone: 'ok',
                  },
                ],
                progress: [],
                items: [],
              },
              {
                id: 'jellyfin-continue',
                title: 'Continue Watching',
                type: 'file',
                template: 'media-row',
                placement: 'above-groups',
                sourceState: 'ok',
                sensitive: false,
                metrics: [],
                progress: [],
                items: [
                  {
                    id: 'andor-s01e06',
                    title: 'Andor',
                    subtitle: 'S01E06 · The Eye',
                    meta: '24m left',
                    url: 'https://jellyfin.example.test/watch/1',
                    imageUrl: '/api/v1/widgets/jellyfin-continue/media?ref=test-ref',
                    progressPercent: 58,
                    tone: 'ok',
                  },
                ],
              },
            ],
          });
        case '/api/v1/admin/security':
          return jsonResponse({
            sourceState: 'ok',
            lastUpdated: '2026-12-29T05:00:00Z',
            threatLevel: 'low',
            activeBans: 0,
            totalBans24h: 4,
            flaggedProbes24h: 0,
            geoIpDrops24h: 118,
            jails: [{ name: 'sshd', activeBans: 0, totalBans: 14, status: 'ok' }],
            recentEvents: [],
            crowdsecStatus: 'connected',
            crowdsecDecisions: 0,
          });
        case '/api/v1/admin/backups':
          return jsonResponse({
            sourceState: 'ok',
            overallStatus: 'ok',
            lastUpdated: '2026-12-29T05:00:00Z',
            lastRunAt: '2026-12-29T03:42:18Z',
            lastVerifyAt: '2026-12-28T05:10:00Z',
            verifyStatus: 'ok',
            repositories: [
              {
                name: 'hdd-archive',
                tier: 'HDD',
                sizeBytes: 4294967296000,
                snapshotCount: 42,
                lastSnapshotAt: '2026-12-28T05:10:00Z',
                status: 'ok',
              },
            ],
            errors: [],
          });
        case '/api/v1/admin/updates':
          return jsonResponse({
            sourceState: 'ok',
            lastUpdated: '2026-12-29T05:00:00Z',
            pendingCount: 0,
            items: [],
          });
        case '/api/v1/admin/shortcuts':
          return jsonResponse({
            shortcuts: [
              {
                id: 'metrics',
                label: 'Host Metrics',
                description: 'Server metrics',
                url: 'https://metrics.example.test',
              },
            ],
            containerLogsUrlTemplate: 'https://logs.example.test/container/{container}',
          });
        default:
          return jsonResponse({ code: 'not_found', message: 'Not found' }, 404);
      }
    });

    vi.stubGlobal('fetch', fetchMock);
    const removeListenerSpy = vi.spyOn(window, 'removeEventListener');

    const { unmount } = render(<App />);

    await screen.findByText(/Good .*, Root/);
    await screen.findByText('Austin');
    await screen.findByText('14.5h');
    await screen.findByText('Storage Overview');

    await waitFor(() => {
      expect(document.title).toBe('Tower Ops — Home');
    });

    // Primary rail nav renders Home, Apps, and System & Ops
    expect(document.querySelector('[data-ct-home-view]')).not.toBeNull();
    expect(document.querySelector('[data-ct-nav-item="home"]')).not.toBeNull();
    expect(document.querySelector('[data-ct-nav-item="apps"]')).not.toBeNull();
    expect(document.querySelector('[data-ct-nav-item="ops"]')).not.toBeNull();
    expect(document.querySelector('[data-ct-ops-view]')).toBeNull();
    // Smart polling: /api/v1/telemetry is paused while viewing Home
    expect(requestedPaths).not.toContain('/api/v1/telemetry');

    // Privacy Mode toggle flips data-ct-privacy-mode on root shell and re-blurs revealed sensitive widgets
    const shell = document.querySelector('[data-ct-shell]') as HTMLElement;
    expect(shell).toHaveAttribute('data-ct-privacy-mode', 'false');
    const financeCard = document.querySelector(
      '[data-ct-widget-card="finance-snapshot"]',
    ) as HTMLElement;
    expect(financeCard).toHaveAttribute('data-ct-widget-blurred', 'true');
    fireEvent.click(
      document.querySelector('[data-ct-widget-reveal="finance-snapshot"]') as HTMLElement,
    );
    expect(financeCard).toHaveAttribute('data-ct-widget-blurred', 'false');

    fireEvent.click(document.querySelector('[data-ct-privacy-toggle]') as HTMLElement);
    expect(shell).toHaveAttribute('data-ct-privacy-mode', 'true');
    expect(financeCard).toHaveAttribute('data-ct-widget-blurred', 'true');
    fireEvent.click(document.querySelector('[data-ct-privacy-toggle]') as HTMLElement);
    expect(shell).toHaveAttribute('data-ct-privacy-mode', 'false');
    expect(financeCard).toHaveAttribute('data-ct-widget-blurred', 'true');

    // Navigate to Apps via primary nav -> renders catalog + updates document.title
    fireEvent.click(document.querySelector('[data-ct-nav-item="apps"]') as HTMLElement);
    await screen.findByText('Grafana');
    expect(window.location.pathname).toBe('/apps');
    await waitFor(() => {
      expect(document.title).toBe('Tower Ops — Apps');
    });
    expect(document.querySelector('[data-ct-container-logs="grafana"]')).toHaveAttribute(
      'href',
      'https://logs.example.test/container/grafana',
    );

    // Switch to System & Ops -> Host Vitals via Command Palette (and verify widget item appears)
    fireEvent.keyDown(window, { key: 'k', ctrlKey: true });
    expect(document.querySelector('[data-ct-command-palette]')).not.toBeNull();
    expect(screen.getByRole('option', { name: /Andor/i })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('option', { name: /Host Vitals Monitor/i }));

    await waitFor(() => {
      expect(requestedPaths).toContain('/api/v1/telemetry');
      expect(document.title).toBe('Tower Ops — Host Vitals');
    });
    expect(window.location.pathname).toBe('/ops/vitals');

    expect(document.querySelector('[data-ct-ops-view]')).not.toBeNull();
    expect(document.querySelector('[data-ct-telemetry-bar]')).not.toBeNull();
    expect(document.querySelector('[data-ct-admin-bar]')).not.toBeNull();

    // Switch to Security & IPS tab inside Ops Workspace -> updates URL & document.title
    fireEvent.click(document.querySelector('[data-ct-admin-pill="security"]') as HTMLElement);
    expect(window.location.pathname).toBe('/ops/security');
    await waitFor(() => {
      expect(document.title).toBe('Tower Ops — Security & IPS');
    });
    expect(document.querySelector('[data-ct-admin-panel="security"]')).not.toBeNull();
    expect(screen.getByText('sshd')).toBeInTheDocument();

    // Return to Home -> updates URL back to '/'
    fireEvent.click(screen.getByRole('button', { name: /Return to Home/i }));
    expect(window.location.pathname).toBe('/');
    expect(document.querySelector('[data-ct-ops-view]')).toBeNull();
    expect(document.querySelector('[data-ct-home-view]')).not.toBeNull();

    // Browser Back/Forward (popstate) restores /ops/security
    window.history.pushState(null, '', '/ops/security');
    fireEvent.popState(window);
    await waitFor(() => {
      expect(document.querySelector('[data-ct-admin-panel="security"]')).not.toBeNull();
    });

    expect(requestedPaths).toContain('/api/v1/telemetry');
    expect(requestedPaths).toContain('/api/v1/admin/security');
    expect(requestedPaths).toContain('/api/v1/admin/backups');
    expect(requestedPaths).toContain('/api/v1/admin/updates');
    expect(requestedPaths).toContain('/api/v1/admin/shortcuts');

    unmount();
    expect(removeListenerSpy).toHaveBeenCalledWith('keydown', expect.any(Function));
  });

  it('auto-falls back to Apps on / and hides empty Home nav when user has zero visible Home widgets, with strict non-admin RBAC', async () => {
    const requestedPaths: string[] = [];

    const fetchMock = vi.fn<typeof fetch>().mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      requestedPaths.push(url);

      switch (url) {
        case '/api/v1/me':
          return jsonResponse({
            username: 'bob',
            displayName: 'Bob Member',
            email: 'bob@example.test',
            initials: 'BM',
            avatarUrl: null,
            isAdmin: false,
            canViewTelemetry: false,
            groups: ['media-users'],
            profileUrl: null,
            signOutUrl: '/logout',
          });
        case '/api/v1/preferences':
          return jsonResponse({
            favorites: [],
            collapsedGroups: {},
            privacyMode: false,
            landingPreference: 'auto',
            updatedAt: null,
          });
        case '/api/v1/services':
          return jsonResponse({
            title: 'Clocktower',
            updatedAt: '2026-12-29T05:00:00Z',
            groups: [],
          });
        case '/api/v1/weather':
          return jsonResponse({
            sourceState: 'missing',
            locationName: 'Home',
          });
        case '/api/v1/media/highlights':
          return jsonResponse({
            sourceState: 'missing',
            username: 'bob',
          });
        case '/api/v1/widgets':
          return jsonResponse({
            updatedAt: '2026-12-31T05:00:00Z',
            widgets: [
              {
                id: 'jellyfin-continue',
                title: 'Continue Watching',
                type: 'file',
                template: 'media-row',
                placement: 'above-groups',
                sourceState: 'missing',
                sensitive: false,
                metrics: [],
                progress: [],
                items: [],
              },
            ],
          });
        default:
          return jsonResponse({ code: 'forbidden', message: 'Forbidden' }, 403);
      }
    });

    vi.stubGlobal('fetch', fetchMock);
    window.history.replaceState(null, '', '/ops/security');
    render(<App />);

    await screen.findByText(/Good .*, Bob/);
    await waitFor(() => {
      expect(window.location.pathname).toBe('/');
      expect(document.querySelector('[data-ct-home-view]')).toBeNull();
      expect(document.querySelector('[data-ct-nav-item="home"]')).toBeNull();
      expect(document.querySelector('[data-ct-nav-item="apps"]')).not.toBeNull();
      expect(document.title).toBe('Clocktower — Apps');
    });

    // Trigger manual refresh via Avatar Menu and open Command Palette to verify zero leaks
    fireEvent.keyDown(screen.getByRole('button', { name: 'Account menu for Bob Member' }), {
      key: 'Enter',
    });
    fireEvent.click(screen.getByRole('menuitem', { name: 'Refresh dashboard' }));
    fireEvent.keyDown(window, { key: 'k', ctrlKey: true });
    expect(document.querySelector('[data-ct-command-palette]')).not.toBeNull();
    expect(screen.queryByRole('option', { name: /Host Vitals Monitor/i })).toBeNull();
    expect(screen.queryByRole('option', { name: /Security & IPS Monitor/i })).toBeNull();

    // Assert ZERO ops-nav, ops-view, telemetry-bar, container-logs, or data-ct-admin-* attributes exist
    expect(document.querySelector('[data-ct-nav-item="ops"]')).toBeNull();
    expect(document.querySelector('[data-ct-ops-view]')).toBeNull();
    expect(document.querySelector('[data-ct-telemetry-bar]')).toBeNull();
    expect(document.querySelector('[data-ct-container-logs]')).toBeNull();

    const allElements = Array.from(document.querySelectorAll('*'));
    const adminAttrMatches = allElements.flatMap((el) =>
      Array.from(el.attributes)
        .map((attr) => attr.name)
        .filter((name) => name.startsWith('data-ct-admin-')),
    );
    expect(adminAttrMatches).toEqual([]);

    expect(requestedPaths.filter((path) => path.includes('/api/v1/telemetry'))).toEqual([]);
    expect(requestedPaths.filter((path) => path.includes('/api/v1/admin'))).toEqual([]);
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

  it('gives Photo Highlights a distinct subtitle from Up Next in Customize Widgets modal', async () => {
    const fetchMock = vi.fn<typeof fetch>().mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      switch (url) {
        case '/api/v1/me':
          return jsonResponse({
            username: 'alex',
            displayName: 'Alex Mercer',
            email: 'alex@example.com',
            initials: 'AM',
            avatarUrl: null,
            isAdmin: false,
            canViewTelemetry: false,
            groups: ['users'],
            profileUrl: null,
            signOutUrl: '/auth/logout',
          });
        case '/api/v1/preferences':
          return jsonResponse({
            favorites: [],
            collapsedGroups: {},
            privacyMode: false,
            landingPreference: 'auto',
            widgetOrder: [],
            enabledWidgets: {},
            updatedAt: null,
          });
        case '/api/v1/services':
          return jsonResponse({ title: 'Clocktower', groups: [] });
        case '/api/v1/weather':
          return jsonResponse({
            sourceState: 'missing',
            locationName: '',
            collectedAt: '2026-12-28T22:00:00Z',
          });
        case '/api/v1/media/highlights':
          return jsonResponse({
            sourceState: 'missing',
            username: 'alex',
            collectedAt: '2026-12-28T22:00:00Z',
          });
        case '/api/v1/widgets':
          return jsonResponse({
            widgets: [
              {
                id: 'jellyfin-up-next',
                title: 'Up Next',
                type: 'http',
                template: 'media-row',
                placement: 'above-groups',
                sourceState: 'ok',
                sensitive: false,
                metrics: [],
                progress: [],
                items: [{ title: 'Andor' }],
              },
              {
                id: 'immich-memories',
                title: 'Photo Highlights',
                type: 'http',
                template: 'media-row',
                placement: 'above-groups',
                sourceState: 'ok',
                sensitive: false,
                metrics: [],
                progress: [],
                items: [{ title: 'Summer Trip' }],
              },
            ],
          });
        default:
          return jsonResponse({ code: 'not_found', message: 'Not found' }, 404);
      }
    });

    vi.stubGlobal('fetch', fetchMock);
    window.history.replaceState(null, '', '/');
    render(<App />);

    const customizeBtn = await screen.findByRole('button', { name: 'Customize widgets' });
    fireEvent.click(customizeBtn);

    expect(await screen.findByText('On This Day photo memories.')).toBeInTheDocument();
    expect(
      screen.getByText('Media shelf with thumbnails and playback progress.'),
    ).toBeInTheDocument();
  });
});
