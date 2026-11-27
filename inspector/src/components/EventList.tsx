import type { CSSProperties } from 'react'
import type { CastEvent, EventType } from '@/lib/types'
import type { Wait } from '@/lib/waits'
import { useVirtualizer } from '@tanstack/react-virtual'
import { ListFilterIcon, SearchIcon, XIcon } from 'lucide-react'
import { memo, useEffect, useMemo, useRef } from 'react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Menu, MenuCheckboxItem, MenuContent, MenuGroup, MenuGroupLabel, MenuSeparator, MenuTrigger } from '@/components/ui/menu'
import { seek, setState, useInspector } from '@/inspector'
import { formatTime } from '@/lib/format'
import { annotationTool, eventColor, laneItems, severity, typeColor, waitColor } from '@/lib/lanes'
import { cn } from '@/lib/utils'

const types: EventType[] = ['output', 'input', 'mark', 'annotation', 'resize', 'focus', 'scroll', 'scrollback', 'theme', 'exit']
const allTypes = new Set<string>(types)
const ROW_H = 26

function matches(e: CastEvent, q: string) {
  return (e.label ?? '').toLowerCase().includes(q)
    || (e.kind ?? '').toLowerCase().includes(q)
    || e.type.includes(q)
    || (e.tags && Object.keys(e.tags).some(t => t.toLowerCase().includes(q)))
}

function binaryIndex(list: CastEvent[], i: number) {
  let lo = 0
  let hi = list.length - 1
  while (lo <= hi) {
    const mid = (lo + hi) >> 1
    const v = list[mid]!.i
    if (v === i)
      return mid
    if (v < i)
      lo = mid + 1
    else hi = mid - 1
  }
  return -1
}

// Each steep wait draws a line down the gutter from its start to its end,
// capped where those annotations are. A side the recording cut off fades
// out at the recording's edge.
function waitSegment(w: Wait, i: number): CSSProperties {
  const color = waitColor(w)
  const fadeIn = w.start === undefined && i === w.from
  const fadeOut = w.end === undefined && i === w.to
  return {
    left: `${4 + w.depth * 5}px`,
    top: i === w.start ? '50%' : '0',
    bottom: i === w.end ? '50%' : '0',
    background: fadeIn || fadeOut ? `linear-gradient(${fadeIn ? 'to bottom' : 'to top'}, transparent, ${color})` : color,
  }
}

// A row renders again only when its event, place or selection changes, so
// moving the cursor redraws two rows. waits are all the recording's.
const Row = memo(({ event, start, selected, gutterW, waits }: { event: CastEvent, start: number, selected: boolean, gutterW: number, waits: Wait[] }) => {
  const tool = annotationTool(event.kind)
  const sev = severity(event)
  const count = Object.values(event.tags ?? {}).reduce((a, b) => a + b, 0)
  const color = eventColor(event)
  const kind = tool ? event.kind!.slice(tool.length + 1) : event.kind
  const style = sev === 'error'
    ? 'bg-destructive/12 border-l-destructive hover:bg-destructive/18'
    : sev === 'warn'
      ? 'bg-warning/10 border-l-warning hover:bg-warning/15'
      : tool === 'steep' ? 'bg-[#c084fc]/[0.05]' : ''
  return (
    <button
      type="button"
      role="option"
      aria-selected={selected}
      className={cn('absolute inset-x-0 flex h-[26px] items-center gap-2 border-l-2 border-transparent pr-2 pl-1.5 text-left text-[12.5px] hover:bg-muted aria-selected:bg-primary/12 aria-selected:text-foreground', style)}
      style={{ transform: `translateY(${start}px)` }}
      onClick={() => seek(event.i)}
    >
      {gutterW > 0 && (
        <span aria-hidden="true" className="relative -my-px shrink-0 self-stretch" style={{ width: `${gutterW}px` }}>
          {waits.filter(w => w.from <= event.i && event.i <= w.to).map(w => (
            <span key={w.from}>
              <span className="absolute w-[1.5px]" style={waitSegment(w, event.i)} title={`wait ${w.id}: ${w.what}, ${w.outcome ?? 'unfinished'}`} />
              {(event.i === w.start || event.i === w.end) && (
                <span className="absolute top-1/2 h-[1.5px] w-[4px] -translate-y-1/2" style={{ left: `${4 + w.depth * 5}px`, background: waitColor(w) }} />
              )}
            </span>
          ))}
        </span>
      )}
      <span className="tabular w-9 shrink-0 text-right font-mono text-[11px] text-dim">{event.i}</span>
      <span className="tabular w-[58px] shrink-0 font-mono text-[11px] text-muted-foreground">{formatTime(event.at)}</span>
      <span className="size-1.5 shrink-0 rounded-full" style={{ background: color }} />
      <span className={cn('w-[62px] shrink-0', tool ? 'font-medium' : 'text-muted-foreground')} style={tool ? { color } : undefined}>{tool ?? event.type}</span>
      <span className={cn('min-w-0 flex-1 truncate font-mono text-[11.5px]', event.type === 'mark' ? 'font-sans text-[12.5px] font-medium' : 'text-foreground/85')}>
        {event.type === 'annotation'
          ? (
              <>
                <span className="text-foreground">{kind}</span>
                {event.label && (
                  <span className="text-muted-foreground">
                    {'\u2002'}
                    {event.label}
                  </span>
                )}
              </>
            )
          : event.label}
      </span>
      {count > 0 && <span className="shrink-0 font-mono text-[10.5px] text-dim">{`${count} seq`}</span>}
    </button>
  )
})

