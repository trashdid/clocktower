import type { WidgetData, WidgetTone } from '../../api/types';
import { formatWidgetValue } from '../../utils/formatters';
import type { CardDensity } from '../ServiceCard';
import { StatusBadge } from '../StatusBadge';
import { SensitiveValue } from './SensitiveValue';
import { resolveWidgetTone } from './widgetHelpers';

export interface ServiceWidgetMicroBadgeProps {
  widget?: WidgetData;
  isLoading?: boolean;
  hasWidgetId: boolean;
  variant: CardDensity;
  isBlurred: boolean;
}

interface MicroEntry {
  key: string;
  label: string;
  value: string;
  tone: WidgetTone | null | undefined;
}

function extractMicroEntries(widget: WidgetData, maxCount: number): MicroEntry[] {
  const entries: MicroEntry[] = [];

  if (widget.metrics.length > 0) {
    for (let i = 0; i < widget.metrics.length && entries.length < maxCount; i++) {
      const m = widget.metrics[i];
      if (!m) {
        continue;
      }
      entries.push({
        key: m.id ?? `${m.label}-${i}`,
        label: m.label,
        value: formatWidgetValue({
          value: m.value,
          numericValue: m.numericValue,
          format: m.format,
          currency: m.currency,
          unit: m.unit,
        }),
        tone: m.tone,
      });
    }
    return entries;
  }

  if (widget.progress.length > 0) {
    for (let i = 0; i < widget.progress.length && entries.length < maxCount; i++) {
      const p = widget.progress[i];
      if (!p) {
        continue;
      }
      entries.push({
        key: `${p.label}-${i}`,
        label: p.label,
        value: `${Math.round(Math.max(0, Math.min(100, p.percent)))}%`,
        tone: p.tone,
      });
    }
    return entries;
  }

  if (widget.badge) {
    entries.push({
      key: 'badge',
      label: widget.badge.label,
      value: formatWidgetValue({
        value: widget.badge.value,
        numericValue: widget.badge.numericValue,
        format: widget.badge.format,
        currency: widget.badge.currency,
      }),
      tone: widget.badge.tone,
    });
    return entries;
  }

  if (widget.items.length > 0) {
    entries.push({
      key: 'items-count',
      label: 'Items',
      value: String(widget.items.length),
      tone: 'neutral',
    });
  }

  return entries;
}

export function ServiceWidgetMicroBadge({
  widget,
  isLoading = false,
  hasWidgetId,
  variant,
  isBlurred,
}: ServiceWidgetMicroBadgeProps) {
  if (!hasWidgetId) {
    return null;
  }

  if (isLoading && !widget) {
    return (
      <div
        aria-hidden="true"
        className={
          variant === 'compact' ? 'ct-skeleton h-[18px] w-16 shrink-0' : 'ct-skeleton h-[22px] w-28'
        }
      />
    );
  }

  if (!widget) {
    return null;
  }

  const isHardDegraded =
    widget.sourceState === 'missing' ||
    widget.sourceState === 'unconfigured' ||
    widget.sourceState === 'error';

  if (isHardDegraded) {
    return (
      <div
        data-ct-service-widget={widget.id}
        data-ct-status={widget.sourceState}
        data-ct-widget-blurred={widget.sensitive ? (isBlurred ? 'true' : 'false') : undefined}
        className={variant === 'compact' ? 'shrink-0' : 'pt-1'}
      >
        <StatusBadge status={widget.sourceState} compact={variant === 'compact'} />
      </div>
    );
  }

  const entries = extractMicroEntries(widget, variant === 'compact' ? 1 : 3);
  if (entries.length === 0) {
    return null;
  }

  return (
    <div
      data-ct-service-widget={widget.id}
      data-ct-status={widget.sourceState}
      data-ct-widget-blurred={widget.sensitive ? (isBlurred ? 'true' : 'false') : undefined}
      className={variant === 'compact' ? 'shrink-0' : 'pt-1'}
    >
      {entries.map((entry) => {
        const tone = resolveWidgetTone(entry.tone);
        return (
          <span
            key={entry.key}
            data-ct-tone={tone}
            className="ct-service-widget-pill ct-widget-tone-pill"
          >
            <span
              aria-hidden="true"
              className="ct-widget-tone-dot inline-block h-1.5 w-1.5 shrink-0 rounded-full"
            />
            <span style={{ color: 'var(--ct-text-muted)' }} className="truncate">
              {entry.label}
            </span>
            <SensitiveValue
              sensitive={widget.sensitive}
              blurred={isBlurred}
              className="shrink-0 font-semibold"
            >
              <span data-ct-mono="">{entry.value}</span>
            </SensitiveValue>
          </span>
        );
      })}
      {widget.sourceState === 'stale' && (
        <StatusBadge status="stale" compact={variant === 'compact'} />
      )}
    </div>
  );
}
