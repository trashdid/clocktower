import { AlertTriangle, HardDrive } from 'lucide-react';
import type { BackupStatusResponse } from '../api/types';
import { deriveBackupsPillStatus } from '../utils/adminStatus';
import { formatBytes, formatDateTime } from '../utils/formatters';
import { StatusBadge } from './StatusBadge';

export interface AdminBackupsPanelProps {
  backups: BackupStatusResponse | null;
  isLoading: boolean;
  isStale?: boolean;
  error?: Error | null;
}

function mapVerifyBadgeStatus(verifyStatus: BackupStatusResponse['verifyStatus']): string {
  switch (verifyStatus) {
    case 'ok':
      return 'ok';
    case 'stale':
      return 'stale';
    case 'failed':
      return 'error';
    default:
      return 'unknown';
  }
}

export function AdminBackupsPanel({
  backups,
  isLoading,
  isStale = false,
  error = null,
}: AdminBackupsPanelProps) {
  const pillStatus = deriveBackupsPillStatus(backups, isLoading, isStale, error);
  const degradedMessage =
    backups?.degradedReason ??
    error?.message ??
    (isStale ? 'Showing cached backup snapshot; background refresh failed.' : null);

  return (
    <section
      data-ct-admin-panel="backups"
      aria-label="Backup & DR details"
      className="flex flex-col gap-4"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <span
            style={{ color: 'var(--ct-accent-tertiary)' }}
            className="ct-icon-pedestal flex h-8 w-8 shrink-0 items-center justify-center"
            aria-hidden="true"
          >
            <HardDrive className="h-4 w-4" />
          </span>
          <div>
            <div className="flex flex-wrap items-center gap-2.5">
              <h2
                style={{ color: 'var(--ct-text-primary)' }}
                className="text-base leading-tight font-semibold"
              >
                Backup &amp; DR
              </h2>
              <StatusBadge
                status={pillStatus}
                label={backups ? backups.overallStatus.toUpperCase() : undefined}
              />
            </div>
            <p style={{ color: 'var(--ct-text-muted)' }} className="mt-0.5 text-xs">
              Nightly cross-drive Restic snapshots, HDD &amp; NVMe repository status, and weekly
              integrity verify drill.
            </p>
          </div>
        </div>

        <span data-ct-mono="" style={{ color: 'var(--ct-text-muted)' }} className="text-[11px]">
          {backups?.lastUpdated
            ? `Updated ${formatDateTime(backups.lastUpdated)}`
            : 'Timestamp unavailable'}
        </span>
      </div>

      {isLoading && !backups ? (
        <div className="flex flex-col gap-3">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            {Array.from({ length: 3 }, (_, idx) => (
              <div key={idx} className="ct-admin-panel flex flex-col gap-1.5 p-3.5">
                <div className="ct-skeleton h-2.5 w-20" />
                <div className="ct-skeleton h-4 w-24" />
              </div>
            ))}
          </div>
          <div className="ct-skeleton h-24 w-full" />
        </div>
      ) : !backups ? (
        <div
          role="alert"
          className="ct-admin-alert ct-admin-alert-error flex items-start gap-2.5 p-3.5 text-xs"
        >
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{error?.message ?? 'Backup & DR status is currently unavailable.'}</span>
        </div>
      ) : backups.sourceState === 'error' || backups.sourceState === 'missing' ? (
        <div className="flex flex-col gap-3">
          <div
            role="status"
            className={`ct-admin-alert flex items-start gap-2.5 p-3 text-xs ${
              backups.sourceState === 'error' || backups.overallStatus === 'error'
                ? 'ct-admin-alert-error'
                : 'ct-admin-alert-warn'
            }`.trim()}
          >
            <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
            <div className="min-w-0">
              <span className="font-medium capitalize">{backups.sourceState} state: </span>
              <span>{degradedMessage ?? 'Backup status data is unavailable.'}</span>
            </div>
          </div>

          {backups.errors.length > 0 && (
            <div className="flex flex-col gap-2">
              <h3
                data-ct-mono=""
                style={{ color: 'var(--ct-status-error)' }}
                className="text-[11.5px] font-medium tracking-[0.12em] uppercase"
              >
                Backup Errors ({backups.errors.length})
              </h3>
              <ul className="ct-admin-alert ct-admin-alert-error flex flex-col gap-1.5 p-3.5 text-xs">
                {backups.errors.map((errText, idx) => (
                  <li key={idx} className="leading-relaxed">
                    {errText}
                  </li>
                ))}
              </ul>
            </div>
          )}
        </div>
      ) : (
        <>
          {(backups.sourceState !== 'ok' || isStale || degradedMessage) && (
            <div
              role="status"
              className="ct-admin-alert ct-admin-alert-warn flex items-start gap-2.5 p-3 text-xs"
            >
              <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
              <div className="min-w-0">
                <span className="font-medium capitalize">{backups.sourceState} state: </span>
                <span>{degradedMessage ?? 'Backup status requires attention.'}</span>
              </div>
            </div>
          )}

          {/* Nightly Run & Weekly Verify Summary */}
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <div className="ct-admin-panel flex flex-col gap-1.5 p-3.5">
              <span
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="text-[11px] tracking-[0.06em] uppercase"
              >
                Nightly Restic
              </span>
              <StatusBadge status={backups.overallStatus} label={backups.overallStatus} />
            </div>

            <div className="ct-admin-panel flex flex-col gap-1.5 p-3.5">
              <span
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="text-[11px] tracking-[0.06em] uppercase"
              >
                Last Run
              </span>
              <div className="flex items-baseline justify-between gap-2">
                <span
                  data-ct-mono=""
                  style={{ color: 'var(--ct-text-primary)' }}
                  className="text-xs font-medium"
                >
                  {formatDateTime(backups.lastRunAt)}
                </span>
                {backups.durationSeconds != null && (
                  <span
                    data-ct-mono=""
                    style={{ color: 'var(--ct-text-muted)' }}
                    className="text-[11px]"
                  >
                    ({backups.durationSeconds}s)
                  </span>
                )}
              </div>
            </div>

            <div className="ct-admin-panel flex flex-col gap-1.5 p-3.5">
              <span
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="text-[11px] tracking-[0.06em] uppercase"
              >
                Weekly Verify Drill
              </span>
              <div className="flex items-center justify-between gap-2">
                <StatusBadge
                  status={mapVerifyBadgeStatus(backups.verifyStatus)}
                  label={backups.verifyStatus}
                />
                <span
                  data-ct-mono=""
                  style={{ color: 'var(--ct-text-muted)' }}
                  className="text-[11px]"
                >
                  {formatDateTime(backups.lastVerifyAt)}
                </span>
              </div>
            </div>
          </div>

          {/* Reported Errors */}
          {backups.errors.length > 0 && (
            <div className="flex flex-col gap-2">
              <h3
                data-ct-mono=""
                style={{ color: 'var(--ct-status-error)' }}
                className="text-[11.5px] font-medium tracking-[0.12em] uppercase"
              >
                Backup Errors ({backups.errors.length})
              </h3>
              <ul className="ct-admin-alert ct-admin-alert-error flex flex-col gap-1.5 p-3.5 text-xs">
                {backups.errors.map((errText, idx) => (
                  <li key={idx} className="leading-relaxed">
                    {errText}
                  </li>
                ))}
              </ul>
            </div>
          )}

          {/* Restic Repositories */}
          <div className="flex flex-col gap-2">
            {(() => {
              const totalBytes = backups.repositories.reduce(
                (sum, repo) => sum + (Number.isFinite(repo.sizeBytes) ? repo.sizeBytes : 0),
                0,
              );
              const tierTotals = new Map<string, number>();
              for (const repo of backups.repositories) {
                const tier = repo.tier.trim();
                if (!tier) continue;
                tierTotals.set(
                  tier,
                  (tierTotals.get(tier) ?? 0) +
                    (Number.isFinite(repo.sizeBytes) ? repo.sizeBytes : 0),
                );
              }
              const tierEntries = Array.from(tierTotals.entries());
              return (
                <div className="flex flex-wrap items-baseline justify-between gap-2">
                  <h3
                    data-ct-mono=""
                    style={{ color: 'var(--ct-text-muted)' }}
                    className="text-[11.5px] font-medium tracking-[0.12em] uppercase"
                  >
                    Repositories ({backups.repositories.length})
                  </h3>
                  {backups.repositories.length > 0 && (
                    <div
                      data-ct-mono=""
                      style={{ color: 'var(--ct-text-muted)' }}
                      className="flex flex-wrap items-center gap-x-2.5 gap-y-0.5 text-[11px]"
                    >
                      <span>
                        Total:{' '}
                        <strong data-ct-sensitive="" style={{ color: 'var(--ct-text-secondary)' }}>
                          {formatBytes(totalBytes)}
                        </strong>
                      </span>
                      {tierEntries.length >= 2 && (
                        <span>
                          (
                          {tierEntries
                            .map(([tier, bytes]) => `${tier}: ${formatBytes(bytes)}`)
                            .join(' · ')}
                          )
                        </span>
                      )}
                    </div>
                  )}
                </div>
              );
            })()}
            {backups.repositories.length === 0 ? (
              <p style={{ color: 'var(--ct-text-muted)' }} className="ct-admin-panel p-3.5 text-xs">
                No Restic repositories reported.
              </p>
            ) : (
              <div className="grid grid-cols-1 gap-2.5 lg:grid-cols-2">
                {backups.repositories.map((repo) => (
                  <div
                    key={repo.name}
                    className="ct-admin-panel flex flex-col gap-2.5 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between"
                  >
                    <div className="flex min-w-0 flex-col gap-1">
                      <div className="flex items-center gap-2">
                        <span
                          data-ct-mono=""
                          data-ct-sensitive=""
                          style={{ color: 'var(--ct-text-primary)' }}
                          className="truncate text-xs font-semibold"
                        >
                          {repo.name}
                        </span>
                        <span
                          data-ct-mono=""
                          style={{
                            backgroundColor: 'var(--ct-bg-surface-elevated)',
                            borderColor: 'var(--ct-border-subtle)',
                            color: 'var(--ct-accent-tertiary)',
                            borderRadius: 'var(--ct-radius-sm)',
                          }}
                          className="shrink-0 border px-1.5 py-0.5 text-[11px] uppercase"
                        >
                          {repo.tier}
                        </span>
                        <StatusBadge status={repo.status} />
                      </div>
                      {repo.lastSnapshotAt ? (
                        <span
                          data-ct-mono=""
                          style={{ color: 'var(--ct-text-muted)' }}
                          className="text-[11px]"
                        >
                          Last snapshot: {formatDateTime(repo.lastSnapshotAt)}
                        </span>
                      ) : repo.lastVerifyAt ? (
                        <span
                          data-ct-mono=""
                          style={{ color: 'var(--ct-text-muted)' }}
                          className="text-[11px]"
                        >
                          Last verified: {formatDateTime(repo.lastVerifyAt)}
                        </span>
                      ) : null}
                    </div>

                    <div
                      data-ct-mono=""
                      className="flex shrink-0 items-center gap-4 text-right text-xs"
                    >
                      <div className="flex flex-col">
                        <span
                          data-ct-sensitive=""
                          style={{ color: 'var(--ct-text-primary)' }}
                          className="font-medium"
                        >
                          {formatBytes(repo.sizeBytes)}
                        </span>
                        <span
                          style={{ color: 'var(--ct-text-muted)' }}
                          className="text-[11px] uppercase"
                        >
                          Size
                        </span>
                      </div>
                      {repo.snapshotCount != null && (
                        <div className="flex flex-col">
                          <span style={{ color: 'var(--ct-text-primary)' }} className="font-medium">
                            {repo.snapshotCount}
                          </span>
                          <span
                            style={{ color: 'var(--ct-text-muted)' }}
                            className="text-[11px] uppercase"
                          >
                            Snapshots
                          </span>
                        </div>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </>
      )}
    </section>
  );
}
