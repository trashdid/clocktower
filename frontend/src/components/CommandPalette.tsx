import {
  Activity,
  ChevronsDownUp,
  ChevronsUpDown,
  ExternalLink,
  Eye,
  EyeOff,
  HardDrive,
  Home,
  LayoutGrid,
  LogOut,
  Package,
  RefreshCw,
  Shield,
  Sparkles,
  User,
} from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type {
  AdminAction,
  AdminShortcut,
  MeResponse,
  ServiceGroup,
  ServiceItem,
} from '../api/types';
import { bestFuzzyScore } from '../utils/fuzzySearch';
import type { OpsTabId, WorkspaceView } from '../utils/routes';
import { safeUrl } from '../utils/url';
import { ServiceIconFallback } from './ServiceIconFallback';
import { StatusBadge } from './StatusBadge';

/**
 * Extensible searchable item contract allowing future pluggable widgets
 * (e.g., recently played games, Continue Watching) to contribute Cmd/Ctrl+K entries.
 */
export interface CommandPaletteItem {
  id: string;
  label: string;
  description?: string;
  category: string;
  keywords?: string[];
  href?: string;
  openInNewTab?: boolean;
  onSelect?: () => void;
}

export interface CommandPaletteProps {
  isOpen: boolean;
  onClose: () => void;
  groups: ServiceGroup[];
  me: MeResponse | null;
  onExpandAll: () => void;
  onCollapseAll: () => void;
  onRefreshNow: () => void;
  adminShortcuts?: AdminShortcut[];
  adminActions?: AdminAction[];
  onSelectAdminAction?: (actionId: string) => void;
  activeView?: WorkspaceView;
  showHomeNav?: boolean;
  onSelectHome?: () => void;
  onSelectApps?: () => void;
  onSelectDashboard?: () => void;
  onSelectOps?: (tab: OpsTabId) => void;
  privacyMode?: boolean;
  onTogglePrivacyMode?: () => void;
  extraItems?: CommandPaletteItem[];
}

type PaletteEntry =
  | {
      kind: 'service';
      key: string;
      score: number;
      service: ServiceItem;
      groupName: string;
      href: string | null;
    }
  | {
      kind: 'widget';
      key: string;
      score: number;
      item: CommandPaletteItem;
      href: string | null;
    }
  | {
      kind: 'action';
      key: string;
      score: number;
      label: string;
      description: string;
      icon:
        | 'expand'
        | 'collapse'
        | 'refresh'
        | 'privacy-on'
        | 'privacy-off'
        | 'profile'
        | 'signout'
        | 'home'
        | 'apps'
        | 'vitals'
        | 'security'
        | 'backups'
        | 'updates'
        | 'shortcut';
      onSelect: () => void;
    };

