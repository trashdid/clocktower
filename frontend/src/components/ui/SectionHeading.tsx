import type { ReactNode } from 'react';

export interface SectionHeadingProps {
  as?: 'h2' | 'h3';
  children: ReactNode;
  accent?: 'primary' | 'secondary' | 'tertiary';
  count?: string | number;
  action?: ReactNode;
  className?: string;
}

const ACCENT_COLORS = {
  primary: 'var(--ct-accent-primary)',
  secondary: 'var(--ct-accent-secondary)',
  tertiary: 'var(--ct-accent-tertiary)',
};

export function SectionHeading({
  as = 'h2',
  children,
  accent,
  count,
  action,
  className = '',
}: SectionHeadingProps) {
  const HeadingTag = as;
  const headingClass =
    as === 'h2'
      ? 'truncate text-[15.5px] leading-snug font-semibold tracking-[-0.015em]'
      : 'truncate text-[11.5px] leading-snug font-medium tracking-[0.12em] uppercase';

  return (
    <div className={`flex items-center justify-between gap-3 ${className}`.trim()}>
      <div className="flex min-w-0 items-center gap-2">
        {accent && (
          <span
            aria-hidden="true"
            style={{ backgroundColor: ACCENT_COLORS[accent] }}
            className="inline-block h-3 w-0.5 shrink-0 rounded-full"
          />
        )}
        <HeadingTag
          data-ct-mono={as === 'h3' ? '' : undefined}
          style={{
            color: as === 'h2' ? 'var(--ct-text-primary)' : 'var(--ct-text-muted)',
          }}
          className={headingClass}
        >
          {children}
        </HeadingTag>
        {count != null && (
          <span
            data-ct-mono=""
            style={{ color: 'var(--ct-text-muted)' }}
            className="shrink-0 text-[11px] font-medium"
          >
            {count}
          </span>
        )}
      </div>
      {action && <div className="flex shrink-0 items-center gap-2">{action}</div>}
    </div>
  );
}
