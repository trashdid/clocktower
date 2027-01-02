import { ArrowDown, ArrowUp, ChevronDown, ChevronRight } from 'lucide-react';
import { useState } from 'react';
import type {
  DiskUsage,
  GpuTelemetry,
  SmartDisk,
  SmartDiskHealth,
  TempBand,
  TelemetryResponse,
} from '../api/types';
import { useTelemetryHistory } from '../hooks/useTelemetryHistory';
import {
  formatBytes,
  formatPercent,
  formatTemperature,
  formatThroughput,
  formatUptime,
  tempBandToStatus,
} from '../utils/formatters';
import { StatusBadge } from './StatusBadge';
import { SectionHeading } from './ui';

export interface TelemetryBarProps {
  telemetry: TelemetryResponse | null;
  isLoading: boolean;
  isStale?: boolean;
  error?: Error | null;
  layout?: 'sidebar' | 'workspace';
}

function clampPercent(value: number | null | undefined): number {
  if (value == null || !Number.isFinite(value)) {
    return 0;
  }
  return Math.max(0, Math.min(100, value));
}

function resolveDiskFillColor(percent: number | null | undefined): string {
  if (percent == null || !Number.isFinite(percent)) {
    return 'var(--ct-text-muted)';
  }
  if (percent >= 92) {
    return 'var(--ct-status-error)';
  }
  if (percent >= 80) {
    return 'var(--ct-status-warn)';
  }
  return 'var(--ct-accent-primary)';
}

function resolveThermalColors(band: TempBand | null | undefined): {
  color: string;
  backgroundColor: string;
} {
  switch (band) {
    case 'cool':
      return {
        color: 'var(--ct-accent-tertiary)',
        backgroundColor: 'var(--ct-accent-tertiary-soft)',
      };
    case 'warm':
      return {
        color: 'var(--ct-status-warn)',
        backgroundColor: 'var(--ct-status-warn-soft)',
      };
    case 'hot':
      return {
        color: 'var(--ct-status-error)',
        backgroundColor: 'var(--ct-status-error-soft)',
      };
    default:
      return {
        color: 'var(--ct-text-muted)',
        backgroundColor: 'var(--ct-bg-surface-elevated)',
      };
  }
}

interface SparklineProps {
  values: number[];
  height: number;
  strokeColor: string;
  fillColor: string;
}

function OscilloscopeSparkline({ values, height, strokeColor, fillColor }: SparklineProps) {
  const width = 240;
  const padX = 4;
  const padY = 2;
  const usableW = width - padX * 2;
  const usableH = height - padY * 2;
  const midY = (height / 2).toFixed(2);
  const bottomY = (height - padY).toFixed(2);

  const toY = (v: number) => {
    const clamped = Math.max(0, Math.min(100, Number.isFinite(v) ? v : 0));
    return Number((height - padY - (clamped / 100) * usableH).toFixed(2));
  };

  if (values.length === 0) {
    return (
      <svg
        viewBox={`0 0 ${width} ${height}`}
        width="100%"
        height={height}
        preserveAspectRatio="none"
        aria-hidden="true"
        className="block"
      >
        <line
          x1={padX}
          y1={midY}
          x2={width - padX}
          y2={midY}
          stroke="var(--ct-border-subtle)"
          strokeWidth="1"
          strokeDasharray="2 3"
        />
      </svg>
    );
  }

  if (values.length === 1) {
    const y = toY(values[0] ?? 0);
    const xEnd = width - padX;
    const polygonPoints = `${padX},${bottomY} ${padX},${y} ${xEnd},${y} ${xEnd},${bottomY}`;
    return (
      <svg
        viewBox={`0 0 ${width} ${height}`}
        width="100%"
        height={height}
        preserveAspectRatio="none"
        aria-hidden="true"
        className="block"
      >
        <line
          x1={padX}
          y1={midY}
          x2={xEnd}
          y2={midY}
          stroke="var(--ct-border-subtle)"
          strokeWidth="1"
          strokeDasharray="2 3"
        />
        <polygon points={polygonPoints} fill={fillColor} />
        <line
          x1={padX}
          y1={y}
          x2={xEnd}
          y2={y}
          stroke={strokeColor}
          strokeWidth="1.5"
          strokeLinecap="round"
        />
        <circle cx={xEnd} cy={y} r="3" fill={strokeColor} />
      </svg>
    );
  }

  const stepX = usableW / (values.length - 1);
  const coords = values.map((val, idx) => ({
    x: Number((padX + idx * stepX).toFixed(2)),
    y: toY(val),
  }));

  const linePoints = coords.map((pt) => `${pt.x},${pt.y}`).join(' ');
  const firstPt = coords[0] ?? { x: padX, y: Number(bottomY) };
  const lastPt = coords[coords.length - 1] ?? { x: width - padX, y: Number(bottomY) };
  const polygonPoints = `${firstPt.x},${bottomY} ${linePoints} ${lastPt.x},${bottomY}`;

  return (
    <svg
      viewBox={`0 0 ${width} ${height}`}
      width="100%"
      height={height}
      preserveAspectRatio="none"
      aria-hidden="true"
      className="block"
    >
      <line
        x1={padX}
        y1={midY}
        x2={width - padX}
        y2={midY}
        stroke="var(--ct-border-subtle)"
        strokeWidth="1"
        strokeDasharray="2 3"
      />
      <polygon points={polygonPoints} fill={fillColor} />
      <polyline
        points={linePoints}
        fill="none"
        stroke={strokeColor}
        strokeWidth="1.5"
        strokeLinejoin="round"
        strokeLinecap="round"
      />
      <circle cx={lastPt.x} cy={lastPt.y} r="3" fill={strokeColor} />
    </svg>
  );
}

