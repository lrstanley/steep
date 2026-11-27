import type { CastEvent, EventDetail as Detail, Token } from '@/lib/types'
import { ChevronRightIcon } from 'lucide-react'
import { memo, useCallback, useEffect, useMemo, useState } from 'react'
import { InfoRow, InfoSection } from '@/components/InfoSection'
import { Button } from '@/components/ui/button'
import { Badge, Kbd, Skeleton } from '@/components/ui/misc'
import { Switch } from '@/components/ui/switch'
import { currentEvent, detail, useInspector } from '@/inspector'
import { formatBytes, formatSource, formatTime, shortFunc } from '@/lib/format'
import { eventColor, groupColor, severity } from '@/lib/lanes'
import { cn } from '@/lib/utils'

const TokenRow = memo(({ t, n, open, onToggle }: { t: Token, n: number, open: boolean, onToggle: (n: number) => void }) => {
  const fields = !!t.f?.length
  const content = (
    <>
      <span className={cn('flex min-w-0 items-center gap-1', t.g === 'text' ? 'text-dim' : 'text-foreground')} title={t.d}>
        <span className="truncate">{t.n ?? 'text'}</span>
        {fields && <ChevronRightIcon className={cn('size-3 shrink-0 text-dim transition-transform', open && 'rotate-90')} />}
      </span>
      <span className="min-w-0">
        <span className={cn('break-all', t.g === 'text' ? 'text-foreground/80' : 'text-muted-foreground')}>{t.r}</span>
        {t.continues && <span className="block font-sans text-[11px] text-dim">continues in later output</span>}
        {t.d && <span className="block font-sans text-[11px] text-dim">{t.d}</span>}
      </span>
    </>
  )
  const className = cn('grid w-full grid-cols-[88px_1fr] gap-2 px-3 py-[3px] text-left hover:bg-muted', fields && 'cursor-pointer')
  return (
    <li className="border-l-2" style={{ borderLeftColor: groupColor[t.g] ?? 'transparent' }}>
      {fields
        ? <button type="button" aria-expanded={open} className={className} onClick={() => onToggle(n)}>{content}</button>
        : <div className={className}>{content}</div>}
      {open && (
        <dl className="mx-3 mb-1.5 ml-[100px] grid grid-cols-[minmax(0,auto)_1fr] gap-x-3 gap-y-0.5 rounded-md border bg-card px-2.5 py-1.5">
          {t.f!.map((f, k) => (
            <div key={k} className="contents">
              <dt className="truncate text-dim">{f.k}</dt>
              <dd className="break-all text-foreground">{f.v}</dd>
            </div>
          ))}
        </dl>
      )}
    </li>
  )
})

// The tokens and bytes of an output or input event. Each event, playing or
// not, gets its own, by its key, so its details, how many tokens are shown and
// which are broken out into their fields start afresh.
function Details({ event, playing, showText, setShowText }: { event: CastEvent, playing: boolean, showText: boolean, setShowText: (on: boolean) => void }) {
  const [d, setD] = useState<Detail | null>(null)
  const [limit, setLimit] = useState(400)
  // open holds the tokens broken out into their fields, by their index.
  const [open, setOpen] = useState<ReadonlySet<number>>(() => new Set())

  // While playing, an event's tokens are fetched once it has been shown for a
  // moment, so playback does not wait on rendering hundreds of rows per frame.
  useEffect(() => {
    let canceled = false
    const load = async () => {
      const got = await detail(event.i).catch(() => undefined)
      if (!canceled)
        setD(got ?? null)
    }
    const pending = playing ? setTimeout(load, 250) : undefined
    if (!playing)
      void load()
    return () => {
      canceled = true
      clearTimeout(pending)
    }
  }, [event, playing])

  const toggle = useCallback((n: number) => setOpen((open) => {
    const s = new Set(open)
    if (!s.delete(n))
      s.add(n)
    return s
  }), [])

  const tokens = useMemo(() => (d?.tokens ?? []).map((t, n) => ({ t, n })).filter(({ t }) => showText || t.g !== 'text'), [d, showText])

  return (
    <>
      {event.type === 'output' && (
        <InfoSection
          title="Tokens"
          count={d?.tokens?.length}
          actions={(
            <label className="flex items-center gap-1.5 text-[11px] font-normal">
              <Switch checked={showText} onCheckedChange={setShowText} className="scale-75" />
              text
            </label>
          )}
        >
          {!d
            ? (
                <div className="px-3 pb-2">
                  <Skeleton className="h-24 w-full" />
                </div>
              )
            : (
                <ol className="font-mono text-xs">
                  {tokens.slice(0, limit).map(({ t, n }) => (
                    // Tokens have no identity but their place in the event's bytes.
                    <TokenRow key={n} t={t} n={n} open={open.has(n)} onToggle={toggle} />
                  ))}
                </ol>
              )}
          {tokens.length > limit && (
            <div className="px-3 pt-2">
              <Button variant="outline" size="xs" onClick={() => setLimit(limit + 1000)}>
                {`Show ${Math.min(1000, tokens.length - limit)} more of ${tokens.length - limit}`}
              </Button>
            </div>
          )}
        </InfoSection>
      )}

      {d?.raw && (
        <InfoSection title="Bytes" count={event.size}>
          <pre className="max-h-80 overflow-auto px-3 pb-2 font-mono text-xs leading-relaxed break-all whitespace-pre-wrap text-muted-foreground scrollbar-thin">{d.raw}</pre>
        </InfoSection>
      )}
    </>
  )
}

