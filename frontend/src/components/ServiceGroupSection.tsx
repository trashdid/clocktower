import { ChevronDown, ChevronRight, ChevronUp } from 'lucide-react';
import { useEffect, useState } from 'react';
import type { ServiceGroup, ServiceItem, WidgetData } from '../api/types';
import { ServiceCard, type CardDensity } from './ServiceCard';
import { ServiceIconFallback } from './ServiceIconFallback';

export interface ServiceGroupSectionProps {
  group: ServiceGroup;
  index?: number;
  cardDensity?: CardDensity;
  isStudioShelf?: boolean;
  expanded: boolean;
  onToggle: (groupId: string) => void;
  totalCount?: number;
  favoriteIds?: ReadonlySet<string>;
  canPinMore?: boolean;
  onTogglePin?: (serviceId: string) => void;
  containerLogsUrlTemplate?: string | null;
  serviceWidgetsById?: ReadonlyMap<string, WidgetData>;
  widgetsLoading?: boolean;
  revealedWidgets?: Readonly<Record<string, boolean>>;
  onToggleWidgetReveal?: (widgetId: string) => void;
}

const STUDIO_PREVIEW_MAX_ICONS = 9;

function padTwo(value: number): string {
  return String(value).padStart(2, '0');
}

function summarizeGroupHealth(services: ServiceItem[]): {
  label: string;
  hasIssue: boolean;
} | null {
  const monitored = services.filter((s) => s.containerStatus !== 'none');
  if (monitored.length === 0) {
    return null;
  }
  const issues = monitored.filter(
    (s) => s.containerStatus === 'unhealthy' || s.containerStatus === 'exited',
  ).length;
  if (issues > 0) {
    return {
      label: `${issues} ${issues === 1 ? 'issue' : 'issues'}`,
      hasIssue: true,
    };
  }
  const healthy = monitored.filter(
    (s) => s.containerStatus === 'healthy' || s.containerStatus === 'running',
  ).length;
  return {
    label: `${healthy}/${monitored.length} healthy`,
    hasIssue: false,
  };
}

function StudioPreviewIcon({ service }: { service: ServiceItem }) {
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    setFailed(false);
  }, [service.icon]);

  return (
    <span className="ct-icon-pedestal flex h-[26px] w-[26px] shrink-0 items-center justify-center p-1">
      {!service.icon || failed ? (
        <ServiceIconFallback name={service.name} seed={service.id} size="sm" />
      ) : (
        <img
          src={`/icons/${encodeURIComponent(service.icon)}`}
          alt=""
          onError={() => setFailed(true)}
          className="h-full w-full object-contain"
        />
      )}
    </span>
  );
}

