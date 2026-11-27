import type { Styled, WithChildren } from '@/lib/utils'
import { MenuCheckboxItem as MenuCheckboxItemBase, MenuContent as MenuContentBase, MenuGroupLabel as MenuGroupLabelBase, MenuItemIndicator, MenuSeparator as MenuSeparatorBase } from '@ui-sdk/react/menu'
import { CheckIcon } from 'lucide-react'
import { cn } from '@/lib/utils'

export { Menu, MenuGroup, MenuTrigger } from '@ui-sdk/react/menu'

export function MenuContent({ className, align = 'start', sideOffset = 4, ...props }: Styled<typeof MenuContentBase>) {
  return (
    <MenuContentBase
      align={align}
      sideOffset={sideOffset}
      className={cn('data-open:animate-in data-ending-style:animate-out data-ending-style:fade-out-0 data-open:fade-in-0 data-ending-style:zoom-out-95 data-open:zoom-in-95 data-[side=bottom]:slide-in-from-top-2 data-[side=left]:slide-in-from-right-2 data-[side=right]:slide-in-from-left-2 data-[side=top]:slide-in-from-bottom-2 ring-foreground/10 bg-popover text-popover-foreground min-w-32 rounded-lg border-0 p-1 shadow-md ring-1 duration-100 z-50 max-h-(--available-height) origin-(--transform-origin) overflow-x-hidden overflow-y-auto outline-hidden', className)}
      {...props}
    />
  )
}

export function MenuCheckboxItem({ className, children, closeOnSelect = false, ...props }: WithChildren<typeof MenuCheckboxItemBase>) {
  return (
    <MenuCheckboxItemBase
      closeOnSelect={closeOnSelect}
      className={cn('data-highlighted:bg-accent data-highlighted:text-accent-foreground data-highlighted:**:text-accent-foreground gap-1.5 rounded-md py-1 pr-8 pl-1.5 text-sm [&_svg:not([class*=size-])]:size-4 relative flex cursor-default items-center outline-hidden select-none data-disabled:pointer-events-none data-disabled:opacity-50 [&_svg]:pointer-events-none [&_svg]:shrink-0', className)}
      {...props}
    >
      <span className="pointer-events-none absolute right-2 flex items-center justify-center">
        <MenuItemIndicator>
          <CheckIcon />
        </MenuItemIndicator>
      </span>
      {children}
    </MenuCheckboxItemBase>
  )
}

export function MenuGroupLabel({ className, ...props }: Styled<typeof MenuGroupLabelBase>) {
  return <MenuGroupLabelBase className={cn('text-muted-foreground px-1.5 py-1 text-xs font-medium', className)} {...props} />
}

export function MenuSeparator({ className, ...props }: Styled<typeof MenuSeparatorBase>) {
  return <MenuSeparatorBase className={cn('bg-border -mx-1 my-1 h-px', className)} {...props} />
}
