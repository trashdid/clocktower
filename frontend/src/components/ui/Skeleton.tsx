import type { HTMLAttributes } from 'react';

export type SkeletonProps = HTMLAttributes<HTMLDivElement>;

export function Skeleton({ className = '', ...rest }: SkeletonProps) {
  return <div aria-hidden="true" className={`ct-skeleton ${className}`.trim()} {...rest} />;
}
