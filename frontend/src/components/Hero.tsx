import { Command, Eye, EyeOff, LogOut, RefreshCw, User } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import type { MeResponse } from '../api/types';
import { formatClockDate, getFirstName, getGreeting } from '../utils/formatters';
import { safeUrl } from '../utils/url';
import { ChronometerDial } from './ClocktowerDial';
import { ClocktowerMark } from './ClocktowerMark';

export interface HeroProps {
  me: MeResponse;
  dashboardTitle?: string;
  onOpenCommandPalette?: () => void;
  onRefresh?: () => void;
  isRefreshing?: boolean;
  privacyMode?: boolean;
  onTogglePrivacyMode?: () => void;
  viewSwitcher?: ReactNode;
}

function padTwo(value: number): string {
  return String(value).padStart(2, '0');
}

export function Hero({
  me,
  dashboardTitle,
  onOpenCommandPalette,
  onRefresh,
  isRefreshing = false,
  privacyMode = false,
  onTogglePrivacyMode,
  viewSwitcher,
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

  useEffect(() => {
    const trimmedTitle = dashboardTitle?.trim();
    document.title = trimmedTitle ? `${trimmedTitle} — Dashboard` : 'Clocktower';
  }, [dashboardTitle]);

  const displayName = me.displayName || me.username;
  const greetingName = getFirstName(me.displayName, me.username);
  const greetingText = getGreeting(now);
  const avatarHref = safeUrl(me.avatarUrl);
  const profileHref = safeUrl(me.profileUrl);
  const signOutHref = safeUrl(me.signOutUrl);

  const hhmm = `${padTwo(now.getHours())}:${padTwo(now.getMinutes())}`;
  const secondsStr = padTwo(now.getSeconds());
  const dateLabel = formatClockDate(now).toUpperCase();

  return (
    <header data-ct-hero="" className="flex flex-col">
      {/* Masthead Row */}
      <div
        style={{ borderColor: 'var(--ct-border-subtle)' }}
        className="flex items-center justify-between gap-2 border-b px-5 py-3"
      >
        {viewSwitcher ? (
          <div className="min-w-0">{viewSwitcher}</div>
        ) : (
          <div
            style={{ color: 'var(--ct-text-primary)' }}
            className="flex min-w-0 items-center gap-2"
          >
            <ClocktowerMark className="h-[18px] w-[18px]" />
            <span
              style={{ color: 'var(--ct-text-muted)', fontFamily: 'var(--ct-font-mono)' }}
              className="truncate text-[10px] font-medium tracking-[0.16em] uppercase"
            >
              CLOCKTOWER
            </span>
          </div>
        )}

        <div className="flex shrink-0 items-center gap-1">
          {onOpenCommandPalette && (
            <button
              type="button"
              onClick={onOpenCommandPalette}
              aria-label="Open command palette"
              title="Open command palette (⌘K)"
              className="ct-btn-icon cursor-pointer md:hidden"
            >
              <Command className="h-3.5 w-3.5" aria-hidden="true" />
            </button>
          )}

          {onTogglePrivacyMode && (
            <button
              type="button"
              onClick={onTogglePrivacyMode}
              data-ct-privacy-toggle=""
              aria-pressed={privacyMode}
              aria-label={privacyMode ? 'Disable privacy mode' : 'Enable privacy mode'}
              title={privacyMode ? 'Privacy mode on — click to reveal' : 'Enable privacy mode'}
              className={`ct-btn-icon cursor-pointer ${privacyMode ? 'ct-privacy-active' : ''}`.trim()}
            >
              {privacyMode ? (
                <EyeOff className="h-3.5 w-3.5" aria-hidden="true" />
              ) : (
                <Eye className="h-3.5 w-3.5" aria-hidden="true" />
              )}
            </button>
          )}

          {onRefresh && (
            <button
              type="button"
              onClick={onRefresh}
              disabled={isRefreshing}
              aria-label="Refresh dashboard"
              title="Refresh dashboard"
              className="ct-btn-icon cursor-pointer"
            >
              <RefreshCw
                className={`h-3.5 w-3.5 ${isRefreshing ? 'animate-spin' : ''}`.trim()}
                aria-hidden="true"
              />
            </button>
          )}

          {profileHref && (
            <a
              href={profileHref}
              target="_blank"
              rel="noopener noreferrer"
              aria-label="Profile"
              title="Account profile"
              className="ct-btn-icon no-underline"
            >
              <User className="h-3.5 w-3.5" aria-hidden="true" />
            </a>
          )}

          {signOutHref && (
            <a
              href={signOutHref}
              aria-label="Sign out"
              title="Sign out"
              className="ct-btn-icon no-underline"
            >
              <LogOut className="h-3.5 w-3.5" aria-hidden="true" />
            </a>
          )}

          <div
            className="relative ml-1 shrink-0"
            title={me.email ? `${displayName} (${me.email})` : displayName}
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
              <div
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
              </div>
            )}
            <span
              data-ct-status="ok"
              aria-label="Online"
              title="Online"
              style={{
                backgroundColor: 'var(--ct-status-ok)',
                borderColor: 'var(--ct-bg-surface)',
              }}
              className="absolute -right-0.5 -bottom-0.5 h-2 w-2 rounded-full border"
            />
          </div>
        </div>
      </div>

      {/* Horological Timepiece Lockup */}
      <div className="flex items-center gap-4 px-5 py-4">
        <ChronometerDial date={now} className="h-[52px] w-[52px] md:h-[76px] md:w-[76px]" />

        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <time
            data-ct-mono=""
            dateTime={now.toISOString()}
            className="inline-flex items-baseline gap-0.5 leading-none"
          >
            <span
              style={{ color: 'var(--ct-text-primary)' }}
              className="text-[clamp(1.9rem,2.4vw,2.45rem)] leading-none font-medium tracking-[-0.04em]"
            >
              {hhmm}
            </span>
            <span
              style={{ color: 'var(--ct-accent-secondary)' }}
              className="text-sm leading-none font-medium"
            >
              :{secondsStr}
            </span>
          </time>

          <div
            data-ct-mono=""
            style={{ color: 'var(--ct-text-muted)' }}
            className="truncate text-[11px] tracking-[0.08em] uppercase"
          >
            {dateLabel}
          </div>

          <h1
            title={`${greetingText}, ${displayName}`}
            style={{ color: 'var(--ct-text-secondary)' }}
            className="mt-0.5 truncate text-[13px] leading-snug font-medium tracking-[-0.01em]"
          >
            {greetingText}, {greetingName}
          </h1>

          <div
            style={{ color: 'var(--ct-text-muted)' }}
            className="flex flex-wrap items-center gap-x-2 text-[11px]"
          >
            <span>@{me.username}</span>
            {me.email && (
              <>
                <span aria-hidden="true" className="opacity-45">
                  ·
                </span>
                <span data-ct-sensitive="" className="truncate">
                  {me.email}
                </span>
              </>
            )}
          </div>
        </div>
      </div>
    </header>
  );
}
