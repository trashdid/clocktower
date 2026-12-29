export interface ClocktowerMarkProps {
  className?: string;
  /** Render the entire mark in currentColor (1-bit monochrome). */
  monochrome?: boolean;
  /** Accessible label for standalone usage; omit when paired with visible text. */
  label?: string;
}

/**
 * Authoritative Clocktower identity mark — "Monolith & Counterpoise Aperture".
 * Engineered on a 32x32 4-unit modular integer grid (2 primitives, zero gradients/filters):
 *   1. Stepped architectural tower monolith pierced by a 270° circular dial aperture (currentColor).
 *   2. Single horological counterpoise arbor dot (var(--ct-accent-secondary) or currentColor).
 */
export function ClocktowerMark({
  className = 'h-[18px] w-[18px]',
  monochrome = false,
  label,
}: ClocktowerMarkProps) {
  const isAccessible = Boolean(label);

  return (
    <svg
      viewBox="0 0 32 32"
      fill="none"
      role={isAccessible ? 'img' : undefined}
      aria-label={isAccessible ? label : undefined}
      aria-hidden={isAccessible ? undefined : true}
      className={`shrink-0 ${className}`.trim()}
    >
      {isAccessible && <title>{label}</title>}
      <path d="M5 2H16V6A7 7 0 1 0 23 13H27V26H29V30H3V26H5V2Z" fill="currentColor" />
      <circle
        cx="16"
        cy="13"
        r="3"
        fill={monochrome ? 'currentColor' : 'var(--ct-accent-secondary)'}
      />
    </svg>
  );
}
