import * as DropdownMenu from '@radix-ui/react-dropdown-menu';
import { forwardRef, type ComponentPropsWithoutRef, type ElementRef } from 'react';

export const Menu = DropdownMenu.Root;
export const MenuTrigger = DropdownMenu.Trigger;
export const MenuRadioGroup = DropdownMenu.RadioGroup;

export const MenuContent = forwardRef<
  ElementRef<typeof DropdownMenu.Content>,
  ComponentPropsWithoutRef<typeof DropdownMenu.Content>
>(function MenuContent({ className = '', sideOffset = 6, align = 'end', ...rest }, ref) {
  return (
    <DropdownMenu.Portal>
      <DropdownMenu.Content
        ref={ref}
        align={align}
        sideOffset={sideOffset}
        className={`ct-dropdown-menu z-50 min-w-[220px] p-1.5 ${className}`.trim()}
        {...rest}
      />
    </DropdownMenu.Portal>
  );
});

export const MenuItem = forwardRef<
  ElementRef<typeof DropdownMenu.Item>,
  ComponentPropsWithoutRef<typeof DropdownMenu.Item>
>(function MenuItem({ className = '', ...rest }, ref) {
  return (
    <DropdownMenu.Item
      ref={ref}
      className={`ct-dropdown-item flex min-h-11 cursor-pointer items-center gap-2.5 px-3 py-2 text-xs outline-none lg:min-h-9 ${className}`.trim()}
      {...rest}
    />
  );
});

export const MenuRadioItem = forwardRef<
  ElementRef<typeof DropdownMenu.RadioItem>,
  ComponentPropsWithoutRef<typeof DropdownMenu.RadioItem>
>(function MenuRadioItem({ className = '', children, ...rest }, ref) {
  return (
    <DropdownMenu.RadioItem
      ref={ref}
      className={`ct-dropdown-item flex min-h-11 cursor-pointer items-center justify-between gap-2.5 px-3 py-2 text-xs outline-none lg:min-h-9 ${className}`.trim()}
      {...rest}
    >
      {children}
    </DropdownMenu.RadioItem>
  );
});

export const MenuLabel = forwardRef<
  ElementRef<typeof DropdownMenu.Label>,
  ComponentPropsWithoutRef<typeof DropdownMenu.Label>
>(function MenuLabel({ className = '', ...rest }, ref) {
  return (
    <DropdownMenu.Label
      ref={ref}
      data-ct-mono=""
      style={{ color: 'var(--ct-text-muted)' }}
      className={`px-3 pt-1.5 pb-1 text-[11px] font-medium tracking-[0.1em] uppercase ${className}`.trim()}
      {...rest}
    />
  );
});

export const MenuSeparator = forwardRef<
  ElementRef<typeof DropdownMenu.Separator>,
  ComponentPropsWithoutRef<typeof DropdownMenu.Separator>
>(function MenuSeparator({ className = '', ...rest }, ref) {
  return (
    <DropdownMenu.Separator
      ref={ref}
      style={{ backgroundColor: 'var(--ct-border-subtle)' }}
      className={`my-1.5 h-px ${className}`.trim()}
      {...rest}
    />
  );
});
