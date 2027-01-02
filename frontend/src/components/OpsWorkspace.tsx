import {
  Activity,
  ArrowLeft,
  ArrowUpRight,
  ChevronDown,
  ExternalLink,
  HardDrive,
  Package,
  ScrollText,
  Shield,
  Wrench,
} from 'lucide-react';
import type {
  AdminAction,
  AdminActionTriggerResponse,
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
import type { OpsTabId } from '../utils/routes';
import { safeUrl } from '../utils/url';
import { AdminActionsPanel } from './AdminActionsPanel';
import { AdminBackupsPanel } from './AdminBackupsPanel';
import { AdminSecurityPanel } from './AdminSecurityPanel';
import { AdminUpdatesPanel } from './AdminUpdatesPanel';
import { StatusBadge } from './StatusBadge';
import { TelemetryBar } from './TelemetryBar';
import { Button, Menu, MenuContent, MenuItem, MenuTrigger } from './ui';

export interface OpsWorkspaceProps {
  isAdmin: boolean;
  activeTab: OpsTabId;
  onSelectTab: (tab: OpsTabId) => void;
  onBackToDashboard: () => void;
  backLabel?: string;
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
  isUpdatesBurstPolling?: boolean;
  adminActions?: AdminAction[];
  onTriggerAdminAction?: (id: string) => Promise<AdminActionTriggerResponse>;
  burstActionId?: string | null;
  pendingActionId?: string | null;
  onClearPendingAction?: () => void;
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
    return <Activity className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />;
  }
  if (normalized.includes('log')) {
    return <ScrollText className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />;
  }
  return <ExternalLink className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />;
}

export function OpsWorkspace({
  isAdmin,
  activeTab,
  onSelectTab,
  onBackToDashboard,
  backLabel = 'Back',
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
  isUpdatesBurstPolling = false,
  adminActions = [],
  onTriggerAdminAction,
  burstActionId = null,
  pendingActionId = null,
  onClearPendingAction,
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

  const effectiveTelemetryReasons = (telemetry?.degradedReasons ?? []).filter(
    (reason) => reason.trim().toLowerCase() !== 'network throughput awaiting baseline',
  );
  const onlyWarmupBaseline =
    telemetry != null &&
    telemetry.degradedReasons.length > 0 &&
    effectiveTelemetryReasons.length === 0;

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
            : telemetry.sourceState === 'missing' && !onlyWarmupBaseline
              ? 'missing'
              : effectiveTelemetryReasons.length > 0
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
      {/* Single-Row Sticky Tabular Control Bar */}
      <div
        data-ct-admin-bar={isAdmin ? '' : undefined}
        className="ct-courtyard-bar flex flex-nowrap items-center justify-between gap-2 py-2 lg:gap-3"
      >
        <Button
          variant="secondary"
          size="sm"
          onClick={onBackToDashboard}
          aria-label={`Return to ${backLabel}`}
          className="shrink-0"
        >
          <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
          <span className="hidden sm:inline">{backLabel}</span>
        </Button>

        <div
          role="tablist"
          aria-label="Operations sections"
          className="ct-scroll-strip flex min-w-0 flex-1 flex-nowrap items-center gap-x-2.5 overflow-x-auto lg:gap-x-3.5"
        >
          <button
            type="button"
            role="tab"
            id="ops-tab-vitals"
            aria-selected={effectiveTab === 'vitals'}
            aria-controls="ops-panel-vitals"
            onClick={() => onSelectTab('vitals')}
            className="ct-filter-tab inline-flex min-h-11 shrink-0 cursor-pointer items-center gap-1.5 px-0.5 text-[13px] font-medium whitespace-nowrap lg:min-h-9"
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
                className="ct-filter-tab inline-flex min-h-11 shrink-0 cursor-pointer items-center gap-1.5 px-0.5 text-[13px] font-medium whitespace-nowrap lg:min-h-9"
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
                className="ct-filter-tab inline-flex min-h-11 shrink-0 cursor-pointer items-center gap-1.5 px-0.5 text-[13px] font-medium whitespace-nowrap lg:min-h-9"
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
                className="ct-filter-tab inline-flex min-h-11 shrink-0 cursor-pointer items-center gap-1.5 px-0.5 text-[13px] font-medium whitespace-nowrap lg:min-h-9"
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

        {validShortcuts.length > 0 && (
          <div className="flex shrink-0 items-center">
            {/* Inline links strictly at >=1400px */}
            <div className="ct-ops-shortcuts-inline items-center gap-1">
              {validShortcuts.map((shortcut) => (
                <a
                  key={shortcut.id}
                  href={shortcut.href}
                  target="_blank"
                  rel="noopener noreferrer"
                  title={shortcut.description ?? shortcut.label}
                  data-ct-admin-shortcut={shortcut.id}
                  className="ct-link-mono inline-flex min-h-9 items-center gap-1 rounded-[var(--ct-radius-sm)] px-2 text-[11px] font-medium whitespace-nowrap no-underline"
                >
                  <ShortcutIcon id={shortcut.id} />
                  <span>{shortcut.label}</span>
                  <ArrowUpRight className="h-3 w-3 opacity-75" aria-hidden="true" />
                </a>
              ))}
            </div>

            {/* Compact "Tools ▾" dropdown below 1400px */}
            <div className="ct-ops-shortcuts-menu items-center">
              <Menu>
                <MenuTrigger asChild>
                  <Button
                    variant="secondary"
                    size="sm"
                    data-ct-ops-tools-menu=""
                    aria-label="External admin tools"
                  >
                    <Wrench className="h-3.5 w-3.5" aria-hidden="true" />
                    <span className="hidden sm:inline">Tools</span>
                    <ChevronDown className="h-3.5 w-3.5 opacity-75" aria-hidden="true" />
                  </Button>
                </MenuTrigger>
                <MenuContent align="end">
                  {validShortcuts.map((shortcut) => (
                    <MenuItem key={shortcut.id} asChild>
                      <a
                        href={shortcut.href}
                        target="_blank"
                        rel="noopener noreferrer"
                        title={shortcut.description ?? shortcut.label}
                        data-ct-admin-shortcut={shortcut.id}
                        className="justify-between no-underline"
                        style={{ color: 'var(--ct-text-primary)' }}
                      >
                        <span className="inline-flex min-w-0 items-center gap-2">
                          <ShortcutIcon id={shortcut.id} />
                          <span className="truncate">{shortcut.label}</span>
                        </span>
                        <ArrowUpRight className="h-3 w-3 shrink-0 opacity-75" aria-hidden="true" />
                      </a>
                    </MenuItem>
                  ))}
                </MenuContent>
              </Menu>
            </div>
          </div>
        )}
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
            isBurstPolling={isUpdatesBurstPolling}
            onTriggerRefresh={onTriggerUpdatesRefresh}
          />
        </div>
      )}

      {isAdmin && onTriggerAdminAction && adminActions.length > 0 && (
        <AdminActionsPanel
          actions={adminActions}
          onTriggerAction={onTriggerAdminAction}
          burstActionId={burstActionId}
          pendingActionId={pendingActionId}
          onClearPendingAction={onClearPendingAction}
        />
      )}
    </section>
  );
}
