import { ArrowUpRight, ChevronDown, ChevronUp, Film } from 'lucide-react';
import { useEffect, useState } from 'react';
import type { WidgetData, WidgetListItem, WidgetMetric } from '../../api/types';
import { formatWidgetProgressSummary, formatWidgetValue } from '../../utils/formatters';
import { safeUrl } from '../../utils/url';
import { Button } from '../ui';
import { SensitiveValue } from './SensitiveValue';
import { clampPercent, resolveWidgetTone } from './widgetHelpers';

export interface WidgetTemplateProps {
  widget: WidgetData;
  isBlurred: boolean;
  variant: 'sidebar' | 'courtyard';
}

function MetricPill({
  metric,
  sensitive,
  isBlurred,
}: {
  metric: {
    id?: string | null;
    label: string;
    value: string;
    numericValue?: number | null;
    format?: WidgetMetric['format'];
    currency?: string | null;
    unit?: string | null;
    tone?: WidgetMetric['tone'];
    url?: string | null;
  };
  sensitive: boolean;
  isBlurred: boolean;
}) {
  const tone = resolveWidgetTone(metric.tone);
  const formatted = formatWidgetValue({
    value: metric.value,
    numericValue: metric.numericValue,
    format: metric.format,
    currency: metric.currency,
    unit: metric.unit,
  });
  const href = safeUrl(metric.url);

  const inner = (
    <>
      <span
        aria-hidden="true"
        className="ct-widget-tone-dot inline-block h-1.5 w-1.5 shrink-0 rounded-full"
      />
      <span style={{ color: 'var(--ct-text-muted)' }} className="truncate font-medium">
        {metric.label}
      </span>
      <SensitiveValue sensitive={sensitive} blurred={isBlurred} className="truncate font-semibold">
        <span data-ct-mono="">{formatted}</span>
      </SensitiveValue>
      {href && <ArrowUpRight className="h-3 w-3 shrink-0 opacity-70" aria-hidden="true" />}
    </>
  );

  if (href) {
    return (
      <a
        href={href}
        target="_blank"
        rel="noopener noreferrer"
        data-ct-tone={tone}
        className="ct-widget-pill ct-widget-tone-pill ct-widget-pill-link no-underline"
      >
        {inner}
      </a>
    );
  }

  return (
    <div data-ct-tone={tone} className="ct-widget-pill ct-widget-tone-pill">
      {inner}
    </div>
  );
}

function StatBadgesTemplate({ widget, isBlurred }: WidgetTemplateProps) {
  const items =
    widget.metrics.length > 0
      ? widget.metrics
      : widget.badge
        ? [
            {
              id: 'badge',
              label: widget.badge.label,
              value: widget.badge.value,
              numericValue: widget.badge.numericValue,
              format: widget.badge.format,
              currency: widget.badge.currency,
              tone: widget.badge.tone,
              url: null,
            },
          ]
        : [];

  if (items.length === 0) {
    return null;
  }

  return (
    <div className="flex flex-wrap items-center gap-2">
      {items.map((metric, idx) => (
        <MetricPill
          key={metric.id ?? `${metric.label}-${idx}`}
          metric={metric}
          sensitive={widget.sensitive}
          isBlurred={isBlurred}
        />
      ))}
    </div>
  );
}

