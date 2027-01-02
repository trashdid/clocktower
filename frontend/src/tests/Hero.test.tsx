import { act, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { MeResponse } from '../api/types';
import { Hero } from '../components/Hero';

function makeMe(overrides: Partial<MeResponse> = {}): MeResponse {
  return {
    username: 'alex',
    displayName: 'Alex Mercer',
    email: 'alex@example.com',
    initials: 'AM',
    avatarUrl: 'https://cdn.example.com/avatar.png',
    isAdmin: false,
    canViewTelemetry: false,
    groups: ['users'],
    profileUrl: 'https://idp.example.com/user',
    signOutUrl: '/auth/logout',
    ...overrides,
  };
}

describe('components/Hero', () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it('renders slim masthead, chronometer dial, greeting h1, username, and avatar menu trigger', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(2026, 4, 10, 9, 15, 0));

    const { rerender } = render(<Hero me={makeMe()} />);

    const hero = document.querySelector('[data-ct-hero]');
    expect(hero).not.toBeNull();
    // Desktop timepiece padding sits inside an inner wrapper so Tailwind lg:not-sr-only never zeroes it
    const srWrapper = hero?.querySelector('.sr-only.lg\\:not-sr-only');
    expect(srWrapper).not.toBeNull();
    expect(srWrapper?.className).not.toContain('px-4');
    expect(srWrapper?.firstElementChild?.className).toContain('px-4');
    expect(srWrapper?.firstElementChild?.className).toContain('py-4');
    expect(screen.getByText('CLOCKTOWER')).toBeInTheDocument();
    expect(hero?.querySelector('svg[viewBox="0 0 100 100"]')).not.toBeNull();
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Good morning, Alex');
    expect(screen.getByRole('heading', { level: 1 })).toHaveAttribute(
      'title',
      'Good morning, Alex Mercer',
    );
    expect(screen.getByRole('heading', { level: 1 }).className).not.toContain('truncate');
    expect(screen.getByRole('heading', { level: 1 }).className).toContain('text-[18.5px]');
    expect(screen.getByText('@alex')).toBeInTheDocument();
    expect(document.querySelector('[data-ct-account-menu]')).not.toBeNull();

    rerender(<Hero me={makeMe({ displayName: '', email: null })} />);
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Good morning, alex');
  });

  it('renders avatar img and falls back to initials badge on image error with ok status dot', () => {
    render(<Hero me={makeMe()} />);

    const statusDot = document.querySelector('[data-ct-status="ok"]');
    expect(statusDot).not.toBeNull();

    const img = screen.getByRole('img', { name: 'Alex Mercer' });
    expect(img).toHaveAttribute('src', 'https://cdn.example.com/avatar.png');

    fireEvent.error(img);
    expect(screen.queryByRole('img', { name: 'Alex Mercer' })).toBeNull();
    expect(screen.getByText('AM')).toBeInTheDocument();
  });

  it('ticks live clock every second and cleans up interval on unmount', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(2026, 4, 10, 14, 5, 1));
    const clearIntervalSpy = vi.spyOn(window, 'clearInterval');

    const { unmount } = render(<Hero me={makeMe()} />);

    const clockEl = document.querySelector('time[data-ct-mono]');
    const initialText = clockEl?.textContent ?? '';
    expect(initialText).toContain('14:05');
    expect(initialText).toContain(':01');

    act(() => {
      vi.advanceTimersByTime(1000);
    });
    expect(document.querySelector('time[data-ct-mono]')?.textContent).not.toBe(initialText);

    unmount();
    expect(clearIntervalSpy).toHaveBeenCalled();
  });

  it('exposes Refresh, Privacy Mode, Customize Widgets, Profile, and Sign out inside Avatar Account Menu with safe URL checks', () => {
    const onRefresh = vi.fn();
    const onTogglePrivacyMode = vi.fn();
    const onOpenCustomizeWidgets = vi.fn();

    const { rerender } = render(
      <Hero
        me={makeMe()}
        onRefresh={onRefresh}
        onTogglePrivacyMode={onTogglePrivacyMode}
        onOpenCustomizeWidgets={onOpenCustomizeWidgets}
      />,
    );

    // Open Radix dropdown menu via pointerDown/keyDown
    const trigger = screen.getByRole('button', { name: 'Account menu for Alex Mercer' });
    fireEvent.keyDown(trigger, { key: 'Enter' });

    const profileLink = screen.getByRole('menuitem', { name: 'Profile' });
    expect(profileLink).toHaveAttribute('href', 'https://idp.example.com/user');
    expect(profileLink).toHaveAttribute('target', '_blank');
    expect(profileLink).toHaveAttribute('rel', 'noopener noreferrer');

    const signOutLink = screen.getByRole('menuitem', { name: 'Sign out' });
    expect(signOutLink).toHaveAttribute('href', '/auth/logout');

    fireEvent.click(screen.getByRole('menuitem', { name: 'Refresh dashboard' }));
    expect(onRefresh).toHaveBeenCalledTimes(1);

    fireEvent.keyDown(trigger, { key: 'Enter' });
    fireEvent.click(screen.getByRole('menuitem', { name: 'Customize Widgets' }));
    expect(onOpenCustomizeWidgets).toHaveBeenCalledTimes(1);

    rerender(
      <Hero
        me={makeMe({
          avatarUrl: 'javascript:alert(1)',
          profileUrl: null,
          signOutUrl: 'vbscript:msgbox(1)',
        })}
      />,
    );

    expect(screen.queryByRole('img', { name: 'Alex Mercer' })).toBeNull();
    expect(screen.getByText('AM')).toBeInTheDocument();

    fireEvent.keyDown(screen.getByRole('button', { name: 'Account menu for Alex Mercer' }), {
      key: 'Enter',
    });
    expect(screen.queryByRole('menuitem', { name: 'Profile' })).toBeNull();
    expect(screen.queryByRole('menuitem', { name: 'Sign out' })).toBeNull();
  });

  it('renders RBAC-gated primary navigation (Home / Apps / System & Ops) and mobile command trigger', () => {
    const onSelectHome = vi.fn();
    const onSelectApps = vi.fn();
    const onSelectOps = vi.fn();
    const onOpenCommandPalette = vi.fn();

    const { rerender } = render(
      <Hero
        me={makeMe()}
        activeView="home"
        showHomeNav
        canAccessOps={false}
        onSelectHome={onSelectHome}
        onSelectApps={onSelectApps}
        onSelectOps={onSelectOps}
        onOpenCommandPalette={onOpenCommandPalette}
      />,
    );

    expect(document.querySelector('[data-ct-nav-item="home"]')).toHaveAttribute(
      'aria-current',
      'page',
    );
    expect(document.querySelector('[data-ct-nav-item="apps"]')).not.toBeNull();
    expect(document.querySelector('[data-ct-nav-item="ops"]')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Apps' }));
    expect(onSelectApps).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('button', { name: 'Open command palette' }));
    expect(onOpenCommandPalette).toHaveBeenCalledTimes(1);

    rerender(
      <Hero
        me={makeMe({ isAdmin: true, canViewTelemetry: true })}
        activeView="ops"
        showHomeNav={false}
        canAccessOps
        opsStatus="warn"
        onSelectHome={onSelectHome}
        onSelectApps={onSelectApps}
        onSelectOps={onSelectOps}
      />,
    );

    expect(document.querySelector('[data-ct-nav-item="home"]')).toBeNull();
    expect(document.querySelector('[data-ct-nav-item="ops"]')).toHaveAttribute(
      'aria-current',
      'page',
    );
  });
});
