import { ArrowRight, Pin, SlidersHorizontal } from 'lucide-react';
import type { ServiceItem, WidgetData } from '../api/types';
import type { WidgetId } from '../hooks/useWidgetPreferences';
import { ServiceCard } from './ServiceCard';
import { Button, SectionHeading } from './ui';

export interface HomeWorkspaceProps {
  pinnedServices: ServiceItem[];
  canPinMore: boolean;
  onToggleFavorite: (serviceId: string) => void;
  containerLogsUrlTemplate?: string | null;
  serviceWidgetsById?: ReadonlyMap<string, WidgetData>;
  widgetsLoading?: boolean;
  revealedWidgets?: Readonly<Record<string, boolean>>;
  onToggleWidgetReveal?: (widgetId: string) => void;
  visibleWidgetIds: WidgetId[];
  getWidgetTemplate: (id: WidgetId) => WidgetData['template'] | undefined;
  renderWidget: (id: WidgetId) => React.ReactNode;
  onOpenCustomize: () => void;
  onNavigateApps: () => void;
}

function padTwo(value: number): string {
  return String(value).padStart(2, '0');
}

export function HomeWorkspace({
  pinnedServices,
  canPinMore,
  onToggleFavorite,
  containerLogsUrlTemplate,
  serviceWidgetsById,
  widgetsLoading = false,
  revealedWidgets,
  onToggleWidgetReveal,
  visibleWidgetIds,
  getWidgetTemplate,
  renderWidget,
  onOpenCustomize,
  onNavigateApps,
}: HomeWorkspaceProps) {
  return (
    <section data-ct-home-view="" aria-label="Home workspace" className="flex flex-col gap-6">
      <div
        style={{ borderColor: 'var(--ct-border-subtle)' }}
        className="flex items-center justify-between gap-3 border-b pb-3"
      >
        <SectionHeading as="h2">Home</SectionHeading>
        <Button
          variant="secondary"
          size="sm"
          onClick={onOpenCustomize}
          aria-label="Customize widgets"
        >
          <SlidersHorizontal className="h-3.5 w-3.5" aria-hidden="true" />
          <span>Customize</span>
        </Button>
      </div>

      {/* Quick Launch (Pinned Favorites) */}
      {pinnedServices.length > 0 ? (
        <section data-ct-quick-launch="" aria-label="Quick Launch" className="flex flex-col gap-3">
          <SectionHeading
            as="h3"
            accent="secondary"
            count={padTwo(pinnedServices.length)}
            action={
              <Button variant="ghost" size="sm" onClick={onNavigateApps}>
                <span>All apps</span>
                <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
              </Button>
            }
          >
            Quick Launch
          </SectionHeading>

          <div className="ct-grid-standard">
            {pinnedServices.map((service) => {
              const widget = service.widgetId
                ? serviceWidgetsById?.get(service.widgetId)
                : undefined;
              const isWidgetBlurred = Boolean(widget?.sensitive && !revealedWidgets?.[widget.id]);
              return (
                <ServiceCard
                  key={`home-quick-${service.id}`}
                  service={service}
                  variant="standard"
                  isPinned
                  canPin={canPinMore}
                  onTogglePin={onToggleFavorite}
                  containerLogsUrlTemplate={containerLogsUrlTemplate}
                  widget={widget}
                  widgetsLoading={widgetsLoading}
                  isWidgetBlurred={isWidgetBlurred}
                  onToggleWidgetReveal={onToggleWidgetReveal}
                />
              );
            })}
          </div>
        </section>
      ) : (
        <div
          style={{
            backgroundColor: 'var(--ct-bg-surface)',
            borderColor: 'var(--ct-border-subtle)',
            borderRadius: 'var(--ct-radius-md)',
          }}
          className="flex flex-wrap items-center justify-between gap-3 border px-4 py-3 text-xs"
        >
          <span className="flex items-center gap-2" style={{ color: 'var(--ct-text-secondary)' }}>
            <Pin
              className="h-3.5 w-3.5 shrink-0"
              style={{ color: 'var(--ct-accent-secondary)' }}
              aria-hidden="true"
            />
            <span>Pin favorite services from Apps for one-click Quick Launch here.</span>
          </span>
          <Button variant="ghost" size="sm" onClick={onNavigateApps}>
            <span>Browse Apps</span>
            <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
          </Button>
        </div>
      )}

      {/* Responsive Multi-Column Widget Canvas */}
      {visibleWidgetIds.length > 0 && (
        <div data-ct-widget-canvas="" className="ct-widget-canvas">
          {(() => {
            const segments: Array<
              { kind: 'full'; id: WidgetId } | { kind: 'compact'; ids: WidgetId[] }
            > = [];
            for (const id of visibleWidgetIds) {
              if (getWidgetTemplate(id) === 'media-row') {
                segments.push({ kind: 'full', id });
              } else {
                const last = segments[segments.length - 1];
                if (last && last.kind === 'compact') {
                  last.ids.push(id);
                } else {
                  segments.push({ kind: 'compact', ids: [id] });
                }
              }
            }
            return segments.map((seg, idx) => {
              if (seg.kind === 'full') {
                return (
                  <div
                    key={seg.id}
                    data-ct-widget={seg.id}
                    data-ct-canvas-span="full"
                    className="min-w-0"
                  >
                    {renderWidget(seg.id)}
                  </div>
                );
              }
              const rowMode =
                seg.ids.length === 1
                  ? '1'
                  : seg.ids.length === 2 || seg.ids.length === 4
                    ? '2'
                    : 'auto';
              return (
                <div
                  key={`compact-row-${idx}-${seg.ids[0] ?? 'empty'}`}
                  className="ct-widget-row"
                  data-ct-widget-row={rowMode}
                >
                  {seg.ids.map((id) => (
                    <div key={id} data-ct-widget={id} className="h-full min-w-0">
                      {renderWidget(id)}
                    </div>
                  ))}
                </div>
              );
            });
          })()}
        </div>
      )}
    </section>
  );
}
