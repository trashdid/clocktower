import { useEffect, useState } from 'react';
import type { TelemetryResponse } from '../api/types';

export interface TelemetrySample {
  collectedAt: string;
  cpuPercent: number;
  memoryPercent: number;
}

function clampPercent(value: number | null | undefined): number {
  if (typeof value !== 'number' || !Number.isFinite(value)) {
    return 0;
  }
  return Math.max(0, Math.min(100, value));
}

export function useTelemetryHistory(
  telemetry: TelemetryResponse | null,
  maxSamples = 30,
): TelemetrySample[] {
  const [samples, setSamples] = useState<TelemetrySample[]>([]);
  const cap = Math.max(1, Math.floor(maxSamples));

  useEffect(() => {
    if (!telemetry) {
      return;
    }
    if (typeof telemetry.cpuPercent !== 'number' || !Number.isFinite(telemetry.cpuPercent)) {
      return;
    }

    const collectedAt = telemetry.collectedAt ?? '';
    const nextSample: TelemetrySample = {
      collectedAt,
      cpuPercent: clampPercent(telemetry.cpuPercent),
      memoryPercent: clampPercent(telemetry.memoryPercent),
    };

    setSamples((prev) => {
      const latest = prev[prev.length - 1];
      if (latest && collectedAt !== '' && latest.collectedAt === collectedAt) {
        return prev;
      }
      const combined = [...prev, nextSample];
      return combined.length > cap ? combined.slice(combined.length - cap) : combined;
    });
  }, [telemetry, cap]);

  return samples;
}