function resetFilters() {
  setState({ listQuery: '', listTypes: null, failuresOnly: false, laneFilter: null })
}

// The filter field and menu, which render only when the filters change, not
// as the cursor moves.
const Toolbar = memo(({ query, present, shown, failuresOnly, filtered, anyFilter }: { query: string, present: { type: EventType, count: number }[], shown: ReadonlySet<string>, failuresOnly: boolean, filtered: boolean, anyFilter: boolean }) => {
  function toggleType(t: EventType, on: boolean) {
    const s = new Set(shown)
    if (on)
      s.add(t)
    else
      s.delete(t)
    setState({ listTypes: types.every(x => s.has(x)) ? null : s })
  }

  return (
    <div className="flex h-10 shrink-0 items-center gap-1.5 border-b px-2">
      <div className="relative flex-1">
        <SearchIcon className="pointer-events-none absolute top-1/2 left-2 size-3.5 -translate-y-1/2 text-dim" />
        <Input
          value={query}
          onValueChange={v => setState({ listQuery: v })}
          placeholder="Filter events"
          aria-label="Filter events"
          className="h-7 border-transparent bg-transparent pl-7 text-[13px] shadow-none focus-visible:border-input dark:bg-transparent"
        />
      </div>
      <Menu>
        <MenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label="Filter by type" className={cn(filtered && 'text-primary')} />}>
          <ListFilterIcon />
        </MenuTrigger>
        <MenuContent align="end" className="w-52">
          <MenuGroup>
            <MenuGroupLabel className="flex items-center justify-between">
              Event types
              <Button variant="ghost" size="xs" className="h-5 px-1.5 text-[11px] font-normal" disabled={!anyFilter} onClick={resetFilters}>
                Reset
              </Button>
            </MenuGroupLabel>
            {present.map(p => (
              <MenuCheckboxItem key={p.type} value={p.type} checked={shown.has(p.type)} onCheckedChange={v => toggleType(p.type, v)}>
                <span className="size-2 rounded-full" style={{ background: typeColor[p.type] }} />
                {p.type}
                <span className="tabular ml-auto font-mono text-xs text-dim">{p.count}</span>
              </MenuCheckboxItem>
            ))}
          </MenuGroup>
          <MenuSeparator />
          <MenuGroup>
            <MenuCheckboxItem value="failures" checked={failuresOnly} onCheckedChange={v => setState({ failuresOnly: v })}>
              Failures and warnings only
            </MenuCheckboxItem>
          </MenuGroup>
        </MenuContent>
      </Menu>
    </div>
  )
})

