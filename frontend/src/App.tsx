import { AlertCircle, RefreshCw, X } from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { ServiceItem, WidgetData } from './api/types';
import { AuthExpiredView } from './components/AuthExpiredView';
import { CommandPalette, type CommandPaletteItem } from './components/CommandPalette';
import { Hero } from './components/Hero';
import { HomeWorkspace } from './components/HomeWorkspace';
import { MediaStrip } from './components/MediaStrip';
import { OpsWorkspace } from './components/OpsWorkspace';
import { ServiceLauncher } from './components/ServiceLauncher';
import { WeatherWidget } from './components/WeatherWidget';
import { WidgetCustomizeModal } from './components/WidgetCustomizeModal';
import { WidgetCard } from './components/widgets/WidgetCard';
import { Button, Skeleton } from './components/ui';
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
import {
  buildRoutePath,
  formatDocumentTitle,
  parseRoute,
  type LandingPreference,
  type OpsTabId,
  type WorkspaceView,
} from './utils/routes';
import { safeUrl } from './utils/url';

function isEditableElement(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) {
    return false;
  }
  const tag = target.tagName;
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable;
}

function describeWidget(widget: WidgetData): string {
  const haystack = `${widget.id} ${widget.title}`;
  if (widget.template === 'media-row' && /photo|memor|immich/i.test(haystack)) {
    return 'On This Day photo memories.';
  }
  if (widget.template === 'list' && /now[\s_-]*playing/i.test(haystack)) {
    return 'Live active streams and playback sessions.';
  }
  switch (widget.template) {
    case 'stat-badges':
      return 'Live status metrics and quick counters.';
    case 'progress':
      return 'Capacity, quota, and progress bars.';
    case 'kv':
      return 'Key-value snapshot metrics.';
    case 'list':
      return 'Recent items and activity feed.';
    case 'media-row':
      return 'Media shelf with thumbnails and playback progress.';
    default:
      return 'App insight widget.';
  }
}

