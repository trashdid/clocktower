import type { ReactNode } from 'react';

export interface SensitiveValueProps {
  sensitive: boolean;
  blurred: boolean;
  children: ReactNode;
  className?: string;
}

/**
 * Renders sensitive widget content with zero accessibility/attribute leakage
 * while blurred. When blurred, the visual text is marked aria-hidden and paired
 * with a generic screen-reader notice.
 */
export function SensitiveValue({ sensitive, blurred, children, className }: SensitiveValueProps) {
  if (!sensitive) {
    return <span className={className}>{children}</span>;
  }
  if (blurred) {
    return (
      <>
        <span data-ct-sensitive="hidden" aria-hidden="true" className={className}>
          {children}
        </span>
        <span className="sr-only">Sensitive value hidden</span>
      </>
    );
  }
  return (
    <span data-ct-sensitive="revealed" className={className}>
      {children}
    </span>
  );
}
