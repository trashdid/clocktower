import { describe, expect, it } from 'vitest';
import { buildRoutePath, parseRoute } from '../utils/routes';

describe('utils/routes', () => {
  it('parses Dashboard and System & Ops routes including trailing slashes and unknown paths', () => {
    expect(parseRoute('/')).toEqual({ view: 'dashboard', opsTab: 'vitals' });
    expect(parseRoute('/ops')).toEqual({ view: 'ops', opsTab: 'vitals' });
    expect(parseRoute('/ops/')).toEqual({ view: 'ops', opsTab: 'vitals' });
    expect(parseRoute('/ops/vitals')).toEqual({ view: 'ops', opsTab: 'vitals' });
    expect(parseRoute('/ops/vitals/')).toEqual({ view: 'ops', opsTab: 'vitals' });
    expect(parseRoute('/ops/security')).toEqual({ view: 'ops', opsTab: 'security' });
    expect(parseRoute('/ops/backups')).toEqual({ view: 'ops', opsTab: 'backups' });
    expect(parseRoute('/ops/updates')).toEqual({ view: 'ops', opsTab: 'updates' });
    expect(parseRoute('/unknown/path')).toEqual({ view: 'dashboard', opsTab: 'vitals' });
  });

  it('builds canonical route paths for Dashboard and Ops tabs', () => {
    expect(buildRoutePath('dashboard', 'vitals')).toBe('/');
    expect(buildRoutePath('dashboard', 'security')).toBe('/');
    expect(buildRoutePath('ops', 'vitals')).toBe('/ops/vitals');
    expect(buildRoutePath('ops', 'security')).toBe('/ops/security');
    expect(buildRoutePath('ops', 'backups')).toBe('/ops/backups');
    expect(buildRoutePath('ops', 'updates')).toBe('/ops/updates');
  });
});
