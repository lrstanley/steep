import type { Lane } from '@/lib/lanes'
import type { RecentCast } from '@/lib/recentCasts'
import type { CastEvent, Display, Frame, Screen, Summary } from '@/lib/types'
import type { Axis, View } from '@/lib/view'
import type { Rpc } from '@/lib/workerProtocol'
import { useSyncExternalStore } from 'react'
import wasmUrl from '@/wasm/reel.wasm.gzip?url'
import { toast } from '@/components/ui/toaster'
import { createFrameScheduler, InspectorSession, targetKey } from '@/lib/frameScheduler'
import { buildLanes } from '@/lib/lanes'
import { mouseAt } from '@/lib/mouse'
import { deleteCast, listRecent, readCast, storeCast } from '@/lib/recentCasts'
import { defaultView, readView, writeView } from '@/lib/view'
import { createWorkerClient } from '@/lib/workerClient'

// One inspector per page: its state lives here, and components read the
// parts they show with useInspector, so each renders only when those change.

// Source is where the open cast came from, which the address names: a cast
// kept in this browser, by id, or one fetched from a URL.
type Source = { kind: 'cast', id: string } | { kind: 'url', url: string }

export interface InspectorState {
  // loading is whether a cast is opening, which can begin before reel's
  // module has started, as booted says.
  loading: boolean
  fatal: string
  booted: boolean
  wasmProgress: { loaded: number, total: number }
  fileName: string
  fileSize: number
  summary: Summary | null
  lanes: Lane[]
  cursor: number
  frame: Frame | null
  frameScale: number
  generation: number
  playing: boolean
  speed: number
  hiddenLanes: ReadonlySet<string>
  // laneFilter is the id of the lane the event list shows only, or null.
  laneFilter: string | null
  // playhead is the time in ms the timeline's playhead is at: the playback
  // clock while playing, so it moves smoothly at the playback speed, where a
  // pause left it, and the selected event's time after a seek.
  playhead: number
  axis: Axis
  highlightColor: string | null
  source: Source | null
  // The event list's filters, the timeline's collapsed groups, and the
  // inspector's tab, which the address keeps with the rest of the view.
  listQuery: string
  listTypes: ReadonlySet<string> | null
  failuresOnly: boolean
  collapsedGroups: ReadonlySet<string>
  panelTab: string
  // displayOverrides are the parts drawn around the grid turned on or off
  // against what the cast turns on by default; see displayOf.
  displayOverrides: Record<string, boolean>
  hoverCell: { x: number, y: number } | null
  recent: RecentCast[]
}

let state: InspectorState = {
  loading: false,
  fatal: '',
  booted: false,
  wasmProgress: { loaded: 0, total: 0 },
  fileName: '',
  fileSize: 0,
  summary: null,
  lanes: [],
  cursor: -1,
  frame: null,
  frameScale: 1,
  generation: 0,
  playing: false,
  speed: 1,
  hiddenLanes: new Set(),
  laneFilter: null,
  playhead: 0,
  axis: 'time',
  highlightColor: null,
  source: null,
  listQuery: '',
  listTypes: null,
  failuresOnly: false,
  collapsedGroups: new Set(),
  panelTab: 'event',
  displayOverrides: {},
  hoverCell: null,
  recent: [],
}

type Listener = (next: InspectorState, prev: InspectorState) => void
const listeners = new Set<Listener>()

export function getState() {
  return state
}

export function setState(patch: Partial<InspectorState>) {
  const prev = state
  const next = { ...state, ...patch }
  state = next
  for (const l of listeners)
    l(next, prev)
}

