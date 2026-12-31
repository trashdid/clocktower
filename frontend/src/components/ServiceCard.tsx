import { ArrowUpRight, Eye, EyeOff, Pin, ScrollText } from 'lucide-react';
import { useEffect, useState } from 'react';
import type { ServiceItem, WidgetData } from '../api/types';
import { buildContainerLogsUrl, safeUrl } from '../utils/url';
import { ServiceIconFallback } from './ServiceIconFallback';
import { StatusBadge } from './StatusBadge';
import { ServiceWidgetMicroBadge } from './widgets/ServiceWidgetMicroBadge';

export type CardDensity = 'standard' | 'compact';

export interface ServiceCardProps {
  service: ServiceItem;
  variant?: CardDensity;
  isPinned?: boolean;
  canPin?: boolean;
  onTogglePin?: (serviceId: string) => void;
  containerLogsUrlTemplate?: string | null;
  widget?: WidgetData;
  widgetsLoading?: boolean;
  isWidgetBlurred?: boolean;
  onToggleWidgetReveal?: (widgetId: string) => void;
}

function extractHostname(rawUrl: string | null): string {
  if (!rawUrl) {
    return '';
  }
  try {
    return new URL(rawUrl).host;
  } catch {
    return '';
  }
}

export function ServiceCard({
  service,
  variant = 'standard',
  isPinned = false,
  canPin = true,
  onTogglePin,
  containerLogsUrlTemplate,
  widget,
  widgetsLoading = false,
  isWidgetBlurred = false,
  onToggleWidgetReveal,
}: ServiceCardProps) {
  const [iconError, setIconError] = useState(false);
  const [iconLoaded, setIconLoaded] = useState(false);

  useEffect(() => {
    setIconError(false);
    setIconLoaded(false);
  }, [service.icon]);

  const href = safeUrl(service.url);
  const showFallback = !service.icon || iconError;
  const iconSrc = service.icon ? `/icons/${encodeURIComponent(service.icon)}` : '';
  const hostname = extractHostname(href);
  const cardTitle = hostname ? `${service.name} — ${hostname}` : service.name;

  const logsHref = buildContainerLogsUrl(containerLogsUrlTemplate, service.container);
  const isLogsAlert =
    service.containerStatus === 'unhealthy' || service.containerStatus === 'exited';

  const hasWidgetId = Boolean(service.widgetId);
  const showWidgetReveal = Boolean(widget?.sensitive && onToggleWidgetReveal);
  const hasActions = Boolean(onTogglePin || logsHref || showWidgetReveal);
  const pinDisabled = !isPinned && !canPin;

  const actionControls = hasActions ? (
    <div
      className={`ct-card-actions flex shrink-0 items-center gap-0.5 ${
        variant === 'compact' ? 'pr-2' : 'pt-2.5 pr-2.5'
      }`.trim()}
    >
      {showWidgetReveal && widget && onToggleWidgetReveal && (
        <button
          type="button"
          data-ct-widget-reveal={widget.id}
          aria-pressed={!isWidgetBlurred}
          aria-label={
            isWidgetBlurred
              ? `Reveal sensitive values for ${widget.title}`
              : `Hide sensitive values for ${widget.title}`
          }
          title={isWidgetBlurred ? 'Reveal sensitive values' : 'Hide sensitive values'}
          onClick={() => onToggleWidgetReveal(widget.id)}
          className={`ct-card-action-btn inline-flex h-6 w-6 cursor-pointer items-center justify-center ${
            !isWidgetBlurred ? 'ct-widget-reveal-active' : ''
          }`.trim()}
        >
          {isWidgetBlurred ? (
            <Eye className="h-3 w-3" aria-hidden="true" />
          ) : (
            <EyeOff className="h-3 w-3" aria-hidden="true" />
          )}
        </button>
      )}
      {logsHref && service.container && (
        <a
          href={logsHref}
          target="_blank"
          rel="noopener noreferrer"
          data-ct-container-logs={service.container}
          data-ct-logs-alert={isLogsAlert ? 'true' : undefined}
          aria-label={`View container logs for ${service.name}`}
          title={
            isLogsAlert
              ? `Inspect logs for ${service.container} (${service.containerStatus})`
              : `View logs for ${service.container}`
          }
          className="ct-card-action-btn inline-flex h-6 w-6 items-center justify-center no-underline"
        >
          <ScrollText className="h-3.5 w-3.5" aria-hidden="true" />
        </a>
      )}
      {onTogglePin && (
        <button
          type="button"
          data-ct-pin-service={service.id}
          aria-pressed={isPinned}
          disabled={pinDisabled}
          onClick={() => onTogglePin(service.id)}
          aria-label={
            isPinned
              ? `Unpin ${service.name} from Quick Launch`
              : `Pin ${service.name} to Quick Launch`
          }
          title={
            isPinned
              ? 'Unpin from Quick Launch'
              : pinDisabled
                ? 'Quick Launch limit reached (8 max)'
                : 'Pin to Quick Launch'
          }
          className={`ct-card-action-btn inline-flex h-6 w-6 cursor-pointer items-center justify-center ${
            isPinned ? 'ct-card-pin-active' : ''
          }`.trim()}
        >
          <Pin className="h-3 w-3" aria-hidden="true" />
        </button>
      )}
    </div>
  ) : null;

  const cardBody =
    variant === 'compact' ? (
      <div className="flex h-full min-w-0 flex-1 items-center gap-2.5 px-3 py-2.5">
        <div className="ct-icon-pedestal flex h-8 w-8 shrink-0 items-center justify-center p-1.5">
          {showFallback ? (
            <ServiceIconFallback name={service.name} seed={service.id} size="sm" />
          ) : (
            <img
              src={iconSrc}
              alt=""
              onLoad={() => setIconLoaded(true)}
              onError={() => setIconError(true)}
              className={`h-full w-full object-contain transition-opacity duration-150 ${
                iconLoaded ? 'opacity-100' : 'opacity-0'
              }`.trim()}
            />
          )}
        </div>

        <div className="min-w-0 flex-1">
          <div
            style={{ color: 'var(--ct-text-primary)' }}
            className="truncate text-[13.5px] leading-tight font-medium tracking-[-0.01em]"
          >
            {service.name}
          </div>
          <p
            style={{ color: 'var(--ct-text-muted)' }}
            title={service.description}
            className="mt-0.5 truncate text-[11.5px] leading-snug"
          >
            {service.description}
          </p>
        </div>

        <div className="flex shrink-0 items-center gap-2">
          <ServiceWidgetMicroBadge
            widget={widget}
            isLoading={widgetsLoading}
            hasWidgetId={hasWidgetId}
            variant="compact"
            isBlurred={isWidgetBlurred}
          />
          {service.containerStatus !== 'none' && (
            <StatusBadge status={service.containerStatus} compact />
          )}
          {href && (
            <ArrowUpRight
              className="ct-card-chevron h-3.5 w-3.5 shrink-0 opacity-45"
              style={{ color: 'var(--ct-text-muted)' }}
              aria-hidden="true"
            />
          )}
        </div>
      </div>
    ) : (
      <div className="flex h-full min-w-0 flex-1 flex-col gap-2 p-3.5">
        <div className="flex items-center justify-between gap-2.5">
          <div className="flex min-w-0 items-center gap-2.5">
            <div className="ct-icon-pedestal flex h-9 w-9 shrink-0 items-center justify-center p-1.5">
              {showFallback ? (
                <ServiceIconFallback name={service.name} seed={service.id} />
              ) : (
                <img
                  src={iconSrc}
                  alt=""
                  onLoad={() => setIconLoaded(true)}
                  onError={() => setIconError(true)}
                  className={`h-full w-full object-contain transition-opacity duration-150 ${
                    iconLoaded ? 'opacity-100' : 'opacity-0'
                  }`.trim()}
                />
              )}
            </div>
            <span
              style={{ color: 'var(--ct-text-primary)' }}
              className="truncate text-sm leading-snug font-medium tracking-[-0.01em]"
            >
              {service.name}
            </span>
          </div>

          <div className="flex shrink-0 items-center gap-2">
            {service.containerStatus !== 'none' && <StatusBadge status={service.containerStatus} />}
            {href && (
              <ArrowUpRight
                className="ct-card-chevron h-3.5 w-3.5 shrink-0 opacity-50"
                style={{ color: 'var(--ct-text-muted)' }}
                aria-hidden="true"
              />
            )}
          </div>
        </div>

        <p
          style={{ color: 'var(--ct-text-secondary)' }}
          className="line-clamp-2 text-[12.5px] leading-[1.45]"
        >
          {service.description}
        </p>

        <ServiceWidgetMicroBadge
          widget={widget}
          isLoading={widgetsLoading}
          hasWidgetId={hasWidgetId}
          variant="standard"
          isBlurred={isWidgetBlurred}
        />
      </div>
    );

  if (!href) {
    return (
      <div
        data-ct-service-card={service.id}
        data-ct-card-density={variant}
        aria-disabled="true"
        title={cardTitle}
        className="flex h-full items-stretch opacity-55"
      >
        <div className="min-w-0 flex-1">{cardBody}</div>
        {actionControls && (
          <div className={variant === 'compact' ? 'flex items-center' : 'flex items-start'}>
            {actionControls}
          </div>
        )}
      </div>
    );
  }

  return (
    <div
      data-ct-service-card={service.id}
      data-ct-card-density={variant}
      className="group flex h-full items-stretch"
    >
      <a
        href={href}
        title={cardTitle}
        target={service.openInNewTab ? '_blank' : undefined}
        rel={service.openInNewTab ? 'noopener noreferrer' : undefined}
        className="ct-card-link block min-w-0 flex-1 no-underline"
      >
        {cardBody}
      </a>
      {actionControls && (
        <div className={variant === 'compact' ? 'flex items-center' : 'flex items-start'}>
          {actionControls}
        </div>
      )}
    </div>
  );
}
