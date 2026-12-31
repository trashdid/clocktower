import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api/client';
import type {
  AdminShortcut,
  BackupStatusResponse,
  SecurityStatusResponse,
  TelemetryResponse,
  UpdateRefreshResponse,
  UpdatesStatusResponse,
} from '../api/types';
import { AdminBackupsPanel } from '../components/AdminBackupsPanel';
import { AdminSecurityPanel } from '../components/AdminSecurityPanel';
import { AdminUpdatesPanel } from '../components/AdminUpdatesPanel';
import { OpsWorkspace } from '../components/OpsWorkspace';
import { WidgetRail } from '../components/WidgetRail';
import type { WidgetId } from '../hooks/useWidgetPreferences';

const TELEMETRY_OK: TelemetryResponse = {
  sourceState: 'ok',
  collectedAt: '2026-12-29T05:00:00Z',
  cpuPercent: 22.4,
  memoryPercent: 48.0,
  memoryUsedBytes: 8 * 1024 ** 3,
  memoryTotalBytes: 16 * 1024 ** 3,
  uptimeSeconds: 86400,
  cpuTempCelsius: 44.5,
  cpuTempBand: 'cool',
  rootDisk: {
    mountPath: '/',
    usedPercent: 32,
    usedBytes: 32 * 1024 ** 3,
    totalBytes: 100 * 1024 ** 3,
    freeBytes: 68 * 1024 ** 3,
  },
  storageDisk: null,
  networkRxBytesPerSec: 4096,
  networkTxBytesPerSec: 2048,
  degradedReasons: [],
};

const SECURITY_OK: SecurityStatusResponse = {
  sourceState: 'ok',
  lastUpdated: '2026-12-29T04:55:00Z',
  threatLevel: 'low',
  activeBans: 0,
  totalBans24h: 20,
  flaggedProbes24h: 0,
  geoIpDrops24h: 118,
  jails: [
    { name: 'sshd', activeBans: 0, totalBans: 14, status: 'ok' },
    { name: 'npm-auth', activeBans: 0, totalBans: 6, status: 'ok' },
  ],
  recentEvents: [
    {
      timestamp: '2026-12-28T16:10:00Z',
      source: 'fail2ban',
      action: 'unban',
      summary: 'sshd unban 198.51.100.42',
    },
  ],
  crowdsecStatus: 'connected',
  crowdsecDecisions: 0,
};

const SECURITY_ELEVATED: SecurityStatusResponse = {
  ...SECURITY_OK,
  threatLevel: 'elevated',
  activeBans: 3,
  flaggedProbes24h: 7,
  geoIpDrops24h: 942,
  crowdsecDecisions: 4,
  jails: [
    { name: 'sshd', activeBans: 2, totalBans: 29, status: 'alert' },
    { name: 'npm-auth', activeBans: 1, totalBans: 11, status: 'alert' },
  ],
};

const BACKUPS_OK: BackupStatusResponse = {
  sourceState: 'ok',
  overallStatus: 'ok',
  lastUpdated: '2026-12-29T04:15:00Z',
  lastRunAt: '2026-12-29T03:42:18Z',
  lastVerifyAt: '2026-12-27T05:10:00Z',
  verifyStatus: 'ok',
  repositories: [
    {
      name: 'hdd-archive',
      tier: 'HDD',
      sizeBytes: 4294967296000,
      snapshotCount: 42,
      lastSnapshotAt: '2026-12-27T05:10:00Z',
      status: 'ok',
    },
    {
      name: 'nvme-fast',
      tier: 'NVMe',
      sizeBytes: 312458870784,
      snapshotCount: 30,
      lastSnapshotAt: '2026-12-27T04:45:00Z',
      status: 'ok',
    },
  ],
  errors: [],
};

