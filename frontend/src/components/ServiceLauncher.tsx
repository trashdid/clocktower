import {
  AlertCircle,
  ChevronsDownUp,
  ChevronsUpDown,
  Layers,
  LayoutGrid,
  Pin,
  RefreshCw,
  Rows3,
  Search,
  X,
} from 'lucide-react';
import { useMemo, useState, type ReactNode, type RefObject } from 'react';
import type { ServiceGroup, ServiceItem, ServicesResponse, WidgetData } from '../api/types';
import { ServiceCard, type CardDensity } from './ServiceCard';
import { ServiceGroupSection } from './ServiceGroupSection';
import { Button, IconButton, SectionHeading } from './ui';

export interface ServiceLauncherProps {
  servicesData: ServicesResponse | null;
  isLoading: boolean;
  isStale?: boolean;
  error: Error | null;
  onRetry: () => void;
  searchQuery: string;
  onSearchChange: (value: string) => void;
  searchInputRef?: RefObject<HTMLInputElement | null>;
  expandedGroups: Record<string, boolean>;
  onToggleGroup: (groupId: string) => void;
  onExpandAll: () => void;
  onCollapseAll: () => void;
  showQuickLaunch?: boolean;
  favorites?: readonly string[];
  canPinMore?: boolean;
  onToggleFavorite?: (serviceId: string) => void;
  containerLogsUrlTemplate?: string | null;
  serviceWidgetsById?: ReadonlyMap<string, WidgetData>;
  widgetsLoading?: boolean;
  revealedWidgets?: Readonly<Record<string, boolean>>;
  onToggleWidgetReveal?: (widgetId: string) => void;
  aboveGroupsSlot?: ReactNode;
  belowGroupsSlot?: ReactNode;
}

interface FilteredGroupEntry {
  group: ServiceGroup;
  originalIndex: number;
  totalCount: number;
}

const CARD_DENSITY_STORAGE_KEY = 'clocktower:card_density';

function readStoredDensity(): CardDensity {
  try {
    const raw = window.localStorage.getItem(CARD_DENSITY_STORAGE_KEY);
    if (raw === 'compact' || raw === 'standard') {
      return raw;
    }
  } catch {
    // Ignore storage access restrictions
  }
  return 'standard';
}

function writeStoredDensity(density: CardDensity): void {
  try {
    window.localStorage.setItem(CARD_DENSITY_STORAGE_KEY, density);
  } catch {
    // Ignore storage access restrictions
  }
}

function padTwo(value: number): string {
  return String(value).padStart(2, '0');
}

