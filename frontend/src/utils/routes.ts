import type { OpsTabId, WorkspaceView } from '../components/ViewSwitcher';

export interface RouteState {
  view: WorkspaceView;
  opsTab: OpsTabId;
}

export function parseRoute(pathname: string): RouteState {
  const normalized = pathname.replace(/\/+$/, '') || '/';

  switch (normalized) {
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
      return { view: 'dashboard', opsTab: 'vitals' };
  }
}

export function buildRoutePath(view: WorkspaceView, opsTab: OpsTabId): string {
  if (view === 'dashboard') {
    return '/';
  }
  return `/ops/${opsTab}`;
}
