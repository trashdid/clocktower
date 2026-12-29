import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { MediaHighlightsResponse } from '../api/types';
import { MediaStrip } from '../components/MediaStrip';

function makeMedia(overrides: Partial<MediaHighlightsResponse> = {}): MediaHighlightsResponse {
  return {
    sourceState: 'ok',
    username: 'alex',
    hoursWatched: 42.5,
    totalPlays: 31,
    moviesCompleted: 9,
    episodesCompleted: 22,
    topTitle: 'Andor',
    lastWatchedTitle: 'Severance S02E01',
    statsUrl: 'https://stats.example.com/u/alex',
    wrappedUrl: 'https://stats.example.com/u/alex/wrapped',
    degradedReason: null,
    ...overrides,
  };
}

describe('components/MediaStrip', () => {
  it('renders Personal Screening Ledger metrics and conditional safe Stats / Wrapped links', () => {
    const { rerender } = render(<MediaStrip media={makeMedia()} isLoading={false} />);

    expect(document.querySelector('[data-ct-media-strip]')).not.toBeNull();
    expect(screen.getByText('PERSONAL MEDIA')).toBeInTheDocument();
    expect(screen.getByText('42.5h')).toBeInTheDocument();
    expect(screen.getByText('31')).toBeInTheDocument();
    expect(screen.getByText('9')).toBeInTheDocument();
    expect(screen.getByText('22')).toBeInTheDocument();
    expect(screen.getByText('Andor')).toBeInTheDocument();
    expect(screen.getByText('Severance S02E01')).toBeInTheDocument();

    const statsLink = screen.getByRole('link', { name: 'Stats' });
    expect(statsLink).toHaveAttribute('href', 'https://stats.example.com/u/alex');
    expect(statsLink).toHaveAttribute('target', '_blank');
    expect(statsLink).toHaveAttribute('rel', 'noopener noreferrer');

    const wrappedLink = screen.getByRole('link', { name: 'Wrapped' });
    expect(wrappedLink).toHaveAttribute('href', 'https://stats.example.com/u/alex/wrapped');

    // Null or XSS-unsafe URLs are omitted
    rerender(
      <MediaStrip
        media={makeMedia({ statsUrl: null, wrappedUrl: 'javascript:alert(1)' })}
        isLoading={false}
      />,
    );
    expect(screen.queryByRole('link', { name: 'Stats' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Wrapped' })).toBeNull();
  });

  it('renders stale badge and degradedReason in stale state', () => {
    render(
      <MediaStrip
        media={makeMedia({
          sourceState: 'stale',
          degradedReason: 'Streamystats export older than 24h',
        })}
        isLoading={false}
      />,
    );

    expect(document.querySelector('[data-ct-media-strip] [data-ct-status="stale"]')).not.toBeNull();
    expect(screen.getByText('Streamystats export older than 24h')).toBeInTheDocument();
  });

  it('collapses quietly with hidden attribute and zero error alert when sourceState is missing', () => {
    render(
      <MediaStrip
        media={makeMedia({ sourceState: 'missing', username: 'alex' })}
        isLoading={false}
      />,
    );

    const strip = document.querySelector('[data-ct-media-strip]');
    expect(strip).not.toBeNull();
    expect(strip).toHaveAttribute('hidden');
    expect(screen.queryByRole('alert')).toBeNull();
    expect(
      document.querySelector('[data-ct-media-strip] [data-ct-status="missing"]'),
    ).not.toBeNull();
  });

  it('renders compact error notice when sourceState is error or fetch failed', () => {
    const { rerender } = render(
      <MediaStrip
        media={makeMedia({
          sourceState: 'error',
          degradedReason: 'Invalid media highlights payload',
        })}
        isLoading={false}
      />,
    );

    expect(screen.getByText('Invalid media highlights payload')).toBeInTheDocument();
    expect(document.querySelector('[data-ct-media-strip] [data-ct-status="error"]')).not.toBeNull();

    rerender(<MediaStrip media={null} isLoading={false} error={new Error('500')} />);
    expect(screen.getByText('Media highlights currently unavailable')).toBeInTheDocument();
    expect(document.querySelector('[data-ct-media-strip] [data-ct-status="error"]')).not.toBeNull();
  });

  it('renders clear empty-activity message when ok response has all null metrics', () => {
    render(
      <MediaStrip
        media={makeMedia({
          hoursWatched: null,
          totalPlays: null,
          moviesCompleted: null,
          episodesCompleted: null,
          topTitle: null,
          lastWatchedTitle: null,
        })}
        isLoading={false}
      />,
    );

    expect(screen.getByText('No recent media activity recorded.')).toBeInTheDocument();
  });
});
