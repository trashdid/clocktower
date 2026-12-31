import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it } from 'vitest';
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
});
