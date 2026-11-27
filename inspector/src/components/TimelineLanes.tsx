import type { LaneGroup } from '@/lib/lanes'
import { SlidersHorizontalIcon } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { getState, setState, toggleLane, useInspector } from '@/inspector'
import { laneCount, laneGroups } from '@/lib/lanes'
import { cn } from '@/lib/utils'

function setGroup(g: LaneGroup, on: boolean) {
  const { lanes, hiddenLanes } = getState()
  const s = new Set(hiddenLanes)
  for (const l of lanes.filter(l => l.group === g)) {
    if (on)
      s.delete(l.id)
    else
      s.add(l.id)
  }
  setState({ hiddenLanes: s })
}

export function TimelineLanes() {
  const lanes = useInspector(s => s.lanes)
  const hidden = useInspector(s => s.hiddenLanes)
  const byGroup = laneGroups.map(g => ({ group: g, lanes: lanes.filter(l => l.group === g) })).filter(g => g.lanes.length)

  return (
    <Popover>
      <PopoverTrigger render={<Button variant="ghost" size="sm" className="h-6 text-xs" />}>
        <SlidersHorizontalIcon data-icon="inline-start" />
        Lanes
        {hidden.size > 0 && <span className="tabular font-mono text-dim">{`${lanes.length - hidden.size}/${lanes.length}`}</span>}
      </PopoverTrigger>
      <PopoverContent align="end" className="max-h-[60vh] w-72 overflow-y-auto p-0 scrollbar-thin" aria-label="Lanes">
        {byGroup.map(g => (
          <div key={g.group} className="border-b py-1.5 last:border-b-0">
            <div className="flex items-center justify-between px-3 py-1">
              <span className="text-xs font-medium text-muted-foreground">{g.group}</span>
              <span className="flex gap-1">
                <Button variant="ghost" size="xs" className="h-5 px-1.5 text-[11px]" onClick={() => setGroup(g.group, true)}>All</Button>
                <Button variant="ghost" size="xs" className="h-5 px-1.5 text-[11px]" onClick={() => setGroup(g.group, false)}>None</Button>
              </span>
            </div>
            {g.lanes.map(l => (
              <label key={l.id} className="flex cursor-pointer items-center gap-2 px-3 py-1 hover:bg-muted">
                <Checkbox checked={!hidden.has(l.id)} onCheckedChange={() => toggleLane(l.id)} />
                <span className="size-2 rounded-[2px]" style={{ background: l.color }} />
                <span className={cn('truncate', l.group !== 'Events' && 'font-mono text-xs')}>{l.label}</span>
                <span className="tabular ml-auto font-mono text-[11px] text-dim">{laneCount(l)}</span>
              </label>
            ))}
          </div>
        ))}
      </PopoverContent>
    </Popover>
  )
}