const UPDATES_PENDING: UpdatesStatusResponse = {
  sourceState: 'ok',
  lastUpdated: '2026-12-29T04:45:00Z',
  pendingCount: 2,
  items: [
    {
      name: 'jellyfin',
      currentVersion: '10.10.2',
      latestVersion: '10.10.3',
      pinned: true,
      releaseUrl: 'https://github.com/jellyfin/jellyfin/releases/tag/v10.10.3',
      notes: 'Bugfix release addressing subtitle transcode fallback.',
    },
    {
      name: 'streamystats',
      currentVersion: 'latest',
      latestVersion: 'unpinned',
      pinned: false,
      releaseUrl: 'javascript:alert(1)',
      notes: 'Container uses unpinned :latest tag; consider pinning a release tag.',
    },
  ],
};

const SHORTCUTS: AdminShortcut[] = [
  {
    id: 'metrics',
    label: 'Host Metrics',
    description: 'Server performance',
    url: 'https://metrics.home.example.test',
  },
  {
    id: 'logs',
    label: 'Container Logs',
    description: 'Live logs',
    url: 'https://logs.home.example.test',
  },
  {
    id: 'unsafe',
    label: 'Blocked JS Link',
    description: 'Should be filtered out',
    url: 'javascript:alert(1)',
  },
];