function ProgressTemplate({ widget, isBlurred }: WidgetTemplateProps) {
  const [showCategories, setShowCategories] = useState(false);
  const canCollapse = widget.progress.length > 1;
  const visibleProgress =
    canCollapse && !showCategories ? widget.progress.slice(0, 1) : widget.progress;
  const visibleMetrics =
    canCollapse && !showCategories ? widget.metrics.slice(0, 2) : widget.metrics;
  const hiddenCount = widget.progress.length - 1;

  return (
    <div className="flex flex-col gap-3">
      {visibleProgress.map((entry, idx) => {
        const tone = resolveWidgetTone(entry.tone);
        const pct = clampPercent(entry.percent);
        const summary = formatWidgetProgressSummary(entry);
        const hideNumericA11y = widget.sensitive && isBlurred;

        return (
          <div key={`${entry.label}-${idx}`} data-ct-tone={tone} className="flex flex-col gap-1.5">
            <div className="flex items-baseline justify-between gap-2 text-xs">
              <span style={{ color: 'var(--ct-text-secondary)' }} className="truncate font-medium">
                {entry.label}
              </span>
              <SensitiveValue
                sensitive={widget.sensitive}
                blurred={isBlurred}
                className="shrink-0 text-[11px]"
              >
                <span data-ct-mono="" style={{ color: 'var(--ct-text-primary)' }}>
                  {summary}
                </span>
              </SensitiveValue>
            </div>
            <div
              role="progressbar"
              aria-label={entry.label}
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={hideNumericA11y ? undefined : Math.round(pct)}
              aria-valuetext={hideNumericA11y ? 'Sensitive value hidden' : `${Math.round(pct)}%`}
              className="ct-vernier-track"
            >
              <div
                className="ct-vernier-fill ct-widget-tone-fill"
                style={{ width: `${hideNumericA11y ? 0 : pct}%` }}
              />
            </div>
          </div>
        );
      })}

      {visibleMetrics.length > 0 && (
        <div className="flex flex-wrap items-center gap-1.5 pt-0.5">
          {visibleMetrics.map((metric, idx) => (
            <MetricPill
              key={metric.id ?? `${metric.label}-${idx}`}
              metric={metric}
              sensitive={widget.sensitive}
              isBlurred={isBlurred}
            />
          ))}
        </div>
      )}

      {canCollapse && (
        <div className="pt-0.5">
          <Button
            variant="ghost"
            size="sm"
            data-ct-progress-toggle={widget.id}
            aria-expanded={showCategories}
            onClick={() => setShowCategories((prev) => !prev)}
            className="-ml-2"
          >
            {showCategories ? (
              <>
                <ChevronUp className="h-3.5 w-3.5" aria-hidden="true" />
                <span>Hide categories</span>
              </>
            ) : (
              <>
                <ChevronDown className="h-3.5 w-3.5" aria-hidden="true" />
                <span>Show categories ({hiddenCount})</span>
              </>
            )}
          </Button>
        </div>
      )}
    </div>
  );
}

function KeyValueTemplate({ widget, isBlurred }: WidgetTemplateProps) {
  return (
    <dl className="flex flex-col">
      {widget.metrics.map((metric, idx) => {
        const tone = resolveWidgetTone(metric.tone);
        const formatted = formatWidgetValue({
          value: metric.value,
          numericValue: metric.numericValue,
          format: metric.format,
          currency: metric.currency,
          unit: metric.unit,
        });
        const href = safeUrl(metric.url);

        return (
          <div
            key={metric.id ?? `${metric.label}-${idx}`}
            data-ct-tone={tone}
            className="ct-widget-list-row flex items-center justify-between gap-3 py-1.5 text-xs"
          >
            <dt className="flex min-w-0 items-center gap-2">
              <span
                aria-hidden="true"
                className="ct-widget-tone-dot inline-block h-1.5 w-1.5 shrink-0 rounded-full"
              />
              {href ? (
                <a
                  href={href}
                  target="_blank"
                  rel="noopener noreferrer"
                  style={{ color: 'var(--ct-text-secondary)' }}
                  className="inline-flex min-w-0 items-center gap-1 truncate no-underline hover:underline"
                >
                  <span className="truncate">{metric.label}</span>
                  <ArrowUpRight className="h-3 w-3 shrink-0 opacity-65" aria-hidden="true" />
                </a>
              ) : (
                <span style={{ color: 'var(--ct-text-secondary)' }} className="truncate">
                  {metric.label}
                </span>
              )}
            </dt>
            <dd className="m-0 shrink-0 text-right">
              <SensitiveValue
                sensitive={widget.sensitive}
                blurred={isBlurred}
                className="text-xs font-medium"
              >
                <span
                  data-ct-mono=""
                  style={{ color: 'var(--ct-tone-ink, var(--ct-text-primary))' }}
                >
                  {formatted}
                </span>
              </SensitiveValue>
            </dd>
          </div>
        );
      })}
    </dl>
  );
}

