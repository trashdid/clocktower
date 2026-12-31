import { AlertCircle, RefreshCw } from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { WidgetData } from './api/types';
import { AuthExpiredView } from './components/AuthExpiredView';
import { CommandPalette, type CommandPaletteItem } from './components/CommandPalette';
import { Hero } from './components/Hero';
import { MediaStrip } from './components/MediaStrip';
import { OpsWorkspace } from './components/OpsWorkspace';
import { ServiceLauncher } from './components/ServiceLauncher';
import { ViewSwitcher, type OpsTabId, type WorkspaceView } from './components/ViewSwitcher';
import { WeatherWidget } from './components/WeatherWidget';
import { WidgetRail } from './components/WidgetRail';
import { WidgetCard } from './components/widgets/WidgetCard';
import { WidgetRegion } from './components/widgets/WidgetRegion';
import { useDashboardData } from './hooks/useDashboardData';
import { useUserPreferences } from './hooks/useUserPreferences';
import { useWeatherPreferences } from './hooks/useWeatherPreferences';
import { useWidgetPreferences, type WidgetId, type WidgetMeta } from './hooks/useWidgetPreferences';
import {
  deriveBackupsPillStatus,
  deriveOverallOpsStatus,
  deriveSecurityPillStatus,
  deriveUpdatesPillStatus,
} from './utils/adminStatus';
import { buildRoutePath, parseRoute } from './utils/routes';
import { safeUrl } from './utils/url';

function isEditableElement(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) {
    return false;
  }
  const tag = target.tagName;
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable;
}