describe('components/OpsWorkspace', () => {
  it('renders merged Host Vitals + Admin Ops tabs, summary pills, and filtered shortcuts for admins', () => {
    const onSelectTab = vi.fn();
    const onBackToDashboard = vi.fn();

    render(
      <OpsWorkspace
        isAdmin
        activeTab="vitals"
        onSelectTab={onSelectTab}
        onBackToDashboard={onBackToDashboard}
        telemetry={TELEMETRY_OK}
        telemetryLoading={false}
        security={SECURITY_OK}
        securityLoading={false}
        backups={BACKUPS_OK}
        backupsLoading={false}
        updates={UPDATES_PENDING}
        updatesLoading={false}
        shortcuts={SHORTCUTS}
        onTriggerUpdatesRefresh={vi.fn()}
      />,
    );

    expect(document.querySelector('[data-ct-ops-view]')).not.toBeNull();
    expect(document.querySelector('[data-ct-telemetry-bar]')).not.toBeNull();
    expect(document.querySelector('[data-ct-admin-bar]')).not.toBeNull();

    const secPill = document.querySelector('[data-ct-admin-pill="security"]') as HTMLButtonElement;
    const bkpPill = document.querySelector('[data-ct-admin-pill="backups"]') as HTMLButtonElement;
    const updPill = document.querySelector('[data-ct-admin-pill="updates"]') as HTMLButtonElement;

    expect(secPill).toHaveAttribute('data-ct-status', 'ok');
    expect(secPill).toHaveTextContent('0 bans');
    expect(bkpPill).toHaveAttribute('data-ct-status', 'ok');
    expect(bkpPill).toHaveTextContent('OK');
    expect(updPill).toHaveAttribute('data-ct-status', 'warn');
    expect(updPill).toHaveTextContent('2 pending');

    fireEvent.click(secPill);
    fireEvent.click(bkpPill);
    fireEvent.click(updPill);
    expect(onSelectTab).toHaveBeenNthCalledWith(1, 'security');
    expect(onSelectTab).toHaveBeenNthCalledWith(2, 'backups');
    expect(onSelectTab).toHaveBeenNthCalledWith(3, 'updates');

    expect(screen.getByRole('link', { name: /Host Metrics/i })).toHaveAttribute(
      'href',
      'https://metrics.home.example.test',
    );
    expect(screen.getByRole('link', { name: /Container Logs/i })).toHaveAttribute(
      'href',
      'https://logs.home.example.test',
    );
    expect(screen.queryByRole('link', { name: /Blocked JS Link/i })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: /Return to Back/i }));
    expect(onBackToDashboard).toHaveBeenCalledTimes(1);
  });

  it('renders high-threat security as warn with ban count instead of Error, reserving Error for sourceState=error', () => {
    const highThreat: SecurityStatusResponse = {
      ...SECURITY_ELEVATED,
      sourceState: 'ok',
      threatLevel: 'high',
      activeBans: 336,
    };
    const { rerender } = render(
      <OpsWorkspace
        isAdmin
        activeTab="security"
        onSelectTab={vi.fn()}
        onBackToDashboard={vi.fn()}
        telemetry={TELEMETRY_OK}
        telemetryLoading={false}
        security={highThreat}
        securityLoading={false}
        backups={BACKUPS_OK}
        backupsLoading={false}
        updates={UPDATES_PENDING}
        updatesLoading={false}
        shortcuts={SHORTCUTS}
        onTriggerUpdatesRefresh={vi.fn()}
      />,
    );

    const secPill = document.querySelector('[data-ct-admin-pill="security"]') as HTMLButtonElement;
    expect(secPill).toHaveAttribute('data-ct-status', 'warn');
    expect(secPill).toHaveTextContent('336 bans');
    expect(secPill).not.toHaveTextContent('Error');

    rerender(
      <OpsWorkspace
        isAdmin
        activeTab="security"
        onSelectTab={vi.fn()}
        onBackToDashboard={vi.fn()}
        telemetry={TELEMETRY_OK}
        telemetryLoading={false}
        security={{ ...highThreat, activeBans: 0 }}
        securityLoading={false}
        backups={BACKUPS_OK}
        backupsLoading={false}
        updates={UPDATES_PENDING}
        updatesLoading={false}
        shortcuts={SHORTCUTS}
        onTriggerUpdatesRefresh={vi.fn()}
      />,
    );
    expect(secPill).toHaveAttribute('data-ct-status', 'warn');
    expect(secPill).toHaveTextContent('High');

    rerender(
      <OpsWorkspace
        isAdmin
        activeTab="security"
        onSelectTab={vi.fn()}
        onBackToDashboard={vi.fn()}
        telemetry={TELEMETRY_OK}
        telemetryLoading={false}
        security={{ ...highThreat, sourceState: 'error', threatLevel: 'unknown', activeBans: 0 }}
        securityLoading={false}
        backups={BACKUPS_OK}
        backupsLoading={false}
        updates={UPDATES_PENDING}
        updatesLoading={false}
        shortcuts={SHORTCUTS}
        onTriggerUpdatesRefresh={vi.fn()}
      />,
    );
    expect(secPill).toHaveAttribute('data-ct-status', 'error');
    expect(secPill).toHaveTextContent('Error');
  });

  it('renders Host Vitals tab only with zero admin DOM hooks for telemetry-group non-admins', () => {
    render(
      <OpsWorkspace
        isAdmin={false}
        activeTab="security"
        onSelectTab={vi.fn()}
        onBackToDashboard={vi.fn()}
        telemetry={TELEMETRY_OK}
        telemetryLoading={false}
        security={SECURITY_OK}
        securityLoading={false}
        backups={BACKUPS_OK}
        backupsLoading={false}
        updates={UPDATES_PENDING}
        updatesLoading={false}
        shortcuts={SHORTCUTS}
        onTriggerUpdatesRefresh={vi.fn()}
      />,
    );

    expect(document.querySelector('[data-ct-telemetry-bar]')).not.toBeNull();
    expect(document.querySelector('[data-ct-admin-bar]')).toBeNull();
    expect(document.querySelector('[data-ct-admin-pill]')).toBeNull();
    expect(document.querySelector('[data-ct-admin-shortcut]')).toBeNull();
    expect(screen.queryByRole('tab', { name: /Security & IPS/i })).toBeNull();
    expect(screen.queryByRole('tab', { name: /Backup & DR/i })).toBeNull();
    expect(screen.queryByRole('tab', { name: /Service Updates/i })).toBeNull();
  });
});

