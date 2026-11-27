import { InfoRow, InfoSection } from '@/components/InfoSection'
import { Skeleton } from '@/components/ui/misc'
import { useInspector } from '@/inspector'
import { cursorShapes } from '@/lib/format'
import { cn } from '@/lib/utils'

const yesNo = (v: boolean | undefined) => (v ? 'yes' : 'no')

function Swatch({ color }: { color: string }) {
  return (
    <span className="flex items-center gap-1.5">
      <span className="size-3 rounded-[3px] border border-border-strong" style={{ background: color }} />
      {color}
    </span>
  )
}

export function StatePanel() {
  const frame = useInspector(s => s.frame)
  const st = frame?.state
  if (!frame || !st) {
    return (
      <div className="p-3">
        <Skeleton className="h-40 w-full" />
      </div>
    )
  }
  return (
    <div>
      <InfoSection title="Screen">
        <dl>
          <InfoRow label="Title"><span className={cn(!st.title && 'text-dim')}>{st.title || 'none'}</span></InfoRow>
          {st.working_directory && <InfoRow label="Directory" mono>{st.working_directory}</InfoRow>}
          <InfoRow label="Size" mono>{`${frame.cols}×${frame.rows}`}</InfoRow>
          <InfoRow label="Alt screen">{yesNo(st.alt_screen)}</InfoRow>
          <InfoRow label="Focused">{yesNo(st.focused)}</InfoRow>
          <InfoRow label="Reverse video">{yesNo(st.reverse_colors)}</InfoRow>
          <InfoRow label="Scrollback" mono>{`${st.scrollback_len} rows${st.scrollback_offset ? `, scrolled up ${st.scrollback_offset}` : ''}`}</InfoRow>
          <InfoRow label="Generation" mono>{st.generation}</InfoRow>
        </dl>
      </InfoSection>

      <InfoSection title="Cursor">
        <dl>
          <InfoRow label="Position" mono>{`${st.cursor.X}, ${st.cursor.Y}`}</InfoRow>
          <InfoRow label="Visible">{yesNo(st.cursor.Visible)}</InfoRow>
          <InfoRow label="Shape">{`${cursorShapes[st.cursor.Shape] ?? st.cursor.Shape}${st.cursor.Blink ? ', blinking' : ''}`}</InfoRow>
          <InfoRow label="Color" mono>
            <span className="flex items-center gap-1.5">
              {st.cursor_color && <span className="size-3 rounded-[3px] border border-border-strong" style={{ background: st.cursor_color }} />}
              {st.cursor_color || 'renderer default'}
            </span>
          </InfoRow>
        </dl>
      </InfoSection>

      <InfoSection title="Defaults">
        <dl>
          <InfoRow label="Foreground" mono><Swatch color={st.fg} /></InfoRow>
          <InfoRow label="Background" mono><Swatch color={st.bg} /></InfoRow>
        </dl>
      </InfoSection>

      <InfoSection title="Signals">
        <dl>
          <InfoRow label="Progress" mono><span className={cn(!st.progress && 'text-dim')}>{st.progress || 'none'}</span></InfoRow>
          <InfoRow label="Bells" mono>{st.bells}</InfoRow>
          <InfoRow label="Prompt" mono><span className={cn(!st.prompt && 'text-dim')}>{st.prompt || 'none'}</span></InfoRow>
          {st.clipboard && <InfoRow label="Clipboard" mono>{st.clipboard}</InfoRow>}
        </dl>
      </InfoSection>

      {!!st.prompt_marks?.length && (
        <InfoSection title="Prompt marks" count={st.prompt_marks.length}>
          <dl>
            {st.prompt_marks.map((m, n) => (
              <InfoRow key={n} label={`row ${m.Row}`} mono>
                {m.Ended ? (m.HasExitCode ? `exit ${m.ExitCode}` : 'ended') : 'running'}
              </InfoRow>
            ))}
          </dl>
        </InfoSection>
      )}

      {!!st.notifications?.length && (
        <InfoSection title="Notifications" count={st.notifications.length}>
          <ul className="flex flex-col gap-1 px-3 pb-1">
            {st.notifications.map((n, k) => (
              <li key={k} className="rounded-md border bg-card px-2.5 py-1.5">
                <p className="font-medium">{n.Title || 'Untitled'}</p>
                <p className="text-xs text-muted-foreground">{n.Body}</p>
              </li>
            ))}
          </ul>
        </InfoSection>
      )}

      {!!st.program_status?.length && (
        <InfoSection title="Program status" count={st.program_status.length}>
          <dl>
            {st.program_status.map((p, k) => (
              <InfoRow key={k} label={p.id || 'root'} mono>
                {`${p.state}${p.kind ? ` · ${p.kind}` : ''}${p.progress !== undefined ? ` · ${p.progress}%` : ''}`}
                {(p.title || p.message) && <span className="block font-sans text-muted-foreground">{[p.app, p.title, p.message].filter(Boolean).join(' — ')}</span>}
              </InfoRow>
            ))}
          </dl>
        </InfoSection>
      )}

      {st.palette_set && (
        <InfoSection title="Palette set by the program" count={Object.keys(st.palette_set).length}>
          <div className="flex flex-wrap gap-1.5 px-3 pb-1">
            {Object.entries(st.palette_set).map(([idx, hex]) => (
              <span key={idx} className="flex items-center gap-1.5 rounded-md border px-1.5 py-0.5 font-mono text-[11px]">
                <span className="size-3 rounded-[3px]" style={{ background: hex }} />
                {`${idx} ${hex}`}
              </span>
            ))}
          </div>
        </InfoSection>
      )}
    </div>
  )
}