// subscribe calls listener after every change, with the state before it.
export function subscribe(listener: Listener) {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

const reactSubscribe = (onChange: () => void) => subscribe(onChange)

// useInspector returns what select picks from the state, and renders again
// when that changes. select must return the same value while what it reads
// is unchanged, not a new object each time.
export function useInspector<T>(select: (s: InspectorState) => T): T {
  return useSyncExternalStore(reactSubscribe, () => select(state))
}

// displayOf returns the parts drawn around the grid: the cast's defaults with
// the overrides over them, the same object until either changes.
let lastDisplay: { summary: Summary | null, overrides: Record<string, boolean>, display: Readonly<Display> | null } | undefined
export function displayOf(s: InspectorState): Readonly<Display> | null {
  if (lastDisplay?.summary !== s.summary || lastDisplay.overrides !== s.displayOverrides)
    lastDisplay = { summary: s.summary, overrides: s.displayOverrides, display: s.summary && { ...s.summary.display, ...s.displayOverrides } }
  return lastDisplay.display
}

export const currentEvent = (s: InspectorState): CastEvent | undefined => (s.cursor >= 0 ? s.summary?.events[s.cursor] : undefined)
export const booting = (s: InspectorState) => !s.booted && !s.fatal

let session = new InspectorSession(0)

let client: ReturnType<typeof createWorkerClient> | undefined
const rpc: Rpc = (op, args) => client!.rpc(op, args)

// boot starts reel's worker, before anything else asks it for work.
export function boot() {
  client = createWorkerClient(`${import.meta.env.BASE_URL}reel-worker.js`, wasmUrl, {
    ready: () => setState({ booted: true }),
    progress: value => setState({ wasmProgress: value }),
    fatal: (err) => {
      invalidate()
      setState({ fatal: err.message })
    },
  })
  void refreshRecent()
  // Back and Forward change the address to another cast or view.
  window.addEventListener('popstate', () => restore())
  window.addEventListener('focus', refreshRecent)
}

let recentRead = 0
async function refreshRecent() {
  const read = ++recentRead
  const rows = await listRecent().catch(() => [])
  if (read === recentRead)
    setState({ recent: rows })
}

async function remember(name: string, bytes: Uint8Array) {
  try {
    await storeCast(name, bytes)
    await refreshRecent()
  }
  catch (err) {
    toast.warning(`Couldn't keep ${name} in this browser`, { description: (err as Error).message })
  }
}

export async function keepFile(file: File) {
  await remember(file.name, new Uint8Array(await file.arrayBuffer()))
}

export async function forget(id: string) {
  await deleteCast(id).catch(() => {})
  await refreshRecent()
}

// Invalidate before any asynchronous read, including file and network reads.
function invalidate() {
  clearTimeout(urlTimer)
  stop()
  const generation = state.generation + 1
  session = new InspectorSession(generation)
  state.frame?.bitmap.close()
  setState({
    generation,
    frame: null,
    summary: null,
    lanes: [],
    cursor: -1,
    playhead: 0,
    source: null,
    hoverCell: null,
    highlightColor: null,
    loading: false,
  })
  return session
}

function beginOpen() {
  const next = invalidate()
  setState({ loading: true })
  void rpc('unload', [next.generation]).catch(() => {})
  return next
}

interface OpenOptions {
  // at is the event to show; the first by default.
  at?: number
  // view restores a view, such as an address's; a newly opened cast gets
  // the default filters, and keeps the axis, speed, and tab.
  view?: View
  // source is where the cast came from; by default, this browser's store.
  source?: Source
  // restoring is true when the address asked for the cast, so it is not
  // added to the history again.
  restoring?: boolean
}

async function openBytes(active: InspectorSession, name: string, bytes: Uint8Array, opts: OpenOptions = {}) {
  if (session !== active)
    return
  try {
    const frameScale = Math.min(2, Math.max(1, Math.round(window.devicePixelRatio || 1)))
    setState({ frameScale })
    const s = await rpc('load', [active.generation, bytes, frameScale])
    if (session !== active)
      return
    setState({
      lanes: buildLanes(s),
      ...viewPatch(opts.view ?? { ...defaultView(), axis: state.axis, speed: state.speed, tab: state.panelTab }),
      fileName: name,
      fileSize: bytes.length,
      frame: null,
      summary: s,
      loading: false,
      source: opts.source ?? { kind: 'cast', id: name },
    })
    seek(opts.at ?? 0)
    writeUrl(!opts.restoring)
    void remember(name, bytes)
  }
  catch (err) {
    openFailed(active, `Couldn't open ${name}`, err)
  }
}

export async function openFile(file: File) {
  const active = beginOpen()
  try {
    await openBytes(active, file.name, new Uint8Array(await file.arrayBuffer()))
  }
  catch (err) {
    openFailed(active, `Couldn't read ${file.name}`, err)
  }
}

function openFailed(active: InspectorSession, message: string, err: unknown) {
  if (session !== active)
    return
  setState({ loading: false })
  toast.error(message, { description: (err as Error).message })
}

export async function openStored(id: string, opts: OpenOptions = {}) {
  const active = beginOpen()
  try {
    const stored = await readCast(id)
    if (session !== active)
      return
    if (!stored) {
      toast.error(`${id} is no longer stored in this browser`)
      close(opts.restoring)
      return
    }
    await openBytes(active, stored.name, stored.bytes, { ...opts, source: { kind: 'cast', id: stored.name } })
  }
  catch (err) {
    openFailed(active, `Couldn't open ${id}`, err)
  }
}

export async function openUrl(url: string, opts: OpenOptions = {}) {
  const active = beginOpen()
  try {
    const res = await fetch(url)
    if (!res.ok)
      throw new Error(`${res.status} ${res.statusText}`)
    const name = decodeURIComponent(new URL(url, location.href).pathname.split('/').pop() || 'cast')
    await openBytes(active, name, new Uint8Array(await res.arrayBuffer()), { ...opts, source: { kind: 'url', url } })
  }
  catch (err) {
    openFailed(active, `Couldn't fetch ${url}`, err)
  }
}

export function close(restoring = false) {
  const next = invalidate()
  void rpc('unload', [next.generation]).catch(() => {})
  writeUrl(!restoring)
}

// The view and the address. Every setting the view holds is written to the
// address as it changes, so a reload or Back returns to it, and each tab
// keeps its own.
function currentView(): View {
  return {
    q: state.listQuery,
    types: state.listTypes && [...state.listTypes],
    fail: state.failuresOnly,
    lane: state.laneFilter,
    hide: [...state.hiddenLanes],
    collapsed: [...state.collapsedGroups],
    axis: state.axis,
    speed: state.speed,
    tab: state.panelTab,
    display: { ...state.displayOverrides },
  }
}

function viewPatch(v: View): Partial<InspectorState> {
  return {
    listQuery: v.q,
    listTypes: v.types && new Set(v.types),
    failuresOnly: v.fail,
    laneFilter: v.lane,
    hiddenLanes: new Set(v.hide),
    collapsedGroups: new Set(v.collapsed),
    axis: v.axis,
    speed: v.speed,
    panelTab: v.tab,
    displayOverrides: { ...v.display },
  }
}

// Overrides matching the cast's default are omitted from its address.
export function setDisplayPart(key: keyof Display, on: boolean) {
  const next = { ...state.displayOverrides }
  if (on === state.summary?.display[key])
    delete next[key]
  else
    next[key] = on
  setState({ displayOverrides: next })
  renderFrames()
}

export function resetDisplay() {
  setState({ displayOverrides: {} })
  renderFrames()
}

// setScale draws frames at scale from now on, such as to match the size
// the page shows them at, so no more pixels are drawn than are seen.
export function setScale(scale: number) {
  if (!state.summary || scale === state.frameScale)
    return
  setState({ frameScale: scale })
  renderFrames()
}

function urlFor(): string {
  const src = state.source
  if (!src || !state.summary)
    return location.pathname
  const p = new URLSearchParams()
  if (src.kind === 'url')
    p.set('url', src.url)
  else
    p.set('cast', src.id)
  writeView(currentView(), p)
  return `${location.pathname}?${p.toString().replace(/%2C/g, ',').replace(/%3A/g, ':').replace(/%2F/g, '/')}#e=${state.cursor}`
}

let urlTimer: ReturnType<typeof setTimeout> | undefined

// writeUrl writes the address now, as a new history entry when push is set,
// such as for another cast; scheduleUrl writes it shortly, in place, so
// scrubbing doesn't flood the history.
function writeUrl(push = false) {
  clearTimeout(urlTimer)
  const url = urlFor()
  if (url === location.pathname + location.search + location.hash)
    return
  if (push)
    history.pushState(null, '', url)
  else
    history.replaceState(null, '', url)
}

function scheduleUrl() {
  clearTimeout(urlTimer)
  urlTimer = setTimeout(() => writeUrl(), 150)
}

const viewKeys = ['cursor', 'listQuery', 'listTypes', 'failuresOnly', 'laneFilter', 'hiddenLanes', 'collapsedGroups', 'axis', 'speed', 'panelTab', 'displayOverrides'] as const

subscribe((next, prev) => {
  if (next.summary && viewKeys.some(k => next[k] !== prev[k]))
    scheduleUrl()
  // Each event's frame, and the mouse's as it moves between events, which
  // follows the playhead; the scheduler skips those mouseAt leaves the same.
  if (next.cursor !== prev.cursor || (next.playhead !== prev.playhead && displayOf(next)?.mouse))
    renderFrames()
  if (next.speed !== prev.speed && next.playing)
    clock = { at: clock.at + (performance.now() - clock.t0) * prev.speed, t0: performance.now() }
})

// restore opens what the address names, with its view: on load, and when
// Back or Forward changes it.
export async function restore() {
  const p = new URLSearchParams(location.search)
  const m = /^#e=(-?\d+)$/.exec(location.hash)
  const view = readView(p)
  const opts: OpenOptions = { at: m ? Number(m[1]) : undefined, view, restoring: true }
  const url = p.get('url')
  const id = p.get('cast')
  const src = state.source
  const same = src && (url ? src.kind === 'url' && src.url === url : src.kind === 'cast' && src.id === id)
  if (same && state.summary) {
    setState(viewPatch(view))
    renderFrames()
    if (opts.at !== undefined)
      seek(opts.at)
    return
  }
  if (url)
    await openUrl(url, opts)
  else if (id)
    await openStored(id, opts)
  else
    close(true)
}

function frameTarget(index = state.cursor) {
  const display = displayOf(state)
  if (!display)
    return null
  return { generation: session.generation, index, scale: state.frameScale, display }
}

// shownTarget is the frame to show: frameTarget's, with the mouse as of
// the playhead when the display draws it.
function shownTarget() {
  const target = frameTarget()
  if (!target?.display.mouse)
    return target
  return { ...target, at: mouseAt(state.summary?.mouse_spans ?? [], state.playhead) }
}

const scheduler = createFrameScheduler(rpc, shownTarget, (next) => {
  state.frame?.bitmap.close()
  setState({ frame: next })
}, err => toast.error('Replay failed', { description: err.message }))
const renderFrames = scheduler.render

export function cellsAt(i: number): Promise<Screen | undefined> {
  const active = session
  const target = frameTarget(i)
  if (!target)
    return Promise.resolve(undefined)
  const key = targetKey(target)
  if (active.cells?.key !== key) {
    active.cells = { key, screen: rpc('cells', [active.generation, i, { scale: target.scale, display: target.display }]).then((response) => {
      const current = frameTarget(i)
      return session === active && current && targetKey(current) === key ? response.screen : undefined
    }) }
  }
  return active.cells.screen
}

// seek moves to event i. at is a time in ms at or after it to put the
// playhead at, such as where a drag on the timeline is; without it, the
// playhead snaps to the event. While playing, playback carries on from
// there.
export function seek(i: number, at?: number) {
  const s = state.summary
  if (!s)
    return
  const cursor = Math.max(-1, Math.min(s.events.length - 1, Math.round(i)))
  const eventAt = cursor < 0 ? 0 : s.events[cursor]!.at
  if (state.playing)
    rebase(at ?? eventAt)
  setState(state.playing ? { cursor } : { cursor, playhead: at ?? eventAt })
  renderFrames()
}

// indexAt returns the last event at or before t ms, or -1.
export function indexAt(t: number): number {
  const ev = state.summary?.events ?? []
  let lo = 0
  let hi = ev.length - 1
  let ans = -1
  while (lo <= hi) {
    const mid = (lo + hi) >> 1
    if (ev[mid]!.at <= t) {
      ans = mid
      lo = mid + 1
    }
    else {
      hi = mid - 1
    }
  }
  return ans
}

export function step(n: number) {
  seek(state.cursor + n)
}

// jump moves to the next or previous event the predicate accepts.
export function jump(dir: 1 | -1, pred: (e: CastEvent) => boolean) {
  const ev = state.summary?.events ?? []
  for (let i = state.cursor + dir; i >= 0 && i < ev.length; i += dir) {
    if (pred(ev[i]!)) {
      seek(i)
      return true
    }
  }
  return false
}

// Playback walks a clock through the events' times, showing the last event
// due at each animation frame. A seek from elsewhere, or a speed change,
// rebases the clock so playback carries on from there.
let raf = 0
let clock = { at: 0, t0: 0 }

function rebase(at: number) {
  clock = { at, t0: performance.now() }
}

function play() {
  const s = state.summary
  if (!s || s.events.length === 0)
    return
  if (state.cursor >= s.events.length - 1)
    seek(-1)
  // Resume where a pause left the playhead, if it is still past the event
  // shown; any seek since put it on that event.
  const eventAt = state.cursor < 0 ? 0 : s.events[state.cursor]!.at
  const next = s.events[state.cursor + 1]
  const ph = state.playhead
  rebase(ph > eventAt && (!next || ph < next.at) ? ph : eventAt)
  setState({ playing: true })
  const tick = () => {
    if (!state.playing)
      return
    const t = clock.at + (performance.now() - clock.t0) * state.speed
    // The cursor and playhead change together, so a frame drawn for the
    // playhead's mouse is drawn for the event it has reached.
    setState({ playhead: Math.min(t, s.duration), cursor: indexAt(t) })
    if (state.cursor >= s.events.length - 1) {
      stop()
      return
    }
    raf = requestAnimationFrame(tick)
  }
  raf = requestAnimationFrame(tick)
}

function stop() {
  cancelAnimationFrame(raf)
  if (state.playing)
    setState({ playing: false })
}

export function togglePlay() {
  if (state.playing)
    stop()
  else
    play()
}

export async function detail(i: number) {
  const active = session
  if (!active.details.has(i))
    active.details.set(i, rpc('detail', [active.generation, i]))
  const result = await active.details.get(i)!
  return session === active ? result : undefined
}

export function toggleLane(id: string) {
  const s = new Set(state.hiddenLanes)
  if (s.has(id))
    s.delete(id)
  else
    s.add(id)
  setState({ hiddenLanes: s })
}

export function toggleGroup(group: string) {
  const s = new Set(state.collapsedGroups)
  if (s.has(group))
    s.delete(group)
  else
    s.add(group)
  setState({ collapsedGroups: s })
}
