import { fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { MeResponse, ServiceGroup } from '../api/types';
import { CommandPalette } from '../components/CommandPalette';

const GROUPS: ServiceGroup[] = [
  {
    id: 'media',
    name: 'Media',
    description: 'Media services',
    icon: 'media.svg',
    collapsed: false,
    services: [
      {
        id: 'plex',
        name: 'Plex',
        description: 'Movies and TV',
        url: 'https://plex.example.com',
        icon: 'plex.svg',
        openInNewTab: true,
        container: 'plex-server',
        containerStatus: 'healthy',
      },
    ],
  },
  {
    id: 'artcraft-creative-suite',
    name: 'ArtCraft Creative Suite',
    description: 'Creative apps',
    icon: 'artcraft.svg',
    collapsed: true,
    services: [
      {
        id: 'blender-studio',
        name: 'Blender Studio',
        description: '3D rendering',
        url: 'https://blender.example.com',
        icon: 'blender.svg',
        openInNewTab: true,
        container: 'artcraft-blender',
        containerStatus: 'running',
      },
    ],
  },
];

const ME: MeResponse = {
  username: 'alex',
  displayName: 'Alex',
  initials: 'AL',
  isAdmin: false,
  canViewTelemetry: false,
  groups: ['users'],
  profileUrl: 'https://idp.example.com/profile',
  signOutUrl: '/auth/logout',
};

describe('components/CommandPalette', () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it('does not render when closed and searches collapsed ArtCraft services when open', () => {
    const { rerender } = render(
      <CommandPalette
        isOpen={false}
        onClose={vi.fn()}
        groups={GROUPS}
        me={ME}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
        onRefreshNow={vi.fn()}
      />,
    );

    expect(document.querySelector('[data-ct-command-palette]')).toBeNull();

    rerender(
      <CommandPalette
        isOpen
        onClose={vi.fn()}
        groups={GROUPS}
        me={ME}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
        onRefreshNow={vi.fn()}
      />,
    );

    const dialog = screen.getByRole('dialog', { name: 'Command palette' });
    expect(dialog).toHaveAttribute('aria-modal', 'true');
    expect(dialog).toHaveAttribute('data-ct-command-palette', '');

    const input = screen.getByRole('textbox', { name: 'Search services and actions' });
    fireEvent.change(input, { target: { value: 'artcraft-blender' } });

    expect(screen.getByText('Blender Studio')).toBeInTheDocument();
    expect(screen.queryByText('Plex')).toBeNull();
  });

  it('supports ArrowDown, ArrowUp, Enter launch, Escape, and backdrop click close', () => {
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null);
    const onClose = vi.fn();

    render(
      <CommandPalette
        isOpen
        onClose={onClose}
        groups={GROUPS}
        me={ME}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
        onRefreshNow={vi.fn()}
      />,
    );

    const dialog = screen.getByRole('dialog', { name: 'Command palette' });
    const options = screen.getAllByRole('option');
    expect(options[0]).toHaveAttribute('aria-selected', 'true');

    fireEvent.keyDown(dialog, { key: 'ArrowDown' });
    expect(screen.getAllByRole('option')[1]).toHaveAttribute('aria-selected', 'true');

    fireEvent.keyDown(dialog, { key: 'ArrowUp' });
    expect(screen.getAllByRole('option')[0]).toHaveAttribute('aria-selected', 'true');

    fireEvent.keyDown(dialog, { key: 'Enter' });
    expect(openSpy).toHaveBeenCalledWith(
      'https://plex.example.com',
      '_blank',
      'noopener,noreferrer',
    );
    expect(onClose).toHaveBeenCalledTimes(1);

    fireEvent.keyDown(dialog, { key: 'Escape' });
    expect(onClose).toHaveBeenCalledTimes(2);

    const backdrop = dialog.parentElement as HTMLElement;
    fireEvent.click(backdrop);
    expect(onClose).toHaveBeenCalledTimes(3);
  });

  it('closes on window Escape when focus is outside the dialog without double-calling onClose', () => {
    const onClose = vi.fn();

    render(
      <CommandPalette
        isOpen
        onClose={onClose}
        groups={GROUPS}
        me={ME}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
        onRefreshNow={vi.fn()}
      />,
    );

    const dialog = screen.getByRole('dialog', { name: 'Command palette' });

    // Inside dialog: called exactly once (window listener respects defaultPrevented)
    fireEvent.keyDown(dialog, { key: 'Escape' });
    expect(onClose).toHaveBeenCalledTimes(1);

    // Outside dialog on window: closes reliably even before focus moves inside
    fireEvent.keyDown(window, { key: 'Escape' });
    expect(onClose).toHaveBeenCalledTimes(2);
  });

  it('executes dashboard quick actions and restores focus to previous element on close', () => {
    vi.useFakeTimers();
    const onExpandAll = vi.fn();
    const onCollapseAll = vi.fn();
    const onRefreshNow = vi.fn();
    const onClose = vi.fn();

    const trigger = document.createElement('button');
    trigger.textContent = 'Trigger';
    document.body.appendChild(trigger);
    trigger.focus();

    const { rerender } = render(
      <CommandPalette
        isOpen
        onClose={onClose}
        groups={GROUPS}
        me={ME}
        onExpandAll={onExpandAll}
        onCollapseAll={onCollapseAll}
        onRefreshNow={onRefreshNow}
      />,
    );

    vi.runAllTimers();
    expect(document.activeElement).toBe(
      screen.getByRole('textbox', { name: 'Search services and actions' }),
    );

    fireEvent.click(screen.getByRole('option', { name: /Expand All Groups/i }));
    expect(onExpandAll).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('option', { name: /Collapse All Groups/i }));
    expect(onCollapseAll).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('option', { name: /Refresh Now/i }));
    expect(onRefreshNow).toHaveBeenCalledTimes(1);

    expect(screen.getByRole('option', { name: /Open Profile/i })).toBeInTheDocument();
    expect(screen.getByRole('option', { name: /Sign Out/i })).toBeInTheDocument();

    rerender(
      <CommandPalette
        isOpen={false}
        onClose={onClose}
        groups={GROUPS}
        me={ME}
        onExpandAll={onExpandAll}
        onCollapseAll={onCollapseAll}
        onRefreshNow={onRefreshNow}
      />,
    );

    expect(document.activeElement).toBe(trigger);
    trigger.remove();
  });

  it('shows ops and admin monitor entries strictly according to canViewTelemetry and isAdmin', () => {
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null);
    const onSelectOps = vi.fn();
    const onSelectDashboard = vi.fn();
    const onClose = vi.fn();
    const shortcuts = [
      {
        id: 'metrics',
        label: 'Host Metrics',
        description: 'Server performance',
        url: 'https://metrics.example.test',
      },
      {
        id: 'bad',
        label: 'Unsafe Link',
        description: 'Blocked',
        url: 'javascript:alert(1)',
      },
    ];

    // Standard user sees zero ops or admin options even if callbacks/shortcuts are passed
    const { rerender } = render(
      <CommandPalette
        isOpen
        onClose={onClose}
        groups={GROUPS}
        me={ME}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
        onRefreshNow={vi.fn()}
        adminShortcuts={shortcuts}
        onSelectDashboard={onSelectDashboard}
        onSelectOps={onSelectOps}
      />,
    );

    expect(screen.queryByRole('option', { name: /Host Vitals Monitor/i })).toBeNull();
    expect(screen.queryByRole('option', { name: /Security & IPS Monitor/i })).toBeNull();
    expect(screen.queryByRole('option', { name: /Backup & DR Monitor/i })).toBeNull();
    expect(screen.queryByRole('option', { name: /Service Updates Monitor/i })).toBeNull();
    expect(screen.queryByRole('option', { name: /Host Metrics/i })).toBeNull();

    // Telemetry-only user sees Host Vitals only (zero admin items)
    rerender(
      <CommandPalette
        isOpen
        onClose={onClose}
        groups={GROUPS}
        me={{ ...ME, canViewTelemetry: true, groups: ['ops'] }}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
        onRefreshNow={vi.fn()}
        adminShortcuts={shortcuts}
        onSelectDashboard={onSelectDashboard}
        onSelectOps={onSelectOps}
      />,
    );

    fireEvent.click(screen.getByRole('option', { name: /Host Vitals Monitor/i }));
    expect(onSelectOps).toHaveBeenCalledWith('vitals');
    expect(screen.queryByRole('option', { name: /Security & IPS Monitor/i })).toBeNull();
    expect(screen.queryByRole('option', { name: /Host Metrics/i })).toBeNull();

    // Admin sees Host Vitals + all 3 admin monitors + safe shortcut (unsafe URL omitted)
    rerender(
      <CommandPalette
        isOpen
        onClose={onClose}
        groups={GROUPS}
        me={{ ...ME, isAdmin: true, canViewTelemetry: true, groups: ['admins'] }}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
        onRefreshNow={vi.fn()}
        adminShortcuts={shortcuts}
        activeView="ops"
        onSelectDashboard={onSelectDashboard}
        onSelectOps={onSelectOps}
      />,
    );

    fireEvent.click(screen.getByRole('option', { name: /Switch to Home/i }));
    expect(onSelectDashboard).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('option', { name: /Security & IPS Monitor/i }));
    expect(onSelectOps).toHaveBeenCalledWith('security');

    fireEvent.click(screen.getByRole('option', { name: /Backup & DR Monitor/i }));
    expect(onSelectOps).toHaveBeenCalledWith('backups');

    fireEvent.click(screen.getByRole('option', { name: /Service Updates Monitor/i }));
    expect(onSelectOps).toHaveBeenCalledWith('updates');

    expect(screen.queryByRole('option', { name: /Unsafe Link/i })).toBeNull();
    fireEvent.click(screen.getByRole('option', { name: /Host Metrics/i }));
    expect(openSpy).toHaveBeenCalledWith(
      'https://metrics.example.test',
      '_blank',
      'noopener,noreferrer',
    );
  });

  it('supports ranked fuzzy matching, extensible widget extraItems, and Privacy Mode toggle', () => {
    const onSelectItem = vi.fn();
    const onTogglePrivacyMode = vi.fn();

    render(
      <CommandPalette
        isOpen
        onClose={vi.fn()}
        groups={GROUPS}
        me={ME}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
        onRefreshNow={vi.fn()}
        privacyMode={false}
        onTogglePrivacyMode={onTogglePrivacyMode}
        extraItems={[
          {
            id: 'widget:recent-game',
            label: 'Elden Ring',
            description: 'Recently played on RomM',
            category: 'Games',
            keywords: ['romm', 'soulslike'],
            onSelect: onSelectItem,
          },
        ]}
      />,
    );

    const input = screen.getByRole('textbox', { name: 'Search services and actions' });

    // Fuzzy subsequence matches Blender Studio ("bldrs")
    fireEvent.change(input, { target: { value: 'bldrs' } });
    expect(screen.getByRole('option', { name: /Blender Studio/i })).toBeInTheDocument();

    // Extensible widget item matches via keyword ("romm")
    fireEvent.change(input, { target: { value: 'romm' } });
    fireEvent.click(screen.getByRole('option', { name: /Elden Ring/i }));
    expect(onSelectItem).toHaveBeenCalledTimes(1);

    // Privacy Mode quick action
    fireEvent.change(input, { target: { value: 'privacy' } });
    fireEvent.click(screen.getByRole('option', { name: /Enable Privacy Mode/i }));
    expect(onTogglePrivacyMode).toHaveBeenCalledTimes(1);
  });
});
