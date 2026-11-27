import type { Styled } from '@/lib/utils'
import { Toggle, ToggleGroup as ToggleGroupBase } from '@ui-sdk/react/toggle'
import { cn } from '@/lib/utils'

// The outline style of a small group with no spacing, the only one the
// inspector uses.
export function ToggleGroup({ className, ...props }: Styled<typeof ToggleGroupBase>) {
  return <ToggleGroupBase className={cn('group/toggle-group flex w-fit flex-row items-center rounded-[min(var(--radius-md),10px)] data-[orientation=vertical]:flex-col data-[orientation=vertical]:items-stretch', className)} {...props} />
}

export function ToggleGroupItem({ className, ...props }: Styled<typeof Toggle>) {
  return (
    <Toggle
      className={cn(
        'hover:text-foreground aria-pressed:bg-muted focus-visible:border-ring focus-visible:ring-ring/50 group/toggle hover:bg-muted inline-flex items-center justify-center gap-1 text-sm font-medium whitespace-nowrap transition-all outline-none focus-visible:ring-3 disabled:pointer-events-none disabled:opacity-50 [&_svg]:pointer-events-none [&_svg]:shrink-0',
        'border-input border bg-transparent h-7 min-w-7 px-2 text-[0.8rem] [&_svg:not([class*=size-])]:size-3.5',
        'shrink-0 rounded-none focus:z-10 focus-visible:z-10',
        className,
      )}
      {...props}
    />
  )
}
