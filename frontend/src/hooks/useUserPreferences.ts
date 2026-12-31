import { useCallback, useEffect, useState } from 'react';
import type { LandingPreference } from '../utils/routes';

export const MAX_FAVORITES = 8;

export interface UserPreferences {
  favorites: string[];
  collapsedGroups: Record<string, boolean>;
  privacyMode: boolean;
  landingPreference: LandingPreference;
  lastKnownHasHomeWidgets: boolean | null;
}

const DEFAULT_PREFERENCES: UserPreferences = {
  favorites: [],
  collapsedGroups: {},
  privacyMode: false,
  landingPreference: 'auto',
  lastKnownHasHomeWidgets: null,
};

function normalizeLandingPreference(value: unknown): LandingPreference {
  if (value === 'home' || value === 'apps' || value === 'auto') {
    return value;
  }
  return 'auto';
}

export function getUserPreferencesKey(username: string | null | undefined): string {
  const userKey = username?.trim() || 'default';
  return `clocktower_prefs_${userKey}_v1`;
}

function normalizePreferences(raw: unknown): UserPreferences {
  if (typeof raw !== 'object' || raw === null) {
    return {
      favorites: [],
      collapsedGroups: {},
      privacyMode: false,
      landingPreference: 'auto',
      lastKnownHasHomeWidgets: null,
    };
  }

  const obj = raw as Record<string, unknown>;

  const favorites: string[] = [];
  const seenFavorites = new Set<string>();
  if (Array.isArray(obj.favorites)) {
    for (const item of obj.favorites) {
      if (typeof item === 'string') {
        const trimmed = item.trim();
        if (trimmed && !seenFavorites.has(trimmed)) {
          seenFavorites.add(trimmed);
          favorites.push(trimmed);
          if (favorites.length >= MAX_FAVORITES) {
            break;
          }
        }
      }
    }
  }

  const collapsedGroups: Record<string, boolean> = {};
  if (
    typeof obj.collapsedGroups === 'object' &&
    obj.collapsedGroups !== null &&
    !Array.isArray(obj.collapsedGroups)
  ) {
    for (const [key, value] of Object.entries(obj.collapsedGroups as Record<string, unknown>)) {
      const trimmedKey = key.trim();
      if (trimmedKey && typeof value === 'boolean') {
        collapsedGroups[trimmedKey] = value;
      }
    }
  }

  const privacyMode = typeof obj.privacyMode === 'boolean' ? obj.privacyMode : false;
  const landingPreference = normalizeLandingPreference(obj.landingPreference);
  const lastKnownHasHomeWidgets =
    typeof obj.lastKnownHasHomeWidgets === 'boolean' ? obj.lastKnownHasHomeWidgets : null;

  return {
    favorites,
    collapsedGroups,
    privacyMode,
    landingPreference,
    lastKnownHasHomeWidgets,
  };
}

function readUserPreferences(storageKey: string): UserPreferences {
  try {
    const raw = window.localStorage.getItem(storageKey);
    if (!raw) {
      return { ...DEFAULT_PREFERENCES, favorites: [], collapsedGroups: {} };
    }
    return normalizePreferences(JSON.parse(raw));
  } catch {
    return { ...DEFAULT_PREFERENCES, favorites: [], collapsedGroups: {} };
  }
}

function writeUserPreferences(storageKey: string, prefs: UserPreferences): void {
  try {
    window.localStorage.setItem(storageKey, JSON.stringify(prefs));
  } catch {
    // Ignore storage access restrictions (e.g., private browsing quota)
  }
}

export interface UseUserPreferencesResult {
  favorites: string[];
  isFavorite: (serviceId: string) => boolean;
  canPinMore: boolean;
  toggleFavorite: (serviceId: string) => void;
  collapsedGroups: Record<string, boolean>;
  setGroupCollapsed: (groupId: string, collapsed: boolean) => void;
  setAllGroupsCollapsed: (groupIds: readonly string[], collapsed: boolean) => void;
  privacyMode: boolean;
  togglePrivacyMode: () => void;
  setPrivacyMode: (value: boolean) => void;
  landingPreference: LandingPreference;
  setLandingPreference: (value: LandingPreference) => void;
  lastKnownHasHomeWidgets: boolean | null;
  setLastKnownHasHomeWidgets: (value: boolean) => void;
}

