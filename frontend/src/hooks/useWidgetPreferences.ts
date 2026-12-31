import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { UserPreferencesResponse, UserPreferencesUpdateRequest } from '../api/types';

export type WidgetId = string;

export const DEFAULT_WIDGET_ORDER: readonly WidgetId[] = ['weather', 'media'];

export interface WidgetMeta {
  id: WidgetId;
  label: string;
  description: string;
}

export const WIDGET_CATALOG: readonly WidgetMeta[] = [
  {
    id: 'weather',
    label: 'Weather',
    description: 'Local temperature, sky conditions, wind speed, and humidity.',
  },
  {
    id: 'media',
    label: 'Personal Media',
    description: 'Your watch hours, plays, completed titles, and Wrapped links.',
  },
];

interface StoredWidgetPrefs {
  order: WidgetId[];
  enabled: Record<WidgetId, boolean>;
}

const DEFAULT_ENABLED: Record<WidgetId, boolean> = {
  weather: true,
  media: true,
};

function isValidWidgetId(value: unknown): value is WidgetId {
  return typeof value === 'string' && value.trim().length > 0;
}

function normalizePrefs(raw: unknown): StoredWidgetPrefs {
  const defaultPrefs: StoredWidgetPrefs = {
    order: [...DEFAULT_WIDGET_ORDER],
    enabled: { ...DEFAULT_ENABLED },
  };
  if (typeof raw !== 'object' || raw === null) {
    return defaultPrefs;
  }
  const obj = raw as Record<string, unknown>;

  const seen = new Set<WidgetId>();
  const order: WidgetId[] = [];
  if (Array.isArray(obj.order)) {
    for (const item of obj.order) {
      if (isValidWidgetId(item) && !seen.has(item)) {
        seen.add(item);
        order.push(item);
      }
    }
  }
  for (const fallback of DEFAULT_WIDGET_ORDER) {
    if (!seen.has(fallback)) {
      seen.add(fallback);
      order.push(fallback);
    }
  }

  const enabled: Record<WidgetId, boolean> = { ...DEFAULT_ENABLED };
  if (typeof obj.enabled === 'object' && obj.enabled !== null && !Array.isArray(obj.enabled)) {
    const enabledObj = obj.enabled as Record<string, unknown>;
    for (const [id, val] of Object.entries(enabledObj)) {
      if (isValidWidgetId(id) && typeof val === 'boolean') {
        enabled[id] = val;
      }
    }
  }

  return { order, enabled };
}

function cloneStoredPrefs(prefs: StoredWidgetPrefs): StoredWidgetPrefs {
  return {
    order: [...prefs.order],
    enabled: { ...prefs.enabled },
  };
}

function mergeCatalog(dynamicWidgets?: readonly WidgetMeta[]): WidgetMeta[] {
  const seen = new Set<string>();
  const merged: WidgetMeta[] = [];
  for (const item of WIDGET_CATALOG) {
    if (!seen.has(item.id)) {
      seen.add(item.id);
      merged.push(item);
    }
  }
  for (const item of dynamicWidgets ?? []) {
    if (isValidWidgetId(item.id) && !seen.has(item.id)) {
      seen.add(item.id);
      merged.push(item);
    }
  }
  return merged;
}

function readWidgetPrefs(storageKey: string): StoredWidgetPrefs {
  try {
    const raw = window.localStorage.getItem(storageKey);
    if (!raw) {
      return normalizePrefs(null);
    }
    return normalizePrefs(JSON.parse(raw));
  } catch {
    return normalizePrefs(null);
  }
}

function writeWidgetPrefs(storageKey: string, prefs: StoredWidgetPrefs): void {
  try {
    window.localStorage.setItem(storageKey, JSON.stringify(prefs));
  } catch {
    // Ignore storage access restrictions
  }
}

export interface RemoteWidgetPreferencesSync {
  remoteOrder?: string[];
  remoteEnabled?: Record<string, boolean>;
  remoteUpdatedAt?: string | null;
  onSave?: (patch: UserPreferencesUpdateRequest) => Promise<UserPreferencesResponse>;
  onError?: (message: string) => void;
}

