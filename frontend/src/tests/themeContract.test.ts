// @vitest-environment node
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { customCssLastPlugin, ensureCustomCssLast } from '../../vite.config';

const TESTS_DIR = dirname(fileURLToPath(import.meta.url));
const FRONTEND_DIR = resolve(TESTS_DIR, '../..');
const indexHtml = readFileSync(resolve(FRONTEND_DIR, 'index.html'), 'utf8');
const indexCss = readFileSync(resolve(FRONTEND_DIR, 'src/index.css'), 'utf8');
const tokensCss = readFileSync(resolve(FRONTEND_DIR, 'src/styles/tokens.css'), 'utf8');

const EXPECTED_CT_TOKENS: Record<string, string> = {
  // Surfaces & Glass (7)
  '--ct-bg-canvas': '#0d0f10',
  '--ct-bg-surface': '#131617',
  '--ct-bg-surface-elevated': '#1a1e20',
  '--ct-bg-glass': 'rgba(19, 22, 23, 0.84)',
  '--ct-border-subtle': 'rgba(226, 232, 228, 0.085)',
  '--ct-border-accent': 'rgba(126, 179, 154, 0.36)',
  '--ct-backdrop-blur': '14px',

  // Typography (5)
  '--ct-text-primary': '#edf1ee',
  '--ct-text-secondary': '#b0bbb5',
  '--ct-text-muted': '#839089',
  '--ct-font-sans':
    '"Instrument Sans Variable", "Instrument Sans", ui-sans-serif, system-ui, sans-serif',
  '--ct-font-mono': '"IBM Plex Mono", ui-monospace, SFMono-Regular, Menlo, monospace',

  // Brand & Semantic Colors (7)
  '--ct-accent-primary': '#7eb39a',
  '--ct-accent-secondary': '#c9a86a',
  '--ct-accent-tertiary': '#7fa6bf',
  '--ct-status-ok': '#6ebd94',
  '--ct-status-warn': '#d4a75a',
  '--ct-status-error': '#e07676',
  '--ct-glow-primary': 'rgba(126, 179, 154, 0.14)',

  // Radii (4)
  '--ct-radius-sm': '4px',
  '--ct-radius-md': '8px',
  '--ct-radius-lg': '12px',
  '--ct-radius-pill': '9999px',
};

