import { fireEvent, render, renderHook, act, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { getWidgetById, getWidgets } from '../api/client';
import type { ServiceItem, WidgetData } from '../api/types';
import { CommandPalette, type CommandPaletteItem } from '../components/CommandPalette';
import { ServiceCard } from '../components/ServiceCard';
import { WidgetRail } from '../components/WidgetRail';
import { WidgetCard } from '../components/widgets/WidgetCard';
import { WidgetRegion } from '../components/widgets/WidgetRegion';
import { useWidgetPreferences } from '../hooks/useWidgetPreferences';
import {
  formatWidgetCurrency,
  formatWidgetDuration,
  formatWidgetNumber,
  formatWidgetProgressSummary,
  formatWidgetValue,
} from '../utils/formatters';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function makeWidget(overrides: Partial<WidgetData>): WidgetData {
  return {
    id: 'w-test',
    title: 'Test Widget',
    type: 'file',
    template: 'stat-badges',
    placement: 'sidebar',
    sourceState: 'ok',
    sensitive: false,
    metrics: [],
    progress: [],
    items: [],
    ...overrides,
  };
}

describe('Widget API client helpers', () => {
  it('calls GET /api/v1/widgets and encoded GET /api/v1/widgets/{id}', async () => {
    const fetchMock = vi
      .fn<typeof fetch>()
      .mockResolvedValueOnce(
        jsonResponse({
          widgets: [makeWidget({ id: 'paperless-inbox' })],
          updatedAt: '2026-12-31T05:00:00Z',
        }),
      )
      .mockResolvedValueOnce(jsonResponse(makeWidget({ id: 'foo bar' })));

    const list = await getWidgets({ fetchImpl: fetchMock });
    expect(fetchMock).toHaveBeenNthCalledWith(
      1,
      '/api/v1/widgets',
      expect.objectContaining({ method: 'GET' }),
    );
    expect(list.widgets).toHaveLength(1);

    const single = await getWidgetById('foo bar', { fetchImpl: fetchMock });
    expect(fetchMock).toHaveBeenNthCalledWith(
      2,
      '/api/v1/widgets/foo%20bar',
      expect.objectContaining({ method: 'GET' }),
    );
    expect(single.id).toBe('foo bar');
  });
});

describe('Widget value formatters', () => {
  it('formats number, bytes, currency, percent, duration, and text values', () => {
    expect(formatWidgetNumber(1248)).toMatch(/1.?248/);
    expect(formatWidgetNumber(null)).toBe('N/A');

    expect(formatWidgetDuration(null)).toBe('N/A');
    expect(formatWidgetDuration(-1)).toBe('N/A');
    expect(formatWidgetDuration(45)).toBe('45s');
    expect(formatWidgetDuration(120)).toBe('2m');
    expect(formatWidgetDuration(125)).toBe('2m 5s');
    expect(formatWidgetDuration(3660)).toBe('1h 1m');
    expect(formatWidgetDuration(90000)).toBe('1d 1h');

    expect(formatWidgetCurrency(3420.5, 'USD')).toMatch(/3.?420\.50/);
    expect(formatWidgetCurrency(10, 'INVALID')).toBe('10.00');
    expect(formatWidgetCurrency(null, 'USD')).toBe('N/A');

    expect(formatWidgetValue({ numericValue: 2048, format: 'bytes' })).toBe('2.0 KiB');
    expect(formatWidgetValue({ numericValue: 68, format: 'percent' })).toBe('68%');
    expect(formatWidgetValue({ numericValue: 68.4, format: 'percent' })).toBe('68.4%');
    expect(formatWidgetValue({ numericValue: 125, format: 'duration' })).toBe('2m 5s');
    expect(formatWidgetValue({ numericValue: 42, format: 'number', unit: 'docs' })).toBe('42 docs');
    expect(formatWidgetValue({ value: 'Healthy', format: 'text' })).toBe('Healthy');
    expect(formatWidgetValue({ value: '', format: 'text' })).toBe('N/A');
  });

  it('formats progress summaries with explicit displayValue or format fallback', () => {
    expect(
      formatWidgetProgressSummary({
        label: 'Array',
        current: 13.6,
        max: 20,
        percent: 68,
        displayValue: '13.6 / 20 TB',
      }),
    ).toBe('13.6 / 20 TB');

    expect(
      formatWidgetProgressSummary({
        label: 'Disk',
        current: 1024,
        max: 2048,
        percent: 50,
        format: 'bytes',
      }),
    ).toBe('1.0 KiB / 2.0 KiB');

    expect(
      formatWidgetProgressSummary({
        label: 'Quota',
        current: 75,
        max: 100,
        percent: 75,
        format: 'percent',
      }),
    ).toBe('75%');
  });
});

describe('Widget templates, degraded states & sensitive privacy reveal', () => {
  it('renders stat-badges with tones and safeUrl link sanitization', () => {
    const widget = makeWidget({
      id: 'paperless-inbox',
      title: 'Paperless Inbox',
      template: 'stat-badges',
      metrics: [
        {
          id: 'inbox',
          label: 'Inbox',
          value: '4',
          numericValue: 4,
          format: 'number',
          tone: 'warn',
          url: 'https://docs.home.example.test',
        },
        {
          id: 'bad-link',
          label: 'Blocked',
          value: '1',
          numericValue: 1,
          format: 'number',
          tone: 'error',
          url: 'javascript:alert(1)',
        },
      ],
    });

    render(<WidgetCard widget={widget} variant="courtyard" isBlurred={false} />);
    const link = screen.getByRole('link', { name: /Inbox/i });
    expect(link).toHaveAttribute('href', 'https://docs.home.example.test');
    expect(screen.queryByRole('link', { name: /Blocked/i })).toBeNull();
    expect(document.querySelector('[data-ct-tone="warn"]')).not.toBeNull();
    expect(document.querySelector('[data-ct-tone="error"]')).not.toBeNull();
  });

  it('collapses multi-bar progress widgets by default and toggles categories while preserving blur', () => {
    const widget = makeWidget({
      id: 'homelab-storage',
      title: 'Storage Overview',
      template: 'progress',
      sensitive: true,
      progress: [
        {
          label: 'Overall',
          current: 13.6,
          max: 20,
          percent: 68,
          displayValue: '13.6 / 20 TB',
          tone: 'ok',
        },
        {
          label: 'Overflow',
          current: 120,
          max: 100,
          percent: 120,
          tone: 'error',
        },
      ],
      metrics: [
        {
          id: 'spent',
          label: 'Spent',
          value: '$500',
          numericValue: 500,
          format: 'currency',
          currency: 'USD',
          tone: 'neutral',
        },
        {
          id: 'rem',
          label: 'Remaining',
          value: '$200',
          numericValue: 200,
          format: 'currency',
          currency: 'USD',
          tone: 'ok',
        },
        {
          id: 'extra',
          label: 'Extra',
          value: '$10',
          numericValue: 10,
          format: 'currency',
          currency: 'USD',
          tone: 'neutral',
        },
      ],
    });

    const { rerender } = render(<WidgetCard widget={widget} variant="courtyard" isBlurred />);

    const overallBar = screen.getByRole('progressbar', { name: 'Overall' });
    expect(overallBar).not.toHaveAttribute('aria-valuenow');
    expect(screen.queryByRole('progressbar', { name: 'Overflow' })).toBeNull();
    expect(screen.queryByText('Extra')).toBeNull();

    const toggleBtn = document.querySelector(
      '[data-ct-progress-toggle="homelab-storage"]',
    ) as HTMLButtonElement;
    expect(toggleBtn).toHaveAttribute('aria-expanded', 'false');
    expect(toggleBtn).toHaveTextContent('Show categories (1)');

    fireEvent.click(toggleBtn);
    expect(toggleBtn).toHaveAttribute('aria-expanded', 'true');
    expect(toggleBtn).toHaveTextContent('Hide categories');
    const overflowBlurred = screen.getByRole('progressbar', { name: 'Overflow' });
    expect(overflowBlurred).not.toHaveAttribute('aria-valuenow');
    expect(screen.getByText('Extra')).toBeInTheDocument();

    rerender(<WidgetCard widget={widget} variant="courtyard" isBlurred={false} />);
    expect(screen.getByRole('progressbar', { name: 'Overall' })).toHaveAttribute(
      'aria-valuenow',
      '68',
    );
    expect(screen.getByRole('progressbar', { name: 'Overflow' })).toHaveAttribute(
      'aria-valuenow',
      '100',
    );
  });

  it('renders list template with metadata and safe links', () => {
    const widget = makeWidget({
      id: 'admin-ops-queue',
      title: 'Admin Ops Queue',
      template: 'list',
      placement: 'below-groups',
      items: [
        {
          id: 'job-1',
          title: 'Verify Offsite Restic Repo',
          subtitle: 'Scheduled maintenance',
          meta: 'Due in 4h',
          url: 'https://restic.home.example.test',
          tone: 'ok',
        },
        {
          id: 'job-2',
          title: 'Unsafe Job',
          url: 'javascript:alert(1)',
          tone: 'warn',
        },
      ],
    });

    render(<WidgetCard widget={widget} variant="courtyard" isBlurred={false} />);
    expect(screen.getByRole('link', { name: /Verify Offsite Restic Repo/i })).toHaveAttribute(
      'href',
      'https://restic.home.example.test',
    );
    expect(screen.getByText('Due in 4h')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /Unsafe Job/i })).toBeNull();
  });

  it('renders media-row template with proxied image URLs, fallback on image error, and progress', () => {
    const widget = makeWidget({
      id: 'jellyfin-continue',
      title: 'Continue Watching',
      template: 'media-row',
      placement: 'above-groups',
      items: [
        {
          id: 'andor-s01e06',
          title: 'Andor',
          subtitle: 'S01E06 · The Eye',
          meta: '24m left',
          url: 'https://jellyfin.home.example.test/watch/1',
          imageUrl: '/api/v1/widgets/jellyfin-continue/media?ref=opaque-ref-1',
          progressPercent: 58,
          tone: 'ok',
        },
      ],
    });

    render(<WidgetCard widget={widget} variant="courtyard" isBlurred={false} />);
    const img = document.querySelector('img') as HTMLImageElement;
    expect(img).not.toBeNull();
    expect(img).toHaveAttribute('src', '/api/v1/widgets/jellyfin-continue/media?ref=opaque-ref-1');
    expect(screen.getByRole('progressbar', { name: 'Andor' })).toHaveAttribute(
      'aria-valuenow',
      '58',
    );

    // Fallback poster renders when proxied image errors
    fireEvent.error(img);
    expect(document.querySelector('img')).toBeNull();
    expect(document.querySelector('[data-ct-media-fallback]')).not.toBeNull();
    expect(screen.getByText('No artwork')).toBeInTheDocument();
  });

  it('renders dark-industrial fallback poster when image loads with naturalWidth === 0', () => {
    const widget = makeWidget({
      id: 'jellyfin-zero',
      title: 'Continue Watching',
      template: 'media-row',
      items: [
        {
          id: 'broken-art',
          title: 'Dune',
          imageUrl: '/api/v1/widgets/jellyfin-zero/media?ref=zero-width',
        },
      ],
    });

    render(<WidgetCard widget={widget} variant="courtyard" isBlurred={false} />);
    const img = document.querySelector('img') as HTMLImageElement;
    Object.defineProperty(img, 'naturalWidth', { value: 0, configurable: true });
    fireEvent.load(img);
    expect(document.querySelector('[data-ct-media-fallback]')).not.toBeNull();
  });

  it('blurs sensitive kv widget by default without leaking values in title/aria-label, and reveals on toggle', () => {
    const onToggleReveal = vi.fn();
    const widget = makeWidget({
      id: 'finance-snapshot',
      title: 'Finance Snapshot',
      template: 'kv',
      sensitive: true,
      badge: {
        label: 'Net',
        value: '12450.00',
        numericValue: 12450,
        format: 'currency',
        currency: 'USD',
        tone: 'ok',
      },
      metrics: [
        {
          id: 'checking',
          label: 'Checking',
          value: '3420.50',
          numericValue: 3420.5,
          format: 'currency',
          currency: 'USD',
          tone: 'ok',
        },
      ],
    });

    const { rerender } = render(
      <WidgetCard widget={widget} variant="sidebar" isBlurred onToggleReveal={onToggleReveal} />,
    );

    const card = document.querySelector('[data-ct-widget-card="finance-snapshot"]') as HTMLElement;
    expect(card).toHaveAttribute('data-ct-widget-blurred', 'true');
    expect(card).toHaveAttribute('data-ct-widget-sensitive', 'true');

    // Audit every title and aria-label inside card while blurred
    for (const el of Array.from(card.querySelectorAll('*'))) {
      const title = el.getAttribute('title') ?? '';
      const ariaLabel = el.getAttribute('aria-label') ?? '';
      const combined = `${title} ${ariaLabel}`;
      expect(combined).not.toMatch(/3,?420|12,?450/);
    }

    const revealBtn = document.querySelector(
      '[data-ct-widget-reveal="finance-snapshot"]',
    ) as HTMLButtonElement;
    expect(revealBtn).toHaveAttribute('aria-pressed', 'false');
    fireEvent.click(revealBtn);
    expect(onToggleReveal).toHaveBeenCalledWith('finance-snapshot');

    rerender(
      <WidgetCard
        widget={widget}
        variant="sidebar"
        isBlurred={false}
        onToggleReveal={onToggleReveal}
      />,
    );
    expect(card).toHaveAttribute('data-ct-widget-blurred', 'false');
    expect(document.querySelectorAll('[data-ct-sensitive="revealed"]').length).toBeGreaterThan(0);
    expect(revealBtn).toHaveAttribute('aria-pressed', 'true');
  });

  it('hides progress aria-valuenow/valuetext when sensitive progress widget is blurred', () => {
    const widget = makeWidget({
      id: 'private-quota',
      title: 'Private Quota',
      template: 'progress',
      sensitive: true,
      progress: [
        {
          label: 'Vault',
          current: 42,
          max: 100,
          percent: 42,
          tone: 'warn',
        },
      ],
    });

    render(<WidgetCard widget={widget} variant="sidebar" isBlurred />);
    const bar = screen.getByRole('progressbar', { name: 'Vault' });
    expect(bar).not.toHaveAttribute('aria-valuenow');
    expect(bar).toHaveAttribute('aria-valuetext', 'Sensitive value hidden');
  });

  it.each([
    ['stale', 'Widget data is stale'],
    ['missing', 'No data file available for this widget.'],
    ['unconfigured', 'missing env var'],
    ['error', 'upstream timeout'],
  ] as const)('renders graceful degraded state for %s', (state, reason) => {
    const widget = makeWidget({
      id: `degraded-${state}`,
      title: `Degraded ${state}`,
      sourceState: state,
      degradedReason: state === 'missing' ? null : reason,
      metrics:
        state === 'stale'
          ? [{ id: 'm1', label: 'Cached', value: '99', numericValue: 99, format: 'number' }]
          : [],
    });

    render(<WidgetCard widget={widget} variant="courtyard" isBlurred={false} />);
    const card = document.querySelector(`[data-ct-widget-card="degraded-${state}"]`);
    expect(card).toHaveAttribute('data-ct-status', state);
    expect(screen.getByText(reason)).toBeInTheDocument();
    if (state === 'stale') {
      expect(screen.getByText('Cached')).toBeInTheDocument();
    }
  });

  it('renders Courtyard WidgetRegion only when widgets are present', () => {
    const { container } = render(
      <WidgetRegion placement="top" widgets={[]} revealedWidgets={{}} onToggleReveal={vi.fn()} />,
    );
    expect(container.firstChild).toBeNull();

    render(
      <WidgetRegion
        placement="top"
        widgets={[makeWidget({ id: 'top-kpi', placement: 'top' })]}
        revealedWidgets={{}}
        onToggleReveal={vi.fn()}
      />,
    );
    expect(document.querySelector('[data-ct-widget-region="top"]')).not.toBeNull();
    expect(document.querySelector('[data-ct-widget-card="top-kpi"]')).not.toBeNull();
  });
});

