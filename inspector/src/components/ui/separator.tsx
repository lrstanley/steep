import type { Styled } from '@/lib/utils'
import { Separator as SeparatorBase } from '@ui-sdk/react/separator'
import { cn } from '@/lib/utils'

export function Separator({ className, orientation = 'horizontal', decorative = true, ...props }: Styled<typeof SeparatorBase>) {
  return <SeparatorBase orientation={orientation} decorative={decorative} className={cn('bg-border shrink-0 data-[orientation=horizontal]:h-px data-[orientation=horizontal]:w-full data-[orientation=vertical]:w-px data-[orientation=vertical]:self-stretch', className)} {...props} />
}
