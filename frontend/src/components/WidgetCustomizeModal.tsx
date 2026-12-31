import * as Dialog from '@radix-ui/react-dialog';
import { ArrowDown, ArrowUp, RotateCcw, X } from 'lucide-react';
import type { WidgetId, WidgetMeta } from '../hooks/useWidgetPreferences';
import { Button, IconButton } from './ui';

export interface WidgetCustomizeModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  widgetOrder: WidgetId[];
  enabledWidgets: Record<WidgetId, boolean>;
  catalog: readonly WidgetMeta[];
  onToggleWidget: (id: WidgetId) => void;
  onMoveWidget: (id: WidgetId, direction: 'up' | 'down') => void;
  onResetWidgets: () => void;
}

export function WidgetCustomizeModal({
  open,
  onOpenChange,
  widgetOrder,
  enabledWidgets,
  catalog,
  onToggleWidget,
  onMoveWidget,
  onResetWidgets,
}: WidgetCustomizeModalProps) {
  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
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
                Customize Widgets
              </Dialog.Title>
              <Dialog.Description
                style={{ color: 'var(--ct-text-muted)' }}
                className="mt-1 text-xs leading-relaxed"
              >
                Choose which personal and app widgets appear on Home and set their display order.
              </Dialog.Description>
            </div>
            <Dialog.Close asChild>
              <IconButton aria-label="Close widget customization">
                <X className="h-4 w-4" aria-hidden="true" />
              </IconButton>
            </Dialog.Close>
          </div>

          <div className="flex flex-col gap-2 overflow-y-auto px-5 py-4">
            {widgetOrder.map((id, idx) => {
              const meta = catalog.find((item) => item.id === id);
              if (!meta) {
                return null;
              }
              const checked = enabledWidgets[id] ?? true;
              return (
                <div
                  key={id}
                  data-ct-widget-config-row={id}
                  className="ct-admin-panel flex items-center justify-between gap-2 px-3 py-2"
                >
                  <label className="flex min-h-11 min-w-0 flex-1 cursor-pointer items-center gap-3 lg:min-h-9">
                    <input
                      type="checkbox"
                      checked={checked}
                      onChange={() => onToggleWidget(id)}
                      aria-label={`Show ${meta.label} widget`}
                      style={{ accentColor: 'var(--ct-accent-primary)' }}
                      className="h-4 w-4 shrink-0 cursor-pointer"
                    />
                    <span className="min-w-0">
                      <span
                        style={{ color: 'var(--ct-text-primary)' }}
                        className="block truncate text-xs font-medium"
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

                  <div className="flex shrink-0 items-center gap-0.5">
                    <IconButton
                      onClick={() => onMoveWidget(id, 'up')}
                      disabled={idx === 0}
                      aria-label={`Move ${meta.label} up`}
                    >
                      <ArrowUp className="h-3.5 w-3.5" aria-hidden="true" />
                    </IconButton>
                    <IconButton
                      onClick={() => onMoveWidget(id, 'down')}
                      disabled={idx === widgetOrder.length - 1}
                      aria-label={`Move ${meta.label} down`}
                    >
                      <ArrowDown className="h-3.5 w-3.5" aria-hidden="true" />
                    </IconButton>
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
            <Button variant="ghost" size="sm" onClick={onResetWidgets}>
              <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
              <span>Reset defaults</span>
            </Button>
            <Dialog.Close asChild>
              <Button variant="primary" size="sm">
                Done
              </Button>
            </Dialog.Close>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