describe('ServiceCard micro-widgets', () => {
  const baseService: ServiceItem = {
    id: 'paperless',
    name: 'Paperless-ngx',
    description: 'OCR document archive.',
    url: 'https://docs.home.example.test',
    icon: 'paperless.svg',
    openInNewTab: true,
    container: 'paperless-ngx',
    containerStatus: 'healthy',
    widgetId: 'paperless-inbox',
  };

  const paperlessWidget = makeWidget({
    id: 'paperless-inbox',
    title: 'Paperless Inbox',
    placement: 'service-card',
    serviceId: 'paperless',
    metrics: [
      { id: 'inbox', label: 'Inbox', value: '4', numericValue: 4, format: 'number', tone: 'warn' },
      {
        id: 'docs',
        label: 'Documents',
        value: '1248',
        numericValue: 1248,
        format: 'number',
        tone: 'neutral',
      },
    ],
  });

  it('renders micro-badges in standard and compact densities plus loading skeleton', () => {
    const { rerender } = render(
      <ServiceCard service={baseService} variant="standard" widgetsLoading />,
    );
    expect(document.querySelector('.ct-skeleton')).not.toBeNull();

    rerender(<ServiceCard service={baseService} variant="standard" widget={paperlessWidget} />);
    const microStandard = document.querySelector('[data-ct-service-widget="paperless-inbox"]');
    expect(microStandard).not.toBeNull();
    expect(screen.getByText('Inbox')).toBeInTheDocument();
    expect(screen.getByText('Documents')).toBeInTheDocument();

    rerender(<ServiceCard service={baseService} variant="compact" widget={paperlessWidget} />);
    expect(screen.getByText('Inbox')).toBeInTheDocument();
    expect(screen.queryByText('Documents')).toBeNull();
  });

  it('renders external reveal toggle outside card link for sensitive service micro-widget', () => {
    const onToggleReveal = vi.fn();
    const sensitiveWidget = makeWidget({
      ...paperlessWidget,
      sensitive: true,
    });

    render(
      <ServiceCard
        service={baseService}
        variant="standard"
        widget={sensitiveWidget}
        isWidgetBlurred
        onToggleWidgetReveal={onToggleReveal}
      />,
    );

    const revealBtn = document.querySelector(
      '[data-ct-widget-reveal="paperless-inbox"]',
    ) as HTMLButtonElement;
    expect(revealBtn).not.toBeNull();
    expect(revealBtn.closest('a')).toBeNull();
    fireEvent.click(revealBtn);
    expect(onToggleReveal).toHaveBeenCalledWith('paperless-inbox');
  });
});

