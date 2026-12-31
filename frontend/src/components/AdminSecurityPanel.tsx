import { AlertTriangle, Shield } from 'lucide-react';
import type { SecurityStatusResponse } from '../api/types';
import { deriveSecurityPillStatus } from '../utils/adminStatus';
import { formatDateTime } from '../utils/formatters';
import { StatusBadge } from './StatusBadge';

export interface AdminSecurityPanelProps {
  security: SecurityStatusResponse | null;
  isLoading: boolean;
  isStale?: boolean;
  error?: Error | null;
}

function mapJailStatus(status: string): string {
  const normalized = status.trim().toLowerCase();
  if (normalized === 'ok' || normalized === 'healthy' || normalized === 'active') {
    return 'ok';
  }
  if (normalized === 'alert' || normalized === 'warn' || normalized === 'elevated') {
    return 'warn';
  }
  if (normalized === 'error' || normalized === 'down') {
    return 'error';
  }
  return 'unknown';
}

function mapThreatLabel(threatLevel: SecurityStatusResponse['threatLevel']): string {
  switch (threatLevel) {
    case 'low':
      return 'Threat: Low';
    case 'elevated':
      return 'Threat: Elevated';
    case 'high':
      return 'Threat: High';
    default:
      return 'Threat: Unknown';
  }
}