export function App() {
  const weatherPrefs = useWeatherPreferences();
  const [activeView, setActiveView] = useState<WorkspaceView>(
    () => parseRoute(window.location.pathname).view,
  );
  const [activeOpsTab, setActiveOpsTab] = useState<OpsTabId>(
    () => parseRoute(window.location.pathname).opsTab,
  );

  const {
    authStatus,
    authResolution,
    me,
    services,
    telemetry,
    weather,
    mediaHighlights,
    widgets,
    adminSecurity,
    adminBackups,
    adminUpdates,
    adminShortcuts,
    triggerUpdatesRefresh,
    refreshAll,
    retryAuth,
  } = useDashboardData({
    weatherCoords: weatherPrefs.coords,
    activeView,
  });

  const [searchQuery, setSearchQuery] = useState('');
  const [isPaletteOpen, setIsPaletteOpen] = useState(false);
  const [isRefreshing, setIsRefreshing] = useState(false);
  const [revealedWidgets, setRevealedWidgets] = useState<Record<string, boolean>>({});

  const allWidgets = useMemo<WidgetData[]>(() => widgets.data?.widgets ?? [], [widgets.data]);

  const {
    sidebarWidgetsById,
    dynamicSidebarMeta,
    topWidgets,
    aboveGroupsWidgets,
    belowGroupsWidgets,
    serviceWidgetsById,
  } = useMemo(() => {
    const sidebarById = new Map<string, WidgetData>();
    const sidebarMeta: WidgetMeta[] = [];
    const top: WidgetData[] = [];
    const above: WidgetData[] = [];
    const below: WidgetData[] = [];
    const byServiceWidgetId = new Map<string, WidgetData>();

    for (const w of allWidgets) {
      switch (w.placement) {
        case 'sidebar':
          sidebarById.set(w.id, w);
          sidebarMeta.push({
            id: w.id,
            label: w.title,
            description: `Pluggable ${w.template} widget`,
          });
          break;
        case 'top':
          top.push(w);
          break;
        case 'above-groups':
          above.push(w);
          break;
        case 'below-groups':
          below.push(w);
          break;
        case 'service-card':
          byServiceWidgetId.set(w.id, w);
          break;
      }
    }

    return {
      sidebarWidgetsById: sidebarById,
      dynamicSidebarMeta: sidebarMeta,
      topWidgets: top,
      aboveGroupsWidgets: above,
      belowGroupsWidgets: below,
      serviceWidgetsById: byServiceWidgetId,
    };
  }, [allWidgets]);

  const {
    widgetOrder,
    enabledWidgets,
    catalog: widgetCatalog,
    toggleWidget,
    moveWidget,
    resetWidgets,
  } = useWidgetPreferences(me.data?.username, dynamicSidebarMeta);

  const {
    favorites,
    canPinMore,
    toggleFavorite,
    collapsedGroups,
    setGroupCollapsed,
    setAllGroupsCollapsed,
    privacyMode,
    togglePrivacyMode,
  } = useUserPreferences(me.data?.username);

  const prevPrivacyModeRef = useRef(privacyMode);
  useEffect(() => {
    if (privacyMode && !prevPrivacyModeRef.current) {
      setRevealedWidgets({});
    }
    prevPrivacyModeRef.current = privacyMode;
  }, [privacyMode]);

  const handleTogglePrivacyMode = useCallback(() => {
    if (!privacyMode) {
      setRevealedWidgets({});
    }
    togglePrivacyMode();
  }, [privacyMode, togglePrivacyMode]);

  const handleToggleWidgetReveal = useCallback((widgetId: string) => {
    setRevealedWidgets((prev) => ({
      ...prev,
      [widgetId]: !prev[widgetId],
    }));
  }, []);

  const widgetPaletteItems = useMemo<CommandPaletteItem[]>(() => {
    const items: CommandPaletteItem[] = [];
    for (const w of allWidgets) {
      if (w.sourceState !== 'ok' && w.sourceState !== 'stale') {
        continue;
      }
      // Omit sensitive widget items while blurred so hidden values never leak in search.
      if (w.sensitive && !revealedWidgets[w.id]) {
        continue;
      }
      for (let i = 0; i < w.items.length; i++) {
        const entry = w.items[i];
        if (!entry) {
          continue;
        }
        const safeHref = safeUrl(entry.url) ?? undefined;
        const keywords = [entry.subtitle, entry.meta, w.id].filter((k): k is string => Boolean(k));
        items.push({
          id: `${w.id}:${entry.id ?? i}`,
          label: entry.title,
          description: [entry.subtitle, entry.meta].filter(Boolean).join(' · ') || undefined,
          category: w.title,
          keywords,
          href: safeHref,
          openInNewTab: true,
        });
      }
    }
    return items;
  }, [allWidgets, revealedWidgets]);

  const expandedGroups = useMemo<Record<string, boolean>>(() => {
    const map: Record<string, boolean> = {};
    for (const [groupId, collapsed] of Object.entries(collapsedGroups)) {
      map[groupId] = !collapsed;
    }
    return map;
  }, [collapsedGroups]);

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
      const currentlyCollapsed = collapsedGroups[groupId] ?? group?.collapsed ?? false;
      setGroupCollapsed(groupId, !currentlyCollapsed);
    },
    [services.data, collapsedGroups, setGroupCollapsed],
  );

  const handleExpandAll = useCallback(() => {
    const groups = services.data?.groups ?? [];
    setAllGroupsCollapsed(
      groups.map((g) => g.id),
      false,
    );
  }, [services.data, setAllGroupsCollapsed]);

  const handleCollapseAll = useCallback(() => {
    const groups = services.data?.groups ?? [];
    setAllGroupsCollapsed(
      groups.map((g) => g.id),
      true,
    );
  }, [services.data, setAllGroupsCollapsed]);

  const handleRefresh = useCallback(() => {
    setIsRefreshing(true);
    void refreshAll().finally(() => {
      setIsRefreshing(false);
    });
  }, [refreshAll]);

  useEffect(() => {
    const handlePopState = () => {
      const next = parseRoute(window.location.pathname);
      setActiveView(next.view);
      setActiveOpsTab(next.opsTab);
    };
    window.addEventListener('popstate', handlePopState);
    return () => {
      window.removeEventListener('popstate', handlePopState);
    };
  }, []);

  useEffect(() => {
    if (authStatus !== 'authenticated' || !me.data) {
      return;
    }
    const userCanAccessOps = me.data.canViewTelemetry === true || me.data.isAdmin === true;
    if (!userCanAccessOps && activeView === 'ops') {
      setActiveView('dashboard');
      setActiveOpsTab('vitals');
      if (window.location.pathname !== '/') {
        window.history.replaceState(null, '', '/');
      }
      return;
    }
    if (userCanAccessOps && !me.data.isAdmin && activeView === 'ops' && activeOpsTab !== 'vitals') {
      setActiveOpsTab('vitals');
      const vitalsPath = buildRoutePath('ops', 'vitals');
      if (window.location.pathname !== vitalsPath) {
        window.history.replaceState(null, '', vitalsPath);
      }
    }
  }, [authStatus, me.data, activeView, activeOpsTab]);

  const handleSelectDashboard = useCallback(() => {
    setActiveView('dashboard');
    const nextPath = buildRoutePath('dashboard', 'vitals');
    if (window.location.pathname !== nextPath) {
      window.history.pushState(null, '', nextPath);
    }
  }, []);

  const handleSelectOps = useCallback((tab: OpsTabId) => {
    setActiveOpsTab(tab);
    setActiveView('ops');
    const nextPath = buildRoutePath('ops', tab);
    if (window.location.pathname !== nextPath) {
      window.history.pushState(null, '', nextPath);
    }
  }, []);

  const overallOpsStatus = useMemo(() => {
    if (!me.data?.isAdmin) {
      return undefined;
    }
    return deriveOverallOpsStatus([
      deriveSecurityPillStatus(
        adminSecurity.data,
        adminSecurity.isLoading,
        adminSecurity.isStale,
        adminSecurity.error,
      ),
      deriveBackupsPillStatus(
        adminBackups.data,
        adminBackups.isLoading,
        adminBackups.isStale,
        adminBackups.error,
      ),
      deriveUpdatesPillStatus(
        adminUpdates.data,
        adminUpdates.isLoading,
        adminUpdates.isStale,
        adminUpdates.error,
      ),
    ]);
  }, [me.data?.isAdmin, adminSecurity, adminBackups, adminUpdates]);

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

  const canAccessOps = me.data.canViewTelemetry === true || me.data.isAdmin === true;
  const effectiveView: WorkspaceView = canAccessOps ? activeView : 'dashboard';

  const renderSidebarWidget = (id: WidgetId) => {
    switch (id) {
      case 'weather':
        return (
          <WeatherWidget
            weather={weather.data}
            isLoading={weather.isLoading}
            isStale={weather.isStale}
            error={weather.error}
            unit={weatherPrefs.unit}
            onToggleUnit={weatherPrefs.toggleUnit}
            locationMode={weatherPrefs.locationMode}
            hasBrowserCoords={weatherPrefs.hasBrowserCoords}
            isLocating={weatherPrefs.isLocating}
            locationError={weatherPrefs.locationError}
            onRequestBrowserLocation={weatherPrefs.requestBrowserLocation}
          />
        );
      case 'media':
        return (
          <MediaStrip
            media={mediaHighlights.data}
            isLoading={mediaHighlights.isLoading}
            isStale={mediaHighlights.isStale}
            error={mediaHighlights.error}
          />
        );
      default: {
        const customWidget = sidebarWidgetsById.get(id);
        if (!customWidget) {
          return null;
        }
        const isBlurred = customWidget.sensitive && !revealedWidgets[customWidget.id];
        return (
          <WidgetCard
            widget={customWidget}
            variant="sidebar"
            isBlurred={isBlurred}
            onToggleReveal={handleToggleWidgetReveal}
          />
        );
      }
    }
  };

  return (
    <div data-ct-shell="" data-ct-privacy-mode={privacyMode ? 'true' : 'false'}>
      <div className="ct-layout-grid">
        {/* Left Architectural Column — Clock & Modular Personal Widget Rail */}
        <aside className="ct-tower" aria-label="Clocktower Widgets">
          <div className="ct-tower-body">
            <div className="flex flex-col">
              <Hero
                me={me.data}
                dashboardTitle={services.data?.title}
                onOpenCommandPalette={() => setIsPaletteOpen(true)}
                onRefresh={handleRefresh}
                isRefreshing={isRefreshing}
                privacyMode={privacyMode}
                onTogglePrivacyMode={handleTogglePrivacyMode}
                viewSwitcher={
                  canAccessOps ? (
                    <ViewSwitcher
                      activeView={effectiveView}
                      activeOpsTab={activeOpsTab}
                      isAdmin={me.data.isAdmin}
                      opsStatus={overallOpsStatus}
                      onSelectDashboard={handleSelectDashboard}
                      onSelectOps={handleSelectOps}
                    />
                  ) : undefined
                }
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

            <div className="ct-tower-widgets-col">
              <WidgetRail
                widgetOrder={widgetOrder}
                enabledWidgets={enabledWidgets}
                catalog={widgetCatalog}
                onToggleWidget={toggleWidget}
                onMoveWidget={moveWidget}
                onResetWidgets={resetWidgets}
                renderWidget={renderSidebarWidget}
              />
            </div>
          </div>
        </aside>

        {/* Right Fluid Workspace Canvas — Dashboard Services or Unified System & Ops Hub */}
        <main className="ct-courtyard">
          <div className="ct-courtyard-inner">
            {effectiveView === 'ops' && canAccessOps ? (
              <OpsWorkspace
                isAdmin={me.data.isAdmin}
                activeTab={activeOpsTab}
                onSelectTab={handleSelectOps}
                onBackToDashboard={handleSelectDashboard}
                telemetry={telemetry.data}
                telemetryLoading={telemetry.isLoading}
                telemetryStale={telemetry.isStale}
                telemetryError={telemetry.error}
                security={adminSecurity.data}
                securityLoading={adminSecurity.isLoading}
                securityStale={adminSecurity.isStale}
                securityError={adminSecurity.error}
                backups={adminBackups.data}
                backupsLoading={adminBackups.isLoading}
                backupsStale={adminBackups.isStale}
                backupsError={adminBackups.error}
                updates={adminUpdates.data}
                updatesLoading={adminUpdates.isLoading}
                updatesStale={adminUpdates.isStale}
                updatesError={adminUpdates.error}
                shortcuts={adminShortcuts.data?.shortcuts ?? []}
                onTriggerUpdatesRefresh={triggerUpdatesRefresh}
              />
            ) : (
              <>
                <WidgetRegion
                  placement="top"
                  widgets={topWidgets}
                  revealedWidgets={revealedWidgets}
                  onToggleReveal={handleToggleWidgetReveal}
                />
                <ServiceLauncher
                  servicesData={services.data}
                  isLoading={services.isLoading}
                  isStale={services.isStale}
                  error={services.error}
                  onRetry={() => void services.refetch()}
                  searchQuery={searchQuery}
                  onSearchChange={setSearchQuery}
                  searchInputRef={searchInputRef}
                  expandedGroups={expandedGroups}
                  onToggleGroup={handleToggleGroup}
                  onExpandAll={handleExpandAll}
                  onCollapseAll={handleCollapseAll}
                  favorites={favorites}
                  canPinMore={canPinMore}
                  onToggleFavorite={toggleFavorite}
                  containerLogsUrlTemplate={
                    me.data.isAdmin ? adminShortcuts.data?.containerLogsUrlTemplate : undefined
                  }
                  serviceWidgetsById={serviceWidgetsById}
                  widgetsLoading={widgets.isLoading}
                  revealedWidgets={revealedWidgets}
                  onToggleWidgetReveal={handleToggleWidgetReveal}
                  aboveGroupsSlot={
                    <WidgetRegion
                      placement="above-groups"
                      widgets={aboveGroupsWidgets}
                      revealedWidgets={revealedWidgets}
                      onToggleReveal={handleToggleWidgetReveal}
                    />
                  }
                  belowGroupsSlot={
                    <WidgetRegion
                      placement="below-groups"
                      widgets={belowGroupsWidgets}
                      revealedWidgets={revealedWidgets}
                      onToggleReveal={handleToggleWidgetReveal}
                    />
                  }
                />
              </>
            )}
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
        adminShortcuts={me.data.isAdmin ? (adminShortcuts.data?.shortcuts ?? []) : undefined}
        activeView={effectiveView}
        onSelectDashboard={canAccessOps ? handleSelectDashboard : undefined}
        onSelectOps={canAccessOps ? handleSelectOps : undefined}
        privacyMode={privacyMode}
        onTogglePrivacyMode={handleTogglePrivacyMode}
        extraItems={widgetPaletteItems}
      />
    </div>
  );
}

export default App;