function normalizeCssValue(value: string): string {
  return value
    .replace(/\s+/g, ' ')
    .replace(/'/g, '"')
    .replace(/#[0-9a-fA-F]{3,8}\b/g, (hex) => hex.toLowerCase())
    .replace(/(\d+\.\d*?[1-9])0+\b/g, '$1')
    .trim();
}

function parseRootCustomProperties(css: string): Map<string, string> {
  const withoutComments = css.replace(/\/\*[\s\S]*?\*\//g, '');
  const rootMatch = withoutComments.match(/:root\s*\{([\s\S]*?)\}/);
  expect(rootMatch).not.toBeNull();

  const body = rootMatch?.[1] ?? '';
  const tokens = new Map<string, string>();
  const declRe = /(--[a-z0-9-]+)\s*:\s*([^;]+);/gi;

  for (const match of body.matchAll(declRe)) {
    const name = match[1];
    const value = match[2];
    if (name && value) {
      tokens.set(name, value.replace(/\s+/g, ' ').trim());
    }
  }

  return tokens;
}

describe('Clocktower Default theme & /custom.css contract', () => {
  describe('frontend/index.html', () => {
    it('sets data-ct-theme="default" on <html>, includes /custom.css, and loads zero external font CDNs', () => {
      const htmlTagMatch = indexHtml.match(/<html\b[^>]*>/i);
      expect(htmlTagMatch).not.toBeNull();
      const htmlTag = htmlTagMatch?.[0] ?? '';
      expect(htmlTag).toMatch(/\blang=["']en["']/i);
      expect(htmlTag).toMatch(/\bdata-ct-theme=["']default["']/i);

      const headMatch = indexHtml.match(/<head\b[^>]*>([\s\S]*?)<\/head>/i);
      expect(headMatch).not.toBeNull();
      const headHtml = headMatch?.[1] ?? '';

      const customCssLinks = headHtml.match(
        /<link\b[^>]*\brel=["']stylesheet["'][^>]*\bhref=["']\/custom\.css["'][^>]*>/gi,
      );
      expect(customCssLinks).toHaveLength(1);
      expect(headHtml).toMatch(/<title>Clocktower<\/title>/i);
      expect(headHtml).toMatch(
        /<script\b[^>]*\btype=["']module["'][^>]*\bsrc=["']\/src\/main\.tsx["'][^>]*>/i,
      );
      expect(indexHtml).not.toMatch(/https?:\/\//i);
    });
  });

  describe('Vite ensureCustomCssLast / transformIndexHtml post-transform', () => {
    it('exposes a post-enforced plugin with transformIndexHtml handler', () => {
      const plugin = customCssLastPlugin();
      expect(plugin.name).toBe('clocktower-custom-css-last');
      expect(plugin.enforce).toBe('post');
      expect(typeof plugin.transformIndexHtml).toBe('object');

      if (plugin.transformIndexHtml && typeof plugin.transformIndexHtml === 'object') {
        expect(plugin.transformIndexHtml.order).toBe('post');
        const result = plugin.transformIndexHtml.handler(
          '<html><head><link rel="stylesheet" href="/custom.css" /><link rel="stylesheet" href="/assets/index-abc.css"></head></html>',
          { path: '/index.html', filename: 'index.html' },
        );
        expect(typeof result).toBe('string');
        const out = result as string;
        expect(out.indexOf('/assets/index-abc.css')).toBeLessThan(out.indexOf('/custom.css'));
      }
    });

    it('moves /custom.css strictly after Vite-injected /assets/*.css stylesheets', () => {
      const htmlWithCustomBeforeBundle = [
        '<!doctype html>',
        '<html lang="en" data-ct-theme="default">',
        '  <head>',
        '    <meta charset="UTF-8" />',
        '    <link rel="stylesheet" href="/custom.css" />',
        '    <script type="module" crossorigin src="/assets/index-1234abcd.js"></script>',
        '    <link rel="stylesheet" crossorigin href="/assets/vendor-9999.css">',
        '    <link rel="stylesheet" crossorigin href="/assets/index-1234abcd.css">',
        '  </head>',
        '  <body><div id="root"></div></body>',
        '</html>',
      ].join('\n');

      const transformed = ensureCustomCssLast(htmlWithCustomBeforeBundle);
      const vendorPos = transformed.indexOf('/assets/vendor-9999.css');
      const bundlePos = transformed.indexOf('/assets/index-1234abcd.css');
      const customPos = transformed.indexOf('/custom.css');
      const headClosePos = transformed.indexOf('</head>');

      expect(vendorPos).toBeGreaterThan(-1);
      expect(bundlePos).toBeGreaterThan(vendorPos);
      expect(customPos).toBeGreaterThan(bundlePos);
      expect(customPos).toBeLessThan(headClosePos);
      expect(transformed.match(/href=["']\/custom\.css["']/g)).toHaveLength(1);
    });

    it('handles reversed attributes, single quotes, duplicates, and already-last links', () => {
      const edgeCaseHtml = [
        '<html><HEAD>',
        '<link href=\'/custom.css\' rel="stylesheet">',
        '<link rel="stylesheet" href="/assets/index-xyz.css">',
        '<link rel="stylesheet" href="/custom.css" />',
        '</HEAD><body></body></html>',
      ].join('\n');

      const transformed = ensureCustomCssLast(edgeCaseHtml);
      const bundlePos = transformed.indexOf('/assets/index-xyz.css');
      const customPos = transformed.indexOf('/custom.css');

      expect(transformed.match(/\/custom\.css/g)).toHaveLength(1);
      expect(customPos).toBeGreaterThan(bundlePos);
      expect(customPos).toBeLessThan(transformed.search(/<\/head>/i));
    });

    it('inserts /custom.css when missing from <head> and falls back cleanly without </head>', () => {
      const withoutCustom =
        '<html><head><link rel="stylesheet" href="/assets/app.css"></head><body></body></html>';
      const withHead = ensureCustomCssLast(withoutCustom);
      expect(withHead.indexOf('/assets/app.css')).toBeLessThan(withHead.indexOf('/custom.css'));
      expect(withHead.indexOf('/custom.css')).toBeLessThan(withHead.indexOf('</head>'));

      const fragmentWithoutHead = '<div><link rel="stylesheet" href="/custom.css" /></div>';
      const fragmentResult = ensureCustomCssLast(fragmentWithoutHead);
      expect(fragmentResult).toContain('<link rel="stylesheet" href="/custom.css" />');
      expect(fragmentResult.match(/\/custom\.css/g)).toHaveLength(1);
    });
  });

  describe('frontend/src/styles/tokens.css', () => {
    it('defines all 23 canonical --ct-* tokens with exact values and derives extra helpers strictly with --ct-*', () => {
      const parsed = parseRootCustomProperties(tokensCss);
      const expectedKeys = Object.keys(EXPECTED_CT_TOKENS);

      expect(expectedKeys).toHaveLength(23);

      for (const [token, expectedValue] of Object.entries(EXPECTED_CT_TOKENS)) {
        const actualValue = parsed.get(token);
        expect(actualValue, `missing token ${token}`).toBeDefined();
        expect(normalizeCssValue(actualValue ?? '')).toBe(normalizeCssValue(expectedValue));
      }

      // Every token on :root must use --ct- prefix, and derived helpers must not hardcode hex/rgb colors
      for (const [token, value] of parsed.entries()) {
        expect(token.startsWith('--ct-')).toBe(true);
        if (!(token in EXPECTED_CT_TOKENS)) {
          expect(value, `derived helper ${token} must not hardcode color literals`).not.toMatch(
            /#[0-9a-fA-F]{3,8}\b|rgba?\(/i,
          );
        }
      }
    });
  });

  describe('frontend/src/index.css', () => {
    it('imports ./styles/tokens.css strictly before tailwindcss', () => {
      const tokensImportMatch = indexCss.match(/@import\s+["']\.\/styles\/tokens\.css["']\s*;/);
      const tailwindImportMatch = indexCss.match(/@import\s+["']tailwindcss["']\s*;/);

      expect(tokensImportMatch).not.toBeNull();
      expect(tailwindImportMatch).not.toBeNull();

      const tokensIndex = tokensImportMatch?.index ?? -1;
      const tailwindIndex = tailwindImportMatch?.index ?? -1;
      expect(tokensIndex).toBeGreaterThanOrEqual(0);
      expect(tokensIndex).toBeLessThan(tailwindIndex);
    });

    it('contains no hardcoded color literals, external URLs, or !important rules blocking custom.css cascade', () => {
      const withoutComments = indexCss.replace(/\/\*[\s\S]*?\*\//g, '');
      expect(withoutComments).not.toMatch(/#[0-9a-fA-F]{3,8}\b/);
      expect(withoutComments).not.toMatch(/rgba?\(/i);
      expect(withoutComments).not.toMatch(/https?:\/\//i);
      expect(withoutComments).not.toMatch(/!important\b/i);
    });
  });
});