function StorageVernierRow({ label, disk }: { label: string; disk: DiskUsage | null | undefined }) {
  const mountLabel = disk?.mountPath || label;
  const pct = disk ? formatPercent(disk.usedPercent, 0) : 'N/A';
  const ratio = disk ? `${formatBytes(disk.usedBytes)} / ${formatBytes(disk.totalBytes)}` : 'N/A';
  const titleText =
    disk && disk.freeBytes != null
      ? `${mountLabel}: ${pct} used (${formatBytes(disk.freeBytes)} free)`
      : `${mountLabel}: ${pct}`;

  return (
    <div className="flex flex-col gap-1" title={titleText}>
      <div className="flex items-baseline justify-between gap-2 text-[11px]">
        <span
          data-ct-mono=""
          data-ct-sensitive=""
          style={{ color: 'var(--ct-text-secondary)' }}
          className="truncate"
        >
          {mountLabel}
        </span>
        <span
          data-ct-mono=""
          data-ct-sensitive=""
          style={{ color: 'var(--ct-text-muted)' }}
          className="shrink-0"
        >
          {disk ? `${pct} · ${ratio}` : 'N/A'}
        </span>
      </div>
      <div className="ct-vernier-track" aria-hidden="true">
        <div
          className="ct-vernier-fill"
          style={{
            width: `${clampPercent(disk?.usedPercent)}%`,
            backgroundColor: resolveDiskFillColor(disk?.usedPercent),
          }}
        />
        <span className="ct-vernier-tick" style={{ left: '25%' }} />
        <span className="ct-vernier-tick" style={{ left: '50%' }} />
        <span className="ct-vernier-tick" style={{ left: '75%' }} />
      </div>
    </div>
  );
}

function smartHealthToStatus(health: SmartDiskHealth): 'ok' | 'warn' | 'error' | 'unknown' {
  switch (health) {
    case 'passed':
      return 'ok';
    case 'warning':
      return 'warn';
    case 'failed':
      return 'error';
    default:
      return 'unknown';
  }
}

function smartHealthLabel(health: SmartDiskHealth): string {
  switch (health) {
    case 'passed':
      return 'Healthy';
    case 'warning':
      return 'Warning';
    case 'failed':
      return 'Failed';
    default:
      return 'Unknown';
  }
}