export function EventList() {
  const generation = useInspector(s => s.generation)
  const summary = useInspector(s => s.summary)
  const lanes = useInspector(s => s.lanes)
  const laneFilter = useInspector(s => s.laneFilter)
  const cursor = useInspector(s => s.cursor)
  const query = useInspector(s => s.listQuery)
  const listTypes = useInspector(s => s.listTypes)
  const failuresOnly = useInspector(s => s.failuresOnly)

  const events = summary?.events
  const filterLane = useMemo(() => lanes.find(l => l.id === laneFilter), [lanes, laneFilter])
  // shown are the types the list shows; a null filter shows them all.
  const shown = listTypes ?? allTypes

  const present = useMemo(() => {
    const counts = new Map<EventType, number>()
    for (const e of events ?? [])
      counts.set(e.type, (counts.get(e.type) ?? 0) + 1)
    return types.filter(t => counts.has(t)).map(t => ({ type: t, count: counts.get(t)! }))
  }, [events])

  const rows = useMemo(() => {
    const q = query.trim().toLowerCase()
    const all = events ?? []
    const lane = filterLane && new Set(laneItems(filterLane).map(it => it.i))
    if (!q && listTypes === null && !failuresOnly && !lane)
      return all
    return all.filter(e => shown.has(e.type) && (!failuresOnly || severity(e)) && (!lane || lane.has(e.i)) && (!q || matches(e, q)))
  }, [events, query, listTypes, shown, failuresOnly, filterLane])

  const filtered = rows.length !== (events?.length ?? 0)
  const anyFilter = !!query || listTypes !== null || failuresOnly || !!laneFilter

  const scroller = useRef<HTMLDivElement>(null)
  const virtualizer = useVirtualizer({
    count: rows.length,
    getScrollElement: () => scroller.current,
    estimateSize: () => ROW_H,
    overscan: 12,
  })

  // Keep the selected event in view as the cursor moves elsewhere. Rows are
  // all one height, so this needs only where the list is scrolled to and its
  // height, which the virtualizer keeps, and scrolls only when the row is out
  // of view, in the next frame, when the page is laid out anyway: scrolling
  // now would lay it out twice.
  const latestRows = useRef(rows)
  latestRows.current = rows
  useEffect(() => {
    const raf = requestAnimationFrame(() => {
      const el = scroller.current
      const at = binaryIndex(latestRows.current, cursor)
      if (!el || at < 0)
        return
      const top = at * ROW_H
      const from = virtualizer.scrollOffset ?? el.scrollTop
      const height = virtualizer.scrollRect?.height ?? el.clientHeight
      if (top < from)
        el.scrollTop = top
      else if (top + ROW_H > from + height)
        el.scrollTop = top + ROW_H - height
    })
    return () => cancelAnimationFrame(raf)
  }, [cursor, generation, virtualizer])

  const waits = useMemo(() => lanes.find(l => l.kind === 'waits')?.waits ?? [], [lanes])
  const gutterW = useMemo(() => (waits.length ? 6 + 5 * Math.max(1, ...waits.map(w => w.depth + 1)) : 0), [waits])

  return (
    <div className="flex h-full flex-col">
      <Toolbar query={query} present={present} shown={shown} failuresOnly={failuresOnly} filtered={filtered} anyFilter={anyFilter} />

      {filterLane && (
        <div className="flex h-8 shrink-0 items-center gap-2 border-b bg-primary/8 px-3 text-xs">
          <span className="text-muted-foreground">Lane</span>
          <span className="size-2 rounded-[2px]" style={{ background: filterLane.color }} />
          <span className="min-w-0 truncate font-mono text-foreground">
            {filterLane.group === 'steep' || filterLane.group === 'reel' ? `${filterLane.group}.` : ''}
            {filterLane.label}
          </span>
          <Button variant="ghost" size="icon-xs" className="ml-auto" aria-label="Show all lanes" onClick={() => setState({ laneFilter: null })}>
            <XIcon />
          </Button>
        </div>
      )}

      <div ref={scroller} className="min-h-0 flex-1 overflow-y-auto scrollbar-thin" role="listbox" aria-label="Events">
        <div style={{ height: `${virtualizer.getTotalSize()}px` }} className="relative">
          {virtualizer.getVirtualItems().map((item) => {
            const event = rows[item.index]!
            return (
              <Row
                key={event.i}
                event={event}
                start={item.start}
                selected={event.i === cursor}
                gutterW={gutterW}
                waits={waits}
              />
            )
          })}
        </div>
        {rows.length === 0 && <p className="px-4 py-8 text-center text-xs text-muted-foreground">No events match.</p>}
      </div>
      <div className="flex h-7 shrink-0 items-center border-t px-2.5 text-[11px] text-dim">
        <span className="tabular">
          {filtered ? `${rows.length.toLocaleString()} of ` : ''}
          {events?.length.toLocaleString()}
          {' '}
          events
        </span>
      </div>
    </div>
  )
}
