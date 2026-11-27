import type { MouseEvent as ReactMouseEvent } from 'react'
import type { Frame, Screen, ScreenCell } from '@/lib/types'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Transport } from '@/components/Transport'
import { Skeleton, Spinner } from '@/components/ui/misc'
import { useElementSize } from '@/hooks'
import { cellsAt, displayOf, getState, setScale, setState, useInspector } from '@/inspector'
import { attrList, formatTime, underlineNames } from '@/lib/format'
import { cn } from '@/lib/utils'

type Cell = { x: number, y: number }
type Zoom = { factor: number, base: number } | null

function cellSpecs(cell: ScreenCell | null | undefined) {
  const s = cell?.style
  return {
    fg: s?.fg || 'default-fg',
    bg: s?.bg || 'default-bg',
    ul: s?.underline_color || '',
  }
}

const codepoints = (s: string) => [...s].map(ch => `U+${ch.codePointAt(0)!.toString(16).toUpperCase().padStart(4, '0')}`).join(' ')

export function FrameView() {
  const generation = useInspector(s => s.generation)
  const frame = useInspector(s => s.frame)
  const frameScale = useInspector(s => s.frameScale)
  const cursor = useInspector(s => s.cursor)
  const hoverCell = useInspector(s => s.hoverCell)
  const highlight = useInspector(s => s.highlightColor)
  const chrome = useInspector(s => !!displayOf(s)?.chrome)

  const view = useRef<HTMLCanvasElement>(null)
  const overlay = useRef<HTMLCanvasElement>(null)
  const area = useRef<HTMLDivElement>(null)
  const box = useRef<HTMLDivElement>(null)
  const { width: areaW } = useElementSize(area)

  const shownEvent = (frame?.state.applied ?? 0) - 1

  // natural is the frame's size in CSS pixels at 100%, which changes a little
  // with the scale it is drawn at, as reel rounds cells to whole pixels.
  const fs = frame?.scale ?? frameScale
  const natural = frame?.width && frame.height ? { w: frame.width / fs, h: frame.height / fs } : null

  // zoom, set with ctrl+scroll, shows the frame at factor times base, its
  // natural width when zooming began, so drawing it again at another scale
  // does not resize it. Without it, the frame shrinks to fit its panel.
  const [zoom, setZoom] = useState<Zoom>(null)
  const shownW = zoom ? zoom.factor * zoom.base : Math.min(natural?.w ?? 0, areaW - 48)
  const [pinned, setPinned] = useState<Cell | null>(null)
  // fetched holds the cells of the frame they were fetched for, which are
  // only used while that frame is shown.
  const [fetched, setFetched] = useState<{ frame: Frame, screen: Screen | null } | null>(null)
  const cells = fetched && fetched.frame === frame ? fetched.screen : null

  useEffect(() => {
    setZoom(null)
    setPinned(null)
  }, [generation])

  // Frames are drawn at the scale they are shown at, the device's pixel ratio
  // times the zoom, in steps of a quarter rounded up so text stays sharp, and
  // at most about 16 megapixels. Drawing more pixels than are shown costs time
  // in both reel and the browser. As a frame's size is not quite in proportion
  // to its scale, the scale stays while it is close enough, or two scales could
  // each ask for the other.
  let drawScale: number | null = null
  if (frame?.width && frame.height && areaW) {
    const want = fs * shownW * (window.devicePixelRatio || 1) / frame.width
    if (fs >= want * 0.98 && fs <= want * 1.25) {
      drawScale = fs
    }
    else {
      const budget = Math.floor(fs * Math.sqrt(4096 * 4096 / (frame.width * frame.height)) * 4) / 4
      drawScale = Math.max(0.5, Math.min(budget, Math.ceil(want * 4) / 4))
    }
  }
  useEffect(() => {
    const t = setTimeout(() => {
      if (drawScale && drawScale !== getState().frameScale)
        setScale(drawScale)
    }, 150)
    return () => clearTimeout(t)
  }, [drawScale])

  // zoomTo shows the frame at z, keeping the point under (x, y) in place,
  // once the frame is laid out at its new size.
  const anchor = useRef<{ fx: number, fy: number, x: number, y: number } | null>(null)
  function zoomTo(z: Zoom, x?: number, y?: number) {
    const b = box.current
    if (!b)
      return
    const r = b.getBoundingClientRect()
    x ??= r.left + r.width / 2
    y ??= r.top + r.height / 2
    anchor.current = { fx: (x - r.left) / r.width, fy: (y - r.top) / r.height, x, y }
    setZoom(z)
  }
  useLayoutEffect(() => {
    const a = area.current
    const b = box.current
    const at = anchor.current
    if (!a || !b || !at)
      return
    anchor.current = null
    const n = b.getBoundingClientRect()
    a.scrollLeft += n.left + at.fx * n.width - at.x
    a.scrollTop += n.top + at.fy * n.height - at.y
  }, [zoom])

  // React listens for wheel events passively, so ctrl+scroll is caught here
  // to keep the browser from zooming the page.
  const wheel = useRef<(e: WheelEvent) => void>(() => {})
  wheel.current = (e: WheelEvent) => {
    if (!(e.ctrlKey || e.metaKey) || !natural)
      return
    e.preventDefault()
    const base = zoom?.base ?? natural.w
    const now = shownW / base
    const factor = Math.min(8, Math.max(Math.min(0.25, now), now * Math.exp(-e.deltaY * 0.0025)))
    zoomTo({ factor, base }, e.clientX, e.clientY)
  }
  useEffect(() => {
    const a = area.current!
    const on = (e: WheelEvent) => wheel.current(e)
    a.addEventListener('wheel', on, { passive: false })
    return () => a.removeEventListener('wheel', on)
  }, [])

  // The cells, which frames leave out, are fetched only to inspect a cell or
  // highlight a color, for the event the frame shows.
  const needCells = !!(hoverCell || pinned || highlight)
  useEffect(() => {
    if (!needCells || !frame)
      return
    let canceled = false
    void cellsAt(frame.state.applied - 1).catch(() => undefined).then((screen) => {
      if (!canceled)
        setFetched({ frame, screen: screen ?? null })
    })
    return () => {
      canceled = true
    }
  }, [frame, needCells])

  // Draw each frame's pixels as reel rendered them; the overlay marks the
  // hovered cell and the cells using the highlighted color.
  useLayoutEffect(() => drawFrame(view.current, frame), [frame])
  const overlayDrawn = useRef(false)
  useLayoutEffect(() => {
    overlayDrawn.current = drawOverlay(overlay.current, frame, { highlight, pinned, hover: hoverCell, cells, scale: frameScale, drawn: overlayDrawn.current })
  }, [frame, highlight, pinned, hoverCell, cells, frameScale])

  function cellAt(e: ReactMouseEvent): Cell | null {
    const c = view.current
    if (!frame || !c)
      return null
    const r = c.getBoundingClientRect()
    const px = (e.clientX - r.left) * (c.width / r.width)
    const py = (e.clientY - r.top) * (c.height / r.height)
    const x = Math.floor((px - frame.layout.x) / frame.layout.cell_w)
    const y = Math.floor((py - frame.layout.y) / frame.layout.cell_h)
    if (x < 0 || y < 0 || x >= frame.cols || y >= frame.rows)
      return null
    return { x, y }
  }

  function onMove(e: ReactMouseEvent) {
    const c = cellAt(e)
    const h = getState().hoverCell
    if (c?.x !== h?.x || c?.y !== h?.y)
      setState({ hoverCell: c })
  }

  function onClick(e: ReactMouseEvent) {
    const c = cellAt(e)
    setPinned(c && (c.x !== pinned?.x || c.y !== pinned?.y) ? c : null)
  }

  const inspectedCell = hoverCell ?? pinned
  let inspected = null
  if (inspectedCell && frame) {
    const cell = cells?.cells[inspectedCell.y]?.[inspectedCell.x]
    const s = cellSpecs(cell)
    const resolve = (spec: string) => frame.colors.find(u => u.spec === spec)?.hex
    inspected = {
      ...inspectedCell,
      content: cell?.content ?? '',
      width: cell?.width ?? 1,
      fg: s.fg,
      fgHex: resolve(s.fg) ?? frame.state.fg,
      bg: s.bg,
      bgHex: resolve(s.bg) ?? frame.state.bg,
      attrs: attrList(cell?.style?.attrs),
      underline: cell?.style?.underline ? underlineNames[cell.style.underline] : '',
      link: cell?.link?.url ?? '',
    }
  }

  const cssSize = natural ? { width: `${zoom ? shownW : natural.w}px`, aspectRatio: `${natural.w} / ${natural.h}` } : {}

  return (
    <div className="flex h-full flex-col">
      <Transport />

      <div ref={area} className="relative min-h-0 flex-1 overflow-auto scrollbar-thin bg-[radial-gradient(rgb(255_255_255/0.06)_1px,transparent_1px)] [background-size:16px_16px]">
        {/* Zoomed, the frame can be wider than the panel, so this grows with it to scroll to both edges. */}
        <div className={cn('flex min-h-full min-w-full items-center justify-center p-6', zoom !== null && 'w-max')}>
          {!frame && <Skeleton className="aspect-[16/10] w-[640px] max-w-full" />}
          <div
            ref={box}
            className={cn('relative shrink-0', !frame && 'hidden', zoom === null && 'max-w-full', chrome ? 'drop-shadow-[0_16px_32px_rgb(0_0_0/0.6)]' : 'shadow-[0_0_0_1px_rgb(255_255_255/0.08),0_24px_60px_-20px_rgb(0_0_0/0.8)]')}
            style={cssSize}
          >
            <canvas ref={view} className="block size-full" />
            <canvas
              ref={overlay}
              className="absolute inset-0 size-full cursor-crosshair"
              onMouseMove={onMove}
              onMouseLeave={() => setState({ hoverCell: null })}
              onClick={onClick}
            />
          </div>
        </div>
      </div>

      <div className="flex h-7 shrink-0 items-center gap-3 overflow-hidden border-t px-3 font-mono text-[11px] text-muted-foreground">
        {inspected
          ? (
              <>
                <span className="tabular text-foreground">
                  <span className="text-dim">row</span>
                  {` ${inspected.y} `}
                  <span className="text-dim">col</span>
                  {` ${inspected.x}`}
                </span>
                <span className="text-foreground">{`“${inspected.content || ' '}”`}</span>
                {inspected.content && <span className="text-dim">{`${codepoints(inspected.content)}${inspected.width > 1 ? ` w${inspected.width}` : ''}`}</span>}
                <span className="flex items-center gap-1">
                  fg
                  <span className="size-2.5 rounded-[2px] border border-border-strong" style={{ background: inspected.fgHex }} />
                  {inspected.fg}
                </span>
                <span className="flex items-center gap-1">
                  bg
                  <span className="size-2.5 rounded-[2px] border border-border-strong" style={{ background: inspected.bgHex }} />
                  {inspected.bg}
                </span>
                {inspected.attrs.length > 0 && <span>{inspected.attrs.join(' ')}</span>}
                {inspected.underline && <span>{`underline ${inspected.underline}`}</span>}
                {inspected.link && <span className="truncate text-primary">{inspected.link}</span>}
              </>
            )
          : (
              <>
                {frame && (
                  <>
                    <span className="tabular">{shownEvent < 0 ? 'Before the first event' : `After event ${shownEvent}`}</span>
                    <span className="tabular">{formatTime(frame.state.at)}</span>
                  </>
                )}
                {shownEvent !== cursor && <Spinner className="size-3" />}
                {frame && <span className="tabular">{`${frame.cols}×${frame.rows}`}</span>}
                {frame?.state.alt_screen && <span>alt screen</span>}
                <span className="ml-auto font-sans text-dim">Hover a cell to inspect it, click to pin, ctrl+scroll to zoom</span>
              </>
            )}
        {zoom !== null && (
          <button
            type="button"
            className={cn('tabular shrink-0 rounded px-1 text-foreground hover:bg-muted', inspected && 'ml-auto')}
            title="Fit to the panel"
            onClick={() => zoomTo(null)}
          >
            {`${Math.round(zoom.factor * 100)}%`}
          </button>
        )}
      </div>
    </div>
  )
}

