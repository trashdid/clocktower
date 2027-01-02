import {
  Activity,
  Check,
  Command,
  Eye,
  EyeOff,
  Home,
  LayoutGrid,
  LogOut,
  RefreshCw,
  SlidersHorizontal,
  User,
} from 'lucide-react';
import { useEffect, useState } from 'react';
import type { MeResponse } from '../api/types';
import type { AdminPillStatus } from '../utils/adminStatus';
import { formatClockDate, getFirstName, getGreeting } from '../utils/formatters';
import type { LandingPreference, WorkspaceView } from '../utils/routes';
import { safeUrl } from '../utils/url';
import { ChronometerDial } from './ClocktowerDial';
import { ClocktowerMark } from './ClocktowerMark';
import {
  IconButton,
  Menu,
  MenuContent,
  MenuItem,
  MenuLabel,
  MenuRadioGroup,
  MenuRadioItem,
  MenuSeparator,
  MenuTrigger,
} from './ui';

export interface HeroProps {
  me: MeResponse;
  activeView?: WorkspaceView;
  showHomeNav?: boolean;
  canAccessOps?: boolean;
  opsStatus?: AdminPillStatus;
  onSelectHome?: () => void;
  onSelectApps?: () => void;
  onSelectOps?: () => void;
  onOpenCommandPalette?: () => void;
  onRefresh?: () => void;
  isRefreshing?: boolean;
  privacyMode?: boolean;
  onTogglePrivacyMode?: () => void;
  onOpenCustomizeWidgets?: () => void;
  landingPreference?: LandingPreference;
  onChangeLandingPreference?: (value: LandingPreference) => void;
}

function padTwo(value: number): string {
  return String(value).padStart(2, '0');
}

function resolveStatusDotColor(status: AdminPillStatus | undefined): string | null {
  switch (status) {
    case 'error':
      return 'var(--ct-status-error)';
    case 'warn':
    case 'stale':
      return 'var(--ct-status-warn)';
    default:
      return null;
  }
}

