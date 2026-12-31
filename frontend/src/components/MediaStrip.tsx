import { ArrowUpRight } from 'lucide-react';
import type { MediaHighlightsResponse } from '../api/types';
import { safeUrl } from '../utils/url';
import { StatusBadge } from './StatusBadge';

export interface MediaStripProps {
  media: MediaHighlightsResponse | null;
  isLoading: boolean;
  isStale?: boolean;
  error?: Error | null;
}

export function MediaStrip({ media, isLoading, isStale = false, error = null }: MediaStripProps) {
  if (isLoading && !media) {
    return (
      <section
        data-ct-media-strip=""
        aria-label="Media highlights"
        className="flex flex-col gap-2.5 px-5 py-3.5"
      >
        <div className="flex items-center justify-between gap-2">
          <div className="ct-skeleton h-2.5 w-24" />
          <div className="ct-skeleton h-2.5 w-16" />
        </div>
        <div className="ct-skeleton h-3.5 w-36" />
        <div className="grid grid-cols-4 gap-2">
          <div className="ct-skeleton h-6 w-full" />
          <div className="ct-skeleton h-6 w-full" />
          <div className="ct-skeleton h-6 w-full" />
          <div className="ct-skeleton h-6 w-full" />
        </div>
      </section>
    );
  }

  if (!media) {
    if (!error) {
      return (
        <section data-ct-media-strip="" aria-label="Media highlights" hidden>
          <span data-ct-status="missing">Media highlights unavailable</span>
        </section>
      );
    }

    return (
      <section
        data-ct-media-strip=""
        aria-label="Media highlights"
        className="flex items-center justify-between gap-2 px-5 py-2.5 text-xs"
      >
        <span style={{ color: 'var(--ct-text-muted)' }}>
          Media highlights currently unavailable
        </span>
        <StatusBadge status="error" />
      </section>
    );
  }

  // Zero-void quiet collapse when a user has no personal media stats
  if (media.sourceState === 'missing') {
    return (
      <section data-ct-media-strip="" aria-label="Media highlights" hidden>
        <span data-ct-status="missing">
          No personal media highlights available for {media.username}
        </span>
      </section>
    );
  }

  if (media.sourceState === 'error') {
    return (
      <section
        data-ct-media-strip=""
        aria-label="Media highlights"
        className="flex items-center justify-between gap-2 px-5 py-2.5 text-xs"
      >
        <span style={{ color: 'var(--ct-text-secondary)' }} className="truncate">
          {media.degradedReason ?? `Media highlights unavailable for ${media.username}`}
        </span>
        <StatusBadge status="error" />
      </section>
    );
  }

  const effectiveState = media.sourceState === 'ok' && isStale ? 'stale' : media.sourceState;
  const statsHref = safeUrl(media.statsUrl);
  const wrappedHref = safeUrl(media.wrappedUrl);

  const primaryTitle = media.lastWatchedTitle || media.topTitle;
  const secondaryTopTitle =
    media.lastWatchedTitle && media.topTitle && media.topTitle !== media.lastWatchedTitle
      ? media.topTitle
      : null;

  const stats: Array<{ label: string; value: string }> = [];
  if (media.hoursWatched != null) {
    stats.push({ label: 'HRS', value: `${media.hoursWatched.toFixed(1)}h` });
  }
  if (media.totalPlays != null) {
    stats.push({ label: 'PLAYS', value: String(media.totalPlays) });
  }
  if (media.moviesCompleted != null) {
    stats.push({ label: 'FILMS', value: String(media.moviesCompleted) });
  }
  if (media.episodesCompleted != null) {
    stats.push({ label: 'EPS', value: String(media.episodesCompleted) });
  }

  return (
    <section
      data-ct-media-strip=""
      aria-label="Media highlights"
      className="flex flex-col gap-2.5 px-5 py-3.5"
    >
      {/* Header Row: Kicker + Quick Links */}
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <span
            aria-hidden="true"
            style={{ backgroundColor: 'var(--ct-accent-secondary)' }}
            className="inline-block h-2.5 w-0.5 shrink-0 rounded-full"
          />
          <span
            data-ct-mono=""
            style={{ color: 'var(--ct-text-muted)' }}
            className="text-[10px] font-medium tracking-[0.14em] uppercase"
          >
            PERSONAL MEDIA
          </span>
          {effectiveState !== 'ok' && <StatusBadge status={effectiveState} />}
        </div>

        {(statsHref || wrappedHref) && (
          <div className="flex shrink-0 items-center gap-2.5">
            {statsHref && (
              <a
                href={statsHref}
                target="_blank"
                rel="noopener noreferrer"
                className="ct-link-mono inline-flex items-center gap-0.5 text-[11px] font-medium no-underline"
              >
                Stats
                <ArrowUpRight className="h-3 w-3 opacity-75" aria-hidden="true" />
              </a>
            )}
            {wrappedHref && (
              <a
                href={wrappedHref}
                target="_blank"
                rel="noopener noreferrer"
                className="ct-link-mono inline-flex items-center gap-0.5 text-[11px] font-medium no-underline"
              >
                Wrapped
                <ArrowUpRight className="h-3 w-3 opacity-75" aria-hidden="true" />
              </a>
            )}
          </div>
        )}
      </div>

      {/* Title Readout & Empty Fallback */}
      {!primaryTitle && !secondaryTopTitle && stats.length === 0 ? (
        <p style={{ color: 'var(--ct-text-muted)' }} className="text-[11.5px]">
          No recent media activity recorded.
        </p>
      ) : (
        <>
          {(primaryTitle || secondaryTopTitle) && (
            <div className="flex min-w-0 flex-col gap-0.5">
              {primaryTitle && (
                <div
                  data-ct-sensitive=""
                  style={{ color: 'var(--ct-text-primary)' }}
                  className="truncate text-[13px] leading-snug font-medium"
                >
                  {primaryTitle}
                </div>
              )}
              {secondaryTopTitle && (
                <div style={{ color: 'var(--ct-text-muted)' }} className="truncate text-[11px]">
                  Top:{' '}
                  <span data-ct-sensitive="" style={{ color: 'var(--ct-text-secondary)' }}>
                    {secondaryTopTitle}
                  </span>
                </div>
              )}
            </div>
          )}

          {/* Compact 4-up Tabular Micro-Grid */}
          {stats.length > 0 && (
            <div className="grid grid-cols-4 gap-2 pt-0.5">
              {stats.map((item, idx) => (
                <div
                  key={item.label}
                  style={{ borderColor: 'var(--ct-border-subtle)' }}
                  className={`flex min-w-0 flex-col ${idx > 0 ? 'border-l pl-2' : ''}`.trim()}
                >
                  <span
                    data-ct-mono=""
                    data-ct-sensitive=""
                    style={{ color: 'var(--ct-text-primary)' }}
                    className="truncate text-xs leading-tight font-medium"
                  >
                    {item.value}
                  </span>
                  <span
                    data-ct-mono=""
                    style={{ color: 'var(--ct-text-muted)' }}
                    className="text-[9.5px] tracking-[0.08em] uppercase"
                  >
                    {item.label}
                  </span>
                </div>
              ))}
            </div>
          )}
        </>
      )}

      {media.degradedReason && (
        <p style={{ color: 'var(--ct-status-warn)' }} className="truncate text-[11px]">
          {media.degradedReason}
        </p>
      )}
    </section>
  );
}
