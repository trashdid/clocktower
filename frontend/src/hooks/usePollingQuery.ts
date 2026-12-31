import { useCallback, useEffect, useRef, useState } from 'react';
import { ApiError } from '../api/client';

export interface UsePollingQueryOptions<T> {
  fetcher: (signal: AbortSignal) => Promise<T>;
  intervalMs: number | null;
  enabled: boolean;
  onUnauthorized?: () => void;
}

export interface UsePollingQueryResult<T> {
  data: T | null;
  error: Error | null;
  refreshError: Error | null;
  isLoading: boolean;
  isStale: boolean;
  lastUpdatedAt: number | null;
  refetch: () => Promise<void>;
}

function isAbortError(err: unknown): boolean {
  if (err instanceof DOMException && err.name === 'AbortError') {
    return true;
  }
  return err instanceof Error && err.name === 'AbortError';
}

function normalizeError(err: unknown): Error {
  if (err instanceof Error) {
    return err;
  }
  return new Error(typeof err === 'string' ? err : 'Request failed');
}

export function usePollingQuery<T>(options: UsePollingQueryOptions<T>): UsePollingQueryResult<T> {
  const { fetcher, intervalMs, enabled, onUnauthorized } = options;

  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState<Error | null>(null);
  const [refreshError, setRefreshError] = useState<Error | null>(null);
  const [isLoading, setIsLoading] = useState<boolean>(enabled);
  const [isStale, setIsStale] = useState<boolean>(false);
  const [lastUpdatedAt, setLastUpdatedAt] = useState<number | null>(null);

  const fetcherRef = useRef(fetcher);
  fetcherRef.current = fetcher;

  const onUnauthorizedRef = useRef(onUnauthorized);
  onUnauthorizedRef.current = onUnauthorized;

  const enabledRef = useRef(enabled);
  enabledRef.current = enabled;

  const hasDataRef = useRef(false);
  const inFlightRef = useRef(false);
  const activeControllerRef = useRef<AbortController | null>(null);
  const missedWhileHiddenRef = useRef(false);
  const prevEnabledRef = useRef(false);
  const prevIntervalRef = useRef<number | null>(intervalMs);

  const executeFetch = useCallback(async () => {
    if (!enabledRef.current || inFlightRef.current) {
      return;
    }

    const controller = new AbortController();
    activeControllerRef.current = controller;
    inFlightRef.current = true;

    if (!hasDataRef.current) {
      setIsLoading(true);
      setError(null);
    } else {
      setRefreshError(null);
    }

    try {
      const result = await fetcherRef.current(controller.signal);
      if (controller.signal.aborted) {
        return;
      }

      hasDataRef.current = true;
      setData(result);
      setError(null);
      setRefreshError(null);
      setIsStale(false);
      setIsLoading(false);
      setLastUpdatedAt(Date.now());
    } catch (err: unknown) {
      if (controller.signal.aborted || isAbortError(err)) {
        return;
      }

      const normalized = normalizeError(err);
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorizedRef.current?.();
      }

      if (hasDataRef.current) {
        setRefreshError(normalized);
        setIsStale(true);
        setIsLoading(false);
      } else {
        setError(normalized);
        setRefreshError(null);
        setIsStale(false);
        setIsLoading(false);
      }
    } finally {
      if (activeControllerRef.current === controller) {
        activeControllerRef.current = null;
        inFlightRef.current = false;
      }
    }
  }, []);

  useEffect(() => {
    const justEnabled = enabled && !prevEnabledRef.current;
    const prevInterval = prevIntervalRef.current;
    const pollingActivated =
      (prevInterval === null || prevInterval <= 0) && intervalMs !== null && intervalMs > 0;

    prevEnabledRef.current = enabled;
    prevIntervalRef.current = intervalMs;

    if (!enabled) {
      missedWhileHiddenRef.current = false;
      activeControllerRef.current?.abort();
      activeControllerRef.current = null;
      inFlightRef.current = false;
      setIsLoading(false);
      return;
    }

    if (justEnabled || pollingActivated) {
      if (document.hidden) {
        missedWhileHiddenRef.current = true;
      } else {
        missedWhileHiddenRef.current = false;
        void executeFetch();
      }
    }

    const timerId =
      intervalMs !== null && intervalMs > 0
        ? window.setInterval(() => {
            if (document.hidden) {
              missedWhileHiddenRef.current = true;
              return;
            }
            void executeFetch();
          }, intervalMs)
        : null;

    const handleVisibilityChange = () => {
      if (!document.hidden && missedWhileHiddenRef.current && enabledRef.current) {
        missedWhileHiddenRef.current = false;
        void executeFetch();
      }
    };

    document.addEventListener('visibilitychange', handleVisibilityChange);

    return () => {
      if (timerId !== null) {
        window.clearInterval(timerId);
      }
      document.removeEventListener('visibilitychange', handleVisibilityChange);
    };
  }, [enabled, intervalMs, executeFetch]);

  useEffect(() => {
    return () => {
      activeControllerRef.current?.abort();
      activeControllerRef.current = null;
      inFlightRef.current = false;
    };
  }, []);

  const refetch = useCallback(async () => {
    await executeFetch();
  }, [executeFetch]);

  return {
    data,
    error,
    refreshError,
    isLoading: isLoading || (enabled && data === null && error === null),
    isStale,
    lastUpdatedAt,
    refetch,
  };
}
