import type { WidgetData, WidgetTone } from '../../api/types';

export type ResolvedTone = 'neutral' | 'ok' | 'warn' | 'error';

export function resolveWidgetTone(tone: WidgetTone | null | undefined): ResolvedTone {
  switch (tone) {
    case 'ok':
    case 'warn':
    case 'error':
    case 'neutral':
      return tone;
    default:
      return 'neutral';
  }
}

export function clampPercent(value: number | null | undefined): number {
  if (value == null || !Number.isFinite(value)) {
    return 0;
  }
  return Math.max(0, Math.min(100, value));
}

export function hasWidgetBodyData(widget: WidgetData): boolean {
  switch (widget.template) {
    case 'stat-badges':
      return widget.metrics.length > 0 || widget.badge != null;
    case 'progress':
      return widget.progress.length > 0 || widget.metrics.length > 0;
    case 'kv':
      return widget.metrics.length > 0;
    case 'list':
    case 'media-row':
      return widget.items.length > 0;
    default:
      return false;
  }
}
