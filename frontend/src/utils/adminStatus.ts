import type {
  BackupStatusResponse,
  SecurityStatusResponse,
  UpdatesStatusResponse,
} from '../api/types';

export type AdminPillStatus = 'ok' | 'warn' | 'stale' | 'missing' | 'error' | 'unknown';

export function deriveSecurityPillStatus(
  security: SecurityStatusResponse | null,
  isLoading: boolean,
  isStale: boolean,
  error: Error | null,
): AdminPillStatus {
  if (isLoading && !security) {
    return 'unknown';
  }
  if (!security) {
    return error ? 'error' : 'missing';
  }
  if (security.sourceState === 'error') {
    return 'error';
  }
  if (security.sourceState === 'stale' || isStale) {
    return 'stale';
  }
  if (security.sourceState === 'missing') {
    return 'missing';
  }
  if (
    security.threatLevel === 'high' ||
    security.threatLevel === 'elevated' ||
    security.activeBans > 0
  ) {
    return 'warn';
  }
  return 'ok';
}

export function deriveBackupsPillStatus(
  backups: BackupStatusResponse | null,
  isLoading: boolean,
  isStale: boolean,
  error: Error | null,
): AdminPillStatus {
  if (isLoading && !backups) {
    return 'unknown';
  }
  if (!backups) {
    return error ? 'error' : 'missing';
  }
  if (
    backups.sourceState === 'error' ||
    backups.overallStatus === 'error' ||
    backups.verifyStatus === 'failed' ||
    backups.errors.length > 0
  ) {
    return 'error';
  }
  if (
    backups.sourceState === 'stale' ||
    backups.overallStatus === 'stale' ||
    backups.verifyStatus === 'stale' ||
    isStale
  ) {
    return 'stale';
  }
  if (backups.sourceState === 'missing' || backups.overallStatus === 'missing') {
    return 'missing';
  }
  return 'ok';
}

export function deriveUpdatesPillStatus(
  updates: UpdatesStatusResponse | null,
  isLoading: boolean,
  isStale: boolean,
  error: Error | null,
): AdminPillStatus {
  if (isLoading && !updates) {
    return 'unknown';
  }
  if (!updates) {
    return error ? 'error' : 'missing';
  }
  if (updates.sourceState === 'error') {
    return 'error';
  }
  if (updates.sourceState === 'stale' || isStale) {
    return 'stale';
  }
  if (updates.sourceState === 'missing') {
    return 'missing';
  }
  if (updates.pendingCount > 0) {
    return 'warn';
  }
  return 'ok';
}

export function deriveOverallOpsStatus(statuses: AdminPillStatus[]): AdminPillStatus {
  if (statuses.includes('error')) {
    return 'error';
  }
  if (statuses.includes('stale')) {
    return 'stale';
  }
  if (statuses.includes('warn')) {
    return 'warn';
  }
  if (statuses.includes('missing')) {
    return 'missing';
  }
  if (statuses.every((s) => s === 'ok')) {
    return 'ok';
  }
  return 'unknown';
}
