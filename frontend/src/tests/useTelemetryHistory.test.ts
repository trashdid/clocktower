import { renderHook } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { TelemetryResponse } from '../api/types';
import { useTelemetryHistory } from '../hooks/useTelemetryHistory';

function makeTelemetry(
  collectedAt: string,
  cpuPercent: number,
  memoryPercent: number,
): TelemetryResponse {
  return {
    sourceState: 'ok',
    collectedAt,
    cpuPercent,
    memoryPercent,
    memoryUsedBytes: 8 * 1024 ** 3,
    memoryTotalBytes: 16 * 1024 ** 3,
    rootDisk: {
      mountPath: '/',
      usedPercent: 40,
      usedBytes: 40 * 1024 ** 3,
      freeBytes: 60 * 1024 ** 3,
      totalBytes: 100 * 1024 ** 3,
    },
    storageDisk: null,
    networkRxBytesPerSec: 1024,
    networkTxBytesPerSec: 512,
    cpuTempCelsius: 45,
    cpuTempBand: 'cool',
    uptimeSeconds: 3600,
    degradedReasons: [],
  };
}

describe('hooks/useTelemetryHistory', () => {
  it('returns empty history for null telemetry and appends single valid sample cleanly', () => {
    const { result, rerender } = renderHook(
      ({ data }: { data: TelemetryResponse | null }) => useTelemetryHistory(data),
      { initialProps: { data: null as TelemetryResponse | null } },
    );

    expect(result.current).toEqual([]);

    rerender({ data: makeTelemetry('2026-05-10T12:00:00Z', 24.5, 58.2) });
    expect(result.current).toEqual([
      {
        collectedAt: '2026-05-10T12:00:00Z',
        cpuPercent: 24.5,
        memoryPercent: 58.2,
      },
    ]);

    // Subsequent null preserves existing buffer without crashing
    rerender({ data: null });
    expect(result.current).toHaveLength(1);
  });

  it('deduplicates consecutive samples sharing the same collectedAt timestamp', () => {
    const { result, rerender } = renderHook(
      ({ data }: { data: TelemetryResponse | null }) => useTelemetryHistory(data),
      { initialProps: { data: makeTelemetry('2026-05-10T12:00:00Z', 20, 50) } },
    );

    expect(result.current).toHaveLength(1);

    // Same timestamp (re-render or cached response) should not append duplicate
    rerender({ data: makeTelemetry('2026-05-10T12:00:00Z', 20, 50) });
    expect(result.current).toHaveLength(1);

    // New timestamp appends
    rerender({ data: makeTelemetry('2026-05-10T12:00:05Z', 35, 52) });
    expect(result.current).toHaveLength(2);
    expect(result.current[1]?.cpuPercent).toBe(35);
  });

  it('caps the ring buffer at 30 samples by default and clamps out-of-range percentages', () => {
    const { result, rerender } = renderHook(
      ({ data }: { data: TelemetryResponse | null }) => useTelemetryHistory(data),
      { initialProps: { data: null as TelemetryResponse | null } },
    );

    for (let i = 0; i < 35; i += 1) {
      const ts = `2026-05-10T12:00:${String(i).padStart(2, '0')}Z`;
      rerender({
        data: makeTelemetry(ts, i === 34 ? 140 : i * 2, i === 34 ? -12 : 40 + i),
      });
    }

    expect(result.current).toHaveLength(30);
    expect(result.current[0]?.collectedAt).toBe('2026-05-10T12:00:05Z');
    expect(result.current[29]).toEqual({
      collectedAt: '2026-05-10T12:00:34Z',
      cpuPercent: 100,
      memoryPercent: 0,
    });
  });
});
