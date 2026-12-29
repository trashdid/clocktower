import { AlertCircle, RefreshCw } from 'lucide-react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { AuthExpiredView } from './components/AuthExpiredView';
import { CommandPalette } from './components/CommandPalette';
import { Hero } from './components/Hero';
import { MediaStrip } from './components/MediaStrip';
import { ServiceLauncher } from './components/ServiceLauncher';
import { TelemetryBar } from './components/TelemetryBar';
import { WeatherWidget } from './components/WeatherWidget';
import { useDashboardData } from './hooks/useDashboardData';

function isEditableElement(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) {
    return false;
  }
  const tag = target.tagName;
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable;
}

export function App() {
  const {
    authStatus,
    authResolution,
    me,
    services,
    telemetry,
    weather,
    mediaHighlights,
    refreshAll,
    retryAuth,
  } = useDashboardData();

  const [searchQuery, setSearchQuery] = useState('');
  const [isPaletteOpen, setIsPaletteOpen] = useState(false);
  const [groupOverrides, setGroupOverrides] = useState<Record<string, boolean>>({});
  const [isRefreshing, setIsRefreshing] = useState(false);

  const searchInputRef = useRef<HTMLInputElement | null>(null);
  const isPaletteOpenRef = useRef(isPaletteOpen);
  isPaletteOpenRef.current = isPaletteOpen;

  useEffect(() => {
    const handleGlobalKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setIsPaletteOpen((prev) => !prev);
        return;
      }

      if (
        e.key === '/' &&
        !e.metaKey &&
        !e.ctrlKey &&
        !e.altKey &&
        !isPaletteOpenRef.current &&
        !isEditableElement(e.target)
      ) {
        if (searchInputRef.current) {
          e.preventDefault();
          searchInputRef.current.focus();
        }
      }
    };

    window.addEventListener('keydown', handleGlobalKeyDown);
    return () => {
      window.removeEventListener('keydown', handleGlobalKeyDown);
    };
  }, []);

  const handleToggleGroup = useCallback(
    (groupId: string) => {
      const group = services.data?.groups.find((g) => g.id === groupId);
      setGroupOverrides((prev) => {
        const current = prev[groupId] ?? !(group?.collapsed ?? false);
        return {
          ...prev,
          [groupId]: !current,
        };
      });
    },
    [services.data],
  );

  const handleExpandAll = useCallback(() => {
    const groups = services.data?.groups ?? [];
    const next: Record<string, boolean> = {};
    for (const group of groups) {
      next[group.id] = true;
    }
    setGroupOverrides(next);
  }, [services.data]);

  const handleCollapseAll = useCallback(() => {
    const groups = services.data?.groups ?? [];
    const next: Record<string, boolean> = {};
    for (const group of groups) {
      next[group.id] = false;
    }
    setGroupOverrides(next);
  }, [services.data]);

  const handleRefresh = useCallback(() => {
    setIsRefreshing(true);
    void refreshAll().finally(() => {
      setIsRefreshing(false);
    });
  }, [refreshAll]);

  if (authStatus === 'unauthenticated') {
    return (
      <div data-ct-shell="">
        <AuthExpiredView
          resolution={authResolution}
          onRetry={() => void retryAuth()}
          isRetrying={me.isLoading}
        />
      </div>
    );
  }

  if (authStatus !== 'authenticated') {
    const authError = me.error ?? me.refreshError;
    if (authError && !me.isLoading) {
      return (
        <div data-ct-shell="" className="flex min-h-screen items-center justify-center px-4">
          <div role="alert" className="ct-lockplate flex w-full max-w-md flex-col gap-4 p-7">
            <div className="flex items-center gap-2.5">
              <AlertCircle
                className="h-5 w-5 shrink-0"
                style={{ color: 'var(--ct-status-error)' }}
                aria-hidden="true"
              />
              <h1 style={{ color: 'var(--ct-text-primary)' }} className="text-base font-semibold">
                Unable to reach Clocktower API
              </h1>
            </div>
            <p style={{ color: 'var(--ct-text-secondary)' }} className="text-sm leading-relaxed">
              {authError.message || 'An unexpected error occurred while loading your session.'}
            </p>
            <div>
              <button
                type="button"
                onClick={() => void retryAuth()}
                className="ct-btn-primary inline-flex cursor-pointer items-center gap-2 px-4 py-2 text-sm"
              >
                <RefreshCw className="h-4 w-4" aria-hidden="true" />
                Retry
              </button>
            </div>
          </div>
        </div>
      );
    }

    return (
      <div data-ct-shell="" aria-busy="true" aria-label="Loading Clocktower">
        <div className="ct-layout-grid">
          {/* Tower Loading Skeleton */}
          <aside className="ct-tower" aria-hidden="true">
            <div className="flex items-center justify-between border-b border-[var(--ct-border-subtle)] px-5 py-3">
              <div className="ct-skeleton h-4 w-24" />
              <div className="ct-skeleton h-7 w-7" />
            </div>
            <div className="flex items-center gap-4 px-5 py-4">
              <div
                style={{ borderColor: 'var(--ct-border-subtle)' }}
                className="h-[76px] w-[76px] shrink-0 rounded-full border"
              />
              <div className="flex flex-1 flex-col gap-2">
                <div className="ct-skeleton h-8 w-28" />
                <div className="ct-skeleton h-3 w-24" />
                <div className="ct-skeleton h-3.5 w-32" />
              </div>
            </div>
            <div className="border-t border-[var(--ct-border-subtle)] px-5 py-3">
              <div className="ct-skeleton h-6 w-full" />
            </div>
            <div className="flex flex-col gap-3.5 border-t border-[var(--ct-border-subtle)] px-5 py-4">
              <div className="ct-skeleton h-7 w-full" />
              <div className="ct-skeleton h-6 w-full" />
              <div className="ct-skeleton h-3 w-full" />
              <div className="ct-skeleton h-3 w-full" />
            </div>
          </aside>

          {/* Courtyard Loading Skeleton */}
          <main className="ct-courtyard" aria-hidden="true">
            <div className="ct-courtyard-inner">
              <div className="flex items-center justify-between border-b border-[var(--ct-border-subtle)] pb-3">
                <div className="flex gap-3">
                  <div className="ct-skeleton h-5 w-16" />
                  <div className="ct-skeleton h-5 w-24" />
                </div>
                <div className="ct-skeleton h-8 w-52" />
              </div>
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
          </main>
        </div>
      </div>
    );
  }

  if (!me.data) {
    return null;
  }

  return (
    <div data-ct-shell="">
      <div className="ct-layout-grid">
        {/* Left Architectural Instrument Column — The Horological Tower */}
        <aside className="ct-tower" aria-label="Clocktower Instruments">
          <div className="ct-tower-body">
            <div className="flex flex-col">
              <Hero
                me={me.data}
                dashboardTitle={services.data?.title}
                onOpenCommandPalette={() => setIsPaletteOpen(true)}
                onRefresh={handleRefresh}
                isRefreshing={isRefreshing}
              />

              <WeatherWidget
                weather={weather.data}
                isLoading={weather.isLoading}
                isStale={weather.isStale}
                error={weather.error}
              />

              {/* Recessed Command Palette Trigger Bar */}
              <div
                style={{ borderColor: 'var(--ct-border-subtle)' }}
                className="hidden border-t px-5 py-3 md:block"
              >
                <button
                  type="button"
                  onClick={() => setIsPaletteOpen(true)}
                  aria-label="Open command palette"
                  className="ct-command-trigger flex w-full cursor-pointer items-center justify-between gap-2 px-3 py-2 text-left text-xs"
                >
                  <span className="inline-flex min-w-0 items-center gap-2">
                    <span
                      data-ct-mono=""
                      aria-hidden="true"
                      style={{ color: 'var(--ct-accent-primary)' }}
                      className="font-semibold"
                    >
                      &gt;
                    </span>
                    <span className="truncate">Command palette...</span>
                  </span>
                  <kbd className="ct-kbd shrink-0 px-1.5 py-0.5 text-[10px] leading-none">⌘K</kbd>
                </button>
              </div>
            </div>

            <div
              style={{ borderColor: 'var(--ct-border-subtle)' }}
              className="ct-tower-vitals-col border-t"
            >
              <TelemetryBar
                telemetry={telemetry.data}
                isLoading={telemetry.isLoading}
                isStale={telemetry.isStale}
                error={telemetry.error}
              />
            </div>

            <div className="ct-tower-media-col">
              <MediaStrip
                media={mediaHighlights.data}
                isLoading={mediaHighlights.isLoading}
                isStale={mediaHighlights.isStale}
                error={mediaHighlights.error}
              />
            </div>
          </div>

          {/* Reserved Phase 5 Admin Operations Plinth Slot (unrendered / 0px for non-admins) */}
          <div className="ct-tower-ops-slot" aria-hidden="true" />
        </aside>

        {/* Right Fluid Workspace Canvas — Pure Searchable Application Courtyard */}
        <main className="ct-courtyard">
          <div className="ct-courtyard-inner">
            <ServiceLauncher
              servicesData={services.data}
              isLoading={services.isLoading}
              isStale={services.isStale}
              error={services.error}
              onRetry={() => void services.refetch()}
              searchQuery={searchQuery}
              onSearchChange={setSearchQuery}
              searchInputRef={searchInputRef}
              expandedGroups={groupOverrides}
              onToggleGroup={handleToggleGroup}
              onExpandAll={handleExpandAll}
              onCollapseAll={handleCollapseAll}
            />
          </div>
        </main>
      </div>

      <CommandPalette
        isOpen={isPaletteOpen}
        onClose={() => setIsPaletteOpen(false)}
        groups={services.data?.groups ?? []}
        me={me.data}
        onExpandAll={handleExpandAll}
        onCollapseAll={handleCollapseAll}
        onRefreshNow={handleRefresh}
      />
    </div>
  );
}

export default App;
