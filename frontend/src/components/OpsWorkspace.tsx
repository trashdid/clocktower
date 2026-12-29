import {
  Activity,
  ArrowLeft,
  ArrowUpRight,
  ExternalLink,
  HardDrive,
  Package,
  ScrollText,
  Shield,
} from 'lucide-react';
import type {
  AdminShortcut,
  BackupStatusResponse,
  SecurityStatusResponse,
  TelemetryResponse,
  UpdateRefreshResponse,
  UpdatesStatusResponse,
} from '../api/types';
import {
  deriveBackupsPillStatus,
  deriveSecurityPillStatus,
  deriveUpdatesPillStatus,
  type AdminPillStatus,
} from '../utils/adminStatus';
import { safeUrl } from '../utils/url';
import { AdminBackupsPanel } from './AdminBackupsPanel';
import { AdminSecurityPanel } from './AdminSecurityPanel';
import { AdminUpdatesPanel } from './AdminUpdatesPanel';
import { StatusBadge } from './StatusBadge';
import { TelemetryBar } from './TelemetryBar';
import type { OpsTabId } from './ViewSwitcher';

export interface OpsWorkspaceProps {
  isAdmin: boolean;
  activeTab: OpsTabId;
  onSelectTab: (tab: OpsTabId) => void;
  onBackToDashboard: () => void;
  telemetry: TelemetryResponse | null;
  telemetryLoading: boolean;
  telemetryStale?: boolean;
  telemetryError?: Error | null;
  security: SecurityStatusResponse | null;
  securityLoading: boolean;
  securityStale?: boolean;
  securityError?: Error | null;
  backups: BackupStatusResponse | null;
  backupsLoading: boolean;
  backupsStale?: boolean;
  backupsError?: Error | null;
  updates: UpdatesStatusResponse | null;
  updatesLoading: boolean;
  updatesStale?: boolean;
  updatesError?: Error | null;
  shortcuts: AdminShortcut[];
  onTriggerUpdatesRefresh: () => Promise<UpdateRefreshResponse>;
}

function formatSecurityLabel(
  security: SecurityStatusResponse | null,
  status: AdminPillStatus,
): string {
  if (status === 'unknown') return 'Loading';
  if (!security || security.sourceState === 'error' || status === 'error') return 'Error';
  if (status === 'missing') return 'Missing';
  if (status === 'stale') return 'Stale';
  if (security.activeBans > 0) {
    return `${security.activeBans} ${security.activeBans === 1 ? 'ban' : 'bans'}`;
  }
  if (security.threatLevel === 'high') return 'High';
  return security.threatLevel === 'elevated' ? 'Elevated' : '0 bans';
}

function formatBackupsLabel(backups: BackupStatusResponse | null, status: AdminPillStatus): string {
  if (status === 'unknown') return 'Loading';
  if (!backups || status === 'error') return 'Error';
  if (status === 'missing') return 'Missing';
  if (status === 'stale') return 'Stale';
  return 'OK';
}

function formatUpdatesLabel(
  updates: UpdatesStatusResponse | null,
  status: AdminPillStatus,
): string {
  if (status === 'unknown') return 'Loading';
  if (!updates || status === 'error') return 'Error';
  if (status === 'missing') return 'Missing';
  if (status === 'stale') return 'Stale';
  return updates.pendingCount > 0 ? `${updates.pendingCount} pending` : 'Current';
}

function ShortcutIcon({ id }: { id: string }) {
  const normalized = id.toLowerCase();
  if (normalized.includes('metric')) {
    return <Activity className="h-3 w-3 shrink-0" aria-hidden="true" />;
  }
  if (normalized.includes('log')) {
    return <ScrollText className="h-3 w-3 shrink-0" aria-hidden="true" />;
  }
  return <ExternalLink className="h-3 w-3 shrink-0" aria-hidden="true" />;
}