describe('components/AdminSecurityPanel', () => {
  it('renders Fail2Ban jails, CrowdSec status, GeoIP2 drops, and recent ban history', () => {
    render(<AdminSecurityPanel security={SECURITY_ELEVATED} isLoading={false} />);

    expect(document.querySelector('[data-ct-admin-panel="security"]')).not.toBeNull();
    expect(screen.getByText('Threat: Elevated')).toBeInTheDocument();
    expect(screen.getByText('942')).toBeInTheDocument();
    expect(screen.getByText('connected')).toBeInTheDocument();
    expect(screen.getByText('sshd')).toBeInTheDocument();
    expect(screen.getByText('npm-auth')).toBeInTheDocument();
    expect(screen.getByText('sshd unban 198.51.100.42')).toBeInTheDocument();
  });

  it('renders degraded/error states cleanly without misleading zeroed metrics', () => {
    const { rerender } = render(
      <AdminSecurityPanel
        security={{
          sourceState: 'error',
          threatLevel: 'unknown',
          activeBans: 0,
          totalBans24h: 0,
          flaggedProbes24h: 0,
          geoIpDrops24h: 0,
          jails: [],
          recentEvents: [],
          crowdsecDecisions: 0,
          degradedReason: 'security status data could not be parsed',
        }}
        isLoading={false}
      />,
    );

    expect(screen.getByText(/security status data could not be parsed/i)).toBeInTheDocument();
    expect(screen.queryByText('No Fail2Ban jails reported.')).toBeNull();
    expect(screen.queryByText('No recent security events recorded.')).toBeNull();
    expect(screen.queryByText('Active Bans')).toBeNull();

    rerender(
      <AdminSecurityPanel
        security={null}
        isLoading={false}
        error={new Error('Endpoint unreachable')}
      />,
    );
    expect(screen.getByRole('alert')).toHaveTextContent('Endpoint unreachable');
  });

  it('renders optional CrowdSec blocklist/edge drops and GeoIP2 allowed countries', () => {
    render(
      <AdminSecurityPanel
        security={{
          ...SECURITY_ELEVATED,
          crowdsecBlocklistCount: 15248,
          crowdsecEdgeDrops: 39,
          geoIpAllowedCountries: ['US', 'CA'],
          geoIpAllowLan: true,
          geoIpDroppedCountries: [
            { country: 'RU', count: 42 },
            { country: 'CN', count: 17 },
            { country: 'NL' },
          ],
          jails: [
            { name: 'sshd', activeBans: 2, totalBans: 29, status: 'alert' },
            { name: 'npm-auth', activeBans: 1, totalBans: 11, currentlyFailed: 4, status: 'alert' },
          ],
        }}
        isLoading={false}
      />,
    );

    expect(screen.getByText('15,248')).toBeInTheDocument();
    expect(screen.getByText('39')).toBeInTheDocument();
    expect(screen.getByText('Allowed: US, CA + LAN')).toBeInTheDocument();
    expect(screen.getByText('RU')).toBeInTheDocument();
    expect(screen.getByText('42')).toBeInTheDocument();
    expect(screen.getByText('CN')).toBeInTheDocument();
    expect(screen.getByText('NL')).toBeInTheDocument();
    expect(screen.getByText(/Failed:/)).toHaveTextContent('Failed: 4');
  });
});