export function AdminSecurityPanel({
  security,
  isLoading,
  isStale = false,
  error = null,
}: AdminSecurityPanelProps) {
  const pillStatus = deriveSecurityPillStatus(security, isLoading, isStale, error);
  const statusLabel = security ? mapThreatLabel(security.threatLevel) : undefined;
  const degradedMessage =
    security?.degradedReason ??
    error?.message ??
    (isStale ? 'Showing cached security snapshot; background refresh failed.' : null);

  return (
    <section
      data-ct-admin-panel="security"
      aria-label="Security & IPS details"
      className="flex flex-col gap-4"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <span
            style={{ color: 'var(--ct-accent-primary)' }}
            className="ct-icon-pedestal flex h-8 w-8 shrink-0 items-center justify-center"
            aria-hidden="true"
          >
            <Shield className="h-4 w-4" />
          </span>
          <div>
            <div className="flex flex-wrap items-center gap-2.5">
              <h2
                style={{ color: 'var(--ct-text-primary)' }}
                className="text-base leading-tight font-semibold"
              >
                Security &amp; IPS
              </h2>
              <StatusBadge status={pillStatus} label={statusLabel} />
            </div>
            <p style={{ color: 'var(--ct-text-muted)' }} className="mt-0.5 text-xs">
              Fail2Ban jails, active bans, CrowdSec collaborative IPS decisions, and GeoIP2 edge
              filter telemetry.
            </p>
          </div>
        </div>

        <span data-ct-mono="" style={{ color: 'var(--ct-text-muted)' }} className="text-[11px]">
          {security?.lastUpdated
            ? `Updated ${formatDateTime(security.lastUpdated)}`
            : 'Timestamp unavailable'}
        </span>
      </div>

      {isLoading && !security ? (
        <div className="flex flex-col gap-3">
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            {Array.from({ length: 4 }, (_, idx) => (
              <div key={idx} className="ct-admin-panel flex flex-col gap-1.5 p-3.5">
                <div className="ct-skeleton h-2.5 w-16" />
                <div className="ct-skeleton h-5 w-12" />
              </div>
            ))}
          </div>
          <div className="ct-skeleton h-24 w-full" />
        </div>
      ) : !security ? (
        <div
          role="alert"
          className="ct-admin-alert ct-admin-alert-error flex items-start gap-2.5 p-3.5 text-xs"
        >
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{error?.message ?? 'Security & IPS status is currently unavailable.'}</span>
        </div>
      ) : security.sourceState === 'error' || security.sourceState === 'missing' ? (
        <div
          role="status"
          className={`ct-admin-alert flex items-start gap-2.5 p-3 text-xs ${
            security.sourceState === 'error' ? 'ct-admin-alert-error' : 'ct-admin-alert-warn'
          }`.trim()}
        >
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <div className="min-w-0">
            <span className="font-medium capitalize">{security.sourceState} state: </span>
            <span>{degradedMessage ?? 'Security status data is unavailable.'}</span>
          </div>
        </div>
      ) : (
        <>
          {(security.sourceState !== 'ok' || isStale || degradedMessage) && (
            <div
              role="status"
              className="ct-admin-alert ct-admin-alert-warn flex items-start gap-2.5 p-3 text-xs"
            >
              <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
              <div className="min-w-0">
                <span className="font-medium capitalize">{security.sourceState} state: </span>
                <span>{degradedMessage ?? 'Security status data is degraded.'}</span>
              </div>
            </div>
          )}

          {/* Metric Strip */}
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            <div className="ct-admin-panel flex flex-col gap-1 p-3.5">
              <span
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="text-[11px] tracking-[0.06em] uppercase"
              >
                Active Bans
              </span>
              <span
                data-ct-mono=""
                data-ct-sensitive=""
                style={{
                  color:
                    security.activeBans > 0 ? 'var(--ct-status-warn)' : 'var(--ct-text-primary)',
                }}
                className="text-xl leading-tight font-semibold"
              >
                {security.activeBans}
              </span>
            </div>

            <div className="ct-admin-panel flex flex-col gap-1 p-3.5">
              <span
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="text-[11px] tracking-[0.06em] uppercase"
              >
                Bans (24h)
              </span>
              <span
                data-ct-mono=""
                data-ct-sensitive=""
                style={{ color: 'var(--ct-text-primary)' }}
                className="text-xl leading-tight font-semibold"
              >
                {security.totalBans24h}
              </span>
            </div>

            <div className="ct-admin-panel flex flex-col gap-1 p-3.5">
              <span
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="text-[11px] tracking-[0.06em] uppercase"
              >
                Flagged Probes
              </span>
              <span
                data-ct-mono=""
                data-ct-sensitive=""
                style={{
                  color:
                    security.flaggedProbes24h > 0
                      ? 'var(--ct-status-warn)'
                      : 'var(--ct-text-primary)',
                }}
                className="text-xl leading-tight font-semibold"
              >
                {security.flaggedProbes24h}
              </span>
            </div>

            <div className="ct-admin-panel flex flex-col gap-1 p-3.5">
              <span
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="text-[11px] tracking-[0.06em] uppercase"
              >
                GeoIP2 Drops
              </span>
              <span
                data-ct-mono=""
                data-ct-sensitive=""
                style={{ color: 'var(--ct-text-primary)' }}
                className="text-xl leading-tight font-semibold"
              >
                {security.geoIpDrops24h}
              </span>
              {(() => {
                const countries = security.geoIpAllowedCountries ?? [];
                const hasLanEntry = countries.some((c) => c.trim().toUpperCase() === 'LAN');
                const allowLan = security.geoIpAllowLan === true && !hasLanEntry;
                if (countries.length === 0 && !allowLan) {
                  return null;
                }
                const label =
                  countries.length > 0
                    ? `${countries.join(', ')}${allowLan ? ' + LAN' : ''}`
                    : 'LAN';
                return (
                  <span
                    data-ct-mono=""
                    style={{ color: 'var(--ct-text-muted)' }}
                    className="text-[11px]"
                  >
                    Allowed: {label}
                  </span>
                );
              })()}
              {security.geoIpDroppedCountries && security.geoIpDroppedCountries.length > 0 && (
                <div className="mt-0.5 flex flex-wrap gap-1">
                  {security.geoIpDroppedCountries.map((entry) => (
                    <span
                      key={entry.country}
                      data-ct-mono=""
                      style={{
                        backgroundColor: 'var(--ct-bg-surface-elevated)',
                        borderColor: 'var(--ct-border-subtle)',
                        color: 'var(--ct-text-secondary)',
                        borderRadius: 'var(--ct-radius-sm)',
                      }}
                      className="inline-flex items-center gap-1 border px-1.5 py-0.5 text-[11px] leading-none uppercase"
                    >
                      <span>{entry.country}</span>
                      {entry.count != null && (
                        <strong style={{ color: 'var(--ct-status-warn)' }}>{entry.count}</strong>
                      )}
                    </span>
                  ))}
                </div>
              )}
            </div>
          </div>

          {/* CrowdSec Collaborative IPS */}
          <div className="ct-admin-panel flex flex-wrap items-center justify-between gap-2 px-4 py-3">
            <div className="flex items-center gap-2.5">
              <span
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="text-[11px] font-medium tracking-[0.1em] uppercase"
              >
                CrowdSec IPS
              </span>
              <StatusBadge
                status={
                  security.crowdsecStatus === 'connected'
                    ? 'ok'
                    : security.crowdsecStatus === 'disconnected'
                      ? 'error'
                      : 'unknown'
                }
                label={security.crowdsecStatus ?? 'unknown'}
              />
            </div>
            <div
              data-ct-mono=""
              style={{ color: 'var(--ct-text-secondary)' }}
              className="flex flex-wrap items-center gap-3 text-xs"
            >
              <span>
                Active decisions:{' '}
                <strong style={{ color: 'var(--ct-text-primary)' }}>
                  {security.crowdsecDecisions}
                </strong>
              </span>
              {security.crowdsecBlocklistCount != null && (
                <span>
                  Blocklist:{' '}
                  <strong style={{ color: 'var(--ct-text-primary)' }}>
                    {security.crowdsecBlocklistCount.toLocaleString()}
                  </strong>
                </span>
              )}
              {security.crowdsecEdgeDrops != null && (
                <span>
                  Edge drops:{' '}
                  <strong style={{ color: 'var(--ct-text-primary)' }}>
                    {security.crowdsecEdgeDrops.toLocaleString()}
                  </strong>
                </span>
              )}
            </div>
          </div>

          <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
            {/* Fail2Ban Jails */}
            <div className="flex flex-col gap-2">
              <h3
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="text-[11.5px] font-medium tracking-[0.12em] uppercase"
              >
                Fail2Ban Jails ({security.jails.length})
              </h3>
              {security.jails.length === 0 ? (
                <p
                  style={{ color: 'var(--ct-text-muted)' }}
                  className="ct-admin-panel p-3.5 text-xs"
                >
                  No Fail2Ban jails reported.
                </p>
              ) : (
                <div className="flex flex-col gap-1.5">
                  {security.jails.map((jail) => (
                    <div
                      key={jail.name}
                      className="ct-admin-panel flex flex-col gap-1.5 px-3.5 py-2.5 sm:flex-row sm:items-center sm:justify-between sm:gap-3"
                    >
                      <div className="flex min-w-0 items-center gap-2.5">
                        <span
                          data-ct-mono=""
                          style={{ color: 'var(--ct-text-primary)' }}
                          className="truncate text-xs font-medium"
                        >
                          {jail.name}
                        </span>
                        <StatusBadge status={mapJailStatus(jail.status)} label={jail.status} />
                      </div>
                      <div
                        data-ct-mono=""
                        style={{ color: 'var(--ct-text-secondary)' }}
                        className="flex shrink-0 flex-wrap items-center gap-x-3 gap-y-1 text-[11px]"
                      >
                        {jail.currentlyFailed != null && (
                          <span>
                            Failed:{' '}
                            <strong
                              style={{
                                color:
                                  jail.currentlyFailed > 0
                                    ? 'var(--ct-status-warn)'
                                    : 'var(--ct-text-primary)',
                              }}
                            >
                              {jail.currentlyFailed}
                            </strong>
                          </span>
                        )}
                        <span>
                          Active:{' '}
                          <strong
                            style={{
                              color:
                                jail.activeBans > 0
                                  ? 'var(--ct-status-warn)'
                                  : 'var(--ct-text-primary)',
                            }}
                          >
                            {jail.activeBans}
                          </strong>
                        </span>
                        <span>Total: {jail.totalBans}</span>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>

            {/* Recent Ban History & Events */}
            <div className="flex flex-col gap-2">
              <h3
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="text-[11.5px] font-medium tracking-[0.12em] uppercase"
              >
                Recent Events ({security.recentEvents.length})
              </h3>
              {security.recentEvents.length === 0 ? (
                <p
                  style={{ color: 'var(--ct-text-muted)' }}
                  className="ct-admin-panel p-3.5 text-xs"
                >
                  No recent security events recorded.
                </p>
              ) : (
                <div className="flex flex-col gap-1.5">
                  {security.recentEvents.map((event, idx) => (
                    <div
                      key={`${event.timestamp}-${event.source}-${idx}`}
                      className="ct-admin-panel flex flex-col gap-1 px-3.5 py-2.5 sm:flex-row sm:items-center sm:justify-between"
                    >
                      <div className="flex min-w-0 items-center gap-2">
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
                          {event.source}
                        </span>
                        <span
                          data-ct-sensitive=""
                          style={{ color: 'var(--ct-text-primary)' }}
                          className="truncate text-xs"
                        >
                          {event.summary}
                        </span>
                      </div>
                      <span
                        data-ct-mono=""
                        style={{ color: 'var(--ct-text-muted)' }}
                        className="shrink-0 text-[11px]"
                      >
                        {formatDateTime(event.timestamp)}
                      </span>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>
        </>
      )}
    </section>
  );
}
