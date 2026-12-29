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

  it('renders masthead, chronometer dial, greeting, displayName, username, email, and sets document.title', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(2026, 4, 10, 9, 15, 0));

    const { rerender } = render(<Hero me={makeMe()} dashboardTitle="Homelab" />);

    const hero = document.querySelector('[data-ct-hero]');
    expect(hero).not.toBeNull();
    expect(screen.getByText('CLOCKTOWER')).toBeInTheDocument();
    expect(hero?.querySelector('svg[viewBox="0 0 100 100"]')).not.toBeNull();
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Good morning, Alex');
    expect(screen.getByRole('heading', { level: 1 })).toHaveAttribute(
      'title',
      'Good morning, Alex Mercer',
    );
    expect(screen.getByText('@alex')).toBeInTheDocument();
    expect(screen.getByText('alex@example.com')).toBeInTheDocument();
    expect(document.title).toBe('Homelab — Dashboard');

    rerender(<Hero me={makeMe({ displayName: '', email: null })} dashboardTitle="" />);

    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Good morning, alex');
    expect(document.title).toBe('Clocktower');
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

  it('renders provider-agnostic profileUrl/signOutUrl and omits null or XSS-unsafe URLs', () => {
    const { rerender } = render(<Hero me={makeMe()} />);

    const profileLink = screen.getByRole('link', { name: 'Profile' });
    expect(profileLink).toHaveAttribute('href', 'https://idp.example.com/user');
    expect(profileLink).toHaveAttribute('target', '_blank');
    expect(profileLink).toHaveAttribute('rel', 'noopener noreferrer');

    const signOutLink = screen.getByRole('link', { name: 'Sign out' });
    expect(signOutLink).toHaveAttribute('href', '/auth/logout');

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
    expect(screen.queryByRole('link', { name: 'Profile' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Sign out' })).toBeNull();
  });

  it('wires refresh button and mobile command palette trigger', () => {
    const onRefresh = vi.fn();
    const onOpenCommandPalette = vi.fn();

    render(
      <Hero me={makeMe()} onRefresh={onRefresh} onOpenCommandPalette={onOpenCommandPalette} />,
    );

    fireEvent.click(screen.getByRole('button', { name: 'Refresh dashboard' }));
    expect(onRefresh).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('button', { name: 'Open command palette' }));
    expect(onOpenCommandPalette).toHaveBeenCalledTimes(1);
  });
});
