const AUTH_LOOP_GUARD_KEY = 'clocktower:oidc_redirect_ts';
const AUTH_LOOP_WINDOW_MS = 10_000;

export type AuthResolution =
  | { mode: 'oidc_redirecting'; loginUrl: string }
  | { mode: 'oidc_loop_blocked'; loginUrl: string }
  | { mode: 'oidc_unavailable'; loginUrl: string }
  | { mode: 'forward_auth_expired' };

export interface HandleUnauthorizedOptions {
  fetchImpl?: typeof fetch;
  navigate?: (url: string) => void;
  now?: () => number;
  storage?: Storage | null;
  returnTo?: string;
}

let inFlightProbe: Promise<AuthResolution> | null = null;

function getSessionStorage(override?: Storage | null): Storage | null {
  if (override !== undefined) {
    return override;
  }
  try {
    return typeof window !== 'undefined' ? window.sessionStorage : null;
  } catch {
    return null;
  }
}

function defaultNavigate(url: string): void {
  if (typeof window !== 'undefined') {
    window.location.assign(url);
  }
}

export function buildOidcLoginUrl(returnTo?: string): string {
  const target =
    returnTo ??
    (typeof window !== 'undefined' ? `${window.location.pathname}${window.location.search}` : '/');
  return `/auth/login?return_to=${encodeURIComponent(target || '/')}`;
}

export function clearAuthLoopGuard(storageOverride?: Storage | null): void {
  const storage = getSessionStorage(storageOverride);
  if (!storage) {
    return;
  }
  try {
    storage.removeItem(AUTH_LOOP_GUARD_KEY);
  } catch {
    // Ignore storage errors in restricted browser contexts.
  }
}

async function resolveUnauthorized(options: HandleUnauthorizedOptions): Promise<AuthResolution> {
  const loginUrl = buildOidcLoginUrl(options.returnTo);
  const doFetch = options.fetchImpl ?? fetch;

  let res: Response;
  try {
    res = await doFetch('/auth/login', {
      method: 'HEAD',
      redirect: 'manual',
      credentials: 'same-origin',
    });
  } catch {
    return { mode: 'forward_auth_expired' };
  }

  if (res.type === 'opaqueredirect' || (res.status >= 300 && res.status < 400)) {
    const storage = getSessionStorage(options.storage);
    const nowMs = (options.now ?? Date.now)();

    let previousRedirectMs = Number.NaN;
    if (storage) {
      try {
        const raw = storage.getItem(AUTH_LOOP_GUARD_KEY);
        if (raw !== null) {
          previousRedirectMs = Number.parseInt(raw, 10);
        }
      } catch {
        previousRedirectMs = Number.NaN;
      }
    }

    if (
      Number.isFinite(previousRedirectMs) &&
      nowMs - previousRedirectMs >= 0 &&
      nowMs - previousRedirectMs < AUTH_LOOP_WINDOW_MS
    ) {
      return { mode: 'oidc_loop_blocked', loginUrl };
    }

    if (storage) {
      try {
        storage.setItem(AUTH_LOOP_GUARD_KEY, String(nowMs));
      } catch {
        // Ignore storage write failures.
      }
    }

    const navigate = options.navigate ?? defaultNavigate;
    navigate(loginUrl);
    return { mode: 'oidc_redirecting', loginUrl };
  }

  if (res.status === 503) {
    return { mode: 'oidc_unavailable', loginUrl };
  }

  return { mode: 'forward_auth_expired' };
}

export function handleUnauthorized(
  options: HandleUnauthorizedOptions = {},
): Promise<AuthResolution> {
  if (inFlightProbe) {
    return inFlightProbe;
  }

  inFlightProbe = resolveUnauthorized(options).finally(() => {
    inFlightProbe = null;
  });

  return inFlightProbe;
}
