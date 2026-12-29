import { ArrowUpRight } from 'lucide-react';
import { useEffect, useState } from 'react';
import type { ServiceItem } from '../api/types';
import { safeUrl } from '../utils/url';
import { ServiceIconFallback } from './ServiceIconFallback';
import { StatusBadge } from './StatusBadge';

export type CardDensity = 'standard' | 'compact';

export interface ServiceCardProps {
  service: ServiceItem;
  variant?: CardDensity;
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

export function ServiceCard({ service, variant = 'standard' }: ServiceCardProps) {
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

  const cardBody =
    variant === 'compact' ? (
      <div className="flex h-full items-center gap-2.5 px-3 py-2.5">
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
      <div className="flex h-full flex-col gap-2 p-3.5">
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
      </div>
    );

  if (!href) {
    return (
      <div
        data-ct-service-card={service.id}
        data-ct-card-density={variant}
        aria-disabled="true"
        title={cardTitle}
        className="block h-full opacity-55"
      >
        {cardBody}
      </div>
    );
  }

  return (
    <a
      data-ct-service-card={service.id}
      data-ct-card-density={variant}
      href={href}
      title={cardTitle}
      target={service.openInNewTab ? '_blank' : undefined}
      rel={service.openInNewTab ? 'noopener noreferrer' : undefined}
      className="group block h-full no-underline"
    >
      {cardBody}
    </a>
  );
}
