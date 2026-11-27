import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

export function InfoSection({ title, count, actions, children }: { title: string, count?: number | string, actions?: ReactNode, children?: ReactNode }) {
  return (
    <section className="border-b py-2 last:border-b-0">
      <h3 className="flex items-center gap-2 px-3 pt-1 pb-1.5 text-xs font-medium text-muted-foreground">
        {title}
        {count !== undefined && <span className="tabular font-mono text-[11px] text-dim">{count}</span>}
        <span className="ml-auto flex items-center gap-1">{actions}</span>
      </h3>
      {children}
    </section>
  )
}

export function InfoRow({ label, mono, children }: { label: string, mono?: boolean, children?: ReactNode }) {
  return (
    <div className="grid grid-cols-[112px_1fr] items-baseline gap-3 px-3 py-[5px]">
      <dt className="truncate text-muted-foreground">{label}</dt>
      <dd className={cn('min-w-0 break-words', mono && 'font-mono text-xs')}>{children}</dd>
    </div>
  )
}
