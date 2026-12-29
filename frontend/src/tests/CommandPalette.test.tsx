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
});