function ListTemplate({ widget, isBlurred }: WidgetTemplateProps) {
  return (
    <ul className="m-0 flex list-none flex-col p-0">
      {widget.items.map((item, idx) => {
        const tone = resolveWidgetTone(item.tone);
        const href = safeUrl(item.url);

        const content = (
          <div className="flex min-w-0 flex-1 items-center justify-between gap-3">
            <div className="flex min-w-0 items-start gap-2">
              <span
                aria-hidden="true"
                className="ct-widget-tone-dot mt-1.5 inline-block h-1.5 w-1.5 shrink-0 rounded-full"
              />
              <div className="min-w-0">
                <SensitiveValue
                  sensitive={widget.sensitive}
                  blurred={isBlurred}
                  className="block truncate text-xs font-medium"
                >
                  <span style={{ color: 'var(--ct-text-primary)' }}>{item.title}</span>
                </SensitiveValue>
                {item.subtitle && (
                  <SensitiveValue
                    sensitive={widget.sensitive}
                    blurred={isBlurred}
                    className="block truncate text-[11px]"
                  >
                    <span style={{ color: 'var(--ct-text-muted)' }}>{item.subtitle}</span>
                  </SensitiveValue>
                )}
              </div>
            </div>

            <div className="flex shrink-0 items-center gap-1.5">
              {item.meta && (
                <SensitiveValue
                  sensitive={widget.sensitive}
                  blurred={isBlurred}
                  className="text-[11px]"
                >
                  <span
                    data-ct-mono=""
                    style={{ color: 'var(--ct-tone-ink, var(--ct-text-secondary))' }}
                  >
                    {item.meta}
                  </span>
                </SensitiveValue>
              )}
              {href && (
                <ArrowUpRight
                  className="h-3.5 w-3.5 shrink-0 opacity-60"
                  style={{ color: 'var(--ct-text-muted)' }}
                  aria-hidden="true"
                />
              )}
            </div>
          </div>
        );

        return (
          <li
            key={item.id ?? `${item.title}-${idx}`}
            data-ct-tone={tone}
            className="ct-widget-list-row"
          >
            {href ? (
              <a
                href={href}
                target="_blank"
                rel="noopener noreferrer"
                className="ct-widget-row-link -mx-1.5 flex items-center px-1.5 py-2 no-underline"
              >
                {content}
              </a>
            ) : (
              <div className="flex items-center py-2">{content}</div>
            )}
          </li>
        );
      })}
    </ul>
  );
}

