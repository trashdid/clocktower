import { useCallback, useEffect, useRef, useState } from 'react';
import type { UserPreferencesResponse, UserPreferencesUpdateRequest } from '../api/types';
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

function clonePreferences(prefs: UserPreferences): UserPreferences {
  return {
    favorites: [...prefs.favorites],
    collapsedGroups: { ...prefs.collapsedGroups },
    privacyMode: prefs.privacyMode,
    landingPreference: prefs.landingPreference,
    lastKnownHasHomeWidgets: prefs.lastKnownHasHomeWidgets,
  };
}

function mergeFromRemote(local: UserPreferences, remote: UserPreferencesResponse): UserPreferences {
  const normalized = normalizePreferences({
    favorites: remote.favorites,
    collapsedGroups: remote.collapsedGroups,
    privacyMode: remote.privacyMode,
    landingPreference: remote.landingPreference,
    lastKnownHasHomeWidgets: local.lastKnownHasHomeWidgets,
  });
  return normalized;
}

function hasNonDefaultAccountPrefs(prefs: UserPreferences): boolean {
  return (
    prefs.favorites.length > 0 ||
    prefs.privacyMode ||
    prefs.landingPreference !== 'auto' ||
    Object.keys(prefs.collapsedGroups).length > 0
  );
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

export interface RemoteUserPreferencesSync {
  data?: UserPreferencesResponse | null;
  onSave?: (patch: UserPreferencesUpdateRequest) => Promise<UserPreferencesResponse>;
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
  saveError: string | null;
  clearSaveError: () => void;
}

export function useUserPreferences(
  username: string | null | undefined,
  remote?: RemoteUserPreferencesSync,
): UseUserPreferencesResult {
  const storageKey = getUserPreferencesKey(username);
  const [prefs, setPrefs] = useState<UserPreferences>(() => readUserPreferences(storageKey));
  const [saveError, setSaveError] = useState<string | null>(null);

  const storageKeyRef = useRef(storageKey);
  storageKeyRef.current = storageKey;
  const prefsRef = useRef(prefs);
  prefsRef.current = prefs;
  const lastConfirmedRef = useRef<UserPreferences>(clonePreferences(prefs));
  const saveSeqRef = useRef(0);
  const migratedKeyRef = useRef<string | null>(null);
  const remoteOnSaveRef = useRef(remote?.onSave);
  remoteOnSaveRef.current = remote?.onSave;

  // Reset local snapshot whenever the authenticated user changes.
  useEffect(() => {
    const loaded = readUserPreferences(storageKey);
    prefsRef.current = loaded;
    lastConfirmedRef.current = clonePreferences(loaded);
    setPrefs(loaded);
    setSaveError(null);
    migratedKeyRef.current = null;
  }, [storageKey]);

  // Keep already-open tabs in the same browser synchronized via storage events.
  useEffect(() => {
    const handleStorage = (event: StorageEvent) => {
      if (event.key !== storageKey || !event.newValue) {
        return;
      }
      try {
        const synced = normalizePreferences(JSON.parse(event.newValue));
        prefsRef.current = synced;
        lastConfirmedRef.current = clonePreferences(synced);
        setPrefs(synced);
      } catch {
        // Ignore corrupt cross-tab writes
      }
    };
    window.addEventListener('storage', handleStorage);
    return () => {
      window.removeEventListener('storage', handleStorage);
    };
  }, [storageKey]);

  // Hydrate from server account state once fetched; migrate legacy localStorage once if server is brand-new.
  const remoteData = remote?.data;
  useEffect(() => {
    if (!remoteData || !username?.trim()) {
      return;
    }

    if (remoteData.updatedAt != null) {
      const merged = mergeFromRemote(prefsRef.current, remoteData);
      prefsRef.current = merged;
      lastConfirmedRef.current = clonePreferences(merged);
      writeUserPreferences(storageKey, merged);
      setPrefs(merged);
      setSaveError(null);
      return;
    }

    // Server has no saved record yet (updatedAt === null): migrate existing local preferences once.
    const onSave = remoteOnSaveRef.current;
    if (!onSave || migratedKeyRef.current === storageKey) {
      return;
    }
    const localSnapshot = clonePreferences(prefsRef.current);
    if (!hasNonDefaultAccountPrefs(localSnapshot)) {
      return;
    }

    migratedKeyRef.current = storageKey;
    const seq = ++saveSeqRef.current;
    const activeKey = storageKey;
    void onSave({
      favorites: localSnapshot.favorites,
      collapsedGroups: localSnapshot.collapsedGroups,
      privacyMode: localSnapshot.privacyMode,
      landingPreference: localSnapshot.landingPreference,
    })
      .then((saved) => {
        if (seq !== saveSeqRef.current || storageKeyRef.current !== activeKey) {
          return;
        }
        const merged = mergeFromRemote(prefsRef.current, saved);
        prefsRef.current = merged;
        lastConfirmedRef.current = clonePreferences(merged);
        writeUserPreferences(activeKey, merged);
        setPrefs(merged);
      })
      .catch(() => {
        // Non-fatal migration error; local state remains usable until next explicit change.
      });
  }, [remoteData, storageKey, username]);

  const commitAndPersist = useCallback(
    (
      updater: (prev: UserPreferences) => UserPreferences | null,
      buildPatch: (next: UserPreferences) => UserPreferencesUpdateRequest,
    ) => {
      const prev = prefsRef.current;
      const next = updater(prev);
      if (next === null) {
        return;
      }

      const activeKey = storageKeyRef.current;
      prefsRef.current = next;
      writeUserPreferences(activeKey, next);
      setPrefs(next);
      setSaveError(null);

      const onSave = remoteOnSaveRef.current;
      if (!onSave) {
        lastConfirmedRef.current = clonePreferences(next);
        return;
      }

      const seq = ++saveSeqRef.current;
      const rollbackSnapshot = clonePreferences(lastConfirmedRef.current);
      const patch = buildPatch(next);

      void onSave(patch)
        .then((saved) => {
          if (seq !== saveSeqRef.current || storageKeyRef.current !== activeKey) {
            return;
          }
          const confirmed = mergeFromRemote(prefsRef.current, saved);
          prefsRef.current = confirmed;
          lastConfirmedRef.current = clonePreferences(confirmed);
          writeUserPreferences(activeKey, confirmed);
          setPrefs(confirmed);
          setSaveError(null);
        })
        .catch(() => {
          if (seq !== saveSeqRef.current || storageKeyRef.current !== activeKey) {
            return;
          }
          const reverted = clonePreferences(rollbackSnapshot);
          reverted.lastKnownHasHomeWidgets = prefsRef.current.lastKnownHasHomeWidgets;
          prefsRef.current = reverted;
          writeUserPreferences(activeKey, reverted);
          setPrefs(reverted);
          setSaveError('Unable to save preferences — changes were reverted.');
        });
    },
    [],
  );

  const toggleFavorite = useCallback(
    (serviceId: string) => {
      const id = serviceId.trim();
      if (!id) {
        return;
      }
      commitAndPersist(
        (prev) => {
          const exists = prev.favorites.includes(id);
          let nextFavorites: string[];
          if (exists) {
            nextFavorites = prev.favorites.filter((item) => item !== id);
          } else {
            if (prev.favorites.length >= MAX_FAVORITES) {
              return null;
            }
            nextFavorites = [...prev.favorites, id];
          }
          return {
            ...prev,
            favorites: nextFavorites,
          };
        },
        (next) => ({ favorites: next.favorites }),
      );
    },
    [commitAndPersist],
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
      commitAndPersist(
        (prev) => {
          if (prev.collapsedGroups[id] === collapsed) {
            return null;
          }
          return {
            ...prev,
            collapsedGroups: {
              ...prev.collapsedGroups,
              [id]: collapsed,
            },
          };
        },
        (next) => ({ collapsedGroups: next.collapsedGroups }),
      );
    },
    [commitAndPersist],
  );

  const setAllGroupsCollapsed = useCallback(
    (groupIds: readonly string[], collapsed: boolean) => {
      commitAndPersist(
        (prev) => {
          const nextCollapsed: Record<string, boolean> = { ...prev.collapsedGroups };
          for (const rawId of groupIds) {
            const id = rawId.trim();
            if (id) {
              nextCollapsed[id] = collapsed;
            }
          }
          return {
            ...prev,
            collapsedGroups: nextCollapsed,
          };
        },
        (next) => ({ collapsedGroups: next.collapsedGroups }),
      );
    },
    [commitAndPersist],
  );

  const setPrivacyMode = useCallback(
    (value: boolean) => {
      commitAndPersist(
        (prev) => {
          if (prev.privacyMode === value) {
            return null;
          }
          return {
            ...prev,
            privacyMode: value,
          };
        },
        (next) => ({ privacyMode: next.privacyMode }),
      );
    },
    [commitAndPersist],
  );

  const togglePrivacyMode = useCallback(() => {
    commitAndPersist(
      (prev) => ({
        ...prev,
        privacyMode: !prev.privacyMode,
      }),
      (next) => ({ privacyMode: next.privacyMode }),
    );
  }, [commitAndPersist]);

  const setLandingPreference = useCallback(
    (value: LandingPreference) => {
      commitAndPersist(
        (prev) => {
          if (prev.landingPreference === value) {
            return null;
          }
          return {
            ...prev,
            landingPreference: value,
          };
        },
        (next) => ({ landingPreference: next.landingPreference }),
      );
    },
    [commitAndPersist],
  );

  const setLastKnownHasHomeWidgets = useCallback((value: boolean) => {
    const prev = prefsRef.current;
    if (prev.lastKnownHasHomeWidgets === value) {
      return;
    }
    const next: UserPreferences = {
      ...prev,
      lastKnownHasHomeWidgets: value,
    };
    prefsRef.current = next;
    lastConfirmedRef.current = {
      ...lastConfirmedRef.current,
      lastKnownHasHomeWidgets: value,
    };
    writeUserPreferences(storageKeyRef.current, next);
    setPrefs(next);
  }, []);

  const clearSaveError = useCallback(() => {
    setSaveError(null);
  }, []);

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
    saveError,
    clearSaveError,
  };
}
