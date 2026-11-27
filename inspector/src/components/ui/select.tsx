import type { Styled, WithChildren } from '@/lib/utils'
import { SelectContent as SelectContentBase, SelectItem as SelectItemBase, SelectItemIndicator, SelectTrigger as SelectTriggerBase } from '@ui-sdk/react/select'
import { CheckIcon, ChevronDownIcon } from 'lucide-react'
import { cn } from '@/lib/utils'

export { Select, SelectValue } from '@ui-sdk/react/select'

// The small size, the only one the inspector uses.
export function SelectTrigger({ className, children, ...props }: WithChildren<typeof SelectTriggerBase>) {
  return (
    <SelectTriggerBase
      className={cn('border-input data-placeholder:text-muted-foreground dark:bg-input/30 dark:hover:bg-input/50 focus-visible:border-ring focus-visible:ring-ring/50 aria-invalid:ring-destructive/20 dark:aria-invalid:ring-destructive/40 aria-invalid:border-destructive dark:aria-invalid:border-destructive/50 gap-1.5 rounded-lg border bg-transparent py-2 pr-2 pl-2.5 text-sm transition-colors select-none focus-visible:ring-3 aria-invalid:ring-3 h-7 rounded-[min(var(--radius-md),10px)] *:data-[slot=select-value]:gap-1.5 [&_svg:not([class*=size-])]:size-4 flex w-fit items-center justify-between whitespace-nowrap outline-none disabled:cursor-not-allowed disabled:opacity-50 *:data-[slot=select-value]:line-clamp-1 *:data-[slot=select-value]:flex *:data-[slot=select-value]:items-center [&_svg]:pointer-events-none [&_svg]:shrink-0', className)}
      {...props}
    >
      {children}
      <ChevronDownIcon className="text-muted-foreground pointer-events-none size-4" />
    </SelectTriggerBase>
  )
}

export function SelectContent({ className, align = 'start', sideOffset = 4, ...props }: Styled<typeof SelectContentBase>) {
  return (
    <SelectContentBase
      align={align}
      sideOffset={sideOffset}
      className={cn('bg-popover text-popover-foreground data-open:animate-in data-ending-style:animate-out data-ending-style:fade-out-0 data-open:fade-in-0 data-ending-style:zoom-out-95 data-open:zoom-in-95 data-[side=bottom]:slide-in-from-top-2 data-[side=left]:slide-in-from-right-2 data-[side=right]:slide-in-from-left-2 data-[side=top]:slide-in-from-bottom-2 ring-foreground/10 min-w-[max(9rem,var(--anchor-width))] rounded-lg border-0 p-0 shadow-md ring-1 duration-100 relative z-50 max-h-(--available-height) origin-(--transform-origin) overflow-x-hidden overflow-y-auto outline-hidden', className)}
      {...props}
    />
  )
}

export function SelectItem({ className, children, ...props }: WithChildren<typeof SelectItemBase>) {
  return (
    <SelectItemBase
      className={cn('data-highlighted:bg-accent data-highlighted:text-accent-foreground gap-1.5 rounded-md py-1 pr-8 pl-1.5 text-sm [&_svg:not([class*=size-])]:size-4 relative flex w-full cursor-default items-center outline-hidden select-none data-disabled:pointer-events-none data-disabled:opacity-50 [&_svg]:pointer-events-none [&_svg]:shrink-0', className)}
      {...props}
    >
      <span className="pointer-events-none absolute right-2 flex size-4 items-center justify-center">
        <SelectItemIndicator>
          <CheckIcon className="pointer-events-none" />
        </SelectItemIndicator>
      </span>
      {children}
    </SelectItemBase>
  )
}