export function ServiceGroupSection({
  group,
  index = 0,
  cardDensity = 'standard',
  isStudioShelf = false,
  expanded,
  onToggle,
  totalCount,
  favoriteIds,
  canPinMore = true,
  onTogglePin,
  containerLogsUrlTemplate,
  serviceWidgetsById,
  widgetsLoading = false,
  revealedWidgets,
  onToggleWidgetReveal,
}: ServiceGroupSectionProps) {
  const [iconError, setIconError] = useState(false);

  useEffect(() => {
    setIconError(false);
  }, [group.icon]);

  const panelId = `group-panel-${group.id}`;
  const sectionNumber = padTwo(index + 1);
  const hasGroupIcon = Boolean(group.icon) && !iconError;
  const countLabel =
    totalCount != null && totalCount !== group.services.length
      ? `${padTwo(group.services.length)} / ${padTwo(totalCount)}`
      : padTwo(group.services.length);

  const health = summarizeGroupHealth(group.services);

  // Collapsed Studio Bay Preview Shelf for large / default-collapsed suites
  if (isStudioShelf && !expanded) {
    const previewServices = group.services.slice(0, STUDIO_PREVIEW_MAX_ICONS);
    const overflowCount = Math.max(0, group.services.length - previewServices.length);

    return (
      <section
        data-ct-group={group.id}
        data-ct-group-density={cardDensity}
        className="flex flex-col"
      >
        <button
          type="button"
          aria-expanded={false}
          aria-controls={panelId}
          onClick={() => onToggle(group.id)}
          className="ct-studio-shelf flex min-h-[76px] w-full cursor-pointer items-center justify-between gap-4 px-4 py-3.5 text-left"
        >
          <div className="flex min-w-0 flex-col gap-1">
            <div className="flex items-baseline gap-2.5">
              <span
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="text-[11px] font-medium"
              >
                {sectionNumber}
              </span>
              <h2
                style={{ color: 'var(--ct-text-primary)' }}
                className="truncate text-[15.5px] font-medium tracking-[-0.015em]"
              >
                {group.name}
              </h2>
            </div>

            <div
              data-ct-mono=""
              style={{ color: 'var(--ct-text-muted)' }}
              className="flex flex-wrap items-center gap-x-2 text-[11px]"
            >
              <span>{group.services.length} tools</span>
              {health && (
                <>
                  <span aria-hidden="true" className="opacity-45">
                    ·
                  </span>
                  <span
                    style={{
                      color: health.hasIssue ? 'var(--ct-status-error)' : 'var(--ct-status-ok)',
                    }}
                  >
                    {health.label}
                  </span>
                </>
              )}
            </div>
          </div>

          <div aria-hidden="true" className="hidden shrink-0 items-center gap-1.5 md:flex">
            {previewServices.map((service) => (
              <StudioPreviewIcon key={service.id} service={service} />
            ))}
            {overflowCount > 0 && (
              <span
                data-ct-mono=""
                style={{
                  backgroundColor: 'var(--ct-bg-surface-elevated)',
                  borderColor: 'var(--ct-border-subtle)',
                  color: 'var(--ct-text-muted)',
                  borderRadius: 'var(--ct-radius-sm)',
                }}
                className="inline-flex h-[26px] items-center justify-center border px-1.5 text-[11px] font-medium"
              >
                +{overflowCount}
              </span>
            )}
          </div>

          <span
            data-ct-mono=""
            style={{ color: 'var(--ct-accent-primary)' }}
            className="inline-flex shrink-0 items-center gap-1.5 text-[11px] font-medium tracking-[0.04em]"
          >
            <span>Open Studio</span>
            <ChevronDown className="h-3.5 w-3.5" aria-hidden="true" />
          </span>
        </button>
      </section>
    );
  }

  return (
    <section
      data-ct-group={group.id}
      data-ct-group-density={cardDensity}
      className="flex flex-col gap-3"
    >
      <div style={{ borderColor: 'var(--ct-border-subtle)' }} className="border-b pb-2.5">
        <button
          type="button"
          aria-expanded={expanded}
          aria-controls={panelId}
          onClick={() => onToggle(group.id)}
          className="ct-group-trigger flex min-h-11 w-full cursor-pointer items-center justify-between gap-3 px-1 py-1 text-left lg:min-h-9"
        >
          <div className="flex min-w-0 items-center gap-2.5">
            <span
              data-ct-mono=""
              style={{ color: 'var(--ct-text-muted)' }}
              className="text-[11px] font-medium"
            >
              {sectionNumber}
            </span>

            <span className="flex h-4 w-4 shrink-0 items-center justify-center opacity-85">
              {hasGroupIcon && group.icon ? (
                <img
                  src={`/icons/${encodeURIComponent(group.icon)}`}
                  alt=""
                  onError={() => setIconError(true)}
                  className="h-4 w-4 shrink-0 object-contain"
                />
              ) : (
                <ServiceIconFallback name={group.name} seed={group.id} size="sm" />
              )}
            </span>

            <div className="flex min-w-0 flex-wrap items-baseline gap-x-2.5 gap-y-0.5">
              <h2
                style={{ color: 'var(--ct-text-primary)' }}
                className="truncate text-[15.5px] font-medium tracking-[-0.015em]"
              >
                {group.name}
              </h2>
              <span
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="text-[11px] font-medium"
              >
                {countLabel}
              </span>
              {health && (
                <span
                  data-ct-mono=""
                  style={{
                    color: health.hasIssue ? 'var(--ct-status-error)' : 'var(--ct-text-muted)',
                  }}
                  className="hidden text-[11px] sm:inline"
                >
                  · {health.label}
                </span>
              )}
            </div>
          </div>

          <span
            data-ct-mono=""
            style={{
              color: isStudioShelf ? 'var(--ct-accent-primary)' : 'var(--ct-text-muted)',
            }}
            className="inline-flex shrink-0 items-center gap-1 text-[11px]"
          >
            {isStudioShelf ? (
              <>
                <span>Close Studio</span>
                <ChevronUp className="h-3.5 w-3.5" aria-hidden="true" />
              </>
            ) : expanded ? (
              <ChevronDown className="h-4 w-4" aria-hidden="true" />
            ) : (
              <ChevronRight className="h-4 w-4" aria-hidden="true" />
            )}
          </span>
        </button>
      </div>

      {expanded && (
        <div
          id={panelId}
          className={cardDensity === 'compact' ? 'ct-grid-compact' : 'ct-grid-standard'}
        >
          {group.services.map((service) => {
            const widget = service.widgetId ? serviceWidgetsById?.get(service.widgetId) : undefined;
            const isWidgetBlurred = Boolean(widget?.sensitive && !revealedWidgets?.[widget.id]);
            return (
              <ServiceCard
                key={service.id}
                service={service}
                variant={cardDensity}
                isPinned={favoriteIds?.has(service.id) ?? false}
                canPin={canPinMore}
                onTogglePin={onTogglePin}
                containerLogsUrlTemplate={containerLogsUrlTemplate}
                widget={widget}
                widgetsLoading={widgetsLoading}
                isWidgetBlurred={isWidgetBlurred}
                onToggleWidgetReveal={onToggleWidgetReveal}
              />
            );
          })}
        </div>
      )}
    </section>
  );
}
