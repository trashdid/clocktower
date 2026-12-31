import type { WidgetData } from '../../api/types';
import { WidgetCard } from './WidgetCard';

export type CourtyardWidgetPlacement = 'top' | 'above-groups' | 'below-groups';

export interface WidgetRegionProps {
  placement: CourtyardWidgetPlacement;
  widgets: readonly WidgetData[];
  revealedWidgets: Readonly<Record<string, boolean>>;
  onToggleReveal: (widgetId: string) => void;
}

const REGION_LABELS: Record<CourtyardWidgetPlacement, string> = {
  top: 'Top dashboard widgets',
  'above-groups': 'Widgets above service groups',
  'below-groups': 'Widgets below service groups',
};

export function WidgetRegion({
  placement,
  widgets,
  revealedWidgets,
  onToggleReveal,
}: WidgetRegionProps) {
  if (widgets.length === 0) {
    return null;
  }

  return (
    <section data-ct-widget-region={placement} aria-label={REGION_LABELS[placement]}>
      {widgets.map((widget) => {
        const isBlurred = widget.sensitive && !revealedWidgets[widget.id];
        return (
          <WidgetCard
            key={widget.id}
            widget={widget}
            variant="courtyard"
            isBlurred={isBlurred}
            onToggleReveal={onToggleReveal}
          />
        );
      })}
    </section>
  );
}
