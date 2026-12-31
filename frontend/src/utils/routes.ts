export type WorkspaceView = 'home' | 'apps' | 'ops';
export type OpsTabId = 'vitals' | 'security' | 'backups' | 'updates';
export type LandingPreference = 'auto' | 'home' | 'apps';

export interface RouteState {
  view: WorkspaceView;
  opsTab: OpsTabId;
}

const OPS_TAB_TITLES: Record<OpsTabId, string> = {
  vitals: 'Host Vitals',
  security: 'Security & IPS',
  backups: 'Backup & DR',
  updates: 'Service Updates',
};

export function parseRoute(pathname: string): RouteState {
  const normalized = pathname.replace(/\/+$/, '') || '/';

  switch (normalized) {
    case '/apps':
      return { view: 'apps', opsTab: 'vitals' };
    case '/ops':
    case '/ops/vitals':
      return { view: 'ops', opsTab: 'vitals' };
    case '/ops/security':
      return { view: 'ops', opsTab: 'security' };
    case '/ops/backups':
      return { view: 'ops', opsTab: 'backups' };
    case '/ops/updates':
      return { view: 'ops', opsTab: 'updates' };
    default:
      return { view: 'home', opsTab: 'vitals' };
  }
}

export function buildRoutePath(view: WorkspaceView, opsTab: OpsTabId = 'vitals'): string {
  switch (view) {
    case 'apps':
      return '/apps';
    case 'ops':
      return `/ops/${opsTab}`;
    default:
      return '/';
  }
}

export function formatDocumentTitle(
  dashboardTitle: string | null | undefined,
  view: WorkspaceView,
  opsTab: OpsTabId = 'vitals',
): string {
  const base = dashboardTitle?.trim() || 'Clocktower';
  switch (view) {
    case 'apps':
      return `${base} — Apps`;
    case 'ops':
      return `${base} — ${OPS_TAB_TITLES[opsTab]}`;
    default:
      return `${base} — Home`;
  }
}
