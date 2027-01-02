import { act, fireEvent, render, renderHook, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api/client';
import type {
  AdminAction,
  AdminActionTriggerResponse,
  MeResponse,
  TelemetryResponse,
} from '../api/types';
import { AdminActionsPanel } from '../components/AdminActionsPanel';
import { CommandPalette } from '../components/CommandPalette';
import { OpsWorkspace } from '../components/OpsWorkspace';
import { TelemetryBar } from '../components/TelemetryBar';
import { BURST_POLL_INTERVAL_MS, useDashboardData } from '../hooks/useDashboardData';

const SAMPLE_ACTIONS: AdminAction[] = [
  {
    id: 'verify-backups',
    label: 'Verify Backups',
    description: 'Run restic backup verification drill.',
    cooldownSeconds: 30,
    confirm: true,
    adminOnly: true,
    lastTriggeredAt: null,
  },
  {
    id: 'rescan-media',
    label: 'Rescan Media Library',
    description: 'Trigger host media library rescan.',
    cooldownSeconds: 15,
    confirm: false,
    adminOnly: true,
    lastTriggeredAt: '2026-12-30T10:00:00Z',
  },
];

const ADMIN_ME: MeResponse = {
  username: 'alice',
  displayName: 'Alice Admin',
  groups: ['admins'],
  isAdmin: true,
  canViewTelemetry: true,
  initials: 'AA',
  signOutUrl: '/logout',
};

const USER_ME: MeResponse = {
  username: 'bob',
  displayName: 'Bob User',
  groups: ['media-users'],
  isAdmin: false,
  canViewTelemetry: true,
  initials: 'BU',
  signOutUrl: '/logout',
};

const BASE_TELEMETRY: TelemetryResponse = {
  sourceState: 'ok',
  collectedAt: '2026-12-30T12:00:00Z',
  cpuPercent: 22.5,
  cpuTempCelsius: 48,
  cpuTempBand: 'cool',
  memoryUsedBytes: 16 * 1024 ** 3,
  memoryTotalBytes: 64 * 1024 ** 3,
  memoryPercent: 25,
  uptimeSeconds: 3600,
  rootDisk: {
    mountPath: '/',
    usedBytes: 100 * 1024 ** 3,
    totalBytes: 500 * 1024 ** 3,
    freeBytes: 400 * 1024 ** 3,
    usedPercent: 20,
  },
  storageDisk: null,
  networkRxBytesPerSec: 1024,
  networkTxBytesPerSec: 512,
  degradedReasons: [],
};

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('Phase 11 — AdminActionsPanel', () => {
  it('triggers non-confirm action immediately and shows accepted feedback', async () => {
    const onTrigger = vi
      .fn<(id: string) => Promise<AdminActionTriggerResponse>>()
      .mockResolvedValue({
        actionId: 'rescan-media',
        status: 'accepted',
        requestedAt: '2026-12-30T12:00:00Z',
        cooldownSeconds: 15,
        message: 'Action trigger written',
      });

    render(<AdminActionsPanel actions={SAMPLE_ACTIONS} onTriggerAction={onTrigger} />);

    const rescanBtn = document.querySelector<HTMLButtonElement>(
      '[data-ct-admin-action="rescan-media"]',
    );
    expect(rescanBtn).not.toBeNull();
    fireEvent.click(rescanBtn!);

    await waitFor(() => {
      expect(onTrigger).toHaveBeenCalledWith('rescan-media');
    });
    const feedback = await screen.findByRole('status');
    expect(feedback.getAttribute('data-ct-action-feedback')).toBe('accepted');
    expect(feedback.textContent).toContain('Rescan Media Library accepted');
  });

  it('requires confirmation dialog for confirm: true actions before triggering', async () => {
    const onTrigger = vi
      .fn<(id: string) => Promise<AdminActionTriggerResponse>>()
      .mockResolvedValue({
        actionId: 'verify-backups',
        status: 'accepted',
        requestedAt: '2026-12-30T12:00:00Z',
        cooldownSeconds: 30,
        message: 'Action trigger written',
      });

    render(<AdminActionsPanel actions={SAMPLE_ACTIONS} onTriggerAction={onTrigger} />);

    const verifyBtn = document.querySelector<HTMLButtonElement>(
      '[data-ct-admin-action="verify-backups"]',
    );
    fireEvent.click(verifyBtn!);

    expect(onTrigger).not.toHaveBeenCalled();
    expect(screen.getByText('Confirm Verify Backups')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Run Action' }));
    await waitFor(() => {
      expect(onTrigger).toHaveBeenCalledWith('verify-backups');
    });
  });

  it('shows 429 cooldown feedback and Checking… state during burst-polling', async () => {
    const onTrigger = vi
      .fn<(id: string) => Promise<AdminActionTriggerResponse>>()
      .mockRejectedValue(new ApiError(429, 'cooldown_active', 'Cooldown active'));

    render(
      <AdminActionsPanel
        actions={SAMPLE_ACTIONS}
        onTriggerAction={onTrigger}
        burstActionId="verify-backups"
      />,
    );

    const verifyBtn = document.querySelector<HTMLButtonElement>(
      '[data-ct-admin-action="verify-backups"]',
    );
    expect(verifyBtn).toBeDisabled();
    expect(verifyBtn?.textContent).toContain('Checking…');

    const rescanBtn = document.querySelector<HTMLButtonElement>(
      '[data-ct-admin-action="rescan-media"]',
    );
    expect(rescanBtn).not.toBeDisabled();
    fireEvent.click(rescanBtn!);

    const feedback = await screen.findByRole('status');
    expect(feedback.getAttribute('data-ct-action-feedback')).toBe('cooldown');
    expect(feedback.textContent).toContain('Cooldown active');
  });

  it('opens confirmation dialog when triggered externally via pendingActionId', async () => {
    const onClear = vi.fn();
    const onTrigger = vi.fn<(id: string) => Promise<AdminActionTriggerResponse>>();

    render(
      <AdminActionsPanel
        actions={SAMPLE_ACTIONS}
        onTriggerAction={onTrigger}
        pendingActionId="verify-backups"
        onClearPendingAction={onClear}
      />,
    );

    await waitFor(() => {
      expect(onClear).toHaveBeenCalledTimes(1);
    });
    expect(onTrigger).not.toHaveBeenCalled();
    expect(screen.getByText('Confirm Verify Backups')).toBeInTheDocument();
  });
});

describe('Phase 11 — OpsWorkspace & CommandPalette RBAC isolation', () => {
  it('renders AdminActionsPanel for admins and hides it completely for non-admins', () => {
    const { rerender } = render(
      <OpsWorkspace
        isAdmin={false}
        activeTab="vitals"
        onSelectTab={vi.fn()}
        onBackToDashboard={vi.fn()}
        telemetry={BASE_TELEMETRY}
        telemetryLoading={false}
        security={null}
        securityLoading={false}
        backups={null}
        backupsLoading={false}
        updates={null}
        updatesLoading={false}
        shortcuts={[]}
        onTriggerUpdatesRefresh={vi.fn()}
        adminActions={SAMPLE_ACTIONS}
        onTriggerAdminAction={vi.fn()}
      />,
    );
    expect(document.querySelector('[data-ct-admin-actions]')).toBeNull();

    rerender(
      <OpsWorkspace
        isAdmin={true}
        activeTab="vitals"
        onSelectTab={vi.fn()}
        onBackToDashboard={vi.fn()}
        telemetry={BASE_TELEMETRY}
        telemetryLoading={false}
        security={null}
        securityLoading={false}
        backups={null}
        backupsLoading={false}
        updates={null}
        updatesLoading={false}
        shortcuts={[]}
        onTriggerUpdatesRefresh={vi.fn()}
        adminActions={SAMPLE_ACTIONS}
        onTriggerAdminAction={vi.fn()}
      />,
    );
    expect(document.querySelector('[data-ct-admin-actions]')).not.toBeNull();
  });

  it('shows admin actions in CommandPalette for admins and hides them for non-admins', () => {
    const onSelectAdminAction = vi.fn();
    const { rerender } = render(
      <CommandPalette
        isOpen={true}
        onClose={vi.fn()}
        groups={[]}
        me={USER_ME}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
        onRefreshNow={vi.fn()}
        adminActions={SAMPLE_ACTIONS}
        onSelectAdminAction={onSelectAdminAction}
      />,
    );
    expect(screen.queryByText('Verify Backups')).not.toBeInTheDocument();

    rerender(
      <CommandPalette
        isOpen={true}
        onClose={vi.fn()}
        groups={[]}
        me={ADMIN_ME}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
        onRefreshNow={vi.fn()}
        adminActions={SAMPLE_ACTIONS}
        onSelectAdminAction={onSelectAdminAction}
      />,
    );
    fireEvent.click(screen.getByText('Verify Backups'));
    expect(onSelectAdminAction).toHaveBeenCalledWith('verify-backups');
  });
});

describe('Phase 11 — TelemetryBar extended S.M.A.R.T. & GPU panels', () => {
  it('omits S.M.A.R.T. and GPU sections when absent or empty', () => {
    render(<TelemetryBar telemetry={BASE_TELEMETRY} isLoading={false} layout="workspace" />);
    expect(document.querySelector('[data-ct-telemetry-smart]')).toBeNull();
    expect(document.querySelector('[data-ct-telemetry-gpu]')).toBeNull();
  });

  it('renders Drive S.M.A.R.T. and iGPU/QSV panels when populated', () => {
    const extended: TelemetryResponse = {
      ...BASE_TELEMETRY,
      smartDisks: [
        {
          device: '/dev/sda',
          label: 'Storage Bay 1',
          model: 'Example HDD 8TB',
          health: 'passed',
          tempCelsius: 38,
          tempBand: 'cool',
          powerOnHours: 21480,
          wearPercent: null,
        },
        {
          device: '/dev/nvme0n1',
          label: 'System NVMe',
          model: 'Example NVMe 1TB',
          health: 'warning',
          tempCelsius: 51,
          tempBand: 'warm',
          powerOnHours: 8120,
          wearPercent: 7,
        },
      ],
      gpu: {
        label: 'Intel iGPU (QSV)',
        utilizationPercent: 12.5,
        qsvPercent: 8.0,
        tempCelsius: 52,
        tempBand: 'cool',
        powerWatts: 4.2,
      },
    };

    render(<TelemetryBar telemetry={extended} isLoading={false} layout="workspace" />);
    expect(document.querySelector('[data-ct-telemetry-smart]')).not.toBeNull();
    expect(screen.getByText('Storage Bay 1')).toBeInTheDocument();
    expect(screen.getByText('System NVMe')).toBeInTheDocument();
    expect(screen.getByText('Healthy')).toBeInTheDocument();
    expect(screen.getByText('Warning')).toBeInTheDocument();
    expect(screen.getByText('Wear 7%')).toBeInTheDocument();

    expect(document.querySelector('[data-ct-telemetry-gpu]')).not.toBeNull();
    expect(screen.getByText('Intel iGPU (QSV)')).toBeInTheDocument();
    expect(screen.getByText('12.5%')).toBeInTheDocument();
    expect(screen.getByText('8.0%')).toBeInTheDocument();
    expect(screen.getByText('4.2W')).toBeInTheDocument();
  });
});

describe('Phase 11 — useDashboardData burst-polling', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it('starts burst-polling on 202 and stops as soon as lastUpdated advances', async () => {
    let updatesVersion = 0;
    const updatesStamps = ['2026-12-30T10:00:00Z', '2026-12-30T10:00:00Z', '2026-12-30T10:05:00Z'];
    const requestedUrls: string[] = [];

    const fetchMock = vi.fn<typeof fetch>().mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      requestedUrls.push(url);
      switch (url) {
        case '/api/v1/me':
          return jsonResponse(ADMIN_ME);
        case '/api/v1/preferences':
          return jsonResponse({
            favorites: [],
            collapsedGroups: {},
            privacyMode: false,
            landingPreference: 'auto',
          });
        case '/api/v1/services':
          return jsonResponse({
            title: 'Clocktower',
            groups: [],
            updatedAt: '2026-12-30T10:00:00Z',
          });
        case '/api/v1/weather':
          return jsonResponse({ sourceState: 'ok', locationName: 'Home' });
        case '/api/v1/media/highlights':
          return jsonResponse({ sourceState: 'missing', username: 'alice' });
        case '/api/v1/widgets':
          return jsonResponse({ widgets: [] });
        case '/api/v1/admin/updates': {
          const stamp = updatesStamps[Math.min(updatesVersion, updatesStamps.length - 1)];
          updatesVersion += 1;
          return jsonResponse({
            sourceState: 'ok',
            lastUpdated: stamp,
            pendingCount: 0,
            items: [],
          });
        }
        case '/api/v1/admin/updates/refresh':
          return jsonResponse(
            {
              status: 'accepted',
              requestedAt: '2026-12-30T10:01:00Z',
              message: 'Update check trigger written',
            },
            202,
          );
        case '/api/v1/admin/actions':
          return jsonResponse({ actions: SAMPLE_ACTIONS });
        default:
          return jsonResponse({ sourceState: 'ok', shortcuts: [] });
      }
    });

    vi.stubGlobal('fetch', fetchMock);

    const { result } = renderHook(() => useDashboardData({ activeView: 'ops' }));

    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(result.current.authStatus).toBe('authenticated');
    expect(result.current.isBurstPolling).toBe(false);

    await act(async () => {
      await result.current.triggerUpdatesRefresh();
      await Promise.resolve();
    });
    expect(result.current.isBurstPolling).toBe(true);
    expect(result.current.burstActionId).toBeNull();

    // Advance one burst tick; lastUpdated advances -> burst stops automatically.
    await act(async () => {
      await vi.advanceTimersByTimeAsync(BURST_POLL_INTERVAL_MS);
      await Promise.resolve();
    });
    expect(result.current.isBurstPolling).toBe(false);

    const updatesCallsAfterStop = requestedUrls.filter((u) => u === '/api/v1/admin/updates').length;
    await act(async () => {
      await vi.advanceTimersByTimeAsync(BURST_POLL_INTERVAL_MS * 3);
    });
    expect(requestedUrls.filter((u) => u === '/api/v1/admin/updates').length).toBe(
      updatesCallsAfterStop,
    );
  });
});