export interface WidgetPreferencesResult {
  widgetOrder: WidgetId[];
  enabledWidgets: Record<WidgetId, boolean>;
  catalog: WidgetMeta[];
  toggleWidget: (id: WidgetId) => void;
  moveWidget: (id: WidgetId, direction: 'up' | 'down') => void;
  resetWidgets: () => void;
}

export function useWidgetPreferences(
  username: string | null | undefined,
  dynamicWidgets?: readonly WidgetMeta[],
  remote?: RemoteWidgetPreferencesSync,
): WidgetPreferencesResult {
  const userKey = username?.trim() || 'default';
  const prefsKey = `clocktower:widgets:${userKey}`;

  const [prefs, setPrefs] = useState<StoredWidgetPrefs>(() => readWidgetPrefs(prefsKey));

  const prefsKeyRef = useRef(prefsKey);
  prefsKeyRef.current = prefsKey;
  const prefsRef = useRef(prefs);
  prefsRef.current = prefs;
  const lastConfirmedRef = useRef<StoredWidgetPrefs>(cloneStoredPrefs(prefs));
  const saveSeqRef = useRef(0);
  const remoteOnSaveRef = useRef(remote?.onSave);
  remoteOnSaveRef.current = remote?.onSave;
  const remoteOnErrorRef = useRef(remote?.onError);
  remoteOnErrorRef.current = remote?.onError;

  useEffect(() => {
    const loaded = readWidgetPrefs(prefsKey);
    prefsRef.current = loaded;
    lastConfirmedRef.current = cloneStoredPrefs(loaded);
    setPrefs(loaded);
  }, [prefsKey]);

  // Cross-tab sync within the same browser
  useEffect(() => {
    const handleStorage = (event: StorageEvent) => {
      if (event.key !== prefsKey || !event.newValue) {
        return;
      }
      try {
        const synced = normalizePrefs(JSON.parse(event.newValue));
        prefsRef.current = synced;
        lastConfirmedRef.current = cloneStoredPrefs(synced);
        setPrefs(synced);
      } catch {
        // Ignore corrupt cross-tab writes
      }
    };
    window.addEventListener('storage', handleStorage);
    return () => {
      window.removeEventListener('storage', handleStorage);
    };
  }, [prefsKey]);

  // Hydrate widget preferences from account state when present on the server
  const remoteOrder = remote?.remoteOrder;
  const remoteEnabled = remote?.remoteEnabled;
  const remoteUpdatedAt = remote?.remoteUpdatedAt;
  useEffect(() => {
    if (!username?.trim() || remoteUpdatedAt == null) {
      return;
    }
    if (remoteOrder === undefined && remoteEnabled === undefined) {
      return;
    }
    const merged = normalizePrefs({
      order: remoteOrder ?? prefsRef.current.order,
      enabled: remoteEnabled ?? prefsRef.current.enabled,
    });
    prefsRef.current = merged;
    lastConfirmedRef.current = cloneStoredPrefs(merged);
    writeWidgetPrefs(prefsKey, merged);
    setPrefs(merged);
  }, [username, prefsKey, remoteOrder, remoteEnabled, remoteUpdatedAt]);

  const commitWidgetPrefs = useCallback(
    (updater: (prev: StoredWidgetPrefs) => StoredWidgetPrefs | null) => {
      const prev = prefsRef.current;
      const next = updater(prev);
      if (next === null) {
        return;
      }

      const activeKey = prefsKeyRef.current;
      prefsRef.current = next;
      writeWidgetPrefs(activeKey, next);
      setPrefs(next);

      const onSave = remoteOnSaveRef.current;
      if (!onSave) {
        lastConfirmedRef.current = cloneStoredPrefs(next);
        return;
      }

      const seq = ++saveSeqRef.current;
      const rollbackSnapshot = cloneStoredPrefs(lastConfirmedRef.current);
      void onSave({
        widgetOrder: next.order,
        enabledWidgets: next.enabled,
      })
        .then((saved) => {
          if (seq !== saveSeqRef.current || prefsKeyRef.current !== activeKey) {
            return;
          }
          const confirmed = normalizePrefs({
            order: saved.widgetOrder ?? next.order,
            enabled: saved.enabledWidgets ?? next.enabled,
          });
          prefsRef.current = confirmed;
          lastConfirmedRef.current = cloneStoredPrefs(confirmed);
          writeWidgetPrefs(activeKey, confirmed);
          setPrefs(confirmed);
        })
        .catch(() => {
          if (seq !== saveSeqRef.current || prefsKeyRef.current !== activeKey) {
            return;
          }
          const reverted = cloneStoredPrefs(rollbackSnapshot);
          prefsRef.current = reverted;
          writeWidgetPrefs(activeKey, reverted);
          setPrefs(reverted);
          remoteOnErrorRef.current?.('Unable to save widget preferences — changes were reverted.');
        });
    },
    [],
  );

  const catalog = useMemo(() => mergeCatalog(dynamicWidgets), [dynamicWidgets]);
  const catalogIds = useMemo(() => catalog.map((item) => item.id), [catalog]);

  const widgetOrder = useMemo<WidgetId[]>(() => {
    const activeSet = new Set(catalogIds);
    const seen = new Set<WidgetId>();
    const ordered: WidgetId[] = [];
    for (const id of prefs.order) {
      if (activeSet.has(id) && !seen.has(id)) {
        seen.add(id);
        ordered.push(id);
      }
    }
    for (const id of catalogIds) {
      if (!seen.has(id)) {
        seen.add(id);
        ordered.push(id);
      }
    }
    return ordered;
  }, [prefs.order, catalogIds]);

  const enabledWidgets = useMemo<Record<WidgetId, boolean>>(() => {
    const map: Record<WidgetId, boolean> = { ...prefs.enabled };
    for (const id of catalogIds) {
      if (typeof map[id] !== 'boolean') {
        map[id] = true;
      }
    }
    return map;
  }, [prefs.enabled, catalogIds]);

  const toggleWidget = useCallback(
    (id: WidgetId) => {
      commitWidgetPrefs((prev) => {
        const current = typeof prev.enabled[id] === 'boolean' ? prev.enabled[id] : true;
        return {
          order: prev.order.includes(id) ? prev.order : [...prev.order, id],
          enabled: {
            ...prev.enabled,
            [id]: !current,
          },
        };
      });
    },
    [commitWidgetPrefs],
  );

  const moveWidget = useCallback(
    (id: WidgetId, direction: 'up' | 'down') => {
      commitWidgetPrefs((prev) => {
        // Compute order over currently visible catalog items so up/down always swaps adjacent visible widgets.
        const activeSet = new Set(catalogIds);
        const visible: WidgetId[] = [];
        const hidden: WidgetId[] = [];
        const seen = new Set<WidgetId>();
        for (const existing of prev.order) {
          if (seen.has(existing)) {
            continue;
          }
          seen.add(existing);
          if (activeSet.has(existing)) {
            visible.push(existing);
          } else {
            hidden.push(existing);
          }
        }
        for (const cid of catalogIds) {
          if (!seen.has(cid)) {
            seen.add(cid);
            visible.push(cid);
          }
        }

        const idx = visible.indexOf(id);
        if (idx === -1) {
          return null;
        }
        const targetIdx = direction === 'up' ? idx - 1 : idx + 1;
        if (targetIdx < 0 || targetIdx >= visible.length) {
          return null;
        }
        const current = visible[idx];
        const swapped = visible[targetIdx];
        if (!current || !swapped) {
          return null;
        }
        visible[idx] = swapped;
        visible[targetIdx] = current;

        return {
          order: [...visible, ...hidden],
          enabled: prev.enabled,
        };
      });
    },
    [commitWidgetPrefs, catalogIds],
  );

  const resetWidgets = useCallback(() => {
    commitWidgetPrefs(() => normalizePrefs(null));
  }, [commitWidgetPrefs]);

  return {
    widgetOrder,
    enabledWidgets,
    catalog,
    toggleWidget,
    moveWidget,
    resetWidgets,
  };
}