describe('Dynamic sidebar WidgetRail & useWidgetPreferences', () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it('persists dynamic sidebar widget visibility and order across remounts and resets cleanly', () => {
    const dynamicMeta = [
      {
        id: 'homelab-storage',
        label: 'Storage Overview',
        description: 'Pluggable progress widget',
      },
      { id: 'finance-snapshot', label: 'Finance Snapshot', description: 'Pluggable kv widget' },
    ];

    const { result, unmount } = renderHook(() => useWidgetPreferences('alice', dynamicMeta));
    expect(result.current.widgetOrder).toEqual([
      'weather',
      'media',
      'homelab-storage',
      'finance-snapshot',
    ]);

    act(() => {
      result.current.toggleWidget('homelab-storage');
      result.current.moveWidget('finance-snapshot', 'up');
    });

    expect(result.current.enabledWidgets['homelab-storage']).toBe(false);
    expect(result.current.widgetOrder).toEqual([
      'weather',
      'media',
      'finance-snapshot',
      'homelab-storage',
    ]);

    unmount();

    const remount = renderHook(() => useWidgetPreferences('alice', dynamicMeta));
    expect(remount.result.current.enabledWidgets['homelab-storage']).toBe(false);
    expect(remount.result.current.widgetOrder).toEqual([
      'weather',
      'media',
      'finance-snapshot',
      'homelab-storage',
    ]);

    act(() => {
      remount.result.current.resetWidgets();
    });
    expect(remount.result.current.enabledWidgets['homelab-storage']).toBe(true);
    expect(remount.result.current.widgetOrder).toEqual([
      'weather',
      'media',
      'homelab-storage',
      'finance-snapshot',
    ]);
  });

  it('displays dynamic sidebar widgets inside Customize modal', () => {
    const catalog = [
      { id: 'weather', label: 'Weather', description: 'Local weather' },
      {
        id: 'homelab-storage',
        label: 'Storage Overview',
        description: 'Pluggable progress widget',
      },
    ];

    render(
      <WidgetRail
        widgetOrder={['weather', 'homelab-storage']}
        enabledWidgets={{ weather: true, 'homelab-storage': true }}
        catalog={catalog}
        onToggleWidget={vi.fn()}
        onMoveWidget={vi.fn()}
        onResetWidgets={vi.fn()}
        renderWidget={(id) => <div>rail:{id}</div>}
      />,
    );

    expect(screen.getByText('rail:homelab-storage')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Customize sidebar widgets' }));
    expect(screen.getByRole('checkbox', { name: 'Show Storage Overview widget' })).toBeChecked();
  });
});