export function App() {
  const weatherPrefs = useWeatherPreferences();
  const [activeView, setActiveView] = useState<WorkspaceView>(
    () => parseRoute(window.location.pathname).view,
  );
  const [activeOpsTab, setActiveOpsTab] = useState<OpsTabId>(
    () => parseRoute(window.location.pathname).opsTab,
  );
  const [hasExplicitNav, setHasExplicitNav] = useState<boolean>(
    () => window.location.pathname.replace(/\/+$/, '') !== '' && window.location.pathname !== '/',
  );

  const {
    authStatus,
    authResolution,
    me,
    preferences,
    updatePreferences,
    services,
    telemetry,
    weather,
    mediaHighlights,
    widgets,
    adminSecurity,
    adminBackups,
    adminUpdates,
    adminShortcuts,
    adminActions,
    triggerAdminAction,
    isBurstPolling,
    burstActionId,
    triggerUpdatesRefresh,
    refreshAll,
    retryAuth,
  } = useDashboardData({
    weatherCoords: weatherPrefs.coords,
    activeView,
  });

  const [searchQuery, setSearchQuery] = useState('');
  const [isPaletteOpen, setIsPaletteOpen] = useState(false);
  const [isCustomizeOpen, setIsCustomizeOpen] = useState(false);
  const [isRefreshing, setIsRefreshing] = useState(false);
  const [revealedWidgets, setRevealedWidgets] = useState<Record<string, boolean>>({});
  const [widgetSaveError, setWidgetSaveError] = useState<string | null>(null);
  const [pendingActionId, setPendingActionId] = useState<string | null>(null);

  const allWidgets = useMemo<WidgetData[]>(() => widgets.data?.widgets ?? [], [widgets.data]);

  const { homeWidgetsById, dynamicHomeMeta, serviceWidgetsById } = useMemo(() => {
    const homeById = new Map<string, WidgetData>();
    const homeMeta: WidgetMeta[] = [];
    const byServiceWidgetId = new Map<string, WidgetData>();

    for (const w of allWidgets) {
      if (w.placement === 'service-card') {
        byServiceWidgetId.set(w.id, w);
        continue;
      }
      homeById.set(w.id, w);
      homeMeta.push({
        id: w.id,
        label: w.title,
        description: describeWidget(w),
      });
    }

    return {
      homeWidgetsById: homeById,
      dynamicHomeMeta: homeMeta,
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
  } = useWidgetPreferences(me.data?.username, dynamicHomeMeta, {
    remoteOrder: preferences.data?.widgetOrder,
    remoteEnabled: preferences.data?.enabledWidgets,
    remoteUpdatedAt: preferences.data?.updatedAt,
    onSave: updatePreferences,
    onError: setWidgetSaveError,
  });

  const {
    favorites,
    canPinMore,
    toggleFavorite,
    collapsedGroups,
    setGroupCollapsed,
    setAllGroupsCollapsed,
    privacyMode,
    togglePrivacyMode,
    landingPreference,
    setLandingPreference,
    lastKnownHasHomeWidgets,
    setLastKnownHasHomeWidgets,
    saveError: prefsSaveError,
    clearSaveError: clearPrefsSaveError,
  } = useUserPreferences(me.data?.username, {
    data: preferences.data,
    onSave: updatePreferences,
  });

  const activeSaveError = prefsSaveError ?? widgetSaveError;
  const dismissSaveError = useCallback(() => {
    clearPrefsSaveError();
    setWidgetSaveError(null);
  }, [clearPrefsSaveError]);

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

  // Compute visible Home widgets (quietly excluding missing/unconfigured widgets).
  const visibleHomeWidgetIds = useMemo<WidgetId[]>(() => {
    return widgetOrder.filter((id) => {
      if (!enabledWidgets[id]) {
        return false;
      }
      if (id === 'weather') {
        if (weather.data != null) {
          return weather.data.sourceState !== 'missing';
        }
        return Boolean(weather.error);
      }
      if (id === 'media') {
        return mediaHighlights.data != null && mediaHighlights.data.sourceState !== 'missing';
      }
      const w = homeWidgetsById.get(id);
      if (!w) {
        return false;
      }
      return w.sourceState !== 'missing' && w.sourceState !== 'unconfigured';
    });
  }, [
    widgetOrder,
    enabledWidgets,
    weather.data,
    weather.error,
    mediaHighlights.data,
    homeWidgetsById,
  ]);

  const widgetsHydrated =
    authStatus === 'authenticated' &&
    !widgets.isLoading &&
    !weather.isLoading &&
    !mediaHighlights.isLoading;

  useEffect(() => {
    if (authStatus !== 'authenticated') {
      return;
    }
    if (widgetsHydrated || visibleHomeWidgetIds.length > 0) {
      setLastKnownHasHomeWidgets(visibleHomeWidgetIds.length > 0);
    }
  }, [authStatus, widgetsHydrated, visibleHomeWidgetIds.length, setLastKnownHasHomeWidgets]);

  const hasHomeWidgets =
    visibleHomeWidgetIds.length > 0 || (!widgetsHydrated && lastKnownHasHomeWidgets !== false);
  const showHomeNav = hasHomeWidgets;

  // RBAC-pruned pinned favorites (used on Home Quick Launch, and on Apps during zero-widget fallback).
  const pinnedServices = useMemo<ServiceItem[]>(() => {
    const groups = services.data?.groups ?? [];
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
  }, [favorites, services.data?.groups]);

  const widgetPaletteItems = useMemo<CommandPaletteItem[]>(() => {
    const items: CommandPaletteItem[] = [];
    for (const w of allWidgets) {
      if (w.sourceState !== 'ok' && w.sourceState !== 'stale') {
        continue;
      }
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

  const navigateTo = useCallback((view: WorkspaceView, opsTab: OpsTabId = 'vitals') => {
    setHasExplicitNav(true);
    setActiveView(view);
    if (view === 'ops') {
      setActiveOpsTab(opsTab);
    }
    const nextPath = buildRoutePath(view, opsTab);
    if (window.location.pathname !== nextPath) {
      window.history.pushState(null, '', nextPath);
    }
  }, []);

  const handleSelectHome = useCallback(() => {
    navigateTo('home');
  }, [navigateTo]);

  const handleSelectApps = useCallback(() => {
    navigateTo('apps');
  }, [navigateTo]);

  const handleSelectOps = useCallback(
    (tab: OpsTabId) => {
      navigateTo('ops', tab);
    },
    [navigateTo],
  );

  const handleSelectAdminAction = useCallback(
    (actionId: string) => {
      setPendingActionId(actionId);
      navigateTo('ops', activeOpsTab);
    },
    [navigateTo, activeOpsTab],
  );

  const handleClearPendingAction = useCallback(() => {
    setPendingActionId(null);
  }, []);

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
        e.preventDefault();
        if (searchInputRef.current) {
          searchInputRef.current.focus();
        } else {
          navigateTo('apps');
          window.setTimeout(() => {
            searchInputRef.current?.focus();
          }, 0);
        }
      }
    };

    window.addEventListener('keydown', handleGlobalKeyDown);
    return () => {
      window.removeEventListener('keydown', handleGlobalKeyDown);
    };
  }, [navigateTo]);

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
    if (activeView !== 'apps') {
      navigateTo('apps');
    }
  }, [services.data, setAllGroupsCollapsed, activeView, navigateTo]);

  const handleCollapseAll = useCallback(() => {
    const groups = services.data?.groups ?? [];
    setAllGroupsCollapsed(
      groups.map((g) => g.id),
      true,
    );
    if (activeView !== 'apps') {
      navigateTo('apps');
    }
  }, [services.data, setAllGroupsCollapsed, activeView, navigateTo]);

  const handleRefresh = useCallback(() => {
    setIsRefreshing(true);
    void refreshAll().finally(() => {
      setIsRefreshing(false);
    });
  }, [refreshAll]);

  const handleLandingChange = useCallback(
    (next: LandingPreference) => {
      setLandingPreference(next);
    },
    [setLandingPreference],
  );

  useEffect(() => {
    const handlePopState = () => {
      const next = parseRoute(window.location.pathname);
      setHasExplicitNav(true);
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
      setActiveView('home');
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

  const canAccessOps = me.data?.canViewTelemetry === true || me.data?.isAdmin === true;
  const effectiveView: WorkspaceView = useMemo(() => {
    if (activeView === 'ops') {
      return canAccessOps ? 'ops' : hasHomeWidgets ? 'home' : 'apps';
    }
    if (activeView === 'apps') {
      return 'apps';
    }
    // activeView === 'home'
    if (!hasHomeWidgets) {
      return 'apps';
    }
    if (!hasExplicitNav && landingPreference === 'apps') {
      return 'apps';
    }
    return 'home';
  }, [activeView, canAccessOps, hasHomeWidgets, hasExplicitNav, landingPreference]);

  const effectiveOpsTab: OpsTabId = me.data?.isAdmin ? activeOpsTab : 'vitals';

  useEffect(() => {
    document.title = formatDocumentTitle(services.data?.title, effectiveView, effectiveOpsTab);
  }, [services.data?.title, effectiveView, effectiveOpsTab]);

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
              <h1
                style={{ color: 'var(--ct-text-primary)' }}
                className="text-[18.5px] font-semibold"
              >
                Unable to reach Clocktower API
              </h1>
            </div>
            <p style={{ color: 'var(--ct-text-secondary)' }} className="text-sm leading-relaxed">
              {authError.message || 'An unexpected error occurred while loading your session.'}
            </p>
            <div>
              <Button variant="primary" size="md" onClick={() => void retryAuth()}>
                <RefreshCw className="h-4 w-4" aria-hidden="true" />
                Retry
              </Button>
            </div>
          </div>
        </div>
      );
    }

    return (
      <div data-ct-shell="" aria-busy="true" aria-label="Loading Clocktower">
        <div className="ct-layout-grid">
          <aside className="ct-tower" aria-hidden="true">
            <div className="flex items-center justify-between border-b border-[var(--ct-border-subtle)] px-4 py-3">
              <Skeleton className="h-4 w-24" />
              <Skeleton className="h-9 w-9" />
            </div>
            <div className="hidden flex-col gap-3 px-4 py-4 lg:flex">
              <div className="flex items-center gap-3">
                <div
                  style={{ borderColor: 'var(--ct-border-subtle)' }}
                  className="h-[60px] w-[60px] shrink-0 rounded-full border"
                />
                <div className="flex flex-1 flex-col gap-2">
                  <Skeleton className="h-7 w-24" />
                  <Skeleton className="h-3 w-20" />
                </div>
              </div>
              <Skeleton className="h-5 w-36" />
            </div>
            <div className="flex gap-2 px-3 py-2 lg:flex-col">
              <Skeleton className="h-9 w-20 lg:w-full" />
              <Skeleton className="h-9 w-20 lg:w-full" />
            </div>
          </aside>

          <main className="ct-courtyard" aria-hidden="true">
            <div className="ct-courtyard-inner">
              <div className="flex items-center justify-between border-b border-[var(--ct-border-subtle)] pb-3">
                <Skeleton className="h-6 w-24" />
                <Skeleton className="h-9 w-28" />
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
                      <Skeleton className="h-9 w-9 shrink-0" />
                      <Skeleton className="h-4 w-28" />
                    </div>
                    <Skeleton className="h-3 w-full" />
                    <Skeleton className="h-3 w-2/3" />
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

  const getWidgetTemplate = (id: WidgetId): WidgetData['template'] | undefined => {
    if (id === 'weather' || id === 'media') {
      return undefined;
    }
    return homeWidgetsById.get(id)?.template;
  };

  const renderHomeWidget = (id: WidgetId) => {
    switch (id) {
      case 'weather':
        return (
          <div className="ct-widget-card-courtyard h-full">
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
          </div>
        );
      case 'media':
        return (
          <div className="ct-widget-card-courtyard h-full">
            <MediaStrip
              media={mediaHighlights.data}
              isLoading={mediaHighlights.isLoading}
              isStale={mediaHighlights.isStale}
              error={mediaHighlights.error}
            />
          </div>
        );
      default: {
        const customWidget = homeWidgetsById.get(id);
        if (!customWidget) {
          return null;
        }
        const isBlurred = customWidget.sensitive && !revealedWidgets[customWidget.id];
        return (
          <WidgetCard
            widget={customWidget}
            variant="courtyard"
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
        {/* Slim Persistent Left Tower Rail (compact sticky top bar on <1024px) */}
        <aside className="ct-tower" aria-label="Clocktower Navigation">
          <Hero
            me={me.data}
            activeView={effectiveView}
            showHomeNav={showHomeNav}
            canAccessOps={canAccessOps}
            opsStatus={overallOpsStatus}
            onSelectHome={handleSelectHome}
            onSelectApps={handleSelectApps}
            onSelectOps={() => handleSelectOps('vitals')}
            onOpenCommandPalette={() => setIsPaletteOpen(true)}
            onRefresh={handleRefresh}
            isRefreshing={isRefreshing}
            privacyMode={privacyMode}
            onTogglePrivacyMode={handleTogglePrivacyMode}
            onOpenCustomizeWidgets={() => setIsCustomizeOpen(true)}
            landingPreference={landingPreference}
            onChangeLandingPreference={handleLandingChange}
          />

          {/* Recessed Command Palette Trigger Bar (desktop rail) */}
          <div
            style={{ borderColor: 'var(--ct-border-subtle)' }}
            className="mt-auto hidden border-t px-3 py-3 lg:block"
          >
            <button
              type="button"
              onClick={() => setIsPaletteOpen(true)}
              aria-label="Open command palette"
              className="ct-command-trigger flex min-h-9 w-full cursor-pointer items-center justify-between gap-2 px-3 py-2 text-left text-xs"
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
                <span className="truncate">Search...</span>
              </span>
              <kbd className="ct-kbd shrink-0 px-1.5 py-0.5 text-[11px] leading-none">⌘K</kbd>
            </button>
          </div>
        </aside>

        {/* Fluid Right Workspace Canvas: Home, Apps, or System & Ops */}
        <main className="ct-courtyard">
          <div className="ct-courtyard-inner">
            {activeSaveError && (
              <div
                role="alert"
                className="ct-admin-alert ct-admin-alert-error flex items-center justify-between gap-3 px-3.5 py-2.5 text-xs"
              >
                <span className="flex min-w-0 items-center gap-2">
                  <AlertCircle
                    className="h-4 w-4 shrink-0"
                    style={{ color: 'var(--ct-status-error)' }}
                    aria-hidden="true"
                  />
                  <span>{activeSaveError}</span>
                </span>
                <button
                  type="button"
                  onClick={dismissSaveError}
                  aria-label="Dismiss error"
                  className="ct-btn-icon h-9 w-9 shrink-0 cursor-pointer"
                >
                  <X className="h-3.5 w-3.5" aria-hidden="true" />
                </button>
              </div>
            )}
            {effectiveView === 'ops' && canAccessOps ? (
              <OpsWorkspace
                isAdmin={me.data.isAdmin}
                activeTab={effectiveOpsTab}
                onSelectTab={handleSelectOps}
                onBackToDashboard={showHomeNav ? handleSelectHome : handleSelectApps}
                backLabel={showHomeNav ? 'Home' : 'Apps'}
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
                isUpdatesBurstPolling={isBurstPolling && burstActionId === null}
                adminActions={me.data.isAdmin ? (adminActions.data?.actions ?? []) : undefined}
                onTriggerAdminAction={me.data.isAdmin ? triggerAdminAction : undefined}
                burstActionId={me.data.isAdmin ? burstActionId : null}
                pendingActionId={me.data.isAdmin ? pendingActionId : null}
                onClearPendingAction={handleClearPendingAction}
              />
            ) : effectiveView === 'home' ? (
              <HomeWorkspace
                pinnedServices={pinnedServices}
                canPinMore={canPinMore}
                onToggleFavorite={toggleFavorite}
                containerLogsUrlTemplate={
                  me.data.isAdmin ? adminShortcuts.data?.containerLogsUrlTemplate : undefined
                }
                serviceWidgetsById={serviceWidgetsById}
                widgetsLoading={widgets.isLoading}
                revealedWidgets={revealedWidgets}
                onToggleWidgetReveal={handleToggleWidgetReveal}
                visibleWidgetIds={visibleHomeWidgetIds}
                getWidgetTemplate={getWidgetTemplate}
                renderWidget={renderHomeWidget}
                onOpenCustomize={() => setIsCustomizeOpen(true)}
                onNavigateApps={handleSelectApps}
              />
            ) : (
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
                showQuickLaunch={!showHomeNav}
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
              />
            )}
          </div>
        </main>
      </div>

      <WidgetCustomizeModal
        open={isCustomizeOpen}
        onOpenChange={setIsCustomizeOpen}
        widgetOrder={widgetOrder}
        enabledWidgets={enabledWidgets}
        catalog={widgetCatalog}
        onToggleWidget={toggleWidget}
        onMoveWidget={moveWidget}
        onResetWidgets={resetWidgets}
      />

      <CommandPalette
        isOpen={isPaletteOpen}
        onClose={() => setIsPaletteOpen(false)}
        groups={services.data?.groups ?? []}
        me={me.data}
        onExpandAll={handleExpandAll}
        onCollapseAll={handleCollapseAll}
        onRefreshNow={handleRefresh}
        adminShortcuts={me.data.isAdmin ? (adminShortcuts.data?.shortcuts ?? []) : undefined}
        adminActions={me.data.isAdmin ? (adminActions.data?.actions ?? []) : undefined}
        onSelectAdminAction={me.data.isAdmin ? handleSelectAdminAction : undefined}
        activeView={effectiveView}
        showHomeNav={showHomeNav}
        onSelectHome={handleSelectHome}
        onSelectApps={handleSelectApps}
        onSelectOps={canAccessOps ? handleSelectOps : undefined}
        privacyMode={privacyMode}
        onTogglePrivacyMode={handleTogglePrivacyMode}
        extraItems={widgetPaletteItems}
      />
    </div>
  );
}

export default App;
