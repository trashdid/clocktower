import { fireEvent, render, screen, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ServiceItem, ServicesResponse } from '../api/types';
import { ServiceLauncher } from '../components/ServiceLauncher';

function makeArtCraftServices(count = 16): ServiceItem[] {
  return Array.from({ length: count }, (_, index) => ({
    id: `artcraft-app-${index + 1}`,
    name: index === 5 ? 'Inkscape Studio' : `ArtCraft App ${index + 1}`,
    description: `Creative tool #${index + 1}`,
    url: `https://artcraft.example.com/app-${index + 1}`,
    icon: `artcraft-${index + 1}.svg`,
    openInNewTab: true,
    container: `artcraft-${index + 1}`,
    containerStatus: index === 0 ? 'healthy' : 'none',
  }));
}

function makeCatalog(): ServicesResponse {
  return {
    title: 'Clocktower',
    updatedAt: '2026-05-10T12:00:00Z',
    groups: [
      {
        id: 'media',
        name: 'Media',
        description: 'Streaming and media library',
        icon: 'media.svg',
        collapsed: false,
        services: [
          {
            id: 'jellyfin',
            name: 'Jellyfin',
            description: 'Media server',
            url: 'https://jellyfin.example.com',
            icon: 'jellyfin.svg',
            openInNewTab: true,
            container: 'jellyfin',
            containerStatus: 'healthy',
          },
          {
            id: 'sonarr',
            name: 'Sonarr',
            description: 'TV automation',
            url: 'javascript:alert(1)',
            icon: 'sonarr.svg',
            openInNewTab: false,
            container: 'sonarr',
            containerStatus: 'unhealthy',
          },
        ],
      },
      {
        id: 'artcraft-creative-suite',
        name: 'ArtCraft Creative Suite',
        description: '16 creative studio apps',
        icon: 'artcraft.svg',
        collapsed: true,
        services: makeArtCraftServices(16),
      },
    ],
  };
}