export function useUserPreferences(username: string | null | undefined): UseUserPreferencesResult {
  const storageKey = getUserPreferencesKey(username);
  const [prefs, setPrefs] = useState<UserPreferences>(() => readUserPreferences(storageKey));

  useEffect(() => {
    setPrefs(readUserPreferences(storageKey));
  }, [storageKey]);

  const toggleFavorite = useCallback(
    (serviceId: string) => {
      const id = serviceId.trim();
      if (!id) {
        return;
      }
      setPrefs((prev) => {
        const exists = prev.favorites.includes(id);
        let nextFavorites: string[];
        if (exists) {
          nextFavorites = prev.favorites.filter((item) => item !== id);
        } else {
          if (prev.favorites.length >= MAX_FAVORITES) {
            return prev;
          }
          nextFavorites = [...prev.favorites, id];
        }
        const next: UserPreferences = {
          ...prev,
          favorites: nextFavorites,
        };
        writeUserPreferences(storageKey, next);
        return next;
      });
    },
    [storageKey],
  );

  const isFavorite = useCallback(
    (serviceId: string) => prefs.favorites.includes(serviceId),
    [prefs.favorites],
  );

  const setGroupCollapsed = useCallback(
    (groupId: string, collapsed: boolean) => {
      const id = groupId.trim();
      if (!id) {
        return;
      }
      setPrefs((prev) => {
        if (prev.collapsedGroups[id] === collapsed) {
          return prev;
        }
        const next: UserPreferences = {
          ...prev,
          collapsedGroups: {
            ...prev.collapsedGroups,
            [id]: collapsed,
          },
        };
        writeUserPreferences(storageKey, next);
        return next;
      });
    },
    [storageKey],
  );

  const setAllGroupsCollapsed = useCallback(
    (groupIds: readonly string[], collapsed: boolean) => {
      setPrefs((prev) => {
        const nextCollapsed: Record<string, boolean> = { ...prev.collapsedGroups };
        for (const rawId of groupIds) {
          const id = rawId.trim();
          if (id) {
            nextCollapsed[id] = collapsed;
          }
        }
        const next: UserPreferences = {
          ...prev,
          collapsedGroups: nextCollapsed,
        };
        writeUserPreferences(storageKey, next);
        return next;
      });
    },
    [storageKey],
  );

  const setPrivacyMode = useCallback(
    (value: boolean) => {
      setPrefs((prev) => {
        if (prev.privacyMode === value) {
          return prev;
        }
        const next: UserPreferences = {
          ...prev,
          privacyMode: value,
        };
        writeUserPreferences(storageKey, next);
        return next;
      });
    },
    [storageKey],
  );

  const togglePrivacyMode = useCallback(() => {
    setPrefs((prev) => {
      const next: UserPreferences = {
        ...prev,
        privacyMode: !prev.privacyMode,
      };
      writeUserPreferences(storageKey, next);
      return next;
    });
  }, [storageKey]);

  const setLandingPreference = useCallback(
    (value: LandingPreference) => {
      setPrefs((prev) => {
        if (prev.landingPreference === value) {
          return prev;
        }
        const next: UserPreferences = {
          ...prev,
          landingPreference: value,
        };
        writeUserPreferences(storageKey, next);
        return next;
      });
    },
    [storageKey],
  );

  const setLastKnownHasHomeWidgets = useCallback(
    (value: boolean) => {
      setPrefs((prev) => {
        if (prev.lastKnownHasHomeWidgets === value) {
          return prev;
        }
        const next: UserPreferences = {
          ...prev,
          lastKnownHasHomeWidgets: value,
        };
        writeUserPreferences(storageKey, next);
        return next;
      });
    },
    [storageKey],
  );

  return {
    favorites: prefs.favorites,
    isFavorite,
    canPinMore: prefs.favorites.length < MAX_FAVORITES,
    toggleFavorite,
    collapsedGroups: prefs.collapsedGroups,
    setGroupCollapsed,
    setAllGroupsCollapsed,
    privacyMode: prefs.privacyMode,
    togglePrivacyMode,
    setPrivacyMode,
    landingPreference: prefs.landingPreference,
    setLandingPreference,
    lastKnownHasHomeWidgets: prefs.lastKnownHasHomeWidgets,
    setLastKnownHasHomeWidgets,
  };
}