describe('components/AdminBackupsPanel', () => {
  it('renders HDD & NVMe repositories, sizes, snapshots, and error lists', () => {
    const { rerender } = render(<AdminBackupsPanel backups={BACKUPS_OK} isLoading={false} />);

    expect(document.querySelector('[data-ct-admin-panel="backups"]')).not.toBeNull();
    expect(screen.getByText('hdd-archive')).toBeInTheDocument();
    expect(screen.getByText('HDD')).toBeInTheDocument();
    expect(screen.getByText('nvme-fast')).toBeInTheDocument();
    expect(screen.getByText('NVMe')).toBeInTheDocument();

    rerender(
      <AdminBackupsPanel
        backups={{
          ...BACKUPS_OK,
          sourceState: 'error',
          overallStatus: 'error',
          verifyStatus: 'failed',
          errors: [
            'restic snapshot failed for repository hdd-archive: target volume busy',
            'weekly integrity check reported 1 missing pack file',
          ],
          degradedReason: 'backup or verification error reported',
        }}
        isLoading={false}
      />,
    );

    expect(screen.getByText(/backup or verification error reported/i)).toBeInTheDocument();
    expect(screen.getByText(/Backup Errors \(2\)/i)).toBeInTheDocument();
    expect(screen.queryByText('Repositories (2)')).toBeNull();
  });

  it('renders optional backup durationSeconds when present', () => {
    render(
      <AdminBackupsPanel backups={{ ...BACKUPS_OK, durationSeconds: 44 }} isLoading={false} />,
    );
    expect(screen.getByText('(44s)')).toBeInTheDocument();
  });

  it('distinguishes lastSnapshotAt from lastVerifyAt, hides omitted snapshotCount, and shows dynamic IEC totals', () => {
    render(
      <AdminBackupsPanel
        backups={{
          ...BACKUPS_OK,
          repositories: [
            {
              name: 'tier1-hdd',
              tier: 'HDD',
              sizeBytes: 50 * 1024 ** 3,
              snapshotCount: null,
              lastSnapshotAt: null,
              lastVerifyAt: '2026-12-27T05:10:00Z',
              status: 'ok',
            },
            {
              name: 'tier2-hdd',
              tier: 'HDD',
              sizeBytes: 7.2 * 1024 ** 3,
              snapshotCount: null,
              lastSnapshotAt: null,
              lastVerifyAt: null,
              status: 'ok',
            },
            {
              name: 'tier1-nvme',
              tier: 'NVMe',
              sizeBytes: 1.3 * 1024 ** 3,
              snapshotCount: 12,
              lastSnapshotAt: '2026-12-28T22:00:00Z',
              lastVerifyAt: '2026-12-27T05:10:00Z',
              status: 'ok',
            },
          ],
        }}
        isLoading={false}
      />,
    );

    expect(screen.getByText(/Total:/)).toBeInTheDocument();
    expect(screen.getByText('58.5 GiB')).toBeInTheDocument();
    expect(screen.getByText(/HDD: 57\.2 GiB · NVMe: 1\.3 GiB/)).toBeInTheDocument();
    expect(screen.getByText(/Last verified:/)).toBeInTheDocument();
    expect(screen.getByText(/Last snapshot:/)).toBeInTheDocument();
    expect(screen.getAllByText('Snapshots')).toHaveLength(1);
    expect(screen.getByText('12')).toBeInTheDocument();
  });
});

