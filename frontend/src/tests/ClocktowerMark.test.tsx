import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { ClocktowerEmblem, ClocktowerMark } from '../components/ClocktowerDial';

const TESTS_DIR = dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = resolve(TESTS_DIR, '../../..');

describe('components/ClocktowerMark', () => {
  it('renders decorative by default with 2 clean primitives, currentColor, and single CSS var accent', () => {
    const { container } = render(<ClocktowerMark />);
    const svg = container.querySelector('svg');
    expect(svg).not.toBeNull();
    expect(svg).toHaveAttribute('viewBox', '0 0 32 32');
    expect(svg).toHaveAttribute('aria-hidden', 'true');
    expect(svg).not.toHaveAttribute('role');

    const primitives = svg?.querySelectorAll(
      'path, circle, rect, line, polygon, polyline, ellipse',
    );
    expect(primitives?.length).toBeLessThanOrEqual(6);
    expect(primitives?.length).toBe(2);

    // Zero gradient/filter crutches or hardcoded hex colors in the UI component
    expect(svg?.querySelector('defs, linearGradient, radialGradient, filter')).toBeNull();
    expect(svg?.innerHTML).not.toMatch(/#[0-9a-fA-F]{3,8}\b/);

    const path = svg?.querySelector('path');
    const circle = svg?.querySelector('circle');
    expect(path).toHaveAttribute('fill', 'currentColor');
    expect(circle).toHaveAttribute('fill', 'var(--ct-accent-secondary)');
  });

  it('supports monochrome 1-bit rendering and standalone accessible labeling', () => {
    render(<ClocktowerMark monochrome label="Clocktower" className="h-10 w-10" />);

    const img = screen.getByRole('img', { name: 'Clocktower' });
    expect(img).not.toHaveAttribute('aria-hidden');
    expect(img.querySelector('title')?.textContent).toBe('Clocktower');
    expect(img.querySelector('path')).toHaveAttribute('fill', 'currentColor');
    expect(img.querySelector('circle')).toHaveAttribute('fill', 'currentColor');
  });

  it('exports ClocktowerEmblem as a backwards-compatible alias of ClocktowerMark', () => {
    expect(ClocktowerEmblem).toBe(ClocktowerMark);
  });

  it('keeps static clocktower-favicon.svg and README brand SVGs <= 1.5 KB with zero gradients/filters', () => {
    const assetPaths = [
      'frontend/public/clocktower-favicon.svg',
      'docs/assets/clocktower-mark.svg',
      'docs/assets/clocktower-logo-dark.svg',
      'docs/assets/clocktower-logo-light.svg',
    ];

    for (const rel of assetPaths) {
      const fullPath = resolve(REPO_ROOT, rel);
      const raw = readFileSync(fullPath, 'utf8');
      expect(Buffer.byteLength(raw, 'utf8'), `${rel} exceeds 1.5 KB`).toBeLessThanOrEqual(1536);
      expect(raw, `${rel} must not contain gradients or filters`).not.toMatch(
        /<(linearGradient|radialGradient|filter|feGaussianBlur|feDropShadow)\b/i,
      );
      expect(raw, `${rel} must use LF line endings`).not.toContain('\r');
    }

    const favicon = readFileSync(
      resolve(REPO_ROOT, 'frontend/public/clocktower-favicon.svg'),
      'utf8',
    );
    expect(favicon).toMatch(/@media\s*\(prefers-color-scheme:\s*dark\)/);

    const indexHtml = readFileSync(resolve(REPO_ROOT, 'frontend/index.html'), 'utf8');
    expect(indexHtml).toContain('href="/clocktower-favicon.svg"');
  });
});
