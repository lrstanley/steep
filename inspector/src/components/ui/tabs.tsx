import type { Styled } from '@/lib/utils'
import { Tabs as TabsBase, TabsList as TabsListBase, TabsPanel as TabsPanelBase, TabsTab as TabsTabBase } from '@ui-sdk/react/tabs'
import { cn } from '@/lib/utils'

export function Tabs({ className, ...props }: Styled<typeof TabsBase>) {
  return <TabsBase className={cn('group/tabs flex gap-2 data-[orientation=horizontal]:flex-col', className)} {...props} />
}

// The line style, the only one the inspector uses.
export function TabsList({ className, ...props }: Styled<typeof TabsListBase>) {
  return <TabsListBase className={cn('group/tabs-list inline-flex w-fit items-center justify-center gap-1 rounded-none bg-transparent p-0.75 text-muted-foreground group-data-[orientation=horizontal]/tabs:h-8 group-data-[orientation=vertical]/tabs:h-fit group-data-[orientation=vertical]/tabs:flex-col', className)} {...props} />
}

export function TabsTab({ className, ...props }: Styled<typeof TabsTabBase>) {
  return (
    <TabsTabBase
      className={cn(
        'gap-1.5 rounded-md border border-transparent bg-transparent px-1.5 py-0.5 text-sm font-medium [&_svg:not([class*=size-])]:size-4 relative inline-flex h-[calc(100%-1px)] flex-1 items-center justify-center whitespace-nowrap text-foreground/60 transition-all group-data-[orientation=vertical]/tabs:w-full group-data-[orientation=vertical]/tabs:justify-start hover:text-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-1 focus-visible:outline-ring data-disabled:pointer-events-none data-disabled:opacity-50 dark:text-muted-foreground dark:hover:text-foreground [&_svg]:pointer-events-none [&_svg]:shrink-0',
        'data-selected:text-foreground dark:data-selected:text-foreground',
        'after:absolute after:bg-foreground after:opacity-0 after:transition-opacity group-data-[orientation=horizontal]/tabs:after:inset-x-0 group-data-[orientation=horizontal]/tabs:after:bottom-[-5px] group-data-[orientation=horizontal]/tabs:after:h-0.5 group-data-[orientation=vertical]/tabs:after:inset-y-0 group-data-[orientation=vertical]/tabs:after:-right-1 group-data-[orientation=vertical]/tabs:after:w-0.5 data-selected:after:opacity-100',
        className,
      )}
      {...props}
    />
  )
}

export function TabsPanel({ className, ...props }: Styled<typeof TabsPanelBase>) {
  return <TabsPanelBase className={cn('flex-1 text-sm outline-none', className)} {...props} />
}