describe('components/AdminUpdatesPanel', () => {
  it('renders outdated/unpinned items with safe release links and handles 202, 429 cooldown, and 500 Refresh Now states', async () => {
    const acceptedResp: UpdateRefreshResponse = {
      status: 'accepted',
      requestedAt: '2026-12-29T05:00:00Z',
      message: 'Update check trigger written',
    };

    const onTriggerRefresh = vi
      .fn<() => Promise<UpdateRefreshResponse>>()
      .mockResolvedValueOnce(acceptedResp)
      .mockRejectedValueOnce(
        new ApiError(
          429,
          'cooldown_active',
          'Update check refresh cooldown is active; please wait before retrying',
        ),
      )
      .mockRejectedValueOnce(new ApiError(500, 'trigger_write_failed', 'Failed to write trigger'));

    render(
      <AdminUpdatesPanel
        updates={UPDATES_PENDING}
        isLoading={false}
        onTriggerRefresh={onTriggerRefresh}
      />,
    );

    expect(document.querySelector('[data-ct-admin-panel="updates"]')).not.toBeNull();
    expect(screen.getByText('jellyfin')).toBeInTheDocument();
    expect(screen.getByText('Pinned')).toBeInTheDocument();
    expect(screen.getByText('streamystats')).toBeInTheDocument();
    expect(screen.getByText('Unpinned (latest)')).toBeInTheDocument();

    const releaseLinks = screen.getAllByRole('link', { name: /Release/i });
    expect(releaseLinks).toHaveLength(1);
    expect(releaseLinks[0]).toHaveAttribute(
      'href',
      'https://github.com/jellyfin/jellyfin/releases/tag/v10.10.3',
    );

    const refreshBtn = screen.getByRole('button', { name: /Refresh Now/i });

    fireEvent.click(refreshBtn);
    await waitFor(() => {
      const banner = document.querySelector('[data-ct-refresh-feedback="accepted"]');
      expect(banner).not.toBeNull();
      expect(banner).toHaveTextContent('Update check trigger written');
    });

    fireEvent.click(refreshBtn);
    await waitFor(() => {
      const banner = document.querySelector('[data-ct-refresh-feedback="cooldown"]');
      expect(banner).not.toBeNull();
      expect(banner).toHaveTextContent('cooldown is active');
    });

    fireEvent.click(refreshBtn);
    await waitFor(() => {
      const banner = document.querySelector('[data-ct-refresh-feedback="error"]');
      expect(banner).not.toBeNull();
      expect(banner).toHaveTextContent('Failed to write trigger');
    });

    expect(onTriggerRefresh).toHaveBeenCalledTimes(3);
  });

  it('renders calm up-to-date state and derived Unpinned / skipped breakdown when counts differ', () => {
    render(
      <AdminUpdatesPanel
        updates={{
          sourceState: 'ok',
          lastUpdated: '2026-12-29T05:00:00Z',
          pendingCount: 0,
          totalChecked: 57,
          upToDateCount: 54,
          items: [],
        }}
        isLoading={false}
        onTriggerRefresh={vi.fn()}
      />,
    );

    expect(screen.getByText('All pinned services are up to date.')).toBeInTheDocument();
    expect(screen.getByText('54')).toBeInTheDocument();
    expect(screen.getByText(/Unpinned \/ skipped:/)).toHaveTextContent('Unpinned / skipped: 3');
    expect(screen.getByText('57')).toBeInTheDocument();
  });

  it('renders Unpinned (latest) badge cleanly without duplicate severity pill while preserving pinned severity pills', () => {
    render(
      <AdminUpdatesPanel
        updates={{
          sourceState: 'ok',
          lastUpdated: '2026-12-29T05:00:00Z',
          pendingCount: 2,
          items: [
            {
              name: 'firefly',
              currentVersion: '6.7.24',
              latestVersion: '6.7.25',
              pinned: true,
              severity: 'patch',
            },
            {
              name: 'app-floating',
              currentVersion: 'latest',
              latestVersion: 'latest (current)',
              pinned: false,
              severity: 'unpinned',
              notes: 'Other',
            },
          ],
        }}
        isLoading={false}
        onTriggerRefresh={vi.fn()}
      />,
    );

    expect(screen.getByText('Pinned')).toBeInTheDocument();
    expect(screen.getByText('patch')).toBeInTheDocument();
    expect(screen.getByText('Unpinned (latest)')).toBeInTheDocument();
    expect(screen.queryByText(/^unpinned$/i)).toBeNull();
    expect(screen.getByText('Other')).toBeInTheDocument();
  });

  it('suppresses up-to-date message when sourceState is error or missing', () => {
    render(
      <AdminUpdatesPanel
        updates={{
          sourceState: 'error',
          pendingCount: 0,
          items: [],
          degradedReason: 'updates status missing required generatedAt timestamp',
        }}
        isLoading={false}
        onTriggerRefresh={vi.fn()}
      />,
    );

    expect(
      screen.getByText(/updates status missing required generatedAt timestamp/i),
    ).toBeInTheDocument();
    expect(screen.queryByText('All pinned services are up to date.')).toBeNull();
  });
});

describe('components/WidgetRail', () => {
  it('supports toggling, reordering, and resetting widgets via the Customize dialog', () => {
    const onToggleWidget = vi.fn();
    const onMoveWidget = vi.fn();
    const onResetWidgets = vi.fn();
    const order: WidgetId[] = ['weather', 'media'];

    render(
      <WidgetRail
        widgetOrder={order}
        enabledWidgets={{ weather: true, media: false }}
        onToggleWidget={onToggleWidget}
        onMoveWidget={onMoveWidget}
        onResetWidgets={onResetWidgets}
        renderWidget={(id) => <div>widget:{id}</div>}
      />,
    );

    expect(screen.getByText('widget:weather')).toBeInTheDocument();
    expect(screen.queryByText('widget:media')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Customize sidebar widgets' }));
    expect(document.querySelector('[data-ct-widget-customize-modal]')).not.toBeNull();

    fireEvent.click(screen.getByRole('checkbox', { name: 'Show Personal Media widget' }));
    expect(onToggleWidget).toHaveBeenCalledWith('media');

    fireEvent.click(screen.getByRole('button', { name: 'Move Weather down' }));
    expect(onMoveWidget).toHaveBeenCalledWith('weather', 'down');

    fireEvent.click(screen.getByRole('button', { name: /Reset defaults/i }));
    expect(onResetWidgets).toHaveBeenCalledTimes(1);
  });
});