function drawFrame(c: HTMLCanvasElement | null, f: Frame | null) {
  if (!f?.bitmap || !c || !f.width || !f.height)
    return
  if (c.width !== f.width || c.height !== f.height) {
    c.width = f.width
    c.height = f.height
  }
  const ctx = c.getContext('2d')!
  // Rounded corners leave pixels transparent, so clear what was there.
  ctx.clearRect(0, 0, c.width, c.height)
  ctx.drawImage(f.bitmap, 0, 0)
}

// drawOverlay marks the cells using the highlighted color, the pinned cell
// and the hovered one, and returns whether it drew anything, which the next
// call clears.
function drawOverlay(o: HTMLCanvasElement | null, f: Frame | null, m: { highlight: string | null, pinned: Cell | null, hover: Cell | null, cells: Screen | null, scale: number, drawn: boolean }): boolean {
  if (!o || !f?.width || !f.height)
    return m.drawn
  if (o.width !== f.width || o.height !== f.height) {
    o.width = f.width
    o.height = f.height
    m.drawn = false
  }
  const ctx = o.getContext('2d')!
  if (!m.highlight && !m.pinned && !m.hover && !m.drawn)
    return false
  ctx.clearRect(0, 0, o.width, o.height)
  let drawn = false
  const { x: gx, y: gy, cell_w: cw, cell_h: ch } = f.layout
  if (m.highlight && m.cells) {
    drawn = true
    ctx.fillStyle = 'rgba(0,0,0,0.55)'
    ctx.fillRect(gx, gy, f.cols * cw, f.rows * ch)
    ctx.globalCompositeOperation = 'destination-out'
    m.cells.cells.forEach((row, y) => row.forEach((cell, x) => {
      const s = cellSpecs(cell)
      const hasText = !!cell?.content && cell.content !== ' '
      if ((hasText && s.fg === m.highlight) || s.bg === m.highlight || s.ul === m.highlight)
        ctx.fillRect(gx + x * cw, gy + y * ch, cw * Math.max(1, cell?.width ?? 1), ch)
    }))
    ctx.globalCompositeOperation = 'source-over'
  }
  for (const [c, color] of [[m.pinned, '#3b6ef6'], [m.hover, 'rgba(255,255,255,0.85)']] as const) {
    if (!c)
      continue
    drawn = true
    ctx.strokeStyle = color
    ctx.lineWidth = m.scale
    ctx.strokeRect(gx + c.x * cw + 0.5, gy + c.y * ch + 0.5, cw - 1, ch - 1)
  }
  return drawn
}