export function OpsWorkspace({
  isAdmin,
  activeTab,
  onSelectTab,
  onBackToDashboard,
  telemetry,
  telemetryLoading,
  telemetryStale = false,
  telemetryError = null,
  security,
  securityLoading,
  securityStale = false,
  securityError = null,
  backups,
  backupsLoading,
  backupsStale = false,
  backupsError = null,
  updates,
  updatesLoading,
  updatesStale = false,
  updatesError = null,
  shortcuts,
  onTriggerUpdatesRefresh,
}: OpsWorkspaceProps) {
  const effectiveTab: OpsTabId = isAdmin ? activeTab : 'vitals';

  const securityStatus = deriveSecurityPillStatus(
    security,
    securityLoading,
    securityStale,
    securityError,
  );
  const backupsStatus = deriveBackupsPillStatus(
    backups,
    backupsLoading,
    backupsStale,
    backupsError,
  );
  const updatesStatus = deriveUpdatesPillStatus(
    updates,
    updatesLoading,
    updatesStale,
    updatesError,
  );

  const validShortcuts = isAdmin
    ? shortcuts
        .map((item) => ({ ...item, href: safeUrl(item.url) }))
        .filter((item): item is AdminShortcut & { href: string } => item.href !== null)
    : [];

  const telemetryStatus: AdminPillStatus =
    telemetryLoading && !telemetry
      ? 'unknown'
      : !telemetry
        ? telemetryError
          ? 'error'
          : 'missing'
        : telemetry.sourceState === 'error'
          ? 'error'
          : telemetry.sourceState === 'stale' || telemetryStale
            ? 'stale'
            : telemetry.sourceState === 'missing'
              ? 'missing'
              : telemetry.degradedReasons.length > 0
                ? 'warn'
                : 'ok';

  const telemetryLabel =
    telemetryStatus === 'unknown'
      ? 'Loading'
      : telemetryStatus === 'ok'
        ? 'Live'
        : telemetryStatus === 'warn'
          ? 'Degraded'
          : telemetryStatus === 'stale'
            ? 'Stale'
            : telemetryStatus === 'missing'
              ? 'Missing'
              : 'Error';

  return (
    <section data-ct-ops-view="" aria-label="System and Operations" className="flex flex-col gap-5">
      {/* Unified Sticky Tabular Control Bar */}
      <div
        data-ct-admin-bar={isAdmin ? '' : undefined}
        className="ct-courtyard-bar flex flex-col gap-3 py-3 xl:flex-row xl:items-center xl:justify-between"
      >
        <div
          role="tablist"
          aria-label="Operations sections"
          className="flex flex-wrap items-center gap-x-5 gap-y-2"
        >
          <button
            type="button"
            role="tab"
            id="ops-tab-vitals"
            aria-selected={effectiveTab === 'vitals'}
            aria-controls="ops-panel-vitals"
            onClick={() => onSelectTab('vitals')}
            className="ct-filter-tab inline-flex cursor-pointer items-center gap-2 pb-1.5 text-[13px] font-medium"
          >
            <Activity
              className="h-3.5 w-3.5 shrink-0"
              style={{ color: 'var(--ct-accent-primary)' }}
              aria-hidden="true"
            />
            <span>Host Vitals</span>
            <StatusBadge status={telemetryStatus} label={telemetryLabel} />
          </button>

          {isAdmin && (
            <>
              <button
                type="button"
                role="tab"
                id="ops-tab-security"
                data-ct-admin-pill="security"
                data-ct-status={securityStatus}
                aria-selected={effectiveTab === 'security'}
                aria-controls="ops-panel-security"
                onClick={() => onSelectTab('security')}
                className="ct-filter-tab inline-flex cursor-pointer items-center gap-2 pb-1.5 text-[13px] font-medium"
              >
                <Shield
                  className="h-3.5 w-3.5 shrink-0"
                  style={{ color: 'var(--ct-accent-primary)' }}
                  aria-hidden="true"
                />
                <span>Security &amp; IPS</span>
                <StatusBadge
                  status={securityStatus}
                  label={formatSecurityLabel(security, securityStatus)}
                />
              </button>

              <button
                type="button"
                role="tab"
                id="ops-tab-backups"
                data-ct-admin-pill="backups"
                data-ct-status={backupsStatus}
                aria-selected={effectiveTab === 'backups'}
                aria-controls="ops-panel-backups"
                onClick={() => onSelectTab('backups')}
                className="ct-filter-tab inline-flex cursor-pointer items-center gap-2 pb-1.5 text-[13px] font-medium"
              >
                <HardDrive
                  className="h-3.5 w-3.5 shrink-0"
                  style={{ color: 'var(--ct-accent-tertiary)' }}
                  aria-hidden="true"
                />
                <span>Backup &amp; DR</span>
                <StatusBadge
                  status={backupsStatus}
                  label={formatBackupsLabel(backups, backupsStatus)}
                />
              </button>

              <button
                type="button"
                role="tab"
                id="ops-tab-updates"
                data-ct-admin-pill="updates"
                data-ct-status={updatesStatus}
                aria-selected={effectiveTab === 'updates'}
                aria-controls="ops-panel-updates"
                onClick={() => onSelectTab('updates')}
                className="ct-filter-tab inline-flex cursor-pointer items-center gap-2 pb-1.5 text-[13px] font-medium"
              >
                <Package
                  className="h-3.5 w-3.5 shrink-0"
                  style={{ color: 'var(--ct-accent-secondary)' }}
                  aria-hidden="true"
                />
                <span>Service Updates</span>
                <StatusBadge
                  status={updatesStatus}
                  label={formatUpdatesLabel(updates, updatesStatus)}
                />
              </button>
            </>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-3">
          {validShortcuts.map((shortcut) => (
            <a
              key={shortcut.id}
              href={shortcut.href}
              target="_blank"
              rel="noopener noreferrer"
              title={shortcut.description ?? shortcut.label}
              data-ct-admin-shortcut={shortcut.id}
              className="ct-link-mono inline-flex items-center gap-1 text-[11px] font-medium no-underline"
            >
              <ShortcutIcon id={shortcut.id} />
              <span>{shortcut.label}</span>
              <ArrowUpRight className="h-3 w-3 opacity-75" aria-hidden="true" />
            </a>
          ))}

          <button
            type="button"
            onClick={onBackToDashboard}
            className="ct-btn-secondary inline-flex cursor-pointer items-center gap-1.5 px-2.5 py-1 text-xs font-medium"
          >
            <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
            <span>Dashboard</span>
          </button>
        </div>
      </div>

      {/* Active Tab Panel */}
      {effectiveTab === 'vitals' && (
        <div
          id="ops-panel-vitals"
          role="tabpanel"
          aria-labelledby="ops-tab-vitals"
          className="ct-admin-panel overflow-hidden"
        >
          <TelemetryBar
            telemetry={telemetry}
            isLoading={telemetryLoading}
            isStale={telemetryStale}
            error={telemetryError}
            layout="workspace"
          />
        </div>
      )}

      {isAdmin && effectiveTab === 'security' && (
        <div id="ops-panel-security" role="tabpanel" aria-labelledby="ops-tab-security">
          <AdminSecurityPanel
            security={security}
            isLoading={securityLoading}
            isStale={securityStale}
            error={securityError}
          />
        </div>
      )}

      {isAdmin && effectiveTab === 'backups' && (
        <div id="ops-panel-backups" role="tabpanel" aria-labelledby="ops-tab-backups">
          <AdminBackupsPanel
            backups={backups}
            isLoading={backupsLoading}
            isStale={backupsStale}
            error={backupsError}
          />
        </div>
      )}

      {isAdmin && effectiveTab === 'updates' && (
        <div id="ops-panel-updates" role="tabpanel" aria-labelledby="ops-tab-updates">
          <AdminUpdatesPanel
            updates={updates}
            isLoading={updatesLoading}
            isStale={updatesStale}
            error={updatesError}
            onTriggerRefresh={onTriggerUpdatesRefresh}
          />
        </div>
      )}
    </section>
  );
}
