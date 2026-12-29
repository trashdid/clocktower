import { LogIn, RefreshCw } from 'lucide-react';
import type { AuthResolution } from '../auth/authSession';
import { safeUrl } from '../utils/url';
import { ClocktowerMark } from './ClocktowerMark';

export interface AuthExpiredViewProps {
  resolution: AuthResolution | null;
  onRetry: () => void;
  isRetrying?: boolean;
}

export function AuthExpiredView({ resolution, onRetry, isRetrying = false }: AuthExpiredViewProps) {
  const mode = resolution?.mode ?? 'oidc_redirecting';
  const loginHref =
    resolution && 'loginUrl' in resolution
      ? (safeUrl(resolution.loginUrl) ?? '/auth/login')
      : '/auth/login';

  let kicker = 'AUTHENTICATION';
  let heading = 'Authentication required';
  let description = 'Signing you in via your configured identity provider...';

  if (mode === 'oidc_loop_blocked') {
    kicker = 'SIGN-IN PAUSED';
    heading = 'Authentication required — sign-in did not complete';
    description =
      'Automatic sign-in was paused to prevent a redirect loop. Use the sign-in link below to complete authentication.';
  } else if (mode === 'oidc_unavailable') {
    kicker = 'PROVIDER UNAVAILABLE';
    heading = 'Identity provider unavailable';
    description =
      'Clocktower could not reach the configured OIDC identity provider. Retry once it recovers or use the sign-in link below.';
  } else if (mode === 'forward_auth_expired') {
    kicker = 'SESSION EXPIRED';
    heading = 'Session expired';
    description =
      'Your reverse-proxy authentication session has expired or is missing. Re-authenticate via your reverse proxy and reload this page.';
  }

  return (
    <div className="mx-auto flex min-h-screen max-w-[420px] items-center justify-center px-4 py-12">
      <section aria-label="Authentication required" className="ct-lockplate w-full p-8">
        <div className="mb-6 flex flex-col gap-3">
          <div style={{ color: 'var(--ct-text-primary)' }}>
            <ClocktowerMark className="h-10 w-10" />
          </div>
          <div>
            <p
              data-ct-mono=""
              style={{ color: 'var(--ct-accent-primary)' }}
              className="text-[10px] font-medium tracking-[0.16em] uppercase"
            >
              {kicker}
            </p>
            <h1
              style={{ color: 'var(--ct-text-primary)' }}
              className="mt-1.5 text-lg leading-snug font-semibold"
            >
              {heading}
            </h1>
          </div>
        </div>

        <p style={{ color: 'var(--ct-text-secondary)' }} className="mb-7 text-sm leading-relaxed">
          {description}
        </p>

        <div className="flex flex-wrap items-center gap-2.5">
          {mode === 'forward_auth_expired' ? (
            <button
              type="button"
              onClick={() => window.location.reload()}
              className="ct-btn-primary inline-flex cursor-pointer items-center gap-2 px-4 py-2 text-sm"
            >
              <RefreshCw className="h-4 w-4" aria-hidden="true" />
              Reload Page
            </button>
          ) : (
            <a
              href={loginHref}
              className="ct-btn-primary inline-flex items-center gap-2 px-4 py-2 text-sm no-underline"
            >
              <LogIn className="h-4 w-4" aria-hidden="true" />
              Sign in
            </a>
          )}

          <button
            type="button"
            onClick={onRetry}
            disabled={isRetrying}
            className="ct-btn-secondary inline-flex cursor-pointer items-center gap-2 px-4 py-2 text-sm font-medium"
          >
            <RefreshCw
              className={`h-4 w-4 ${isRetrying ? 'animate-spin' : ''}`.trim()}
              aria-hidden="true"
            />
            Retry
          </button>
        </div>
      </section>
    </div>
  );
}
