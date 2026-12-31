import { useCallback, useEffect, useMemo, useState } from 'react';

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
): WidgetPreferencesResult {
  const userKey = username?.trim() || 'default';
  const prefsKey = `clocktower:widgets:${userKey}`;

  const [prefs, setPrefs] = useState<StoredWidgetPrefs>(() => readWidgetPrefs(prefsKey));

  useEffect(() => {
    setPrefs(readWidgetPrefs(prefsKey));
  }, [prefsKey]);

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
      setPrefs((prev) => {
        const current = typeof prev.enabled[id] === 'boolean' ? prev.enabled[id] : true;
        const next: StoredWidgetPrefs = {
          order: prev.order.includes(id) ? prev.order : [...prev.order, id],
          enabled: {
            ...prev.enabled,
            [id]: !current,
          },
        };
        writeWidgetPrefs(prefsKey, next);
        return next;
      });
    },
    [prefsKey],
  );

  const moveWidget = useCallback(
    (id: WidgetId, direction: 'up' | 'down') => {
      setPrefs((prev) => {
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
          return prev;
        }
        const targetIdx = direction === 'up' ? idx - 1 : idx + 1;
        if (targetIdx < 0 || targetIdx >= visible.length) {
          return prev;
        }
        const current = visible[idx];
        const swapped = visible[targetIdx];
        if (!current || !swapped) {
          return prev;
        }
        visible[idx] = swapped;
        visible[targetIdx] = current;

        const next: StoredWidgetPrefs = {
          order: [...visible, ...hidden],
          enabled: prev.enabled,
        };
        writeWidgetPrefs(prefsKey, next);
        return next;
      });
    },
    [prefsKey, catalogIds],
  );

  const resetWidgets = useCallback(() => {
    const next = normalizePrefs(null);
    writeWidgetPrefs(prefsKey, next);
    setPrefs(next);
  }, [prefsKey]);

  return {
    widgetOrder,
    enabledWidgets,
    catalog,
    toggleWidget,
    moveWidget,
    resetWidgets,
  };
}
