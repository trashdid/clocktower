import type { CSSProperties } from 'react';

export interface StatusBadgeProps {
  status: string;
  label?: string;
  showDot?: boolean;
  compact?: boolean;
  className?: string;
}

function isErrorStatus(status: string): boolean {
  return status === 'error' || status === 'unhealthy' || status === 'exited';
}

function resolveDotStyle(status: string): CSSProperties {
  switch (status) {
    case 'healthy':
      return {
        backgroundColor: 'var(--ct-status-ok)',
        boxShadow: '0 0 0 2px var(--ct-status-ok-soft)',
      };
    case 'ok':
    case 'running':
      return {
        backgroundColor: 'var(--ct-status-ok)',
      };
    case 'stale':
    case 'warn':
      return {
        backgroundColor: 'var(--ct-status-warn)',
      };
    case 'error':
    case 'unhealthy':
    case 'exited':
      return {
        backgroundColor: 'var(--ct-status-error)',
      };
    case 'unknown':
      return {
        backgroundColor: 'transparent',
        border: '1.5px solid var(--ct-text-muted)',
      };
    default:
      return {
        backgroundColor: 'var(--ct-text-muted)',
      };
  }
}

function resolveLabelColor(status: string): string {
  if (isErrorStatus(status)) {
    return 'var(--ct-status-error)';
  }
  if (status === 'stale' || status === 'warn') {
    return 'var(--ct-status-warn)';
  }
  return 'var(--ct-text-muted)';
}

export function StatusBadge({
  status,
  label,
  showDot = true,
  compact = false,
  className = '',
}: StatusBadgeProps) {
  const displayLabel = label ?? status;
  const dotOnly =
    compact && !label && (status === 'healthy' || status === 'running' || status === 'unknown');

  return (
    <span
      data-ct-status={status}
      data-ct-mono=""
      title={displayLabel}
      aria-label={dotOnly ? displayLabel : undefined}
      style={{ color: resolveLabelColor(status) }}
      className={`inline-flex shrink-0 items-center gap-1.5 text-[10.5px] leading-none font-medium ${className}`.trim()}
    >
      {showDot && (
        <span
          aria-hidden="true"
          style={resolveDotStyle(status)}
          className="inline-block h-1.5 w-1.5 shrink-0 rounded-full"
        />
      )}
      {!dotOnly && <span>{displayLabel}</span>}
    </span>
  );
}
