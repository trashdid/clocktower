import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { UserPreferencesResponse, UserPreferencesUpdateRequest } from '../api/types';
import {
  getUserPreferencesKey,
  MAX_FAVORITES,
  useUserPreferences,
} from '../hooks/useUserPreferences';

describe('hooks/useUserPreferences', () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it('persists favorites (capped at 8), collapsedGroups, and privacyMode per username', () => {
    expect(getUserPreferencesKey('alice')).toBe('clocktower_prefs_alice_v1');

    const { result, rerender } = renderHook(
      ({ username }: { username: string }) => useUserPreferences(username),
      { initialProps: { username: 'alice' } },
    );

    act(() => {
      for (let i = 1; i <= MAX_FAVORITES + 2; i++) {
        result.current.toggleFavorite(`svc-${i}`);
      }
      result.current.setGroupCollapsed('artcraft-creative-suite', false);
      result.current.togglePrivacyMode();
    });

    expect(result.current.favorites).toHaveLength(MAX_FAVORITES);
    expect(result.current.favorites).not.toContain(`svc-${MAX_FAVORITES + 1}`);
    expect(result.current.canPinMore).toBe(false);
    expect(result.current.collapsedGroups).toEqual({ 'artcraft-creative-suite': false });
    expect(result.current.privacyMode).toBe(true);

    // Unpin one and verify canPinMore flips back to true
    act(() => {
      result.current.toggleFavorite('svc-1');
    });
    expect(result.current.favorites).toHaveLength(MAX_FAVORITES - 1);
    expect(result.current.canPinMore).toBe(true);

    const raw = JSON.parse(window.localStorage.getItem('clocktower_prefs_alice_v1') || '{}');
    expect(raw.privacyMode).toBe(true);
    expect(raw.collapsedGroups['artcraft-creative-suite']).toBe(false);

    // Switching user isolates preferences cleanly
    rerender({ username: 'bob' });
    expect(result.current.favorites).toEqual([]);
    expect(result.current.collapsedGroups).toEqual({});
    expect(result.current.privacyMode).toBe(false);

    // Switching back restores alice's persisted state
    rerender({ username: 'alice' });
    expect(result.current.favorites).toHaveLength(MAX_FAVORITES - 1);
    expect(result.current.privacyMode).toBe(true);
  });

  it('persists landingPreference and lastKnownHasHomeWidgets with safe fallback on invalid values', () => {
    window.localStorage.setItem(
      'clocktower_prefs_alice_v1',
      JSON.stringify({ landingPreference: 'invalid-value', lastKnownHasHomeWidgets: 'nope' }),
    );
    const { result } = renderHook(() => useUserPreferences('alice'));
    expect(result.current.landingPreference).toBe('auto');
    expect(result.current.lastKnownHasHomeWidgets).toBeNull();

    act(() => {
      result.current.setLandingPreference('apps');
      result.current.setLastKnownHasHomeWidgets(false);
    });
    expect(result.current.landingPreference).toBe('apps');
    expect(result.current.lastKnownHasHomeWidgets).toBe(false);

    const saved = JSON.parse(window.localStorage.getItem('clocktower_prefs_alice_v1') || '{}');
    expect(saved.landingPreference).toBe('apps');
    expect(saved.lastKnownHasHomeWidgets).toBe(false);
  });

  it('recovers gracefully from corrupt localStorage JSON', () => {
    window.localStorage.setItem('clocktower_prefs_corrupt_v1', '{not-valid-json');
    const { result } = renderHook(() => useUserPreferences('corrupt'));

    expect(result.current.favorites).toEqual([]);
    expect(result.current.collapsedGroups).toEqual({});
    expect(result.current.privacyMode).toBe(false);
  });

  it('hydrates from server state, persists optimistically via PATCH, and rolls back on error', async () => {
    const serverInitial: UserPreferencesResponse = {
      favorites: ['jellyfin'],
      collapsedGroups: { artcraft: true },
      privacyMode: false,
      landingPreference: 'auto',
      updatedAt: '2026-12-31T17:00:00Z',
    };

    const onSave = vi
      .fn<(patch: UserPreferencesUpdateRequest) => Promise<UserPreferencesResponse>>()
      .mockResolvedValueOnce({
        favorites: ['jellyfin', 'immich'],
        collapsedGroups: { artcraft: true },
        privacyMode: false,
        landingPreference: 'auto',
        updatedAt: '2026-12-31T17:01:00Z',
      })
      .mockRejectedValueOnce(new Error('storage unavailable'));

    const { result } = renderHook(() =>
      useUserPreferences('alice', { data: serverInitial, onSave }),
    );

    await waitFor(() => {
      expect(result.current.favorites).toEqual(['jellyfin']);
      expect(result.current.collapsedGroups).toEqual({ artcraft: true });
    });

    // Optimistic add succeeds
    act(() => {
      result.current.toggleFavorite('immich');
    });
    expect(result.current.favorites).toEqual(['jellyfin', 'immich']);
    await waitFor(() => {
      expect(onSave).toHaveBeenCalledWith({ favorites: ['jellyfin', 'immich'] });
    });

    // Second toggle fails -> reverts cleanly to confirmed snapshot and sets saveError
    act(() => {
      result.current.toggleFavorite('nextcloud');
    });
    expect(result.current.favorites).toEqual(['jellyfin', 'immich', 'nextcloud']);
    await waitFor(() => {
      expect(result.current.favorites).toEqual(['jellyfin', 'immich']);
      expect(result.current.saveError).toMatch(/unable to save/i);
    });

    act(() => {
      result.current.clearSaveError();
    });
    expect(result.current.saveError).toBeNull();
  });

  it('migrates legacy localStorage prefs once when server has updatedAt=null and syncs storage events', async () => {
    window.localStorage.setItem(
      'clocktower_prefs_alice_v1',
      JSON.stringify({
        favorites: ['grafana'],
        collapsedGroups: {},
        privacyMode: true,
        landingPreference: 'apps',
      }),
    );

    const onSave = vi
      .fn<(patch: UserPreferencesUpdateRequest) => Promise<UserPreferencesResponse>>()
      .mockResolvedValueOnce({
        favorites: ['grafana'],
        collapsedGroups: {},
        privacyMode: true,
        landingPreference: 'apps',
        updatedAt: '2026-12-31T18:00:00Z',
      });

    const { result } = renderHook(() =>
      useUserPreferences('alice', {
        data: {
          favorites: [],
          collapsedGroups: {},
          privacyMode: false,
          landingPreference: 'auto',
          updatedAt: null,
        },
        onSave,
      }),
    );

    await waitFor(() => {
      expect(onSave).toHaveBeenCalledTimes(1);
      expect(onSave).toHaveBeenCalledWith({
        favorites: ['grafana'],
        collapsedGroups: {},
        privacyMode: true,
        landingPreference: 'apps',
      });
    });

    // Cross-tab storage event updates state immediately
    act(() => {
      window.dispatchEvent(
        new StorageEvent('storage', {
          key: 'clocktower_prefs_alice_v1',
          newValue: JSON.stringify({
            favorites: ['grafana', 'jellyfin'],
            collapsedGroups: {},
            privacyMode: false,
            landingPreference: 'home',
          }),
        }),
      );
    });
    expect(result.current.favorites).toEqual(['grafana', 'jellyfin']);
    expect(result.current.landingPreference).toBe('home');
  });
});
