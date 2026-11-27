import type { MouseEvent as ReactMouseEvent } from 'react'
import type { Lane, LaneItem } from '@/lib/lanes'
import type { Row, SceneRow, Viewport } from '@/lib/timelineGeometry'
import type { CastEvent } from '@/lib/types'
import type { Wait } from '@/lib/waits'
import { MaximizeIcon, MinusIcon, PlusIcon } from 'lucide-react'
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { TimelineLanes } from '@/components/TimelineLanes'
import { Button } from '@/components/ui/button'
import { Kbd, KbdGroup } from '@/components/ui/misc'
import { Separator } from '@/components/ui/separator'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { useElementSize } from '@/hooks'
import { getState, indexAt, seek, setState, subscribe, toggleGroup, useInspector } from '@/inspector'
import { formatSource, formatTime } from '@/lib/format'
import { laneGroups, laneItems } from '@/lib/lanes'
import { hitMarker, LABEL_W, PAD, PAD_END, playheadUnit, rowHeight, RULER_H, sceneRows, seekAt, unitAt as toUnit, unitOf as eventUnit, xAt } from '@/lib/timelineGeometry'
import { drawTimeline, drawTimelineHead } from '@/lib/timelinePaint'
import { cn } from '@/lib/utils'

interface Hover { x: number, y: number, ev: CastEvent, lane: Lane, item: LaneItem, wait?: Wait }

const noEvents: CastEvent[] = []

