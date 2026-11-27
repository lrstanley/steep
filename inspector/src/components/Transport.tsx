import type { LucideIcon } from 'lucide-react'
import { memo } from 'react'
import { ChevronFirstIcon, ChevronLastIcon, ChevronLeftIcon, ChevronRightIcon, FlagIcon, PauseIcon, PlayIcon, TriangleAlertIcon } from 'lucide-react'
import { DisplayMenu } from '@/components/DisplayMenu'
import { Button } from '@/components/ui/button'
import { Kbd, KbdGroup } from '@/components/ui/misc'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { getState, jump, seek, setState, step, togglePlay, useInspector } from '@/inspector'
import { formatTime } from '@/lib/format'
import { severity } from '@/lib/lanes'

const speeds = ['0.05', '0.25', '0.5', '1', '2', '4'].map(s => ({ value: s, label: `${s}×` }))

interface Control { icon: LucideIcon, label: string, keys: string[], run: () => unknown }

const last = () => (getState().summary?.events.length ?? 0) - 1

const before: Control[] = [
  { icon: ChevronFirstIcon, label: 'Before the first event', keys: ['Home'], run: () => seek(-1) },
  { icon: FlagIcon, label: 'Previous mark', keys: ['⇧', '←'], run: () => jump(-1, e => e.type === 'mark') },
  { icon: TriangleAlertIcon, label: 'Previous failure or warning', keys: ['Alt', '←'], run: () => jump(-1, e => !!severity(e)) },
  { icon: ChevronLeftIcon, label: 'Previous event', keys: ['←'], run: () => step(-1) },
]
const after: Control[] = [
  { icon: ChevronRightIcon, label: 'Next event', keys: ['→'], run: () => step(1) },
  { icon: TriangleAlertIcon, label: 'Next failure or warning', keys: ['Alt', '→'], run: () => jump(1, e => !!severity(e)) },
  { icon: FlagIcon, label: 'Next mark', keys: ['⇧', '→'], run: () => jump(1, e => e.type === 'mark') },
  { icon: ChevronLastIcon, label: 'Last event', keys: ['End'], run: () => seek(last()) },
]

function ControlButton({ c }: { c: Control }) {
  const Icon = c.icon
  return (
    <Tooltip>
      <TooltipTrigger render={<Button variant="ghost" size="icon-sm" aria-label={c.label} onClick={() => void c.run()} />}>
        <Icon />
      </TooltipTrigger>
      <TooltipContent className="flex items-center gap-2">
        {c.label}
        <KbdGroup>{c.keys.map(k => <Kbd key={k}>{k}</Kbd>)}</KbdGroup>
      </TooltipContent>
    </Tooltip>
  )
}

function PlayButton() {
  const playing = useInspector(s => s.playing)
  return (
    <Tooltip>
      <TooltipTrigger render={<Button size="icon-sm" aria-label={playing ? 'Pause' : 'Play'} onClick={togglePlay} />}>
        {playing ? <PauseIcon /> : <PlayIcon />}
      </TooltipTrigger>
      <TooltipContent className="flex items-center gap-2">
        {playing ? 'Pause' : 'Play in real time'}
        <Kbd>Space</Kbd>
      </TooltipContent>
    </Tooltip>
  )
}

function SpeedSelect() {
  const speed = useInspector(s => s.speed)
  return (
    <Select items={speeds} value={String(speed)} onValueChange={v => v && setState({ speed: Number(v) })}>
      <SelectTrigger className="ml-1 h-7 w-[80px] font-mono text-xs" aria-label="Playback speed">
        <SelectValue />
      </SelectTrigger>
      <SelectContent className="p-1">
        {speeds.map(s => (
          <SelectItem key={s.value} value={s.value} className="font-mono text-xs">{s.label}</SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

// The clock and the event shown, which change every frame while playing, so
// they render apart from the controls.
function Position() {
  const playhead = useInspector(s => s.playhead)
  const duration = useInspector(s => s.summary?.duration ?? 0)
  const cursor = useInspector(s => s.cursor)
  const lastEvent = useInspector(s => (s.summary?.events.length ?? 0) - 1)
  return (
    <div className="tabular ml-auto flex items-baseline gap-3 pr-1 font-mono text-xs whitespace-nowrap">
      <span className="text-muted-foreground">
        <span className="text-foreground">{formatTime(playhead)}</span>
        {' '}
        /
        {' '}
        {formatTime(duration)}
      </span>
      <span className="text-dim">
        #
        <span className="text-muted-foreground">{cursor}</span>
        {' '}
        /
        {' '}
        {lastEvent}
      </span>
    </div>
  )
}

// The controls render once; the parts that change read the state themselves.
export const Transport = memo(() => {
  return (
    <div className="flex h-10 shrink-0 items-center gap-1 border-b px-2">
      {before.map(c => <ControlButton key={c.label} c={c} />)}
      <PlayButton />
      {after.map(c => <ControlButton key={c.label} c={c} />)}
      <SpeedSelect />
      <DisplayMenu />
      <Position />
    </div>
  )
})
