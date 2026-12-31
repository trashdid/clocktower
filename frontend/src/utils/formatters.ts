import type { TempBand, WidgetProgress, WidgetValueFormat } from '../api/types';

const BYTE_UNITS = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'] as const;
const THROUGHPUT_UNITS = ['B/s', 'KiB/s', 'MiB/s', 'GiB/s', 'TiB/s'] as const;

export function formatBytes(bytes: number | null | undefined): string {
  if (bytes == null || !Number.isFinite(bytes) || bytes < 0) {
    return 'N/A';
  }
  if (bytes < 1024) {
    return `${Math.round(bytes)} B`;
  }
  let value = bytes;
  let unitIdx = 0;
  while (value >= 1024 && unitIdx < BYTE_UNITS.length - 1) {
    value /= 1024;
    unitIdx += 1;
  }
  const unit = BYTE_UNITS[unitIdx] ?? 'PiB';
  return `${value.toFixed(1)} ${unit}`;
}

export function formatThroughput(bytesPerSec: number | null | undefined): string {
  if (bytesPerSec == null || !Number.isFinite(bytesPerSec) || bytesPerSec < 0) {
    return 'N/A';
  }
  if (bytesPerSec < 1024) {
    return `${Math.round(bytesPerSec)} B/s`;
  }
  let value = bytesPerSec;
  let unitIdx = 0;
  while (value >= 1024 && unitIdx < THROUGHPUT_UNITS.length - 1) {
    value /= 1024;
    unitIdx += 1;
  }
  const unit = THROUGHPUT_UNITS[unitIdx] ?? 'TiB/s';
  return `${value.toFixed(1)} ${unit}`;
}

export function formatPercent(value: number | null | undefined, decimals = 1): string {
  if (value == null || !Number.isFinite(value)) {
    return 'N/A';
  }
  return `${value.toFixed(decimals)}%`;
}

export function formatUptime(seconds: number | null | undefined): string {
  if (seconds == null || !Number.isFinite(seconds) || seconds < 0) {
    return 'N/A';
  }
  const totalMinutes = Math.floor(seconds / 60);
  const days = Math.floor(totalMinutes / (60 * 24));
  const hours = Math.floor((totalMinutes % (60 * 24)) / 60);
  const minutes = totalMinutes % 60;

  if (days > 0) {
    return `${days}d ${hours}h ${minutes}m`;
  }
  if (hours > 0) {
    return `${hours}h ${minutes}m`;
  }
  return `${minutes}m`;
}

export function formatTemperature(celsius: number | null | undefined): string {
  if (celsius == null || !Number.isFinite(celsius)) {
    return 'N/A';
  }
  return `${celsius.toFixed(1)}°C`;
}

export function tempBandToStatus(
  band: TempBand | null | undefined,
): 'ok' | 'warn' | 'error' | 'unknown' {
  switch (band) {
    case 'cool':
      return 'ok';
    case 'warm':
      return 'warn';
    case 'hot':
      return 'error';
    default:
      return 'unknown';
  }
}

export function getGreeting(date: Date = new Date()): string {
  const hour = date.getHours();
  if (hour >= 5 && hour < 12) {
    return 'Good morning';
  }
  if (hour >= 12 && hour < 17) {
    return 'Good afternoon';
  }
  if (hour >= 17 && hour < 22) {
    return 'Good evening';
  }
  return 'Good night';
}

export function getFirstName(displayName: string | null | undefined, fallback: string): string {
  const trimmed = displayName?.trim();
  if (!trimmed) {
    return fallback;
  }
  const firstToken = trimmed.split(/\s+/)[0];
  return firstToken || fallback;
}

export function formatClockTime(date: Date = new Date()): string {
  return new Intl.DateTimeFormat(undefined, {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  }).format(date);
}

export function formatClockDate(date: Date = new Date()): string {
  return new Intl.DateTimeFormat(undefined, {
    weekday: 'short',
    month: 'short',
    day: 'numeric',
    year: 'numeric',
  }).format(date);
}

