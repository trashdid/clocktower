import { SlidersHorizontal } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { WIDGET_CATALOG, type WidgetId, type WidgetMeta } from '../hooks/useWidgetPreferences';
import { WidgetCustomizeModal } from './WidgetCustomizeModal';
import { Button } from './ui';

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
      <div
        style={{ borderColor: 'var(--ct-border-subtle)' }}
        className="flex items-center justify-between gap-2 border-t px-5 py-2.5"
      >
        <span
          data-ct-mono=""
          style={{ color: 'var(--ct-text-muted)' }}
          className="text-[11px] font-medium tracking-[0.14em] uppercase"
        >
          WIDGETS
        </span>

        <Button
          variant="ghost"
          size="sm"
          onClick={() => setCustomizeOpen(true)}
          aria-label="Customize sidebar widgets"
        >
          <SlidersHorizontal className="h-3.5 w-3.5" aria-hidden="true" />
          <span>Customize</span>
        </Button>

        <WidgetCustomizeModal
          open={customizeOpen}
          onOpenChange={setCustomizeOpen}
          widgetOrder={widgetOrder}
          enabledWidgets={enabledWidgets}
          catalog={catalog}
          onToggleWidget={onToggleWidget}
          onMoveWidget={onMoveWidget}
          onResetWidgets={onResetWidgets}
        />
      </div>

      {activeWidgets.length === 0 ? (
        <div
          style={{ borderColor: 'var(--ct-border-subtle)' }}
          className="border-t px-5 py-4 text-xs"
        >
          <p style={{ color: 'var(--ct-text-muted)' }}>
            All widgets are hidden. Use <strong>Customize</strong> to enable widgets.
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