// The timeline draws on two canvases. The lanes are drawn again when what
// they show changes; head, over them, has the playhead and hover line, which
// move far more often, and follows the cursor and playhead outside React, so
// playback never renders this component.
export function Timeline() {
  const summary = useInspector(s => s.summary)
  const lanes = useInspector(s => s.lanes)
  const hiddenLanes = useInspector(s => s.hiddenLanes)
  const laneFilter = useInspector(s => s.laneFilter)
  const axis = useInspector(s => s.axis)
  const collapsed = useInspector(s => s.collapsedGroups)

  const scroller = useRef<HTMLDivElement>(null)
  const canvas = useRef<HTMLCanvasElement>(null)
  const head = useRef<HTMLCanvasElement>(null)
  const { width: viewW, height: viewH } = useElementSize(scroller)
  const scroll = useRef({ x: 0, y: 0 })

  const events = summary?.events ?? noEvents

  // The x axis is time, or event index for recordings whose events bunch up,
  // such as a test that writes many frames in the same millisecond.
  const span = axis === 'time' ? Math.max(1, summary?.duration ?? 1) : Math.max(1, events.length)
  const [zoom, setZoom] = useState(1)
  const fitZoom = Math.max(1e-6, (viewW - LABEL_W - PAD - PAD_END) / span)
  const contentW = LABEL_W + PAD + PAD_END + span * zoom

  const rows = useMemo<Row[]>(() => {
    const out: Row[] = []
    for (const g of laneGroups) {
      const ls = lanes.filter(l => l.group === g && !hiddenLanes.has(l.id))
      if (ls.length === 0)
        continue
      out.push({ kind: 'group', group: g, count: ls.length })
      if (!collapsed.has(g))
        out.push(...ls.map(lane => ({ kind: 'lane' as const, lane })))
    }
    return out
  }, [lanes, hiddenLanes, collapsed])
  const contentH = RULER_H + rows.reduce((h, r) => h + rowHeight(r), 0) + 8

  // Marks and failures draw a faint rule through every lane, for context.
  const marks = useMemo(() => events.filter(e => e.type === 'mark'), [events])
  const failures = useMemo(() => lanes.flatMap(l => laneItems(l).filter(it => it.severity === 'error')).map(it => events[it.i]!), [lanes, events])

  const [hover, setHover] = useState<Hover | null>(null)
  // overLabel is true over the lane names, which filter the event list.
  const [overLabel, setOverLabel] = useState(false)
  useEffect(() => setHover(null), [summary])

  // m is what the drawing and pointer handlers below read, as of the last render.
  const m = useRef({ events, rows, axis, zoom, viewW, viewH, marks, failures, laneFilter, collapsed, hover, summary, fitZoom })
  m.current = { events, rows, axis, zoom, viewW, viewH, marks, failures, laneFilter, collapsed, hover, summary, fitZoom }

  const viewport = (): Viewport => ({ axis: m.current.axis, zoom: m.current.zoom, scrollX: scroll.current.x })
  const xOf = (ev: CastEvent) => xAt(eventUnit(ev, m.current.axis), viewport())
  const unitAt = (x: number) => toUnit(x, viewport())
  const playheadX = () => {
    const { cursor, playhead } = getState()
    return xAt(playheadUnit(m.current.events, cursor, playhead, m.current.axis), viewport())
  }

  const sceneCache = useRef<{ key: unknown[], scene: SceneRow[] } | null>(null)
  function scene(): SceneRow[] {
    const c = m.current
    const key = [c.rows, c.events, c.axis, c.zoom, scroll.current.x, scroll.current.y, c.viewW, c.viewH]
    const cached = sceneCache.current
    if (cached && cached.key.every((v, i) => v === key[i]))
      return cached.scene
    const s = sceneRows(c.rows, c.events, viewport(), scroll.current.y, c.viewW, c.viewH)
    sceneCache.current = { key, scene: s }
    return s
  }

  const requested = useRef({ lanes: false, head: false })
  function redraw() {
    if (requested.current.lanes)
      return
    requested.current.lanes = true
    requestAnimationFrame(() => {
      requested.current.lanes = false
      const c = m.current
      if (canvas.current && c.summary)
        drawTimeline(canvas.current, { width: c.viewW, height: c.viewH, view: viewport(), scene: scene(), marks: c.marks, failures: c.failures, laneFilter: c.laneFilter, collapsed: c.collapsed })
    })
  }
  function redrawHead() {
    if (requested.current.head)
      return
    requested.current.head = true
    requestAnimationFrame(() => {
      requested.current.head = false
      const c = m.current
      if (head.current && c.summary)
        drawTimelineHead(head.current, c.viewW, c.viewH, playheadX(), c.hover ? xOf(c.hover.ev) : undefined)
    })
  }

  useEffect(redraw, [summary, lanes, zoom, viewW, viewH, rows, axis, laneFilter, collapsed])
  useEffect(redrawHead, [summary, zoom, viewW, viewH, hover, axis])
  useEffect(() => {
    void document.fonts?.ready.then(() => {
      redraw()
      redrawHead()
    })
  }, [])

  // pendingLeft is where to scroll once a new zoom has been laid out.
  const pendingLeft = useRef<number | null>(null)
  function applyZoom(z: number, left: number) {
    if (z === m.current.zoom) {
      scroller.current!.scrollLeft = Math.max(0, left)
      onScroll()
      return
    }
    pendingLeft.current = left
    setZoom(z)
  }
  useLayoutEffect(() => {
    if (pendingLeft.current === null || !scroller.current)
      return
    scroller.current.scrollLeft = Math.max(0, pendingLeft.current)
    pendingLeft.current = null
    onScroll()
  }, [zoom])

  function fit() {
    applyZoom(m.current.fitZoom, 0)
  }

  useEffect(fit, [summary, axis])
  // Stay fitted while fitted, as panels resize.
  const lastW = useRef(0)
  useEffect(() => {
    const old = lastW.current
    lastW.current = viewW
    if (!old || Math.abs(m.current.zoom - (old - LABEL_W - PAD - PAD_END) / span) < 1e-9)
      setZoom(fitZoom)
  }, [viewW])

  function onScroll() {
    const s = scroller.current!
    if (s.scrollLeft === scroll.current.x && s.scrollTop === scroll.current.y)
      return
    scroll.current = { x: s.scrollLeft, y: s.scrollTop }
    redraw()
    redrawHead()
  }

  const dragging = useRef(false)

  // Keep the playhead in view as it moves; while playing, follow the
  // playhead itself, which moves between events.
  useEffect(() => subscribe((next, prev) => {
    const s = scroller.current
    if (next.cursor !== prev.cursor) {
      redrawHead()
      const ev = m.current.events[next.cursor]
      if (ev && s && !dragging.current) {
        const x = xOf(ev)
        if (x < LABEL_W + PAD || x > m.current.viewW - PAD)
          s.scrollLeft = Math.max(0, eventUnit(ev, m.current.axis) * m.current.zoom - (m.current.viewW - LABEL_W) / 2)
      }
    }
    if (next.playhead !== prev.playhead) {
      redrawHead()
      if (next.playing && s && !dragging.current) {
        const x = playheadX()
        if (x < LABEL_W + PAD || x > m.current.viewW - PAD)
          s.scrollLeft = Math.max(0, x + scroll.current.x - LABEL_W - PAD - (m.current.viewW - LABEL_W) / 4)
      }
    }
  }), [])

  function zoomAt(factor: number, px: number) {
    const u = unitAt(px)
    const z = Math.min(Math.max(m.current.zoom * factor, m.current.fitZoom * 0.5), 400 / (m.current.axis === 'time' ? 1 : 0.05))
    applyZoom(z, u * z - (px - LABEL_W - PAD))
  }

  // React listens for wheel events passively, so ctrl+scroll is caught here
  // to keep the browser from zooming the page.
  const wheel = useRef<(e: WheelEvent) => void>(() => {})
  wheel.current = (e: WheelEvent) => {
    if (!(e.ctrlKey || e.metaKey))
      return
    e.preventDefault()
    const r = scroller.current!.getBoundingClientRect()
    zoomAt(Math.exp(-e.deltaY * 0.0025), Math.max(LABEL_W, e.clientX - r.left))
  }
  useEffect(() => {
    const s = scroller.current!
    const on = (e: WheelEvent) => wheel.current(e)
    s.addEventListener('wheel', on, { passive: false })
    return () => s.removeEventListener('wheel', on)
  }, [])

  function rowAt(y: number) {
    return scene().find(row => y >= row.top && y < row.top + row.height)?.row
  }

  function hitItem(x: number, y: number) {
    const marker = hitMarker(scene(), x, y)
    return marker && { lane: marker.lane, item: marker.item, wait: marker.kind === 'wait' ? marker.wait : undefined }
  }

  // seekToX moves the playhead to x, between events if that is where x is,
  // and shows the last event at or before it. On the event axis, x between two
  // events' slots is the matching time between theirs.
  function seekToX(x: number) {
    const u = Math.max(0, unitAt(Math.max(LABEL_W, x)))
    if (m.current.axis === 'time') {
      seek(indexAt(u), Math.min(u, m.current.summary?.duration ?? u))
      return
    }
    const target = seekAt(u, m.current.events)
    seek(target.index, target.time)
  }

  function local(e: { clientX: number, clientY: number }) {
    const r = scroller.current!.getBoundingClientRect()
    return { x: e.clientX - r.left, y: e.clientY - r.top }
  }

  function onDown(e: ReactMouseEvent) {
    if (e.button !== 0)
      return
    const { x, y } = local(e)
    if (x < LABEL_W) {
      const row = y >= RULER_H ? rowAt(y) : undefined
      if (row?.kind === 'lane')
        setState({ laneFilter: getState().laneFilter === row.lane.id ? null : row.lane.id })
      else if (row?.kind === 'group')
        toggleGroup(row.group)
      return
    }
    const hit = hitItem(x, y)
    if (hit) {
      seek(hit.item.i)
      return
    }
    dragging.current = true
    seekToX(x)
    const move = (ev: MouseEvent) => seekToX(local(ev).x)
    const up = () => {
      dragging.current = false
      window.removeEventListener('mousemove', move)
      window.removeEventListener('mouseup', up)
    }
    window.addEventListener('mousemove', move)
    window.addEventListener('mouseup', up)
  }

  function onMove(e: ReactMouseEvent) {
    if (dragging.current)
      return
    const { x, y } = local(e)
    setOverLabel(x < LABEL_W && y >= RULER_H)
    const hit = hitItem(x, y)
    setHover(hit ? { x, y, ev: m.current.events[hit.item.i]!, ...hit } : null)
  }

  let tooltip = null
  if (hover) {
    const ev = hover.ev
    const place = { left: Math.max(0, Math.min(hover.x + 12, viewW - 300)), top: hover.y + 36 + 14 }
    if (hover.wait) {
      const wt = hover.wait
      const cut = [wt.start === undefined && 'started before the recording', wt.end === undefined && 'no end in the recording'].filter(Boolean).join(', ')
      tooltip = { what: `wait ${wt.id}`, detail: `${wt.what} · ${wt.outcome ?? 'unfinished'} · ${formatTime(wt.toAt - wt.fromAt)}`, source: cut, at: formatTime(wt.fromAt), i: wt.start ?? wt.from, ...place }
    }
    else {
      const what = ev.type === 'annotation' ? ev.kind : ev.type
      const detail = hover.lane.group === 'Sequences' ? `${hover.item.weight} × ${hover.lane.label}` : ev.label ?? ''
      const source = ev.source && hover.lane.group !== 'Sequences' ? formatSource(ev.source) : ''
      tooltip = { what, detail, source, at: formatTime(ev.at), i: ev.i, ...place }
    }
  }

  const zoomLabel = `${Math.round((zoom / fitZoom) * 100)}%`

  return (
    <div className="relative flex h-full flex-col">
      <div className="flex h-9 shrink-0 items-center gap-2 border-b px-2">
        <span className="pl-1 text-xs font-medium text-muted-foreground">Timeline</span>
        <ToggleGroup value={[axis]} onValueChange={v => v[0] && setState({ axis: v[0] as typeof axis })} deselectable={false} className="ml-2" aria-label="Axis">
          <ToggleGroupItem value="time" className="h-6 px-2 text-xs">Time</ToggleGroupItem>
          <ToggleGroupItem value="index" className="h-6 px-2 text-xs">Events</ToggleGroupItem>
        </ToggleGroup>

        <div className="ml-auto flex items-center gap-1">
          <TimelineLanes />
          <Separator orientation="vertical" className="mx-1 h-4" />
          <Tooltip>
            <TooltipTrigger render={<Button variant="ghost" size="icon-xs" aria-label="Zoom out" onClick={() => zoomAt(1 / 1.6, (viewW + LABEL_W) / 2)} />}>
              <MinusIcon />
            </TooltipTrigger>
            <TooltipContent className="flex items-center gap-2">
              Zoom out
              <KbdGroup>
                <Kbd>Ctrl</Kbd>
                <Kbd>Scroll</Kbd>
              </KbdGroup>
            </TooltipContent>
          </Tooltip>
          <span className="tabular w-12 text-center font-mono text-[11px] text-muted-foreground">{zoomLabel}</span>
          <Tooltip>
            <TooltipTrigger render={<Button variant="ghost" size="icon-xs" aria-label="Zoom in" onClick={() => zoomAt(1.6, (viewW + LABEL_W) / 2)} />}>
              <PlusIcon />
            </TooltipTrigger>
            <TooltipContent className="flex items-center gap-2">
              Zoom in
              <KbdGroup>
                <Kbd>Ctrl</Kbd>
                <Kbd>Scroll</Kbd>
              </KbdGroup>
            </TooltipContent>
          </Tooltip>
          <Tooltip>
            <TooltipTrigger render={<Button variant="ghost" size="icon-xs" aria-label="Fit to width" onClick={fit} />}>
              <MaximizeIcon />
            </TooltipTrigger>
            <TooltipContent>Fit to width</TooltipContent>
          </Tooltip>
        </div>
      </div>

      <div
        ref={scroller}
        className="relative min-h-0 flex-1 overflow-auto scrollbar-thin select-none"
        onScroll={onScroll}
        onMouseDown={onDown}
        onMouseMove={onMove}
        onMouseLeave={() => setHover(null)}
      >
        <div className="sticky top-0 left-0 size-0">
          <canvas ref={canvas} className={cn('absolute top-0 left-0', hover || overLabel ? 'cursor-pointer' : 'cursor-col-resize')} />
          <canvas ref={head} className="pointer-events-none absolute top-0 left-0" />
        </div>
        <div style={{ width: `${contentW}px`, height: `${contentH}px` }} />
      </div>

      {tooltip && (
        <div
          className="pointer-events-none absolute z-40 max-w-[300px] rounded-md border border-border-strong bg-popover px-2.5 py-1.5 shadow-lg"
          style={{ left: `${tooltip.left}px`, top: `${tooltip.top}px` }}
        >
          <p className="flex items-baseline gap-2 text-xs">
            <span className="font-medium">{tooltip.what}</span>
            <span className="tabular ml-auto font-mono text-[11px] text-dim">{`#${tooltip.i} · ${tooltip.at}`}</span>
          </p>
          {tooltip.detail && <p className="mt-0.5 truncate font-mono text-[11px] text-muted-foreground">{tooltip.detail}</p>}
          {tooltip.source && <p className="mt-0.5 truncate font-mono text-[11px] text-dim">{tooltip.source}</p>}
        </div>
      )}
    </div>
  )
}
