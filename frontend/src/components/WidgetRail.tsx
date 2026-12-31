import * as Dialog from '@radix-ui/react-dialog';
import { ArrowDown, ArrowUp, RotateCcw, SlidersHorizontal, X } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { WIDGET_CATALOG, type WidgetId, type WidgetMeta } from '../hooks/useWidgetPreferences';

export interface WidgetRailProps {
  widgetOrder: WidgetId[];
  enabledWidgets: Record<WidgetId, boolean>;
  catalog?: readonly WidgetMeta[];
  onToggleWidget: (id: WidgetId) => void;
  onMoveWidget: (id: WidgetId, direction: 'up' | 'down') => void;
  onResetWidgets: () => void;
  renderWidget: (id: WidgetId) => ReactNode;
}

export function WidgetRail({
  widgetOrder,
  enabledWidgets,
  catalog = WIDGET_CATALOG,
  onToggleWidget,
  onMoveWidget,
  onResetWidgets,
  renderWidget,
}: WidgetRailProps) {
  const [customizeOpen, setCustomizeOpen] = useState(false);

  const activeWidgets = widgetOrder.filter((id) => enabledWidgets[id]);

  return (
    <div data-ct-widget-rail="" className="flex flex-col">
      {/* Rail Header with Customize Trigger */}
      <div
        style={{ borderColor: 'var(--ct-border-subtle)' }}
        className="flex items-center justify-between gap-2 border-t px-5 py-2.5"
      >
        <span
          data-ct-mono=""
          style={{ color: 'var(--ct-text-muted)' }}
          className="text-[10px] font-medium tracking-[0.14em] uppercase"
        >
          WIDGETS
        </span>

        <Dialog.Root open={customizeOpen} onOpenChange={setCustomizeOpen}>
          <Dialog.Trigger asChild>
            <button
              type="button"
              aria-label="Customize sidebar widgets"
              className="ct-link-mono inline-flex cursor-pointer items-center gap-1 text-[10.5px] font-medium"
            >
              <SlidersHorizontal className="h-3 w-3" aria-hidden="true" />
              <span>Customize</span>
            </button>
          </Dialog.Trigger>

          <Dialog.Portal>
            <Dialog.Overlay className="ct-admin-modal-overlay fixed inset-0 z-50" />
            <Dialog.Content
              data-ct-widget-customize-modal=""
              className="ct-admin-modal fixed top-1/2 left-1/2 z-50 flex max-h-[85dvh] w-[calc(100vw-2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden"
            >
              <div
                style={{ borderColor: 'var(--ct-border-subtle)' }}
                className="flex items-start justify-between gap-3 border-b px-5 py-4"
              >
                <div className="min-w-0">
                  <Dialog.Title
                    style={{ color: 'var(--ct-text-primary)' }}
                    className="text-base leading-tight font-semibold"
                  >
                    Customize Sidebar Widgets
                  </Dialog.Title>
                  <Dialog.Description
                    style={{ color: 'var(--ct-text-muted)' }}
                    className="mt-1 text-xs leading-relaxed"
                  >
                    Choose which personal insight widgets appear in your Tower sidebar and set their
                    order.
                  </Dialog.Description>
                </div>
                <Dialog.Close asChild>
                  <button
                    type="button"
                    aria-label="Close widget customization"
                    className="ct-btn-icon cursor-pointer"
                  >
                    <X className="h-4 w-4" aria-hidden="true" />
                  </button>
                </Dialog.Close>
              </div>

              <div className="flex flex-col gap-2 overflow-y-auto px-5 py-4">
                {widgetOrder.map((id, idx) => {
                  const meta = catalog.find((item) => item.id === id);
                  if (!meta) {
                    return null;
                  }
                  const checked = enabledWidgets[id];
                  return (
                    <div
                      key={id}
                      data-ct-widget-config-row={id}
                      className="ct-admin-panel flex items-center justify-between gap-3 px-3.5 py-2.5"
                    >
                      <label className="flex min-w-0 flex-1 cursor-pointer items-start gap-2.5">
                        <input
                          type="checkbox"
                          checked={checked}
                          onChange={() => onToggleWidget(id)}
                          aria-label={`Show ${meta.label} widget`}
                          style={{ accentColor: 'var(--ct-accent-primary)' }}
                          className="mt-0.5 h-3.5 w-3.5 cursor-pointer"
                        />
                        <span className="min-w-0">
                          <span
                            style={{ color: 'var(--ct-text-primary)' }}
                            className="block text-xs font-medium"
                          >
                            {meta.label}
                          </span>
                          <span
                            style={{ color: 'var(--ct-text-muted)' }}
                            className="block text-[11px] leading-snug"
                          >
                            {meta.description}
                          </span>
                        </span>
                      </label>

                      <div className="flex shrink-0 items-center gap-1">
                        <button
                          type="button"
                          onClick={() => onMoveWidget(id, 'up')}
                          disabled={idx === 0}
                          aria-label={`Move ${meta.label} up`}
                          className="ct-btn-icon h-6 w-6 cursor-pointer"
                        >
                          <ArrowUp className="h-3 w-3" aria-hidden="true" />
                        </button>
                        <button
                          type="button"
                          onClick={() => onMoveWidget(id, 'down')}
                          disabled={idx === widgetOrder.length - 1}
                          aria-label={`Move ${meta.label} down`}
                          className="ct-btn-icon h-6 w-6 cursor-pointer"
                        >
                          <ArrowDown className="h-3 w-3" aria-hidden="true" />
                        </button>
                      </div>
                    </div>
                  );
                })}
              </div>

              <div
                style={{
                  borderColor: 'var(--ct-border-subtle)',
                  backgroundColor: 'var(--ct-bg-surface)',
                }}
                className="flex items-center justify-between gap-2 border-t px-5 py-3"
              >
                <button
                  type="button"
                  onClick={onResetWidgets}
                  className="ct-btn-ghost inline-flex cursor-pointer items-center gap-1.5 px-2.5 py-1.5 text-xs font-medium"
                >
                  <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
                  <span>Reset defaults</span>
                </button>
                <Dialog.Close asChild>
                  <button
                    type="button"
                    className="ct-btn-primary cursor-pointer px-3.5 py-1.5 text-xs"
                  >
                    Done
                  </button>
                </Dialog.Close>
              </div>
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>
      </div>

      {/* Rendered Personal Widgets */}
      {activeWidgets.length === 0 ? (
        <div
          style={{ borderColor: 'var(--ct-border-subtle)' }}
          className="border-t px-5 py-4 text-xs"
        >
          <p style={{ color: 'var(--ct-text-muted)' }}>
            All sidebar widgets are hidden. Use <strong>Customize</strong> to enable widgets.
          </p>
        </div>
      ) : (
        activeWidgets.map((id) => (
          <div key={id} data-ct-widget={id}>
            {renderWidget(id)}
          </div>
        ))
      )}
    </div>
  );
}