export function ServiceLauncher({
  servicesData,
  isLoading,
  isStale = false,
  error,
  onRetry,
  searchQuery,
  onSearchChange,
  searchInputRef,
  expandedGroups,
  onToggleGroup,
  onExpandAll,
  onCollapseAll,
  showQuickLaunch = true,
  favorites = [],
  canPinMore = true,
  onToggleFavorite,
  containerLogsUrlTemplate,
  serviceWidgetsById,
  widgetsLoading = false,
  revealedWidgets,
  onToggleWidgetReveal,
  aboveGroupsSlot,
  belowGroupsSlot,
}: ServiceLauncherProps) {
  const [selectedGroupId, setSelectedGroupId] = useState<string | null>(null);
  const [cardDensity, setCardDensity] = useState<CardDensity>(() => readStoredDensity());

  const handleDensityChange = (next: CardDensity) => {
    setCardDensity(next);
    writeStoredDensity(next);
  };

  const groups = useMemo(() => servicesData?.groups ?? [], [servicesData]);
  const favoriteIds = useMemo(() => new Set(favorites), [favorites]);

  // Dynamically prune pinned favorites against the server-side RBAC-filtered catalog.
  const pinnedServices = useMemo<ServiceItem[]>(() => {
    if (favorites.length === 0 || groups.length === 0) {
      return [];
    }
    const byId = new Map<string, ServiceItem>();
    for (const group of groups) {
      for (const service of group.services) {
        byId.set(service.id, service);
      }
    }
    const result: ServiceItem[] = [];
    for (const favId of favorites) {
      const matched = byId.get(favId);
      if (matched) {
        result.push(matched);
      }
    }
    return result;
  }, [favorites, groups]);

  const totalServiceCount = useMemo(
    () => groups.reduce((acc, group) => acc + group.services.length, 0),
    [groups],
  );
  const allGroupsExpanded = useMemo(
    () => groups.length > 0 && groups.every((g) => expandedGroups[g.id] ?? !g.collapsed),
    [groups, expandedGroups],
  );
  const activeGroupId =
    selectedGroupId !== null && groups.some((g) => g.id === selectedGroupId)
      ? selectedGroupId
      : null;

  const trimmedQuery = searchQuery.trim().toLowerCase();
  const isSearching = trimmedQuery.length > 0;

  const filteredGroups = useMemo<FilteredGroupEntry[]>(() => {
    const indexed = groups.map((group, originalIndex) => ({ group, originalIndex }));
    const groupScoped =
      activeGroupId !== null
        ? indexed.filter((entry) => entry.group.id === activeGroupId)
        : indexed;

    if (!isSearching) {
      return groupScoped.map(({ group, originalIndex }) => ({
        group,
        originalIndex,
        totalCount: group.services.length,
      }));
    }

    const result: FilteredGroupEntry[] = [];
    for (const { group, originalIndex } of groupScoped) {
      const groupMatches =
        group.name.toLowerCase().includes(trimmedQuery) ||
        group.id.toLowerCase().includes(trimmedQuery);

      const matchingServices = groupMatches
        ? group.services
        : group.services.filter(
            (service) =>
              service.name.toLowerCase().includes(trimmedQuery) ||
              service.description.toLowerCase().includes(trimmedQuery) ||
              service.id.toLowerCase().includes(trimmedQuery),
          );

      if (matchingServices.length > 0) {
        result.push({
          group: {
            ...group,
            services: matchingServices,
          },
          originalIndex,
          totalCount: group.services.length,
        });
      }
    }
    return result;
  }, [groups, activeGroupId, isSearching, trimmedQuery]);

  if (isLoading && !servicesData) {
    return (
      <div className="flex flex-col gap-6">
        <div className="flex items-center justify-between gap-4 border-b border-[var(--ct-border-subtle)] pb-3">
          <div className="flex gap-3">
            <div className="ct-skeleton h-5 w-14" />
            <div className="ct-skeleton h-5 w-20" />
            <div className="ct-skeleton h-5 w-28" />
          </div>
          <div className="ct-skeleton h-8 w-52" />
        </div>
        <section
          data-ct-service-groups=""
          aria-label="Service launcher"
          className="flex flex-col gap-6"
        >
          <div className="flex flex-col gap-3">
            <div className="ct-skeleton h-4 w-32" />
            <div className="ct-grid-standard">
              {Array.from({ length: 6 }, (_, idx) => (
                <div
                  key={idx}
                  style={{
                    backgroundColor: 'var(--ct-bg-surface)',
                    borderColor: 'var(--ct-border-subtle)',
                    borderRadius: 'var(--ct-radius-md)',
                  }}
                  className="flex flex-col gap-2.5 border p-3.5"
                >
                  <div className="flex items-center gap-2.5">
                    <div className="ct-skeleton h-9 w-9 shrink-0" />
                    <div className="ct-skeleton h-4 w-28" />
                  </div>
                  <div className="ct-skeleton h-3 w-full" />
                  <div className="ct-skeleton h-3 w-2/3" />
                </div>
              ))}
            </div>
          </div>
        </section>
      </div>
    );
  }

  if (!servicesData && error) {
    return (
      <section
        data-ct-service-groups=""
        aria-label="Service launcher"
        role="alert"
        style={{
          backgroundColor: 'var(--ct-bg-surface)',
          borderColor: 'var(--ct-status-error)',
          borderRadius: 'var(--ct-radius-lg)',
        }}
        className="flex flex-col items-start justify-between gap-4 border p-6 sm:flex-row sm:items-center"
      >
        <div className="flex items-start gap-3">
          <AlertCircle
            className="mt-0.5 h-5 w-5 shrink-0"
            style={{ color: 'var(--ct-status-error)' }}
            aria-hidden="true"
          />
          <div>
            <h2 style={{ color: 'var(--ct-text-primary)' }} className="text-sm font-semibold">
              Service catalog unavailable
            </h2>
            <p style={{ color: 'var(--ct-text-secondary)' }} className="mt-1 text-xs">
              {error.message || 'Unable to load authorized services.'}
            </p>
          </div>
        </div>
        <button
          type="button"
          onClick={onRetry}
          className="ct-btn-primary inline-flex cursor-pointer items-center gap-2 px-3.5 py-2 text-xs"
        >
          <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
          Retry
        </button>
      </section>
    );
  }

  if (groups.length === 0) {
    return (
      <section
        data-ct-service-groups=""
        aria-label="Service launcher"
        style={{
          backgroundColor: 'var(--ct-bg-surface)',
          borderColor: 'var(--ct-border-subtle)',
          borderRadius: 'var(--ct-radius-lg)',
        }}
        className="flex flex-col items-center justify-center gap-2 border px-6 py-12 text-center"
      >
        <Layers className="h-5 w-5" style={{ color: 'var(--ct-text-muted)' }} aria-hidden="true" />
        <p style={{ color: 'var(--ct-text-primary)' }} className="text-sm font-medium">
          No services configured for your account
        </p>
        <p style={{ color: 'var(--ct-text-muted)' }} className="max-w-sm text-xs">
          Services authorized for your groups in services.yaml will appear here automatically.
        </p>
      </section>
    );
  }

  const toggleAllLabel = allGroupsExpanded ? 'Collapse all groups' : 'Expand all groups';

  return (
    <div data-ct-apps-view="" className="flex flex-col gap-5">
      <div
        style={{ borderColor: 'var(--ct-border-subtle)' }}
        className="flex items-center justify-between gap-3 border-b pb-3"
      >
        <SectionHeading as="h2" count={padTwo(totalServiceCount)}>
          Apps
        </SectionHeading>
      </div>

      {/* Sticky Courtyard Workspace Control Bar (single-row at >=1024px) */}
      <div className="ct-courtyard-bar flex flex-col gap-2.5 py-2.5 lg:flex-row lg:items-center lg:justify-between">
        <div
          role="group"
          aria-label="Filter by service group"
          className="ct-scroll-strip flex min-w-0 flex-nowrap items-center gap-x-4 overflow-x-auto"
        >
          <button
            type="button"
            aria-pressed={activeGroupId === null}
            onClick={() => setSelectedGroupId(null)}
            className="ct-filter-tab inline-flex min-h-11 min-w-11 shrink-0 cursor-pointer items-center justify-center gap-1.5 px-1 text-[13px] font-medium whitespace-nowrap lg:min-h-9 lg:min-w-0"
          >
            <span>All</span>
            <span data-ct-mono="" style={{ color: 'var(--ct-text-muted)' }} className="text-[11px]">
              {padTwo(totalServiceCount)}
            </span>
          </button>

          {groups.map((group) => {
            const selected = activeGroupId === group.id;
            return (
              <button
                key={group.id}
                type="button"
                aria-pressed={selected}
                onClick={() => setSelectedGroupId(selected ? null : group.id)}
                className="ct-filter-tab inline-flex min-h-11 min-w-11 shrink-0 cursor-pointer items-center justify-center gap-1.5 px-1 text-[13px] font-medium whitespace-nowrap lg:min-h-9 lg:min-w-0"
              >
                <span>{group.name}</span>
                <span
                  data-ct-mono=""
                  style={{ color: 'var(--ct-text-muted)' }}
                  className="text-[11px]"
                >
                  {padTwo(group.services.length)}
                </span>
              </button>
            );
          })}
        </div>

        <div className="flex shrink-0 flex-wrap items-center gap-2 lg:flex-nowrap">
          <div className="ct-search-field relative flex min-w-[180px] flex-1 items-center lg:w-52 lg:flex-initial">
            <Search
              className="pointer-events-none absolute left-2.5 h-3.5 w-3.5 shrink-0"
              style={{ color: 'var(--ct-text-muted)' }}
              aria-hidden="true"
            />
            <input
              ref={searchInputRef}
              type="search"
              value={searchQuery}
              onChange={(e) => onSearchChange(e.target.value)}
              aria-label="Filter services"
              placeholder="Filter services..."
              style={{ color: 'var(--ct-text-primary)' }}
              className="min-h-11 w-full bg-transparent py-1.5 pr-11 pl-8 text-xs outline-none placeholder:text-[var(--ct-text-muted)] lg:min-h-9 lg:pr-9"
            />
            {searchQuery ? (
              <IconButton
                onClick={() => onSearchChange('')}
                aria-label="Clear search"
                className="absolute right-0"
              >
                <X className="h-3.5 w-3.5" aria-hidden="true" />
              </IconButton>
            ) : (
              <kbd
                aria-hidden="true"
                className="ct-kbd pointer-events-none absolute right-2 hidden px-1.5 py-0.5 text-[11px] leading-none sm:inline"
              >
                /
              </kbd>
            )}
          </div>

          <div role="group" aria-label="Card density" className="ct-density-toggle shrink-0">
            <button
              type="button"
              aria-label="Standard view"
              title="Standard cards"
              aria-pressed={cardDensity === 'standard'}
              onClick={() => handleDensityChange('standard')}
              className="ct-density-btn cursor-pointer"
            >
              <LayoutGrid className="h-3.5 w-3.5" aria-hidden="true" />
            </button>
            <button
              type="button"
              aria-label="Compact view"
              title="Compact cards"
              aria-pressed={cardDensity === 'compact'}
              onClick={() => handleDensityChange('compact')}
              className="ct-density-btn cursor-pointer"
            >
              <Rows3 className="h-3.5 w-3.5" aria-hidden="true" />
            </button>
          </div>

          <Button
            variant="ghost"
            size="sm"
            onClick={allGroupsExpanded ? onCollapseAll : onExpandAll}
            aria-label={toggleAllLabel}
            title={toggleAllLabel}
            className="shrink-0"
          >
            {allGroupsExpanded ? (
              <>
                <ChevronsDownUp className="h-3.5 w-3.5" aria-hidden="true" />
                <span className="hidden sm:inline">Collapse all</span>
              </>
            ) : (
              <>
                <ChevronsUpDown className="h-3.5 w-3.5" aria-hidden="true" />
                <span className="hidden sm:inline">Expand all</span>
              </>
            )}
          </Button>
        </div>
      </div>

      {isStale && (
        <div
          role="status"
          style={{
            backgroundColor: 'var(--ct-bg-surface)',
            borderColor: 'var(--ct-status-warn)',
            borderRadius: 'var(--ct-radius-md)',
          }}
          className="flex flex-wrap items-center justify-between gap-2 border px-4 py-2.5 text-xs"
        >
          <span style={{ color: 'var(--ct-text-secondary)' }}>
            Showing cached service catalog — background refresh failed.
          </span>
          <button
            type="button"
            onClick={onRetry}
            className="ct-link-mono cursor-pointer font-medium"
          >
            Retry
          </button>
        </div>
      )}

      {showQuickLaunch && pinnedServices.length > 0 && !isSearching && activeGroupId === null && (
        <section data-ct-quick-launch="" aria-label="Quick Launch" className="flex flex-col gap-3">
          <div style={{ borderColor: 'var(--ct-border-subtle)' }} className="border-b pb-2">
            <SectionHeading as="h2" accent="secondary" count={padTwo(pinnedServices.length)}>
              <span className="inline-flex items-center gap-2">
                <Pin
                  className="h-3.5 w-3.5 shrink-0"
                  style={{ color: 'var(--ct-accent-secondary)' }}
                  aria-hidden="true"
                />
                <span>Quick Launch</span>
              </span>
            </SectionHeading>
          </div>

          <div className={cardDensity === 'compact' ? 'ct-grid-compact' : 'ct-grid-standard'}>
            {pinnedServices.map((service) => {
              const widget = service.widgetId
                ? serviceWidgetsById?.get(service.widgetId)
                : undefined;
              const isWidgetBlurred = Boolean(widget?.sensitive && !revealedWidgets?.[widget.id]);
              return (
                <ServiceCard
                  key={`quick-${service.id}`}
                  service={service}
                  variant={cardDensity}
                  isPinned
                  canPin={canPinMore}
                  onTogglePin={onToggleFavorite}
                  containerLogsUrlTemplate={containerLogsUrlTemplate}
                  widget={widget}
                  widgetsLoading={widgetsLoading}
                  isWidgetBlurred={isWidgetBlurred}
                  onToggleWidgetReveal={onToggleWidgetReveal}
                />
              );
            })}
          </div>
        </section>
      )}

      {aboveGroupsSlot}

      <section
        data-ct-service-groups=""
        aria-label="Service groups"
        className="flex flex-col gap-7"
      >
        {filteredGroups.length === 0 ? (
          <div
            style={{
              backgroundColor: 'var(--ct-bg-surface)',
              borderColor: 'var(--ct-border-subtle)',
              borderRadius: 'var(--ct-radius-md)',
            }}
            className="flex flex-col items-center justify-center gap-3 border px-6 py-12 text-center"
          >
            <p style={{ color: 'var(--ct-text-primary)' }} className="text-sm font-medium">
              {isSearching
                ? `No services match "${searchQuery.trim()}"`
                : 'No services match your current filters.'}
            </p>
            <button
              type="button"
              onClick={() => {
                onSearchChange('');
                setSelectedGroupId(null);
              }}
              className="ct-btn-primary cursor-pointer px-3.5 py-1.5 text-xs"
            >
              Clear filter
            </button>
          </div>
        ) : (
          filteredGroups.map(({ group, originalIndex, totalCount }) => {
            const isStudioShelf = group.collapsed || totalCount > 8;
            const expanded =
              isSearching ||
              activeGroupId === group.id ||
              (expandedGroups[group.id] ?? !group.collapsed);

            return (
              <ServiceGroupSection
                key={group.id}
                group={group}
                index={originalIndex}
                cardDensity={cardDensity}
                isStudioShelf={isStudioShelf}
                expanded={expanded}
                onToggle={onToggleGroup}
                totalCount={totalCount}
                favoriteIds={favoriteIds}
                canPinMore={canPinMore}
                onTogglePin={onToggleFavorite}
                containerLogsUrlTemplate={containerLogsUrlTemplate}
                serviceWidgetsById={serviceWidgetsById}
                widgetsLoading={widgetsLoading}
                revealedWidgets={revealedWidgets}
                onToggleWidgetReveal={onToggleWidgetReveal}
              />
            );
          })
        )}
      </section>

      {belowGroupsSlot}
    </div>
  );
}