function MediaPosterCard({
  item,
  sensitive,
  isBlurred,
  sidebar,
}: {
  item: WidgetListItem;
  sensitive: boolean;
  isBlurred: boolean;
  sidebar: boolean;
}) {
  const [imgFailed, setImgFailed] = useState(false);
  const [imgLoaded, setImgLoaded] = useState(false);

  useEffect(() => {
    setImgFailed(false);
    setImgLoaded(false);
  }, [item.imageUrl]);

  const tone = resolveWidgetTone(item.tone);
  const href = safeUrl(item.url);
  const imageSrc = safeUrl(item.imageUrl);
  const hasProgress =
    typeof item.progressPercent === 'number' && Number.isFinite(item.progressPercent);
  const progressPct = clampPercent(item.progressPercent);
  const showImage = Boolean(imageSrc) && !imgFailed;

  const body = (
    <>
      <div
        className={`ct-media-poster-frame ${sidebar ? 'ct-media-poster-frame-sidebar' : ''}`.trim()}
      >
        {showImage && imageSrc ? (
          <>
            {!imgLoaded && (
              <div aria-hidden="true" className="ct-skeleton absolute inset-0 rounded-none" />
            )}
            <img
              src={imageSrc}
              alt=""
              loading="lazy"
              onLoad={(e) => {
                if (e.currentTarget.naturalWidth === 0) {
                  setImgFailed(true);
                  return;
                }
                setImgLoaded(true);
              }}
              onError={() => setImgFailed(true)}
              className={`h-full w-full object-cover transition-opacity duration-200 ${
                imgLoaded ? 'opacity-100' : 'opacity-0'
              } ${sensitive && isBlurred ? 'blur-md' : ''}`.trim()}
            />
          </>
        ) : (
          <div
            data-ct-media-fallback=""
            className="ct-media-fallback-poster flex h-full w-full flex-col items-center justify-center gap-1.5 px-2 text-center"
          >
            <span className="ct-icon-pedestal flex h-8 w-8 items-center justify-center">
              <Film
                className="h-4 w-4"
                style={{ color: 'var(--ct-accent-tertiary)' }}
                aria-hidden="true"
              />
            </span>
            {!sidebar && !(sensitive && isBlurred) && (
              <span
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="line-clamp-1 max-w-full text-[11px] font-medium tracking-[0.04em] uppercase"
              >
                No artwork
              </span>
            )}
          </div>
        )}
        {hasProgress && !(sensitive && isBlurred) && (
          <div
            role="progressbar"
            aria-label={item.title}
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={Math.round(progressPct)}
            className="ct-media-progress-track"
          >
            <div className="ct-media-progress-fill" style={{ width: `${progressPct}%` }} />
          </div>
        )}
      </div>

      <div className="flex min-w-0 flex-1 flex-col gap-0.5 p-2.5">
        <div className="flex items-start justify-between gap-1.5">
          <SensitiveValue
            sensitive={sensitive}
            blurred={isBlurred}
            className="block min-w-0 truncate text-xs leading-snug font-medium"
          >
            <span style={{ color: 'var(--ct-text-primary)' }}>{item.title}</span>
          </SensitiveValue>
          {href && (
            <ArrowUpRight
              className="mt-0.5 h-3 w-3 shrink-0 opacity-55"
              style={{ color: 'var(--ct-text-muted)' }}
              aria-hidden="true"
            />
          )}
        </div>
        {item.subtitle && (
          <SensitiveValue
            sensitive={sensitive}
            blurred={isBlurred}
            className="block truncate text-[11px]"
          >
            <span style={{ color: 'var(--ct-text-secondary)' }}>{item.subtitle}</span>
          </SensitiveValue>
        )}
        {item.meta && (
          <SensitiveValue
            sensitive={sensitive}
            blurred={isBlurred}
            className="mt-0.5 block truncate text-[11px]"
          >
            <span data-ct-mono="" style={{ color: 'var(--ct-text-muted)' }}>
              {item.meta}
            </span>
          </SensitiveValue>
        )}
      </div>
    </>
  );

  const cardClass = `ct-media-card ${sidebar ? 'ct-media-card-sidebar' : ''}`.trim();

  if (href) {
    return (
      <a
        href={href}
        target="_blank"
        rel="noopener noreferrer"
        data-ct-media-card={item.id ?? item.title}
        data-ct-tone={tone}
        className={`${cardClass} no-underline`}
      >
        {body}
      </a>
    );
  }

  return (
    <div data-ct-media-card={item.id ?? item.title} data-ct-tone={tone} className={cardClass}>
      {body}
    </div>
  );
}

function MediaRowTemplate({ widget, isBlurred, variant }: WidgetTemplateProps) {
  const sidebar = variant === 'sidebar';
  return (
    <div className={sidebar ? 'flex flex-col gap-2' : 'ct-media-row-track'}>
      {widget.items.map((item, idx) => (
        <MediaPosterCard
          key={item.id ?? `${item.title}-${idx}`}
          item={item}
          sensitive={widget.sensitive}
          isBlurred={isBlurred}
          sidebar={sidebar}
        />
      ))}
    </div>
  );
}

export function WidgetTemplateBody(props: WidgetTemplateProps) {
  switch (props.widget.template) {
    case 'stat-badges':
      return <StatBadgesTemplate {...props} />;
    case 'progress':
      return <ProgressTemplate {...props} />;
    case 'kv':
      return <KeyValueTemplate {...props} />;
    case 'list':
      return <ListTemplate {...props} />;
    case 'media-row':
      return <MediaRowTemplate {...props} />;
    default:
      return null;
  }
}