describe('CommandPalette widget items', () => {
  it('displays extraItems contributed by non-hidden widgets', () => {
    const extraItems: CommandPaletteItem[] = [
      {
        id: 'jellyfin-continue:andor',
        label: 'Andor',
        description: 'S01E06 · The Eye · 24m left',
        category: 'Continue Watching',
        href: 'https://jellyfin.home.example.test/watch/1',
      },
    ];

    render(
      <CommandPalette
        isOpen
        onClose={vi.fn()}
        groups={[]}
        me={null}
        onExpandAll={vi.fn()}
        onCollapseAll={vi.fn()}
        onRefreshNow={vi.fn()}
        extraItems={extraItems}
      />,
    );

    expect(screen.getByText('WIDGET ITEMS')).toBeInTheDocument();
    expect(screen.getByRole('option', { name: /Andor/i })).toBeInTheDocument();
  });

  it('renders intentional idle copy for empty healthy widgets and h-full on courtyard variant', () => {
    const { rerender } = render(
      <WidgetCard
        widget={{
          id: 'jellyfin-now-playing',
          title: 'Now Playing',
          type: 'http',
          template: 'list',
          placement: 'above-groups',
          sourceState: 'ok',
          sensitive: false,
          metrics: [],
          progress: [],
          items: [],
        }}
        variant="courtyard"
        isBlurred={false}
      />,
    );

    const card = document.querySelector('[data-ct-widget-card="jellyfin-now-playing"]');
    expect(card?.className).toContain('h-full');
    expect(screen.getByText('Nothing playing right now.')).toBeInTheDocument();
    expect(screen.queryByText('No data available.')).toBeNull();

    rerender(
      <WidgetCard
        widget={{
          id: 'recent-activity',
          title: 'Recent Activity',
          type: 'file',
          template: 'list',
          placement: 'above-groups',
          sourceState: 'ok',
          sensitive: false,
          metrics: [],
          progress: [],
          items: [],
        }}
        variant="courtyard"
        isBlurred={false}
      />,
    );
    expect(screen.getByText('No recent activity.')).toBeInTheDocument();
  });
});
