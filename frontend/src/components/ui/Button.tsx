import { forwardRef, type ButtonHTMLAttributes } from 'react';

export type ButtonVariant = 'primary' | 'secondary' | 'ghost';
export type ButtonSize = 'sm' | 'md';

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
}

const VARIANT_CLASSES: Record<ButtonVariant, string> = {
  primary: 'ct-btn-primary',
  secondary: 'ct-btn-secondary',
  ghost: 'ct-btn-ghost',
};

const SIZE_CLASSES: Record<ButtonSize, string> = {
  sm: 'min-h-11 min-w-11 lg:min-h-9 lg:min-w-9 px-3 py-1.5 text-xs gap-1.5',
  md: 'min-h-11 min-w-11 lg:min-h-9 lg:min-w-9 px-4 py-2 text-sm gap-2',
};

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(function Button(
  { variant = 'secondary', size = 'sm', className = '', type = 'button', ...rest },
  ref,
) {
  return (
    <button
      ref={ref}
      type={type}
      className={`${VARIANT_CLASSES[variant]} inline-flex cursor-pointer items-center justify-center font-medium whitespace-nowrap ${SIZE_CLASSES[size]} ${className}`.trim()}
      {...rest}
    />
  );
});