export function formatDateTime(iso: string | null | undefined): string {
  if (!iso) {
    return 'N/A';
  }
  const parsed = new Date(iso);
  if (Number.isNaN(parsed.getTime())) {
    return 'N/A';
  }
  return new Intl.DateTimeFormat(undefined, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(parsed);
}

const CURRENCY_CODE_RE = /^[A-Za-z]{3}$/;

export function formatWidgetDuration(seconds: number | null | undefined): string {
  if (seconds == null || !Number.isFinite(seconds) || seconds < 0) {
    return 'N/A';
  }
  const rounded = Math.round(seconds);
  if (rounded < 60) {
    return `${rounded}s`;
  }
  const totalMinutes = Math.floor(rounded / 60);
  const remSeconds = rounded % 60;
  if (totalMinutes < 60) {
    return remSeconds > 0 ? `${totalMinutes}m ${remSeconds}s` : `${totalMinutes}m`;
  }
  const days = Math.floor(totalMinutes / (60 * 24));
  const hours = Math.floor((totalMinutes % (60 * 24)) / 60);
  const minutes = totalMinutes % 60;
  if (days > 0) {
    return `${days}d ${hours}h`;
  }
  return `${hours}h ${minutes}m`;
}

export function formatWidgetCurrency(
  value: number | null | undefined,
  currency?: string | null,
): string {
  if (value == null || !Number.isFinite(value)) {
    return 'N/A';
  }
  const code = currency?.trim().toUpperCase();
  if (code && CURRENCY_CODE_RE.test(code)) {
    try {
      return new Intl.NumberFormat(undefined, {
        style: 'currency',
        currency: code,
      }).format(value);
    } catch {
      return `${code} ${value.toFixed(2)}`;
    }
  }
  return new Intl.NumberFormat(undefined, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(value);
}

export function formatWidgetNumber(value: number | null | undefined): string {
  if (value == null || !Number.isFinite(value)) {
    return 'N/A';
  }
  return new Intl.NumberFormat(undefined, {
    maximumFractionDigits: 2,
  }).format(value);
}

export interface WidgetValueInput {
  value?: string | null;
  numericValue?: number | null;
  format?: WidgetValueFormat | null;
  currency?: string | null;
  unit?: string | null;
}

function resolveNumericValue(input: WidgetValueInput): number | null {
  if (typeof input.numericValue === 'number' && Number.isFinite(input.numericValue)) {
    return input.numericValue;
  }
  const raw = input.value?.trim();
  if (!raw) {
    return null;
  }
  const parsed = Number(raw);
  return Number.isFinite(parsed) ? parsed : null;
}

function appendUnit(formatted: string, unit?: string | null): string {
  const trimmedUnit = unit?.trim();
  if (!trimmedUnit || formatted === 'N/A') {
    return formatted;
  }
  if (formatted.endsWith(trimmedUnit)) {
    return formatted;
  }
  return `${formatted} ${trimmedUnit}`;
}

export function formatWidgetValue(input: WidgetValueInput): string {
  const fmt = input.format ?? 'text';
  const num = resolveNumericValue(input);

  switch (fmt) {
    case 'bytes':
      return num != null ? formatBytes(num) : input.value?.trim() || 'N/A';
    case 'currency':
      return num != null ? formatWidgetCurrency(num, input.currency) : input.value?.trim() || 'N/A';
    case 'percent':
      return num != null
        ? formatPercent(num, Number.isInteger(num) ? 0 : 1)
        : input.value?.trim() || 'N/A';
    case 'duration':
      return num != null ? formatWidgetDuration(num) : input.value?.trim() || 'N/A';
    case 'number':
      if (num != null) {
        return appendUnit(formatWidgetNumber(num), input.unit);
      }
      return appendUnit(input.value?.trim() || 'N/A', input.unit);
    case 'text':
    default: {
      const text = input.value?.trim();
      if (text) {
        return appendUnit(text, input.unit);
      }
      if (num != null) {
        return appendUnit(formatWidgetNumber(num), input.unit);
      }
      return 'N/A';
    }
  }
}

export function formatWidgetProgressSummary(entry: WidgetProgress): string {
  const explicit = entry.displayValue?.trim();
  if (explicit) {
    return explicit;
  }
  const fmt = entry.format ?? 'number';
  if (fmt === 'bytes') {
    return `${formatBytes(entry.current)} / ${formatBytes(entry.max)}`;
  }
  if (fmt === 'percent') {
    return formatPercent(entry.percent, Number.isInteger(entry.percent) ? 0 : 1);
  }
  if (fmt === 'duration') {
    return `${formatWidgetDuration(entry.current)} / ${formatWidgetDuration(entry.max)}`;
  }
  if (fmt === 'currency') {
    return `${formatWidgetCurrency(entry.current)} / ${formatWidgetCurrency(entry.max)}`;
  }
  return `${formatWidgetNumber(entry.current)} / ${formatWidgetNumber(entry.max)}`;
}
