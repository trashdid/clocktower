import { describe, expect, it } from 'vitest';
import { buildRoutePath, formatDocumentTitle, parseRoute } from '../utils/routes';

describe('utils/routes', () => {
  it('parses Home, Apps, and System & Ops routes including trailing slashes and unknown paths', () => {
    expect(parseRoute('/')).toEqual({ view: 'home', opsTab: 'vitals' });
    expect(parseRoute('/apps')).toEqual({ view: 'apps', opsTab: 'vitals' });
    expect(parseRoute('/apps/')).toEqual({ view: 'apps', opsTab: 'vitals' });
    expect(parseRoute('/ops')).toEqual({ view: 'ops', opsTab: 'vitals' });
    expect(parseRoute('/ops/')).toEqual({ view: 'ops', opsTab: 'vitals' });
    expect(parseRoute('/ops/vitals')).toEqual({ view: 'ops', opsTab: 'vitals' });
    expect(parseRoute('/ops/vitals/')).toEqual({ view: 'ops', opsTab: 'vitals' });
    expect(parseRoute('/ops/security')).toEqual({ view: 'ops', opsTab: 'security' });
    expect(parseRoute('/ops/backups')).toEqual({ view: 'ops', opsTab: 'backups' });
    expect(parseRoute('/ops/updates')).toEqual({ view: 'ops', opsTab: 'updates' });
    expect(parseRoute('/unknown/path')).toEqual({ view: 'home', opsTab: 'vitals' });
  });

  it('builds canonical route paths for Home, Apps, and Ops tabs', () => {
    expect(buildRoutePath('home', 'vitals')).toBe('/');
    expect(buildRoutePath('home', 'security')).toBe('/');
    expect(buildRoutePath('apps', 'vitals')).toBe('/apps');
    expect(buildRoutePath('ops', 'vitals')).toBe('/ops/vitals');
    expect(buildRoutePath('ops', 'security')).toBe('/ops/security');
    expect(buildRoutePath('ops', 'backups')).toBe('/ops/backups');
    expect(buildRoutePath('ops', 'updates')).toBe('/ops/updates');
  });

  it('formats per-route document.title with fallback base title', () => {
    expect(formatDocumentTitle('Homelab', 'home', 'vitals')).toBe('Homelab — Home');
    expect(formatDocumentTitle('Homelab', 'apps', 'vitals')).toBe('Homelab — Apps');
    expect(formatDocumentTitle('Homelab', 'ops', 'vitals')).toBe('Homelab — Host Vitals');
    expect(formatDocumentTitle('Homelab', 'ops', 'security')).toBe('Homelab — Security & IPS');
    expect(formatDocumentTitle('Homelab', 'ops', 'backups')).toBe('Homelab — Backup & DR');
    expect(formatDocumentTitle('Homelab', 'ops', 'updates')).toBe('Homelab — Service Updates');
    expect(formatDocumentTitle('', 'home', 'vitals')).toBe('Clocktower — Home');
    expect(formatDocumentTitle(null, 'ops', 'updates')).toBe('Clocktower — Service Updates');
  });
});