export function EventDetail() {
  const generation = useInspector(s => s.generation)
  const cursor = useInspector(s => s.cursor)
  const playing = useInspector(s => s.playing)
  const current = useInspector(currentEvent)
  const prev = useInspector(s => (s.cursor > 0 ? s.summary?.events[s.cursor - 1] : undefined))
  const [showText, setShowText] = useState(true)

  if (!current) {
    return (
      <div className="px-4 py-10 text-center text-xs text-muted-foreground">
        Before the first event. Step forward with
        {' '}
        <Kbd>→</Kbd>
        {' '}
        or pick an event.
      </div>
    )
  }

  const sev = severity(current)
  // Annotation fields, with strings shown as text so messages keep their
  // line breaks, and everything else as JSON.
  const fields = Object.entries(current.data ?? {}).map(([k, v]) => ({ k, text: typeof v === 'string', v: typeof v === 'string' ? v : JSON.stringify(v, null, 2) }))
  const tagList = Object.entries(current.tags ?? {}).sort((a, b) => b[1] - a[1])

  return (
    <div>
      <div className="flex flex-col gap-2 border-b px-3 py-3">
        <div className="flex items-center gap-2">
          <span className="size-2 rounded-full" style={{ background: eventColor(current) }} />
          <span className="font-medium">{current.type === 'annotation' ? current.kind : current.type}</span>
          {sev === 'error' && <Badge variant="destructive">failure</Badge>}
          {sev === 'warn' && <Badge variant="outline" className="border-warning/40 text-warning">warning</Badge>}
          <span className="tabular ml-auto font-mono text-xs text-dim">
            #
            {current.i}
          </span>
        </div>
        <dl className="tabular flex flex-wrap gap-x-4 gap-y-1 font-mono text-xs text-muted-foreground">
          <div>
            <dt className="inline text-dim">at </dt>
            <dd className="inline text-foreground">{formatTime(current.at)}</dd>
          </div>
          {prev && (
            <div>
              <dt className="inline text-dim">after prev</dt>
              {' '}
              <dd className="inline">{`+${(current.at - prev.at).toFixed(0)}ms`}</dd>
            </div>
          )}
          {current.size !== undefined && (
            <div>
              <dt className="inline text-dim">size</dt>
              {' '}
              <dd className="inline">{formatBytes(current.size)}</dd>
            </div>
          )}
        </dl>
        {current.type !== 'output' && current.type !== 'annotation' && current.label && (
          <p className="font-mono text-xs break-words">{current.label}</p>
        )}
        {current.source && (
          <p className="font-mono text-xs break-all" title={current.source.func}>
            <span className="text-dim">source </span>
            {formatSource(current.source)}
            {current.source.func && <span className="block text-muted-foreground">{shortFunc(current.source.func)}</span>}
          </p>
        )}
      </div>

      {current.type === 'annotation' && (
        <InfoSection title="Fields" count={fields.length}>
          <dl>
            {fields.map(f => (
              <InfoRow key={f.k} label={f.k} mono>
                <pre className={cn('font-mono text-xs leading-relaxed break-words whitespace-pre-wrap', f.text ? 'text-foreground' : 'text-muted-foreground')}>{f.v}</pre>
              </InfoRow>
            ))}
          </dl>
        </InfoSection>
      )}

      {current.type === 'output' && tagList.length > 0 && (
        <InfoSection title="Sequences" count={tagList.reduce((n, [, c]) => n + c, 0)}>
          <div className="flex flex-wrap gap-1 px-3 pb-1">
            {tagList.map(([tag, n]) => (
              <Badge key={tag} variant="outline" className="gap-1.5 font-mono text-[11px] font-normal">
                {tag}
                <span className="text-dim">{n}</span>
              </Badge>
            ))}
          </div>
        </InfoSection>
      )}

      {(current.type === 'output' || current.type === 'input') && (
        <Details key={`${generation}:${cursor}:${playing}`} event={current} playing={playing} showText={showText} setShowText={setShowText} />
      )}
    </div>
  )
}