function PaletteServiceIcon({ service }: { service: ServiceItem }) {
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    setFailed(false);
  }, [service.icon]);

  return (
    <span className="ct-icon-pedestal flex h-6 w-6 shrink-0 items-center justify-center p-1">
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

export function CommandPalette({
  isOpen,
  onClose,
  groups,
  me,
  onExpandAll,
  onCollapseAll,
  onRefreshNow,
  adminShortcuts,
  adminActions,
  onSelectAdminAction,
  activeView = 'home',
  showHomeNav = true,
  onSelectHome,
  onSelectApps,
  onSelectDashboard,
  onSelectOps,
  privacyMode = false,
  onTogglePrivacyMode,
  extraItems,
}: CommandPaletteProps) {
  const [query, setQuery] = useState('');
  const [activeIndex, setActiveIndex] = useState(0);

  const inputRef = useRef<HTMLInputElement | null>(null);
  const previousFocusRef = useRef<HTMLElement | null>(null);
  const wasOpenRef = useRef(false);
  const optionRefs = useRef<Array<HTMLButtonElement | null>>([]);

  useEffect(() => {
    if (isOpen && !wasOpenRef.current) {
      previousFocusRef.current =
        document.activeElement instanceof HTMLElement ? document.activeElement : null;
      setQuery('');
      setActiveIndex(0);
      if (inputRef.current) {
        inputRef.current.focus();
      } else {
        window.setTimeout(() => {
          inputRef.current?.focus();
        }, 0);
      }
    } else if (!isOpen && wasOpenRef.current) {
      const target = previousFocusRef.current;
      previousFocusRef.current = null;
      if (target && target.isConnected) {
        target.focus();
      }
    }
    wasOpenRef.current = isOpen;
  }, [isOpen]);

  useEffect(() => {
    if (!isOpen) {
      return;
    }
    const handleWindowEscape = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !e.defaultPrevented) {
        e.preventDefault();
        onClose();
      }
    };
    window.addEventListener('keydown', handleWindowEscape);
    return () => {
      window.removeEventListener('keydown', handleWindowEscape);
    };
  }, [isOpen, onClose]);

  const trimmedQuery = query.trim();

  const entries = useMemo<PaletteEntry[]>(() => {
    const items: PaletteEntry[] = [];

    for (const group of groups) {
      for (const service of group.services) {
        const score = bestFuzzyScore(trimmedQuery, [
          service.name,
          service.id,
          group.name,
          service.description,
          service.container,
        ]);
        if (score !== null) {
          items.push({
            kind: 'service',
            key: `service:${group.id}:${service.id}`,
            score,
            service,
            groupName: group.name,
            href: safeUrl(service.url),
          });
        }
      }
    }

    for (const widgetItem of extraItems ?? []) {
      const score = bestFuzzyScore(trimmedQuery, [
        widgetItem.label,
        widgetItem.category,
        widgetItem.description,
        ...(widgetItem.keywords ?? []),
      ]);
      if (score !== null) {
        items.push({
          kind: 'widget',
          key: `widget:${widgetItem.id}`,
          score,
          item: widgetItem,
          href: safeUrl(widgetItem.href),
        });
      }
    }

    const actions: Omit<Extract<PaletteEntry, { kind: 'action' }>, 'kind' | 'score'>[] = [
      {
        key: 'action:expand-all',
        label: 'Expand All Groups',
        description: 'Expand every service group in the Courtyard',
        icon: 'expand',
        onSelect: onExpandAll,
      },
      {
        key: 'action:collapse-all',
        label: 'Collapse All Groups',
        description: 'Collapse every service group in the Courtyard',
        icon: 'collapse',
        onSelect: onCollapseAll,
      },
      {
        key: 'action:refresh-now',
        label: 'Refresh Now',
        description: 'Re-fetch services, telemetry, weather, and media highlights',
        icon: 'refresh',
        onSelect: onRefreshNow,
      },
    ];

    if (onTogglePrivacyMode) {
      actions.push({
        key: 'action:privacy-mode',
        label: privacyMode ? 'Disable Privacy Mode' : 'Enable Privacy Mode',
        description: privacyMode
          ? 'Reveal blurred personal and operational metrics'
          : 'Blur sensitive personal and operational metrics for screen sharing',
        icon: privacyMode ? 'privacy-off' : 'privacy-on',
        onSelect: onTogglePrivacyMode,
      });
    }

    const profileHref = safeUrl(me?.profileUrl);
    if (profileHref) {
      actions.push({
        key: 'action:profile',
        label: 'Open Profile',
        description: 'Open account profile in a new tab',
        icon: 'profile',
        onSelect: () => {
          window.open(profileHref, '_blank', 'noopener,noreferrer');
        },
      });
    }

    const signOutHref = safeUrl(me?.signOutUrl);
    if (signOutHref) {
      actions.push({
        key: 'action:sign-out',
        label: 'Sign Out',
        description: 'End your current Clocktower session',
        icon: 'signout',
        onSelect: () => {
          window.location.assign(signOutHref);
        },
      });
    }

    const handleSelectHome = onSelectHome ?? onSelectDashboard;
    if (showHomeNav && handleSelectHome && activeView !== 'home') {
      actions.push({
        key: 'action:view-home',
        label: 'Switch to Home',
        description: 'Open Quick Launch and personal widgets',
        icon: 'home',
        onSelect: handleSelectHome,
      });
    }

    if (onSelectApps && activeView !== 'apps') {
      actions.push({
        key: 'action:view-apps',
        label: 'Switch to Apps',
        description: 'Browse the full categorized service catalog',
        icon: 'apps',
        onSelect: onSelectApps,
      });
    }

    const canViewOps = Boolean(me?.canViewTelemetry || me?.isAdmin);

    if (canViewOps && onSelectOps) {
      actions.push({
        key: 'action:ops-vitals',
        label: 'Host Vitals Monitor',
        description: 'Inspect live CPU, memory, storage, and network telemetry',
        icon: 'vitals',
        onSelect: () => onSelectOps('vitals'),
      });
    }

    if (me?.isAdmin) {
      if (onSelectOps) {
        actions.push(
          {
            key: 'action:admin-security',
            label: 'Security & IPS Monitor',
            description: 'Inspect Fail2Ban jails, CrowdSec IPS, and GeoIP2 edge drops',
            icon: 'security',
            onSelect: () => onSelectOps('security'),
          },
          {
            key: 'action:admin-backups',
            label: 'Backup & DR Monitor',
            description: 'Inspect nightly Restic status, repositories, and verify drill',
            icon: 'backups',
            onSelect: () => onSelectOps('backups'),
          },
          {
            key: 'action:admin-updates',
            label: 'Service Updates Monitor',
            description: 'Review pending updates or trigger an on-demand host check',
            icon: 'updates',
            onSelect: () => onSelectOps('updates'),
          },
        );
      }

      for (const shortcut of adminShortcuts ?? []) {
        const shortcutHref = safeUrl(shortcut.url);
        if (shortcutHref) {
          actions.push({
            key: `action:admin-shortcut:${shortcut.id}`,
            label: shortcut.label,
            description: shortcut.description || `Open ${shortcut.label} in a new tab`,
            icon: 'shortcut',
            onSelect: () => {
              window.open(shortcutHref, '_blank', 'noopener,noreferrer');
            },
          });
        }
      }

      if (onSelectAdminAction) {
        for (const adminAction of adminActions ?? []) {
          actions.push({
            key: `action:admin-trigger:${adminAction.id}`,
            label: adminAction.label,
            description: adminAction.description || `Trigger ${adminAction.label} host action`,
            icon: 'refresh',
            onSelect: () => {
              onSelectAdminAction(adminAction.id);
            },
          });
        }
      }
    }

    for (const action of actions) {
      const score = bestFuzzyScore(trimmedQuery, [action.label, action.description]);
      if (score !== null) {
        items.push({ kind: 'action', score, ...action });
      }
    }

    if (trimmedQuery) {
      items.sort((a, b) => b.score - a.score);
    }

    return items;
  }, [
    groups,
    me,
    trimmedQuery,
    onExpandAll,
    onCollapseAll,
    onRefreshNow,
    adminShortcuts,
    adminActions,
    onSelectAdminAction,
    activeView,
    showHomeNav,
    onSelectHome,
    onSelectApps,
    onSelectDashboard,
    onSelectOps,
    privacyMode,
    onTogglePrivacyMode,
    extraItems,
  ]);

  const boundedActiveIndex = entries.length === 0 ? -1 : Math.min(activeIndex, entries.length - 1);

  useEffect(() => {
    if (!isOpen || boundedActiveIndex < 0) {
      return;
    }
    const el = optionRefs.current[boundedActiveIndex];
    if (el && typeof el.scrollIntoView === 'function') {
      el.scrollIntoView({ block: 'nearest' });
    }
  }, [isOpen, boundedActiveIndex]);

  const activateEntry = useCallback(
    (entry: PaletteEntry) => {
      if (entry.kind === 'service') {
        if (entry.href) {
          if (entry.service.openInNewTab) {
            window.open(entry.href, '_blank', 'noopener,noreferrer');
          } else {
            window.location.assign(entry.href);
          }
        }
        onClose();
        return;
      }

      if (entry.kind === 'widget') {
        if (entry.item.onSelect) {
          entry.item.onSelect();
        } else if (entry.href) {
          if (entry.item.openInNewTab === false) {
            window.location.assign(entry.href);
          } else {
            window.open(entry.href, '_blank', 'noopener,noreferrer');
          }
        }
        onClose();
        return;
      }

      entry.onSelect();
      onClose();
    },
    [onClose],
  );

  const handleKeyDown = (e: React.KeyboardEvent<HTMLDivElement>) => {
    if (e.key === 'Escape') {
      e.preventDefault();
      onClose();
      return;
    }

    if (entries.length === 0) {
      return;
    }

    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setActiveIndex((prev) => (prev + 1) % entries.length);
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setActiveIndex((prev) => (prev - 1 + entries.length) % entries.length);
    } else if (e.key === 'Enter' && boundedActiveIndex >= 0) {
      const target = entries[boundedActiveIndex];
      if (target) {
        e.preventDefault();
        activateEntry(target);
      }
    }
  };

  if (!isOpen) {
    return null;
  }

  const isRankedSearch = trimmedQuery.length > 0;
  const firstServiceIdx = isRankedSearch ? -1 : entries.findIndex((e) => e.kind === 'service');
  const firstWidgetIdx = isRankedSearch ? -1 : entries.findIndex((e) => e.kind === 'widget');
  const firstActionIdx = isRankedSearch ? -1 : entries.findIndex((e) => e.kind === 'action');

  return (
    <div
      className="ct-palette-backdrop fixed inset-0 z-50 flex items-start justify-center px-4 pt-16 sm:pt-24"
      onClick={(e) => {
        if (e.target === e.currentTarget) {
          onClose();
        }
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label="Command palette"
        data-ct-command-palette=""
        onKeyDown={handleKeyDown}
        className="flex max-h-[72vh] w-full max-w-[600px] flex-col overflow-hidden"
      >
        {/* Top Monospace Prompt Row */}
        <div
          style={{ borderColor: 'var(--ct-border-subtle)' }}
          className="flex items-center gap-3 border-b px-4 py-3.5"
        >
          <span
            data-ct-mono=""
            aria-hidden="true"
            style={{ color: 'var(--ct-accent-primary)' }}
            className="text-sm font-semibold select-none"
          >
            &gt;
          </span>
          <input
            ref={inputRef}
            type="text"
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setActiveIndex(0);
            }}
            aria-label="Search services and actions"
            placeholder="Jump to service or action..."
            style={{ color: 'var(--ct-text-primary)' }}
            className="w-full bg-transparent text-sm outline-none placeholder:text-[var(--ct-text-muted)]"
          />
          <button
            type="button"
            onClick={onClose}
            aria-label="Close command palette"
            className="ct-kbd cursor-pointer px-1.5 py-0.5 text-[11px] font-medium transition-colors hover:border-[var(--ct-border-accent)] hover:text-[var(--ct-text-primary)]"
          >
            ESC
          </button>
        </div>

        {/* Results List */}
        <div role="listbox" aria-label="Command palette results" className="overflow-y-auto p-2">
          {entries.length === 0 ? (
            <p style={{ color: 'var(--ct-text-muted)' }} className="px-3 py-8 text-center text-sm">
              No matching services or actions.
            </p>
          ) : (
            entries.map((entry, idx) => {
              const isActive = idx === boundedActiveIndex;
              const showServicesHeading = idx === firstServiceIdx;
              const showWidgetsHeading = idx === firstWidgetIdx;
              const showActionsHeading = idx === firstActionIdx;

              return (
                <div key={entry.key}>
                  {showServicesHeading && (
                    <div
                      data-ct-mono=""
                      style={{ color: 'var(--ct-text-muted)' }}
                      className="px-3 pt-1.5 pb-1 text-[11px] font-medium tracking-[0.12em] uppercase"
                    >
                      SERVICES
                    </div>
                  )}
                  {showWidgetsHeading && (
                    <div
                      data-ct-mono=""
                      style={{
                        color: 'var(--ct-text-muted)',
                        borderColor: 'var(--ct-border-subtle)',
                      }}
                      className={`px-3 pb-1 text-[11px] font-medium tracking-[0.12em] uppercase ${
                        firstServiceIdx !== -1 ? 'mt-2 border-t pt-2.5' : 'pt-1.5'
                      }`.trim()}
                    >
                      WIDGET ITEMS
                    </div>
                  )}
                  {showActionsHeading && (
                    <div
                      data-ct-mono=""
                      style={{
                        color: 'var(--ct-text-muted)',
                        borderColor: 'var(--ct-border-subtle)',
                      }}
                      className={`px-3 pb-1 text-[11px] font-medium tracking-[0.12em] uppercase ${
                        firstServiceIdx !== -1 || firstWidgetIdx !== -1
                          ? 'mt-2 border-t pt-2.5'
                          : 'pt-1.5'
                      }`.trim()}
                    >
                      QUICK ACTIONS
                    </div>
                  )}

                  {entry.kind === 'service' ? (
                    <button
                      ref={(el) => {
                        optionRefs.current[idx] = el;
                      }}
                      type="button"
                      role="option"
                      aria-selected={isActive}
                      onMouseEnter={() => setActiveIndex(idx)}
                      onClick={() => activateEntry(entry)}
                      className="ct-palette-row flex w-full cursor-pointer items-center justify-between gap-3 px-3 py-2 text-left"
                    >
                      <div className="flex min-w-0 items-center gap-2.5">
                        <PaletteServiceIcon service={entry.service} />
                        <div className="min-w-0">
                          <div className="flex items-center gap-2">
                            <span
                              style={{ color: 'var(--ct-text-primary)' }}
                              className="truncate text-sm font-medium"
                            >
                              {entry.service.name}
                            </span>
                            <span
                              data-ct-mono=""
                              style={{
                                backgroundColor: 'var(--ct-bg-surface)',
                                borderColor: 'var(--ct-border-subtle)',
                                color: 'var(--ct-text-muted)',
                                borderRadius: 'var(--ct-radius-sm)',
                              }}
                              className="shrink-0 truncate border px-1.5 py-0.5 text-[11px] leading-none"
                            >
                              {entry.groupName}
                            </span>
                          </div>
                          <p style={{ color: 'var(--ct-text-muted)' }} className="truncate text-xs">
                            {entry.service.description}
                          </p>
                        </div>
                      </div>

                      <div className="flex shrink-0 items-center gap-2">
                        {entry.service.containerStatus !== 'none' && (
                          <StatusBadge status={entry.service.containerStatus} compact />
                        )}
                        {isActive && (
                          <kbd
                            aria-hidden="true"
                            className="ct-kbd px-1.5 py-0.5 text-[11px] leading-none"
                          >
                            ↵
                          </kbd>
                        )}
                      </div>
                    </button>
                  ) : entry.kind === 'widget' ? (
                    <button
                      ref={(el) => {
                        optionRefs.current[idx] = el;
                      }}
                      type="button"
                      role="option"
                      aria-selected={isActive}
                      onMouseEnter={() => setActiveIndex(idx)}
                      onClick={() => activateEntry(entry)}
                      className="ct-palette-row flex w-full cursor-pointer items-center justify-between gap-3 px-3 py-2 text-left"
                    >
                      <div className="flex min-w-0 items-center gap-2.5">
                        <span
                          style={{ color: 'var(--ct-accent-secondary)' }}
                          className="ct-icon-pedestal flex h-6 w-6 shrink-0 items-center justify-center"
                        >
                          <Sparkles className="h-3.5 w-3.5" aria-hidden="true" />
                        </span>
                        <div className="min-w-0">
                          <div className="flex items-center gap-2">
                            <span
                              style={{ color: 'var(--ct-text-primary)' }}
                              className="truncate text-sm font-medium"
                            >
                              {entry.item.label}
                            </span>
                            <span
                              data-ct-mono=""
                              style={{
                                backgroundColor: 'var(--ct-bg-surface)',
                                borderColor: 'var(--ct-border-subtle)',
                                color: 'var(--ct-text-muted)',
                                borderRadius: 'var(--ct-radius-sm)',
                              }}
                              className="shrink-0 truncate border px-1.5 py-0.5 text-[11px] leading-none"
                            >
                              {entry.item.category}
                            </span>
                          </div>
                          {entry.item.description && (
                            <p
                              style={{ color: 'var(--ct-text-muted)' }}
                              className="truncate text-xs"
                            >
                              {entry.item.description}
                            </p>
                          )}
                        </div>
                      </div>
                      {isActive && (
                        <kbd
                          aria-hidden="true"
                          className="ct-kbd px-1.5 py-0.5 text-[11px] leading-none"
                        >
                          ↵
                        </kbd>
                      )}
                    </button>
                  ) : (
                    <button
                      ref={(el) => {
                        optionRefs.current[idx] = el;
                      }}
                      type="button"
                      role="option"
                      aria-selected={isActive}
                      onMouseEnter={() => setActiveIndex(idx)}
                      onClick={() => activateEntry(entry)}
                      className="ct-palette-row flex w-full cursor-pointer items-center justify-between gap-3 px-3 py-2 text-left"
                    >
                      <div className="flex min-w-0 items-center gap-2.5">
                        <span
                          style={{ color: 'var(--ct-accent-primary)' }}
                          className="ct-icon-pedestal flex h-6 w-6 shrink-0 items-center justify-center"
                        >
                          {entry.icon === 'expand' && (
                            <ChevronsUpDown className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          {entry.icon === 'collapse' && (
                            <ChevronsDownUp className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          {entry.icon === 'refresh' && (
                            <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          {entry.icon === 'privacy-on' && (
                            <EyeOff className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          {entry.icon === 'privacy-off' && (
                            <Eye className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          {entry.icon === 'profile' && (
                            <User className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          {entry.icon === 'signout' && (
                            <LogOut className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          {entry.icon === 'home' && (
                            <Home className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          {entry.icon === 'apps' && (
                            <LayoutGrid className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          {entry.icon === 'vitals' && (
                            <Activity className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          {entry.icon === 'security' && (
                            <Shield className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          {entry.icon === 'backups' && (
                            <HardDrive className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          {entry.icon === 'updates' && (
                            <Package className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          {entry.icon === 'shortcut' && (
                            <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                        </span>
                        <div className="min-w-0">
                          <span
                            style={{ color: 'var(--ct-text-primary)' }}
                            className="block truncate text-sm font-medium"
                          >
                            {entry.label}
                          </span>
                          <span
                            style={{ color: 'var(--ct-text-muted)' }}
                            className="block truncate text-xs"
                          >
                            {entry.description}
                          </span>
                        </div>
                      </div>
                      {isActive && (
                        <kbd
                          aria-hidden="true"
                          className="ct-kbd px-1.5 py-0.5 text-[11px] leading-none"
                        >
                          ↵
                        </kbd>
                      )}
                    </button>
                  )}
                </div>
              );
            })
          )}
        </div>

        {/* Bottom Legend Footer */}
        <div
          data-ct-mono=""
          style={{
            borderColor: 'var(--ct-border-subtle)',
            color: 'var(--ct-text-muted)',
          }}
          className="flex items-center justify-between border-t px-4 py-2.5 text-[11px]"
        >
          <span className="inline-flex items-center gap-2">
            <kbd className="ct-kbd px-1.5 py-0.5 text-[11px] leading-none">↑↓</kbd>
            <span>Navigate</span>
            <span aria-hidden="true" className="opacity-40">
              ·
            </span>
            <kbd className="ct-kbd px-1.5 py-0.5 text-[11px] leading-none">↵</kbd>
            <span>Open</span>
          </span>
          <span className="inline-flex items-center gap-1.5">
            <kbd className="ct-kbd px-1.5 py-0.5 text-[11px] leading-none">ESC</kbd>
            <span>Close</span>
          </span>
        </div>
      </div>
    </div>
  );
}