export function Hero({
  me,
  activeView = 'home',
  showHomeNav = true,
  canAccessOps = false,
  opsStatus,
  onSelectHome,
  onSelectApps,
  onSelectOps,
  onOpenCommandPalette,
  onRefresh,
  isRefreshing = false,
  privacyMode = false,
  onTogglePrivacyMode,
  onOpenCustomizeWidgets,
  landingPreference = 'auto',
  onChangeLandingPreference,
}: HeroProps) {
  const [now, setNow] = useState<Date>(() => new Date());
  const [avatarError, setAvatarError] = useState(false);

  useEffect(() => {
    const timer = window.setInterval(() => {
      setNow(new Date());
    }, 1000);
    return () => {
      window.clearInterval(timer);
    };
  }, []);

  useEffect(() => {
    setAvatarError(false);
  }, [me.avatarUrl]);

  const displayName = me.displayName || me.username;
  const greetingName = getFirstName(me.displayName, me.username);
  const greetingText = getGreeting(now);
  const avatarHref = safeUrl(me.avatarUrl);
  const profileHref = safeUrl(me.profileUrl);
  const signOutHref = safeUrl(me.signOutUrl);
  const alertColor = resolveStatusDotColor(opsStatus);

  const hhmm = `${padTwo(now.getHours())}:${padTwo(now.getMinutes())}`;
  const secondsStr = padTwo(now.getSeconds());
  const dateLabel = formatClockDate(now).toUpperCase();

  return (
    <header data-ct-hero="" className="flex flex-col">
      {/* Masthead Row */}
      <div
        style={{ borderColor: 'var(--ct-border-subtle)' }}
        className="flex items-center justify-between gap-2 border-b px-4 py-2 lg:py-3"
      >
        <div
          style={{ color: 'var(--ct-text-primary)' }}
          className="flex min-w-0 items-center gap-2"
        >
          <ClocktowerMark className="h-[18px] w-[18px] shrink-0" />
          <span
            data-ct-mono=""
            style={{ color: 'var(--ct-text-muted)' }}
            className="truncate text-[11px] font-medium tracking-[0.14em] uppercase"
          >
            CLOCKTOWER
          </span>
          <span
            data-ct-mono=""
            style={{ color: 'var(--ct-text-secondary)' }}
            className="ml-1 shrink-0 text-xs font-medium lg:hidden"
          >
            {hhmm}
          </span>
        </div>

        <div className="flex shrink-0 items-center gap-1">
          {onOpenCommandPalette && (
            <IconButton
              onClick={onOpenCommandPalette}
              aria-label="Open command palette"
              title="Open command palette (⌘K)"
              className="lg:hidden"
            >
              <Command className="h-4 w-4" aria-hidden="true" />
            </IconButton>
          )}

          {onTogglePrivacyMode && (
            <IconButton
              onClick={onTogglePrivacyMode}
              data-ct-privacy-toggle=""
              aria-pressed={privacyMode}
              aria-label={privacyMode ? 'Disable privacy mode' : 'Enable privacy mode'}
              title={privacyMode ? 'Privacy mode on — click to reveal' : 'Enable privacy mode'}
              className={`hidden lg:inline-flex ${privacyMode ? 'ct-privacy-active' : ''}`.trim()}
            >
              {privacyMode ? (
                <EyeOff className="h-4 w-4" aria-hidden="true" />
              ) : (
                <Eye className="h-4 w-4" aria-hidden="true" />
              )}
            </IconButton>
          )}

          {/* Consolidated Radix Avatar Account Menu */}
          <Menu>
            <MenuTrigger asChild>
              <button
                type="button"
                data-ct-account-menu=""
                aria-label={`Account menu for ${displayName}`}
                title={me.email ? `${displayName} (${me.email})` : displayName}
                className="ct-btn-icon relative h-11 w-11 shrink-0 cursor-pointer p-1 lg:h-9 lg:w-9"
              >
                {avatarHref && !avatarError ? (
                  <img
                    src={avatarHref}
                    alt={displayName}
                    onError={() => setAvatarError(true)}
                    style={{
                      borderColor: 'var(--ct-border-subtle)',
                      borderRadius: 'var(--ct-radius-sm)',
                    }}
                    className="h-7 w-7 border object-cover"
                  />
                ) : (
                  <span
                    aria-label={displayName}
                    style={{
                      backgroundColor: 'var(--ct-bg-surface-elevated)',
                      borderColor: 'var(--ct-border-subtle)',
                      color: 'var(--ct-accent-primary)',
                      borderRadius: 'var(--ct-radius-sm)',
                      fontFamily: 'var(--ct-font-mono)',
                    }}
                    className="flex h-7 w-7 items-center justify-center border text-[11px] font-semibold"
                  >
                    {me.initials}
                  </span>
                )}
                <span
                  data-ct-status="ok"
                  aria-label="Online"
                  title="Online"
                  style={{
                    backgroundColor: 'var(--ct-status-ok)',
                    borderColor: 'var(--ct-bg-surface)',
                  }}
                  className="absolute right-1 bottom-1 h-2 w-2 rounded-full border"
                />
              </button>
            </MenuTrigger>

            <MenuContent align="end" data-ct-account-menu-content="" className="min-w-[232px]">
              <div className="px-3 py-2">
                <div
                  style={{ color: 'var(--ct-text-primary)' }}
                  className="truncate text-xs font-semibold"
                >
                  {displayName}
                </div>
                <div
                  style={{ color: 'var(--ct-text-muted)' }}
                  className="mt-0.5 flex flex-col gap-0.5 text-[11px]"
                >
                  <span className="truncate">@{me.username}</span>
                  {me.email && (
                    <span data-ct-sensitive="" className="truncate">
                      {me.email}
                    </span>
                  )}
                </div>
              </div>

              <MenuSeparator />

              {onRefresh && (
                <MenuItem onSelect={onRefresh} disabled={isRefreshing}>
                  <RefreshCw
                    className={`h-3.5 w-3.5 shrink-0 ${isRefreshing ? 'animate-spin' : ''}`.trim()}
                    aria-hidden="true"
                  />
                  <span>Refresh dashboard</span>
                </MenuItem>
              )}

              {onTogglePrivacyMode && (
                <MenuItem onSelect={onTogglePrivacyMode} data-ct-account-privacy-toggle="">
                  {privacyMode ? (
                    <EyeOff
                      className="h-3.5 w-3.5 shrink-0"
                      style={{ color: 'var(--ct-accent-secondary)' }}
                      aria-hidden="true"
                    />
                  ) : (
                    <Eye className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                  )}
                  <span className="flex-1">Privacy Mode</span>
                  {privacyMode && (
                    <Check
                      className="h-3.5 w-3.5 shrink-0"
                      style={{ color: 'var(--ct-accent-primary)' }}
                      aria-hidden="true"
                    />
                  )}
                </MenuItem>
              )}

              {onOpenCustomizeWidgets && (
                <MenuItem onSelect={onOpenCustomizeWidgets}>
                  <SlidersHorizontal className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                  <span>Customize Widgets</span>
                </MenuItem>
              )}

              {onChangeLandingPreference && (
                <>
                  <MenuSeparator />
                  <MenuLabel>Default Landing</MenuLabel>
                  <MenuRadioGroup
                    value={landingPreference}
                    onValueChange={(val) => onChangeLandingPreference(val as LandingPreference)}
                  >
                    <MenuRadioItem value="auto">
                      <span>Auto (Home if widgets)</span>
                      {landingPreference === 'auto' && (
                        <Check
                          className="h-3.5 w-3.5 shrink-0"
                          style={{ color: 'var(--ct-accent-primary)' }}
                          aria-hidden="true"
                        />
                      )}
                    </MenuRadioItem>
                    <MenuRadioItem value="home">
                      <span>Home</span>
                      {landingPreference === 'home' && (
                        <Check
                          className="h-3.5 w-3.5 shrink-0"
                          style={{ color: 'var(--ct-accent-primary)' }}
                          aria-hidden="true"
                        />
                      )}
                    </MenuRadioItem>
                    <MenuRadioItem value="apps">
                      <span>Apps</span>
                      {landingPreference === 'apps' && (
                        <Check
                          className="h-3.5 w-3.5 shrink-0"
                          style={{ color: 'var(--ct-accent-primary)' }}
                          aria-hidden="true"
                        />
                      )}
                    </MenuRadioItem>
                  </MenuRadioGroup>
                </>
              )}

              {(profileHref || signOutHref) && <MenuSeparator />}

              {profileHref && (
                <MenuItem asChild>
                  <a
                    href={profileHref}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="no-underline"
                    style={{ color: 'var(--ct-text-primary)' }}
                  >
                    <User className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                    <span>Profile</span>
                  </a>
                </MenuItem>
              )}

              {signOutHref && (
                <MenuItem asChild>
                  <a
                    href={signOutHref}
                    className="no-underline"
                    style={{ color: 'var(--ct-text-primary)' }}
                  >
                    <LogOut className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                    <span>Sign out</span>
                  </a>
                </MenuItem>
              )}
            </MenuContent>
          </Menu>
        </div>
      </div>

      {/* Horological Timepiece Lockup (full-width greeting visible on desktop; sr-only on mobile for compact sticky top bar) */}
      <div className="sr-only lg:not-sr-only">
        <div className="flex flex-col gap-3 px-4 py-4">
          <div className="flex items-center gap-3.5">
            <ChronometerDial date={now} className="h-[60px] w-[60px] shrink-0" />
            <div className="flex min-w-0 flex-1 flex-col gap-1">
              <time
                data-ct-mono=""
                dateTime={now.toISOString()}
                className="inline-flex items-baseline gap-0.5 leading-none"
              >
                <span
                  style={{ color: 'var(--ct-text-primary)' }}
                  className="text-[1.9rem] leading-none font-medium tracking-[-0.04em]"
                >
                  {hhmm}
                </span>
                <span
                  style={{ color: 'var(--ct-accent-secondary)' }}
                  className="text-xs leading-none font-medium"
                >
                  :{secondsStr}
                </span>
              </time>
              <div
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="truncate text-[11px] tracking-[0.06em] uppercase"
              >
                {dateLabel}
              </div>
            </div>
          </div>

          <div className="flex min-w-0 flex-col gap-0.5">
            <h1
              title={`${greetingText}, ${displayName}`}
              style={{ color: 'var(--ct-text-primary)' }}
              className="line-clamp-2 break-words text-[18.5px] leading-snug font-semibold tracking-[-0.02em]"
            >
              {greetingText}, {greetingName}
            </h1>
            <div
              style={{ color: 'var(--ct-text-muted)' }}
              className="flex min-w-0 items-center gap-x-1.5 text-[11px]"
            >
              <span className="truncate">@{me.username}</span>
            </div>
          </div>
        </div>
      </div>

      {/* Primary Navigation Rail (Horizontal strip on <1024px, Vertical list on >=1024px) */}
      {(onSelectHome || onSelectApps || (canAccessOps && onSelectOps)) && (
        <nav
          data-ct-nav=""
          aria-label="Primary navigation"
          style={{ borderColor: 'var(--ct-border-subtle)' }}
          className="ct-scroll-strip flex flex-row items-center gap-1 overflow-x-auto border-t px-2 lg:flex-col lg:items-stretch lg:gap-1 lg:overflow-visible lg:px-3 lg:py-3"
        >
          {showHomeNav && onSelectHome && (
            <button
              type="button"
              data-ct-nav-item="home"
              aria-current={activeView === 'home' ? 'page' : undefined}
              onClick={onSelectHome}
              className="ct-nav-item flex min-h-11 shrink-0 cursor-pointer items-center gap-2.5 px-3 text-xs font-medium whitespace-nowrap lg:min-h-9 lg:w-full"
            >
              <Home className="h-4 w-4 shrink-0" aria-hidden="true" />
              <span>Home</span>
            </button>
          )}

          {onSelectApps && (
            <button
              type="button"
              data-ct-nav-item="apps"
              aria-current={activeView === 'apps' ? 'page' : undefined}
              onClick={onSelectApps}
              className="ct-nav-item flex min-h-11 shrink-0 cursor-pointer items-center gap-2.5 px-3 text-xs font-medium whitespace-nowrap lg:min-h-9 lg:w-full"
            >
              <LayoutGrid className="h-4 w-4 shrink-0" aria-hidden="true" />
              <span>Apps</span>
            </button>
          )}

          {canAccessOps && onSelectOps && (
            <button
              type="button"
              data-ct-nav-item="ops"
              aria-current={activeView === 'ops' ? 'page' : undefined}
              onClick={onSelectOps}
              className="ct-nav-item flex min-h-11 shrink-0 cursor-pointer items-center justify-between gap-2.5 px-3 text-xs font-medium whitespace-nowrap lg:min-h-9 lg:w-full"
            >
              <span className="inline-flex items-center gap-2.5">
                <Activity className="h-4 w-4 shrink-0" aria-hidden="true" />
                <span>System &amp; Ops</span>
              </span>
              {alertColor && (
                <span
                  aria-hidden="true"
                  style={{ backgroundColor: alertColor }}
                  className="inline-block h-2 w-2 shrink-0 rounded-full"
                />
              )}
            </button>
          )}
        </nav>
      )}
    </header>
  );
}
