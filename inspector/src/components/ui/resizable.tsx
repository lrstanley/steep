import type { Styled } from '@/lib/utils'
import { Resizable as ResizableBase, ResizableHandle as ResizableHandleBase, ResizablePanel as ResizablePanelBase } from '@ui-sdk/react/resizable'
import { cn } from '@/lib/utils'

export function Resizable({ className, ...props }: Styled<typeof ResizableBase>) {
  return <ResizableBase className={cn('flex size-full data-[orientation=vertical]:flex-col', className)} {...props} />
}

export function ResizablePanel({ className, ...props }: Styled<typeof ResizablePanelBase>) {
  return <ResizablePanelBase className={cn('min-h-0 min-w-0 overflow-hidden', className)} {...props} />
}

export function ResizableHandle({ className, ...props }: Styled<typeof ResizableHandleBase>) {
  return <ResizableHandleBase className={cn('bg-border ring-offset-background relative flex w-px items-center justify-center after:absolute after:inset-y-0 after:left-1/2 after:w-1 after:-translate-x-1/2 focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-hidden data-[orientation=vertical]:h-px data-[orientation=vertical]:w-full data-[orientation=vertical]:after:left-0 data-[orientation=vertical]:after:h-1 data-[orientation=vertical]:after:w-full data-[orientation=vertical]:after:translate-x-0 data-[orientation=vertical]:after:-translate-y-1/2', className)} {...props} />
}
