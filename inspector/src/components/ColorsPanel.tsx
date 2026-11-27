import { InfoSection } from '@/components/InfoSection'
import { Button } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { setState, useInspector } from '@/inspector'
import { cn } from '@/lib/utils'

function kind(spec: string) {
  if (spec.startsWith('default-'))
    return 'default'
  if (spec.startsWith('#'))
    return 'rgb'
  return Number(spec) < 16 ? 'ansi' : '256'
}

export function ColorsPanel() {
  const frame = useInspector(s => s.frame)
  const palette = useInspector(s => s.summary?.header.palette)
  const highlight = useInspector(s => s.highlightColor)

  const uses = frame?.colors ?? []
  // Bars scale to the busiest color other than the default, which usually
  // fills most of the screen and would flatten the rest.
  const most = Math.max(1, ...uses.filter(u => !u.spec.startsWith('default-')).map(u => u.fg + u.bg + u.ul))
  const toggle = (spec: string) => setState({ highlightColor: highlight === spec ? null : spec })

  // The 16 base colors as drawn: the program's OSC 4 colors over the cast's.
  const set = frame?.state.palette_set ?? {}
  const base = (palette ?? []).map((hex, i) => ({ i, hex: set[i] ?? hex, changed: i in set }))

  return (
    <div>
      <InfoSection
        title="On screen"
        count={uses.length}
        actions={highlight && (
          <Button variant="ghost" size="xs" onClick={() => setState({ highlightColor: null })}>
            Clear highlight
          </Button>
        )}
      >
        <p className="px-3 pb-2 text-xs text-muted-foreground">
          Cells by the color they set. Pick one to highlight its cells in the frame.
        </p>
        <ul>
          {uses.map((u) => {
            const fg = Math.min(1, u.fg / most)
            return (
              <li key={u.spec}>
                <button
                  type="button"
                  className="grid w-full grid-cols-[18px_128px_1fr] items-center gap-2 px-3 py-1 text-left font-mono text-xs hover:bg-muted aria-pressed:bg-primary/12"
                  aria-pressed={highlight === u.spec}
                  onClick={() => toggle(u.spec)}
                >
                  <span className="size-[18px] rounded-[4px] border border-border-strong" style={{ background: u.hex }} />
                  <span className="flex items-baseline gap-1.5 truncate">
                    {u.spec}
                    {kind(u.spec) !== 'rgb' && <span className="text-[11px] text-muted-foreground">{u.hex}</span>}
                    {kind(u.spec) !== 'default' && <span className="font-sans text-[10.5px] text-dim">{kind(u.spec)}</span>}
                  </span>
                  <span className="flex items-center gap-2">
                    <span className="relative h-1.5 flex-1 overflow-hidden rounded-full bg-muted">
                      <span className="absolute inset-y-0 left-0 rounded-full bg-foreground/50" style={{ width: `${fg * 100}%` }} />
                      <span className="absolute inset-y-0 rounded-full bg-foreground/20" style={{ left: `${fg * 100}%`, width: `${Math.min(1 - fg, u.bg / most) * 100}%` }} />
                    </span>
                    <span className="tabular w-[92px] shrink-0 text-right text-[11px] text-dim" title={`${u.fg} cells of text, ${u.bg} cell backgrounds, ${u.ul} underlines`}>
                      {u.fg}
                      <span className="text-dim/70">fg</span>
                      {' '}
                      {u.bg}
                      <span className="text-dim/70">bg</span>
                      {u.ul > 0 && (
                        <>
                          {' '}
                          {u.ul}
                          <span className="text-dim/70">ul</span>
                        </>
                      )}
                    </span>
                  </span>
                </button>
              </li>
            )
          })}
        </ul>
      </InfoSection>

      <InfoSection title="Base palette">
        <div className="grid grid-cols-8 gap-1.5 px-3 pb-1">
          {base.map(c => (
            <Tooltip key={c.i}>
              <TooltipTrigger
                render={(
                  <button
                    type="button"
                    className="flex flex-col items-center gap-1 rounded-md p-1 hover:bg-muted aria-pressed:bg-primary/12"
                    aria-pressed={highlight === String(c.i)}
                    onClick={() => toggle(String(c.i))}
                  />
                )}
              >
                <span className={cn('h-6 w-full rounded-[4px] border border-border-strong', c.changed && 'ring-1 ring-warning')} style={{ background: c.hex }} />
                <span className="font-mono text-[10px] text-dim">{c.i}</span>
              </TooltipTrigger>
              <TooltipContent className="font-mono">
                {`${c.i} ${c.hex}${c.changed ? ' (set by OSC 4)' : ''}`}
              </TooltipContent>
            </Tooltip>
          ))}
        </div>
      </InfoSection>
    </div>
  )
}
