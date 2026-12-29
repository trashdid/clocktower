import { useCallback, useEffect, useState } from 'react';

export type WidgetId = 'weather' | 'media';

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

function isWidgetId(value: unknown): value is WidgetId {
  return value === 'weather' || value === 'media';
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
      if (isWidgetId(item) && !seen.has(item)) {
        seen.add(item);
        order.push(item);
      }
    }
  }
  for (const fallback of DEFAULT_WIDGET_ORDER) {
    if (!seen.has(fallback)) {
      order.push(fallback);
    }
  }

  const enabled: Record<WidgetId, boolean> = { ...DEFAULT_ENABLED };
  if (typeof obj.enabled === 'object' && obj.enabled !== null) {
    const enabledObj = obj.enabled as Record<string, unknown>;
    for (const id of DEFAULT_WIDGET_ORDER) {
      if (typeof enabledObj[id] === 'boolean') {
        enabled[id] = enabledObj[id];
      }
    }
  }

  return { order, enabled };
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
  toggleWidget: (id: WidgetId) => void;
  moveWidget: (id: WidgetId, direction: 'up' | 'down') => void;
  resetWidgets: () => void;
}

export function useWidgetPreferences(username: string | null | undefined): WidgetPreferencesResult {
  const userKey = username?.trim() || 'default';
  const prefsKey = `clocktower:widgets:${userKey}`;

  const [prefs, setPrefs] = useState<StoredWidgetPrefs>(() => readWidgetPrefs(prefsKey));

  useEffect(() => {
    setPrefs(readWidgetPrefs(prefsKey));
  }, [prefsKey]);

  const toggleWidget = useCallback(
    (id: WidgetId) => {
      setPrefs((prev) => {
        const next: StoredWidgetPrefs = {
          order: prev.order,
          enabled: {
            ...prev.enabled,
            [id]: !prev.enabled[id],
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
        const idx = prev.order.indexOf(id);
        if (idx === -1) {
          return prev;
        }
        const targetIdx = direction === 'up' ? idx - 1 : idx + 1;
        if (targetIdx < 0 || targetIdx >= prev.order.length) {
          return prev;
        }
        const nextOrder = [...prev.order];
        const current = nextOrder[idx];
        const swapped = nextOrder[targetIdx];
        if (!current || !swapped) {
          return prev;
        }
        nextOrder[idx] = swapped;
        nextOrder[targetIdx] = current;
        const next: StoredWidgetPrefs = {
          order: nextOrder,
          enabled: prev.enabled,
        };
        writeWidgetPrefs(prefsKey, next);
        return next;
      });
    },
    [prefsKey],
  );

  const resetWidgets = useCallback(() => {
    const next = normalizePrefs(null);
    writeWidgetPrefs(prefsKey, next);
    setPrefs(next);
  }, [prefsKey]);

  return {
    widgetOrder: prefs.order,
    enabledWidgets: prefs.enabled,
    toggleWidget,
    moveWidget,
    resetWidgets,
  };
}
