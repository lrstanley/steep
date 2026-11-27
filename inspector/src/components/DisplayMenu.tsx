import { AppWindowIcon } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Switch } from '@/components/ui/switch'
import { displayOf, resetDisplay, setDisplayPart, useInspector } from '@/inspector'
import { displayParts } from '@/lib/types'

// The parts reel can draw around and over the grid, the mouse included.
// Each starts as the cast calls for, from the sequences it writes; a change
// sticks to this cast's address.
export function DisplayMenu() {
  const summary = useInspector(s => s.summary)
  const display = useInspector(displayOf)
  const changed = displayParts.filter(p => display && display[p.key] !== summary?.display[p.key]).length

  return (
    <Popover>
      <PopoverTrigger render={<Button variant="ghost" size="icon-sm" className="relative ml-0.5" aria-label="Display" title="Display: what is drawn around and over the screen" />}>
        <AppWindowIcon />
        {changed > 0 && <span className="absolute top-1 right-1 size-1.5 rounded-full bg-primary" />}
      </PopoverTrigger>
      <PopoverContent align="start" className="w-80 p-0" aria-label="Display">
        <div className="flex items-center justify-between border-b px-3 py-2">
          <span className="text-xs font-medium text-muted-foreground">Drawn around and over the screen</span>
          {changed > 0 && (
            <Button variant="ghost" size="xs" className="h-5 px-1.5 text-[11px]" onClick={resetDisplay}>
              Reset
            </Button>
          )}
        </div>
        <ul className="py-1">
          {displayParts.map((p) => {
            const reason = summary?.display_reason?.[p.key]
            return (
              <li key={p.key}>
                <label className="flex cursor-pointer items-start gap-3 px-3 py-1.5 hover:bg-muted">
                  <span className="min-w-0 flex-1">
                    <span className="block text-[13px]">{p.label}</span>
                    <span className="block text-[11px] text-dim">
                      {display && display[p.key] !== summary?.display[p.key]
                        ? 'Changed from the cast\'s default'
                        : reason ? `On: the cast ${reason}` : p.about}
                    </span>
                  </span>
                  <Switch className="mt-0.5" checked={display?.[p.key] ?? false} onCheckedChange={on => setDisplayPart(p.key, on)} />
                </label>
              </li>
            )
          })}
        </ul>
      </PopoverContent>
    </Popover>
  )
}
