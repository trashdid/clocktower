import { AlertTriangle, ArrowUpRight, CheckCircle2, Clock, Package, RefreshCw } from 'lucide-react';
import { useState } from 'react';
import { ApiError } from '../api/client';
import type { UpdateRefreshResponse, UpdatesStatusResponse } from '../api/types';
import { deriveUpdatesPillStatus } from '../utils/adminStatus';
import { formatDateTime } from '../utils/formatters';
import { safeUrl } from '../utils/url';
import { StatusBadge } from './StatusBadge';
import { Button } from './ui';

export interface AdminUpdatesPanelProps {
  updates: UpdatesStatusResponse | null;
  isLoading: boolean;
  isStale?: boolean;
  error?: Error | null;
  isBurstPolling?: boolean;
  onTriggerRefresh: () => Promise<UpdateRefreshResponse>;
}

type RefreshFeedback =
  | { kind: 'accepted'; message: string; requestedAt: string }
  | { kind: 'cooldown'; message: string }
  | { kind: 'error'; message: string }
  | null;

const FLOATING_TAG_NAMES = new Set([
  'latest',
  'edge',
  'nightly',
  'main',
  'master',
  'dev',
  'canary',
  'rolling',
  'unstable',
]);

function extractFloatingTagLabel(currentVersion: string): string | null {
  const token = currentVersion.trim().replace(/^:/, '').split(/[\s(]/)[0]?.toLowerCase();
  if (token && FLOATING_TAG_NAMES.has(token)) {
    return token;
  }
  return null;
}

export function AdminUpdatesPanel({
  updates,
  isLoading,
  isStale = false,
  error = null,
  isBurstPolling = false,
  onTriggerRefresh,
}: AdminUpdatesPanelProps) {
  const [isTriggering, setIsTriggering] = useState(false);
  const [feedback, setFeedback] = useState<RefreshFeedback>(null);
  const isChecking = isTriggering || isBurstPolling;

  const handleRefreshNow = async () => {
    if (isTriggering) {
      return;
    }
    setIsTriggering(true);
    try {
      const response = await onTriggerRefresh();
      setFeedback({
        kind: 'accepted',
        message: response.message || 'Update check trigger accepted.',
        requestedAt: response.requestedAt,
      });
    } catch (err: unknown) {
      if (err instanceof ApiError && err.status === 429) {
        setFeedback({
          kind: 'cooldown',
          message: err.message || 'Refresh cooldown is active; please wait before retrying.',
        });
      } else {
        setFeedback({
          kind: 'error',
          message:
            err instanceof Error ? err.message : 'Unable to trigger an on-demand update check.',
        });
      }
    } finally {
      setIsTriggering(false);
    }
  };

  const pillStatus = deriveUpdatesPillStatus(updates, isLoading, isStale, error);
  const statusLabel = updates
    ? updates.pendingCount > 0
      ? `${updates.pendingCount} pending`
      : 'Up to date'
    : undefined;
  const degradedMessage =
    updates?.degradedReason ??
    error?.message ??
    (isStale ? 'Showing cached updates snapshot; background refresh failed.' : null);

  return (
    <section
      data-ct-admin-panel="updates"
      aria-label="Service Updates details"
      className="flex flex-col gap-4"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <span
            style={{ color: 'var(--ct-accent-secondary)' }}
            className="ct-icon-pedestal flex h-8 w-8 shrink-0 items-center justify-center"
            aria-hidden="true"
          >
            <Package className="h-4 w-4" />
          </span>
          <div>
            <div className="flex flex-wrap items-center gap-2.5">
              <h2
                style={{ color: 'var(--ct-text-primary)' }}
                className="text-base leading-tight font-semibold"
              >
                Service Updates
              </h2>
              <StatusBadge status={pillStatus} label={statusLabel} />
            </div>
            <p style={{ color: 'var(--ct-text-muted)' }} className="mt-0.5 text-xs">
              Pending pinned service upgrades, unpinned container tags, and on-demand host update
              check.
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-3">
          <span data-ct-mono="" style={{ color: 'var(--ct-text-muted)' }} className="text-[11px]">
            {updates?.lastUpdated
              ? `Updated ${formatDateTime(updates.lastUpdated)}`
              : 'Timestamp unavailable'}
          </span>
          <Button
            variant="primary"
            size="sm"
            data-ct-updates-refresh=""
            onClick={() => void handleRefreshNow()}
            disabled={isChecking}
            aria-busy={isChecking}
          >
            <RefreshCw
              className={`h-3.5 w-3.5 ${isChecking ? 'animate-spin' : ''}`.trim()}
              aria-hidden="true"
            />
            <span>{isChecking ? 'Checking…' : 'Refresh Now'}</span>
          </Button>
        </div>
      </div>

      {/* On-demand Refresh Feedback Banner */}
      {feedback && (
        <div
          role={feedback.kind === 'error' ? 'alert' : 'status'}
          data-ct-refresh-feedback={feedback.kind}
          className={`ct-admin-alert flex items-start gap-2.5 p-3 text-xs ${
            feedback.kind === 'accepted'
              ? 'ct-admin-alert-ok'
              : feedback.kind === 'cooldown'
                ? 'ct-admin-alert-warn'
                : 'ct-admin-alert-error'
          }`.trim()}
        >
          {feedback.kind === 'accepted' ? (
            <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          ) : feedback.kind === 'cooldown' ? (
            <Clock className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          ) : (
            <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          )}
          <div className="min-w-0">
            <span className="font-medium">
              {feedback.kind === 'accepted'
                ? 'Refresh accepted: '
                : feedback.kind === 'cooldown'
                  ? 'Cooldown active: '
                  : 'Refresh failed: '}
            </span>
            <span>{feedback.message}</span>
            {feedback.kind === 'accepted' && (
              <span
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="ml-2 text-[11px]"
              >
                ({formatDateTime(feedback.requestedAt)})
              </span>
            )}
          </div>
        </div>
      )}

      {isLoading && !updates ? (
        <div className="flex flex-col gap-2.5">
          <div className="ct-skeleton h-14 w-full" />
          <div className="ct-skeleton h-14 w-full" />
        </div>
      ) : !updates ? (
        <div
          role="alert"
          className="ct-admin-alert ct-admin-alert-error flex items-start gap-2.5 p-3.5 text-xs"
        >
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{error?.message ?? 'Service updates report is currently unavailable.'}</span>
        </div>
      ) : updates.sourceState === 'error' || updates.sourceState === 'missing' ? (
        <div
          role="status"
          className={`ct-admin-alert flex items-start gap-2.5 p-3 text-xs ${
            updates.sourceState === 'error' ? 'ct-admin-alert-error' : 'ct-admin-alert-warn'
          }`.trim()}
        >
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <div className="min-w-0">
            <span className="font-medium capitalize">{updates.sourceState} state: </span>
            <span>{degradedMessage ?? 'Service updates data is unavailable.'}</span>
          </div>
        </div>
      ) : (
        <>
          {(updates.sourceState !== 'ok' || isStale || degradedMessage) && (
            <div
              role="status"
              className="ct-admin-alert ct-admin-alert-warn flex items-start gap-2.5 p-3 text-xs"
            >
              <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
              <div className="min-w-0">
                <span className="font-medium capitalize">{updates.sourceState} state: </span>
                <span>{degradedMessage ?? 'Service updates data is degraded.'}</span>
              </div>
            </div>
          )}

          {(updates.totalChecked != null || updates.upToDateCount != null) &&
            (() => {
              const unpinnedOrSkipped =
                updates.totalChecked != null && updates.upToDateCount != null
                  ? Math.max(0, updates.totalChecked - updates.upToDateCount - updates.pendingCount)
                  : null;
              return (
                <div
                  data-ct-mono=""
                  style={{ color: 'var(--ct-text-secondary)' }}
                  className="ct-admin-panel flex flex-wrap items-center gap-4 px-4 py-2.5 text-xs"
                >
                  {updates.upToDateCount != null && (
                    <span>
                      Up to date:{' '}
                      <strong style={{ color: 'var(--ct-status-ok)' }}>
                        {updates.upToDateCount}
                      </strong>
                    </span>
                  )}
                  {updates.pendingCount > 0 && (
                    <span>
                      Pending:{' '}
                      <strong style={{ color: 'var(--ct-status-warn)' }}>
                        {updates.pendingCount}
                      </strong>
                    </span>
                  )}
                  {unpinnedOrSkipped != null && unpinnedOrSkipped > 0 && (
                    <span>
                      Unpinned / skipped:{' '}
                      <strong style={{ color: 'var(--ct-text-primary)' }}>
                        {unpinnedOrSkipped}
                      </strong>
                    </span>
                  )}
                  {updates.totalChecked != null && (
                    <span>
                      Total checked:{' '}
                      <strong style={{ color: 'var(--ct-text-primary)' }}>
                        {updates.totalChecked}
                      </strong>
                    </span>
                  )}
                </div>
              );
            })()}

          {updates.items.length === 0 ? (
            <div className="ct-admin-panel flex items-center gap-2.5 p-4 text-xs">
              <CheckCircle2
                className="h-4 w-4 shrink-0"
                style={{ color: 'var(--ct-status-ok)' }}
                aria-hidden="true"
              />
              <span style={{ color: 'var(--ct-text-secondary)' }}>
                {updates.pendingCount === 0
                  ? 'All pinned services are up to date.'
                  : `${updates.pendingCount} pending updates reported without detailed items.`}
              </span>
            </div>
          ) : (
            <div className="flex flex-col gap-2">
              <h3
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="text-[11.5px] font-medium tracking-[0.12em] uppercase"
              >
                Pending &amp; Flagged Services ({updates.items.length})
              </h3>

              <div className="flex flex-col gap-2">
                {updates.items.map((item) => {
                  const releaseHref = safeUrl(item.releaseUrl);
                  const isUnpinned = !item.pinned || item.severity === 'unpinned';
                  const floatingTag = isUnpinned
                    ? extractFloatingTagLabel(item.currentVersion)
                    : null;
                  const pinBadgeLabel = isUnpinned
                    ? floatingTag
                      ? `Unpinned (${floatingTag})`
                      : 'Unpinned'
                    : 'Pinned';
                  return (
                    <div
                      key={`${item.name}-${item.currentVersion}-${item.latestVersion}`}
                      className="ct-admin-panel flex flex-col gap-2 px-4 py-3"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex min-w-0 flex-wrap items-center gap-2">
                          <span
                            data-ct-mono=""
                            style={{ color: 'var(--ct-text-primary)' }}
                            className="truncate text-xs font-semibold"
                          >
                            {item.name}
                          </span>
                          <span
                            data-ct-mono=""
                            style={{
                              backgroundColor: isUnpinned
                                ? 'var(--ct-status-warn-soft)'
                                : 'var(--ct-accent-primary-soft)',
                              color: isUnpinned
                                ? 'var(--ct-status-warn)'
                                : 'var(--ct-accent-primary)',
                              borderRadius: 'var(--ct-radius-sm)',
                            }}
                            className="shrink-0 px-1.5 py-0.5 text-[11px] font-medium uppercase"
                          >
                            {pinBadgeLabel}
                          </span>
                          {!isUnpinned &&
                            item.severity &&
                            item.severity !== 'unknown' &&
                            item.severity !== 'unpinned' && (
                              <span
                                data-ct-mono=""
                                style={{
                                  backgroundColor:
                                    item.severity === 'major'
                                      ? 'var(--ct-status-error-soft, var(--ct-status-warn-soft))'
                                      : 'var(--ct-bg-surface-elevated)',
                                  borderColor: 'var(--ct-border-subtle)',
                                  color:
                                    item.severity === 'major'
                                      ? 'var(--ct-status-error)'
                                      : item.severity === 'minor'
                                        ? 'var(--ct-status-warn)'
                                        : 'var(--ct-text-secondary)',
                                  borderRadius: 'var(--ct-radius-sm)',
                                }}
                                className="shrink-0 border px-1.5 py-0.5 text-[11px] font-medium uppercase"
                              >
                                {item.severity}
                              </span>
                            )}
                        </div>

                        <div className="flex min-w-0 flex-wrap items-center gap-3">
                          <span
                            data-ct-mono=""
                            style={{ color: 'var(--ct-text-secondary)' }}
                            className="break-all text-xs"
                          >
                            {item.currentVersion} →{' '}
                            <strong style={{ color: 'var(--ct-accent-secondary)' }}>
                              {item.latestVersion}
                            </strong>
                          </span>

                          {releaseHref && (
                            <a
                              href={releaseHref}
                              target="_blank"
                              rel="noopener noreferrer"
                              className="ct-link-mono inline-flex min-h-11 items-center gap-1 px-2 text-[11px] font-medium no-underline lg:min-h-9"
                            >
                              Release
                              <ArrowUpRight className="h-3 w-3 opacity-75" aria-hidden="true" />
                            </a>
                          )}
                        </div>
                      </div>

                      {item.notes && (
                        <p
                          style={{ color: 'var(--ct-text-secondary)' }}
                          className="text-xs leading-relaxed"
                        >
                          {item.notes}
                        </p>
                      )}
                    </div>
                  );
                })}
              </div>
            </div>
          )}
        </>
      )}
    </section>
  );
}
