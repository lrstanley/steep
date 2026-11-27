import type { ComponentProps } from 'react'
import { TooltipArrow, Tooltip as TooltipBase, TooltipContent as TooltipContentBase } from '@ui-sdk/react/tooltip'
import type { WithChildren } from '@/lib/utils'
import { cn } from '@/lib/utils'

export { TooltipTrigger } from '@ui-sdk/react/tooltip'

export function Tooltip({ delay = 300, ...props }: ComponentProps<typeof TooltipBase>) {
  return <TooltipBase delay={delay} {...props} />
}

export function TooltipContent({ className, children, sideOffset = 9, ...props }: WithChildren<typeof TooltipContentBase>) {
  return (
    <TooltipContentBase
      sideOffset={sideOffset}
      className={cn('data-open:animate-in data-open:fade-in-0 data-open:zoom-in-95 data-instant:animate-none data-ending-style:animate-out data-ending-style:fade-out-0 data-ending-style:zoom-out-95 data-[side=bottom]:slide-in-from-top-2 data-[side=left]:slide-in-from-right-2 data-[side=right]:slide-in-from-left-2 data-[side=top]:slide-in-from-bottom-2 inline-flex items-center gap-1.5 overflow-visible rounded-md px-3 py-1.5 text-xs has-data-[slot=kbd]:pr-1.5 **:data-[slot=kbd]:relative **:data-[slot=kbd]:isolate **:data-[slot=kbd]:z-50 **:data-[slot=kbd]:rounded-sm bg-foreground text-background z-50 w-fit max-w-xs origin-(--transform-origin)', className)}
      {...props}
    >
      {children}
      <TooltipArrow className="absolute size-2.5 rotate-45 rounded-xs bg-foreground data-[side=top]:top-full data-[side=top]:-translate-y-[calc(50%+1px)] data-[side=bottom]:bottom-full data-[side=bottom]:translate-y-[calc(50%+1px)] data-[side=top]:left-[calc(var(--arrow-offset)-5px)] data-[side=bottom]:left-[calc(var(--arrow-offset)-5px)] data-[side=left]:left-full data-[side=left]:-translate-x-[calc(50%+1px)] data-[side=right]:right-full data-[side=right]:translate-x-[calc(50%+1px)] data-[side=left]:top-[calc(var(--arrow-offset)-5px)] data-[side=right]:top-[calc(var(--arrow-offset)-5px)]" />
    </TooltipContentBase>
  )
}