function SmartDiskSection({ disks }: { disks: SmartDisk[] }) {
  return (
    <div
      data-ct-telemetry-smart=""
      style={{ borderColor: 'var(--ct-border-subtle)' }}
      className="flex flex-col gap-2.5 border-t pt-3.5"
    >
      <SectionHeading as="h3" accent="primary" count={disks.length}>
        Drive S.M.A.R.T.
      </SectionHeading>
      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
        {disks.map((disk) => {
          const thermalStyle = resolveThermalColors(disk.tempBand);
          const tempStatus = tempBandToStatus(disk.tempBand);
          return (
            <div
              key={disk.device}
              data-ct-smart-disk={disk.device}
              style={{
                backgroundColor: 'var(--ct-bg-surface-elevated)',
                borderColor: 'var(--ct-border-subtle)',
                borderRadius: 'var(--ct-radius-md)',
              }}
              className="flex flex-col gap-1.5 border px-3 py-2.5"
            >
              <div className="flex items-center justify-between gap-2">
                <div className="min-w-0">
                  <div
                    data-ct-sensitive=""
                    style={{ color: 'var(--ct-text-primary)' }}
                    className="truncate text-xs font-medium"
                  >
                    {disk.label || disk.device}
                  </div>
                  <div
                    data-ct-mono=""
                    data-ct-sensitive=""
                    style={{ color: 'var(--ct-text-muted)' }}
                    className="truncate text-[11px]"
                  >
                    {disk.device}
                    {disk.model ? ` · ${disk.model}` : ''}
                  </div>
                </div>
                <StatusBadge
                  status={smartHealthToStatus(disk.health)}
                  label={smartHealthLabel(disk.health)}
                />
              </div>
              <div className="flex flex-wrap items-center justify-between gap-2 text-[11px]">
                <span
                  data-ct-mono=""
                  data-ct-sensitive=""
                  data-ct-temp-band={disk.tempBand ?? undefined}
                  data-ct-status={tempStatus}
                  style={{
                    color: thermalStyle.color,
                    backgroundColor: thermalStyle.backgroundColor,
                    borderRadius: 'var(--ct-radius-sm)',
                  }}
                  className="px-1.5 py-0.5 leading-none font-medium"
                >
                  {formatTemperature(disk.tempCelsius)}
                </span>
                <div
                  data-ct-mono=""
                  data-ct-sensitive=""
                  style={{ color: 'var(--ct-text-muted)' }}
                  className="flex items-center gap-2.5"
                >
                  {disk.powerOnHours != null && (
                    <span>{Math.round(disk.powerOnHours).toLocaleString()}h</span>
                  )}
                  {disk.wearPercent != null && (
                    <span>Wear {formatPercent(disk.wearPercent, 0)}</span>
                  )}
                </div>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}

function GpuTelemetrySection({ gpu }: { gpu: GpuTelemetry }) {
  const thermalStyle = resolveThermalColors(gpu.tempBand);
  const tempStatus = tempBandToStatus(gpu.tempBand);
  return (
    <div
      data-ct-telemetry-gpu=""
      style={{ borderColor: 'var(--ct-border-subtle)' }}
      className="flex flex-col gap-2.5 border-t pt-3.5"
    >
      <div className="flex items-center justify-between gap-2">
        <SectionHeading as="h3" accent="tertiary">
          {gpu.label || 'iGPU / QSV'}
        </SectionHeading>
        <div className="flex shrink-0 items-center gap-2">
          {gpu.powerWatts != null && (
            <span
              data-ct-mono=""
              data-ct-sensitive=""
              style={{ color: 'var(--ct-text-muted)' }}
              className="text-[11px]"
            >
              {gpu.powerWatts.toFixed(1)}W
            </span>
          )}
          {gpu.tempCelsius != null && (
            <span
              data-ct-mono=""
              data-ct-sensitive=""
              data-ct-temp-band={gpu.tempBand ?? undefined}
              data-ct-status={tempStatus}
              style={{
                color: thermalStyle.color,
                backgroundColor: thermalStyle.backgroundColor,
                borderRadius: 'var(--ct-radius-sm)',
              }}
              className="px-1.5 py-0.5 text-[11px] leading-none font-medium"
            >
              {formatTemperature(gpu.tempCelsius)}
            </span>
          )}
        </div>
      </div>

      <div className="flex flex-col gap-2">
        {gpu.utilizationPercent != null && (
          <div className="flex flex-col gap-1">
            <div className="flex items-baseline justify-between gap-2 text-[11px]">
              <span data-ct-mono="" style={{ color: 'var(--ct-text-muted)' }}>
                GPU Load
              </span>
              <span
                data-ct-mono=""
                data-ct-sensitive=""
                style={{ color: 'var(--ct-text-primary)' }}
              >
                {formatPercent(gpu.utilizationPercent)}
              </span>
            </div>
            <div className="ct-vernier-track" aria-hidden="true">
              <div
                className="ct-vernier-fill"
                style={{
                  width: `${clampPercent(gpu.utilizationPercent)}%`,
                  backgroundColor: 'var(--ct-accent-tertiary)',
                }}
              />
              <span className="ct-vernier-tick" style={{ left: '25%' }} />
              <span className="ct-vernier-tick" style={{ left: '50%' }} />
              <span className="ct-vernier-tick" style={{ left: '75%' }} />
            </div>
          </div>
        )}

        {gpu.qsvPercent != null && (
          <div className="flex flex-col gap-1">
            <div className="flex items-baseline justify-between gap-2 text-[11px]">
              <span data-ct-mono="" style={{ color: 'var(--ct-text-muted)' }}>
                QSV / Media
              </span>
              <span
                data-ct-mono=""
                data-ct-sensitive=""
                style={{ color: 'var(--ct-text-primary)' }}
              >
                {formatPercent(gpu.qsvPercent)}
              </span>
            </div>
            <div className="ct-vernier-track" aria-hidden="true">
              <div
                className="ct-vernier-fill"
                style={{
                  width: `${clampPercent(gpu.qsvPercent)}%`,
                  backgroundColor: 'var(--ct-accent-primary)',
                }}
              />
              <span className="ct-vernier-tick" style={{ left: '25%' }} />
              <span className="ct-vernier-tick" style={{ left: '50%' }} />
              <span className="ct-vernier-tick" style={{ left: '75%' }} />
            </div>
          </div>
        )}
      </div>
    </div>
  );
}

export function TelemetryBar({
  telemetry,
  isLoading,
  isStale = false,
  error = null,
  layout = 'sidebar',
}: TelemetryBarProps) {
  const [mobileExpanded, setMobileExpanded] = useState(false);
  const samples = useTelemetryHistory(telemetry);
  const isWorkspace = layout === 'workspace';

  const isInitialLoading = isLoading && telemetry == null;
  const effectiveDegradedReasons = (telemetry?.degradedReasons ?? []).filter(
    (reason) => reason.trim().toLowerCase() !== 'network throughput awaiting baseline',
  );
  const onlyWarmupBaseline =
    telemetry != null &&
    telemetry.degradedReasons.length > 0 &&
    effectiveDegradedReasons.length === 0;
  const isNetWarmingUp =
    telemetry != null &&
    telemetry.networkRxBytesPerSec == null &&
    telemetry.networkTxBytesPerSec == null &&
    (telemetry.sourceState === 'ok' || (telemetry.sourceState === 'missing' && onlyWarmupBaseline));
  const effectiveState = isInitialLoading
    ? 'loading'
    : telemetry == null
      ? error
        ? 'error'
        : 'missing'
      : telemetry.sourceState === 'missing' && onlyWarmupBaseline
        ? isStale
          ? 'stale'
          : 'ok'
        : telemetry.sourceState === 'ok' && isStale
          ? 'stale'
          : telemetry.sourceState;

  const hasDegraded = effectiveDegradedReasons.length > 0;
  const statusLabel = isInitialLoading
    ? 'LOADING'
    : effectiveState === 'ok'
      ? hasDegraded
        ? 'DEGRADED'
        : 'LIVE'
      : effectiveState.toUpperCase();
  const statusColor = isInitialLoading
    ? 'var(--ct-text-muted)'
    : effectiveState === 'ok' && !hasDegraded
      ? 'var(--ct-status-ok)'
      : effectiveState === 'error'
        ? 'var(--ct-status-error)'
        : effectiveState === 'stale' || hasDegraded
          ? 'var(--ct-status-warn)'
          : 'var(--ct-text-muted)';

  const tempStatus = tempBandToStatus(telemetry?.cpuTempBand);
  const thermalStyle = resolveThermalColors(telemetry?.cpuTempBand);

  const cpuSamples = samples.map((s) => s.cpuPercent);
  const memSamples = samples.map((s) => s.memoryPercent);

  const mobileSummary = `CPU ${formatPercent(telemetry?.cpuPercent, 0)} · MEM ${formatPercent(telemetry?.memoryPercent, 0)}${
    telemetry?.cpuTempCelsius != null ? ` · ${formatTemperature(telemetry.cpuTempCelsius)}` : ''
  }`;

  return (
    <section
      data-ct-telemetry-bar=""
      aria-label="System telemetry"
      className="flex flex-col gap-3 px-5 py-3.5"
    >
      {/* Header strip (desktop/tablet/workspace) + Collapsible toggle (mobile sidebar only) */}
      <div className="flex items-center justify-between gap-2">
        {!isWorkspace && (
          <button
            type="button"
            aria-expanded={mobileExpanded}
            onClick={() => setMobileExpanded((prev) => !prev)}
            className="flex flex-1 cursor-pointer items-center justify-between gap-2 text-left md:hidden"
          >
            <span className="flex min-w-0 items-center gap-2">
              <span
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="text-[11px] font-medium tracking-[0.12em] uppercase"
              >
                HOST VITALS
              </span>
              <span
                data-ct-mono=""
                style={{ color: 'var(--ct-text-secondary)' }}
                className="truncate text-[11px]"
              >
                {isLoading && !telemetry ? 'Loading...' : mobileSummary}
              </span>
            </span>
            <span style={{ color: 'var(--ct-text-muted)' }} className="shrink-0">
              {mobileExpanded ? (
                <ChevronDown className="h-3.5 w-3.5" aria-hidden="true" />
              ) : (
                <ChevronRight className="h-3.5 w-3.5" aria-hidden="true" />
              )}
            </span>
          </button>
        )}

        <span
          data-ct-mono=""
          style={{ color: 'var(--ct-text-muted)' }}
          className={
            isWorkspace
              ? 'text-[11.5px] font-medium tracking-[0.12em] uppercase'
              : 'hidden text-[11.5px] font-medium tracking-[0.12em] uppercase md:inline'
          }
        >
          HOST VITALS
        </span>

        <span
          data-ct-status={effectiveState}
          data-ct-mono=""
          title={hasDegraded ? effectiveDegradedReasons.join(' · ') : statusLabel}
          style={{ color: statusColor }}
          className="inline-flex shrink-0 items-center gap-1.5 text-[11px] font-medium tracking-[0.08em] uppercase"
        >
          <span
            aria-hidden="true"
            style={{ backgroundColor: statusColor }}
            className="inline-block h-1.5 w-1.5 rounded-full"
          />
          {statusLabel}
        </span>
      </div>

      {/* Instrument Bay Body */}
      <div
        className={
          isWorkspace || mobileExpanded ? 'flex flex-col gap-4' : 'hidden flex-col gap-3.5 md:flex'
        }
      >
        {isLoading && !telemetry ? (
          <div aria-label="Loading host telemetry" className="flex flex-col gap-3.5">
            <div className="flex flex-col gap-1.5">
              <div className="flex justify-between">
                <div className="ct-skeleton h-3 w-16" />
                <div className="ct-skeleton h-3 w-12" />
              </div>
              <div className="ct-skeleton h-7 w-full" />
            </div>
            <div className="flex flex-col gap-1.5">
              <div className="flex justify-between">
                <div className="ct-skeleton h-3 w-16" />
                <div className="ct-skeleton h-3 w-20" />
              </div>
              <div className="ct-skeleton h-6 w-full" />
            </div>
            <div className="flex flex-col gap-2">
              <div className="ct-skeleton h-3 w-full" />
              <div className="ct-skeleton h-3 w-full" />
            </div>
          </div>
        ) : (
          <>
            {/* Module 1: CPU Oscilloscope */}
            <div className="flex flex-col gap-1">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-baseline gap-2">
                  <span
                    data-ct-mono=""
                    style={{ color: 'var(--ct-text-muted)' }}
                    className="text-[11px] font-medium"
                  >
                    CPU
                  </span>
                  <span
                    data-ct-mono=""
                    data-ct-sensitive=""
                    style={{ color: 'var(--ct-text-primary)' }}
                    className="text-xs font-medium"
                  >
                    {formatPercent(telemetry?.cpuPercent)}
                  </span>
                </div>

                <span
                  data-ct-mono=""
                  data-ct-temp-band={telemetry?.cpuTempBand ?? undefined}
                  data-ct-status={tempStatus}
                  style={{
                    color: thermalStyle.color,
                    backgroundColor: thermalStyle.backgroundColor,
                    borderRadius: 'var(--ct-radius-sm)',
                  }}
                  className="px-1.5 py-0.5 text-[11px] leading-none font-medium"
                >
                  {formatTemperature(telemetry?.cpuTempCelsius)}
                </span>
              </div>

              <OscilloscopeSparkline
                values={cpuSamples}
                height={28}
                strokeColor="var(--ct-accent-primary)"
                fillColor="var(--ct-accent-primary-soft)"
              />
            </div>

            {/* Module 2: Memory Oscilloscope */}
            <div className="flex flex-col gap-1">
              <div className="flex items-baseline justify-between gap-2">
                <div className="flex items-baseline gap-2">
                  <span
                    data-ct-mono=""
                    style={{ color: 'var(--ct-text-muted)' }}
                    className="text-[11px] font-medium"
                  >
                    MEM
                  </span>
                  <span
                    data-ct-mono=""
                    data-ct-sensitive=""
                    style={{ color: 'var(--ct-text-primary)' }}
                    className="text-xs font-medium"
                  >
                    {formatPercent(telemetry?.memoryPercent)}
                  </span>
                </div>

                <span
                  data-ct-mono=""
                  data-ct-sensitive=""
                  style={{ color: 'var(--ct-text-muted)' }}
                  className="truncate text-[11px]"
                >
                  {telemetry?.memoryUsedBytes != null && telemetry?.memoryTotalBytes != null
                    ? `${formatBytes(telemetry.memoryUsedBytes)} / ${formatBytes(telemetry.memoryTotalBytes)}`
                    : 'N/A'}
                </span>
              </div>

              <OscilloscopeSparkline
                values={memSamples}
                height={24}
                strokeColor="var(--ct-accent-tertiary)"
                fillColor="var(--ct-accent-tertiary-soft)"
              />
            </div>

            {/* Module 3: Storage Vernier Bars */}
            <div className="flex flex-col gap-2">
              <StorageVernierRow label="/" disk={telemetry?.rootDisk} />
              {telemetry?.storageDisk && (
                <StorageVernierRow label="/mnt/storage" disk={telemetry.storageDisk} />
              )}
            </div>

            {/* Optional Extended Telemetry: Drive S.M.A.R.T. */}
            {telemetry?.smartDisks && telemetry.smartDisks.length > 0 && (
              <SmartDiskSection disks={telemetry.smartDisks} />
            )}

            {/* Optional Extended Telemetry: iGPU / QSV */}
            {telemetry?.gpu && <GpuTelemetrySection gpu={telemetry.gpu} />}

            {/* Module 4: Network Flux & Uptime Footer */}
            <div
              data-ct-mono=""
              style={{
                borderColor: 'var(--ct-border-subtle)',
                color: 'var(--ct-text-muted)',
              }}
              className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 border-t pt-2.5 text-[11px]"
            >
              <div className="flex items-center gap-2.5">
                {effectiveState === 'ok' && isNetWarmingUp ? (
                  <span data-ct-sensitive="" style={{ color: 'var(--ct-text-muted)' }}>
                    Warming up
                  </span>
                ) : (
                  <>
                    <span className="inline-flex items-center gap-0.5">
                      <ArrowDown
                        className="h-3 w-3"
                        style={{ color: 'var(--ct-accent-primary)' }}
                        aria-hidden="true"
                      />
                      <span data-ct-sensitive="">
                        {formatThroughput(telemetry?.networkRxBytesPerSec)}
                      </span>
                    </span>
                    <span className="inline-flex items-center gap-0.5">
                      <ArrowUp
                        className="h-3 w-3"
                        style={{ color: 'var(--ct-accent-tertiary)' }}
                        aria-hidden="true"
                      />
                      <span data-ct-sensitive="">
                        {formatThroughput(telemetry?.networkTxBytesPerSec)}
                      </span>
                    </span>
                  </>
                )}
              </div>

              <span data-ct-sensitive="" style={{ color: 'var(--ct-text-secondary)' }}>
                UP {formatUptime(telemetry?.uptimeSeconds)}
              </span>
            </div>

            {hasDegraded && (
              <p style={{ color: 'var(--ct-status-warn)' }} className="truncate text-[11px]">
                {effectiveDegradedReasons.join(' · ')}
              </p>
            )}
          </>
        )}
      </div>
    </section>
  );
}