describe('components/ServiceLauncher', () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it('renders unified standard cards across groups, collapsed Studio Bay shelf, and global Standard/Compact toggle', () => {
    const onToggleGroup = vi.fn();
    const catalog = makeCatalog();

    const { rerender } = render(
      <ServiceLauncher
        servicesData={catalog}
        isLoading={false}
        error={null}
        onRetry={vi.fn()}
        searchQuery=""
        onSearchChange={vi.fn()}
        expandedGroups={{}}
        onToggleGroup={onToggleGroup}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
      />,
    );

    expect(document.querySelector('[data-ct-service-groups]')).not.toBeNull();

    // "All" tab displays total service count (2 + 16 = 18), not group count (2)
    const allTab = screen.getByRole('button', { name: 'All 18' });
    expect(allTab).toBeInTheDocument();
    expect(allTab.className).toContain('min-w-11');

    const mediaGroup = document.querySelector('[data-ct-group="media"]') as HTMLElement;
    const artcraftGroup = document.querySelector(
      '[data-ct-group="artcraft-creative-suite"]',
    ) as HTMLElement;
    expect(mediaGroup).not.toBeNull();
    expect(artcraftGroup).not.toBeNull();

    // Standard cards render consistently with hostname hover tooltip on the primary link
    expect(within(mediaGroup).getByRole('button')).toHaveAttribute('aria-expanded', 'true');
    const mediaCards = mediaGroup.querySelectorAll('[data-ct-service-card]');
    expect(mediaCards).toHaveLength(2);
    expect(mediaCards[0]).toHaveAttribute('data-ct-card-density', 'standard');
    expect(mediaCards[0]?.querySelector('a')).toHaveAttribute(
      'title',
      'Jellyfin — jellyfin.example.com',
    );

    // Collapsed ArtCraft renders Studio Bay Preview Shelf with miniature icons + overflow chip
    const artcraftToggle = within(artcraftGroup).getByRole('button');
    expect(artcraftToggle).toHaveAttribute('aria-expanded', 'false');
    expect(artcraftGroup.querySelectorAll('[data-ct-service-card]')).toHaveLength(0);
    expect(within(artcraftGroup).getByText('Open Studio')).toBeInTheDocument();
    expect(within(artcraftGroup).getByText('+7')).toBeInTheDocument();
    expect(artcraftGroup.querySelectorAll('img')).toHaveLength(9);

    fireEvent.click(artcraftToggle);
    expect(onToggleGroup).toHaveBeenCalledWith('artcraft-creative-suite');

    rerender(
      <ServiceLauncher
        servicesData={catalog}
        isLoading={false}
        error={null}
        onRetry={vi.fn()}
        searchQuery=""
        onSearchChange={vi.fn()}
        expandedGroups={{ 'artcraft-creative-suite': true }}
        onToggleGroup={onToggleGroup}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
      />,
    );

    expect(within(artcraftGroup).getByRole('button')).toHaveAttribute('aria-expanded', 'true');
    expect(within(artcraftGroup).getByText('Close Studio')).toBeInTheDocument();
    const studioCards = artcraftGroup.querySelectorAll('[data-ct-service-card]');
    expect(studioCards).toHaveLength(16);
    // Expanded ArtCraft matches Media's standard card density
    expect(studioCards[0]).toHaveAttribute('data-ct-card-density', 'standard');

    // Global Compact toggle switches ALL groups consistently and persists preference
    const compactBtn = screen.getByRole('button', { name: 'Compact view' });
    const standardBtn = screen.getByRole('button', { name: 'Standard view' });
    expect(standardBtn).toHaveAttribute('aria-pressed', 'true');
    expect(compactBtn).toHaveAttribute('aria-pressed', 'false');

    fireEvent.click(compactBtn);
    expect(compactBtn).toHaveAttribute('aria-pressed', 'true');
    expect(mediaGroup.querySelector('[data-ct-service-card="jellyfin"]')).toHaveAttribute(
      'data-ct-card-density',
      'compact',
    );
    expect(artcraftGroup.querySelector('[data-ct-service-card="artcraft-app-1"]')).toHaveAttribute(
      'data-ct-card-density',
      'compact',
    );
    expect(window.localStorage.getItem('clocktower:card_density')).toBe('compact');

    fireEvent.click(standardBtn);
    expect(artcraftGroup.querySelector('[data-ct-service-card="artcraft-app-1"]')).toHaveAttribute(
      'data-ct-card-density',
      'standard',
    );
    expect(window.localStorage.getItem('clocktower:card_density')).toBe('standard');
  });

  it('shows collapsed Studio Matrix immediately when selected via group filter tab', () => {
    render(
      <ServiceLauncher
        servicesData={makeCatalog()}
        isLoading={false}
        error={null}
        onRetry={vi.fn()}
        searchQuery=""
        onSearchChange={vi.fn()}
        expandedGroups={{}}
        onToggleGroup={vi.fn()}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: 'ArtCraft Creative Suite 16' }));

    expect(document.querySelector('[data-ct-group="media"]')).toBeNull();
    const artcraftGroup = document.querySelector(
      '[data-ct-group="artcraft-creative-suite"]',
    ) as HTMLElement;
    expect(artcraftGroup.querySelectorAll('[data-ct-service-card]')).toHaveLength(16);
  });

  it('auto-expands matching collapsed Studio group on search and wires Clear search / Clear filter', () => {
    const onSearchChange = vi.fn();
    const catalog = makeCatalog();

    const { rerender } = render(
      <ServiceLauncher
        servicesData={catalog}
        isLoading={false}
        error={null}
        onRetry={vi.fn()}
        searchQuery="inkscape"
        onSearchChange={onSearchChange}
        expandedGroups={{}}
        onToggleGroup={vi.fn()}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
      />,
    );

    const input = screen.getByRole('searchbox', { name: 'Filter services' });
    fireEvent.change(input, { target: { value: 'jellyfin' } });
    expect(onSearchChange).toHaveBeenCalledWith('jellyfin');

    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(onSearchChange).toHaveBeenCalledWith('');

    expect(document.querySelector('[data-ct-group="media"]')).toBeNull();
    const artcraftGroup = document.querySelector(
      '[data-ct-group="artcraft-creative-suite"]',
    ) as HTMLElement;
    expect(artcraftGroup.querySelectorAll('[data-ct-service-card]')).toHaveLength(1);
    expect(screen.getByText('Inkscape Studio')).toBeInTheDocument();

    rerender(
      <ServiceLauncher
        servicesData={catalog}
        isLoading={false}
        error={null}
        onRetry={vi.fn()}
        searchQuery="nonexistent-service-xyz"
        onSearchChange={onSearchChange}
        expandedGroups={{}}
        onToggleGroup={vi.fn()}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
      />,
    );

    expect(screen.getByText('No services match "nonexistent-service-xyz"')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filter' }));
    expect(onSearchChange).toHaveBeenCalledWith('');
  });

  it('renders Swiss monogram SVG fallback on error, omits healthy badges while showing unhealthy status, and blocks unsafe URLs', () => {
    render(
      <ServiceLauncher
        servicesData={makeCatalog()}
        isLoading={false}
        error={null}
        onRetry={vi.fn()}
        searchQuery=""
        onSearchChange={vi.fn()}
        expandedGroups={{ 'artcraft-creative-suite': true }}
        onToggleGroup={vi.fn()}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
      />,
    );

    const jellyfinCard = document.querySelector('[data-ct-service-card="jellyfin"]') as HTMLElement;
    const jellyfinLink = jellyfinCard.querySelector('a') as HTMLAnchorElement;
    expect(jellyfinLink).not.toBeNull();
    expect(jellyfinLink).toHaveAttribute('href', 'https://jellyfin.example.com');
    // Healthy cards omit status badge clutter
    expect(jellyfinCard.querySelector('[data-ct-status]')).toBeNull();

    const jellyfinImg = jellyfinCard.querySelector('img') as HTMLImageElement;
    expect(jellyfinImg).toHaveAttribute('src', '/icons/jellyfin.svg');
    fireEvent.error(jellyfinImg);
    expect(jellyfinCard.querySelector('img')).toBeNull();
    expect(jellyfinCard.querySelector('svg[viewBox="0 0 32 32"]')).not.toBeNull();

    // Unsafe URL renders disabled div rather than <a> and always displays unhealthy text
    const sonarrCard = document.querySelector('[data-ct-service-card="sonarr"]') as HTMLElement;
    expect(sonarrCard.tagName).toBe('DIV');
    expect(sonarrCard).toHaveAttribute('aria-disabled', 'true');
    expect(sonarrCard.querySelector('[data-ct-status="unhealthy"]')).not.toBeNull();
    expect(within(sonarrCard).getByText('unhealthy')).toBeInTheDocument();

    // containerStatus: 'none' omits status badge
    const app2Card = document.querySelector(
      '[data-ct-service-card="artcraft-app-2"]',
    ) as HTMLElement;
    expect(app2Card.querySelector('[data-ct-status]')).toBeNull();
  });

  it('uses a single contextual Expand all / Collapse all toggle and supports showQuickLaunch=false', () => {
    const onExpandAll = vi.fn();
    const onCollapseAll = vi.fn();

    const { rerender } = render(
      <ServiceLauncher
        servicesData={makeCatalog()}
        isLoading={false}
        error={null}
        onRetry={vi.fn()}
        searchQuery=""
        onSearchChange={vi.fn()}
        expandedGroups={{}}
        onToggleGroup={vi.fn()}
        onExpandAll={onExpandAll}
        onCollapseAll={onCollapseAll}
        showQuickLaunch={false}
        favorites={['jellyfin']}
      />,
    );

    expect(document.querySelector('[data-ct-quick-launch]')).toBeNull();
    const expandBtn = screen.getByRole('button', { name: 'Expand all groups' });
    expect(expandBtn).toHaveAttribute('title', 'Expand all groups');
    fireEvent.click(expandBtn);
    expect(onExpandAll).toHaveBeenCalledTimes(1);

    rerender(
      <ServiceLauncher
        servicesData={makeCatalog()}
        isLoading={false}
        error={null}
        onRetry={vi.fn()}
        searchQuery=""
        onSearchChange={vi.fn()}
        expandedGroups={{ media: true, 'artcraft-creative-suite': true }}
        onToggleGroup={vi.fn()}
        onExpandAll={onExpandAll}
        onCollapseAll={onCollapseAll}
      />,
    );
    const collapseBtn = screen.getByRole('button', { name: 'Collapse all groups' });
    expect(collapseBtn).toHaveAttribute('title', 'Collapse all groups');
    fireEvent.click(collapseBtn);
    expect(onCollapseAll).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('heading', { level: 2, name: 'Apps' })).toBeInTheDocument();
  });

  it('renders empty catalog and 503 catalog_unavailable error with Retry button', () => {
    const onRetry = vi.fn();
    const { rerender } = render(
      <ServiceLauncher
        servicesData={{ title: 'Clocktower', updatedAt: '2026-05-10T12:00:00Z', groups: [] }}
        isLoading={false}
        error={null}
        onRetry={onRetry}
        searchQuery=""
        onSearchChange={vi.fn()}
        expandedGroups={{}}
        onToggleGroup={vi.fn()}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
      />,
    );

    expect(screen.getByText('No services configured for your account')).toBeInTheDocument();

    rerender(
      <ServiceLauncher
        servicesData={null}
        isLoading={false}
        error={new Error('Service catalog failed to load')}
        onRetry={onRetry}
        searchQuery=""
        onSearchChange={vi.fn()}
        expandedGroups={{}}
        onToggleGroup={vi.fn()}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
      />,
    );

    expect(screen.getByText('Service catalog unavailable')).toBeInTheDocument();
    expect(screen.getByText('Service catalog failed to load')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });

  it('renders Quick Launch row pruned against RBAC catalog and admin container log links with unhealthy highlight', () => {
    const onToggleFavorite = vi.fn();
    const { rerender } = render(
      <ServiceLauncher
        servicesData={makeCatalog()}
        isLoading={false}
        error={null}
        onRetry={vi.fn()}
        searchQuery=""
        onSearchChange={vi.fn()}
        expandedGroups={{}}
        onToggleGroup={vi.fn()}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
        favorites={['jellyfin', 'revoked-admin-service']}
        canPinMore
        onToggleFavorite={onToggleFavorite}
        containerLogsUrlTemplate="https://logs.example.test/container/{container}"
      />,
    );

    const quickLaunch = document.querySelector('[data-ct-quick-launch]') as HTMLElement;
    expect(quickLaunch).not.toBeNull();
    expect(quickLaunch.querySelectorAll('[data-ct-service-card]')).toHaveLength(1);
    expect(quickLaunch.querySelector('[data-ct-service-card="jellyfin"]')).not.toBeNull();

    // Unpin button inside Quick Launch invokes handler
    fireEvent.click(quickLaunch.querySelector('[data-ct-pin-service="jellyfin"]') as HTMLElement);
    expect(onToggleFavorite).toHaveBeenCalledWith('jellyfin');

    // Admin log deep-links render with alert highlight on unhealthy/exited cards
    const jellyfinLogLink = document.querySelector(
      '[data-ct-service-groups] [data-ct-container-logs="jellyfin"]',
    ) as HTMLAnchorElement;
    expect(jellyfinLogLink).toHaveAttribute('href', 'https://logs.example.test/container/jellyfin');
    expect(jellyfinLogLink).not.toHaveAttribute('data-ct-logs-alert');

    const sonarrLogLink = document.querySelector(
      '[data-ct-service-groups] [data-ct-container-logs="sonarr"]',
    ) as HTMLAnchorElement;
    expect(sonarrLogLink).toHaveAttribute('href', 'https://logs.example.test/container/sonarr');
    expect(sonarrLogLink).toHaveAttribute('data-ct-logs-alert', 'true');

    // Non-admin (template omitted) emits ZERO container log links
    rerender(
      <ServiceLauncher
        servicesData={makeCatalog()}
        isLoading={false}
        error={null}
        onRetry={vi.fn()}
        searchQuery=""
        onSearchChange={vi.fn()}
        expandedGroups={{}}
        onToggleGroup={vi.fn()}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
        favorites={['jellyfin']}
        canPinMore
        onToggleFavorite={onToggleFavorite}
      />,
    );
    expect(document.querySelectorAll('[data-ct-container-logs]')).toHaveLength(0);
  });
});
