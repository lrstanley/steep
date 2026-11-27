import { PopoverContent as PopoverContentBase } from '@ui-sdk/react/popover'
import type { Styled } from '@/lib/utils'
import { cn } from '@/lib/utils'

export { Popover, PopoverTrigger } from '@ui-sdk/react/popover'

export function PopoverContent({ className, align = 'center', sideOffset = 4, ...props }: Styled<typeof PopoverContentBase>) {
  return (
    <PopoverContentBase
      align={align}
      sideOffset={sideOffset}
      className={cn('bg-popover text-popover-foreground data-open:animate-in data-ending-style:animate-out data-ending-style:fade-out-0 data-open:fade-in-0 data-ending-style:zoom-out-95 data-open:zoom-in-95 data-[side=bottom]:slide-in-from-top-2 data-[side=left]:slide-in-from-right-2 data-[side=right]:slide-in-from-left-2 data-[side=top]:slide-in-from-bottom-2 ring-foreground/10 flex flex-col gap-2.5 rounded-lg p-2.5 text-sm shadow-md ring-1 duration-100 z-50 w-72 max-w-(--available-width) origin-(--transform-origin) outline-hidden', className)}
      {...props}
    />
  )
}
