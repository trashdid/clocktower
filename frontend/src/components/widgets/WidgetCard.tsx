import { Eye, EyeOff } from 'lucide-react';
import type { WidgetData } from '../../api/types';
import { formatWidgetValue } from '../../utils/formatters';
import { StatusBadge } from '../StatusBadge';
import { SensitiveValue } from './SensitiveValue';
import { WidgetTemplateBody } from './WidgetTemplates';
import { hasWidgetBodyData, resolveWidgetTone } from './widgetHelpers';

export interface WidgetCardProps {
  widget: WidgetData;
  variant: 'sidebar' | 'courtyard';
  isBlurred: boolean;
  onToggleReveal?: (widgetId: string) => void;
}

function degradedMessage(widget: WidgetData): string {
  if (widget.degradedReason?.trim()) {
    return widget.degradedReason.trim();
  }
  switch (widget.sourceState) {
    case 'unconfigured':
      return 'Widget is not configured yet.';
    case 'missing':
      return 'No data file available for this widget.';
    case 'error':
      return 'Widget data is temporarily unavailable.';
    default:
      return 'No data available.';
  }
}

export function WidgetCard({ widget, variant, isBlurred, onToggleReveal }: WidgetCardProps) {
  const isHardDegraded =
    widget.sourceState === 'missing' ||
    widget.sourceState === 'unconfigured' ||
    widget.sourceState === 'error';
  const isStale = widget.sourceState === 'stale';
  const hasData = hasWidgetBodyData(widget);
  const badgeTone = widget.badge ? resolveWidgetTone(widget.badge.tone) : 'neutral';
  const badgeValue = widget.badge
    ? formatWidgetValue({
        value: widget.badge.value,
        numericValue: widget.badge.numericValue,
        format: widget.badge.format,
        currency: widget.badge.currency,
      })
    : '';

  return (
    <section
      data-ct-widget-card={widget.id}
      data-ct-widget-template={widget.template}
      data-ct-widget-placement={widget.placement}
      data-ct-status={widget.sourceState}
      data-ct-widget-sensitive={widget.sensitive ? 'true' : undefined}
      data-ct-widget-blurred={widget.sensitive ? (isBlurred ? 'true' : 'false') : undefined}
      aria-label={widget.title}
      className={variant === 'sidebar' ? 'ct-widget-card-sidebar' : 'ct-widget-card-courtyard'}
    >
      {/* Header Row */}
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <span
            aria-hidden="true"
            style={{ backgroundColor: 'var(--ct-accent-primary)' }}
            className="inline-block h-2.5 w-0.5 shrink-0 rounded-full"
          />
          <h3
            data-ct-mono=""
            style={{ color: 'var(--ct-text-muted)' }}
            className="truncate text-[10px] font-medium tracking-[0.14em] uppercase"
          >
            {widget.title}
          </h3>
          {widget.sourceState !== 'ok' && (
            <StatusBadge status={widget.sourceState} compact={variant === 'sidebar'} />
          )}
        </div>

        <div className="flex shrink-0 items-center gap-1.5">
          {widget.badge && !isHardDegraded && widget.template !== 'stat-badges' && (
            <span
              data-ct-tone={badgeTone}
              className="ct-widget-pill ct-widget-tone-pill py-0.5 text-[10.5px]"
            >
              <span style={{ color: 'var(--ct-text-muted)' }}>{widget.badge.label}</span>
              <SensitiveValue
                sensitive={widget.sensitive}
                blurred={isBlurred}
                className="font-semibold"
              >
                <span data-ct-mono="">{badgeValue}</span>
              </SensitiveValue>
            </span>
          )}

          {widget.sensitive && onToggleReveal && !isHardDegraded && (
            <button
              type="button"
              data-ct-widget-reveal={widget.id}
              aria-pressed={!isBlurred}
              aria-label={
                isBlurred
                  ? `Reveal sensitive values for ${widget.title}`
                  : `Hide sensitive values for ${widget.title}`
              }
              title={isBlurred ? 'Reveal sensitive values' : 'Hide sensitive values'}
              onClick={() => onToggleReveal(widget.id)}
              className={`ct-btn-icon h-6 w-6 cursor-pointer ${
                !isBlurred ? 'ct-widget-reveal-active' : ''
              }`.trim()}
            >
              {isBlurred ? (
                <Eye className="h-3.5 w-3.5" aria-hidden="true" />
              ) : (
                <EyeOff className="h-3.5 w-3.5" aria-hidden="true" />
              )}
            </button>
          )}
        </div>
      </div>

      {/* Body */}
      {isHardDegraded ? (
        <p style={{ color: 'var(--ct-text-muted)' }} className="text-[11.5px] leading-snug">
          {degradedMessage(widget)}
        </p>
      ) : !hasData ? (
        <p style={{ color: 'var(--ct-text-muted)' }} className="text-[11.5px] leading-snug">
          No data available.
        </p>
      ) : (
        <WidgetTemplateBody widget={widget} isBlurred={isBlurred} variant={variant} />
      )}

      {isStale && widget.degradedReason && (
        <p style={{ color: 'var(--ct-status-warn)' }} className="truncate text-[10.5px]">
          {widget.degradedReason}
        </p>
      )}
    </section>
  );
}
