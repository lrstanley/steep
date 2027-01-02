import { useMemo } from 'react'
import { InfoRow, InfoSection } from '@/components/InfoSection'
import { Badge } from '@/components/ui/misc'
import { seek, useInspector } from '@/inspector'
import { formatSource, formatTime } from '@/lib/format'

const fmt = (v: unknown) => (typeof v === 'object' ? JSON.stringify(v) : String(v))

export function RecordingPanel() {
  const summary = useInspector(s => s.summary)!
  const h = summary.header

  // steep records the test's setup and outcome as annotations; show them
  // first, as they say most about why a recording exists.
  const { start, result, failures, effects } = useMemo(() => {
    const find = (kind: string) => summary.events.find(e => e.type === 'annotation' && e.kind === kind)
    return {
      start: find('steep.start'),
      result: find('steep.result'),
      failures: summary.events.filter(e => e.kind === 'steep.failure'),
      effects: summary.events.filter(e => e.kind === 'reel.effect'),
    }
  }, [summary])

  const colors = ([['Foreground', h.fg], ['Background', h.bg], ['Cursor', h.cursor]] as const).filter(([, v]) => v)

  return (
    <div>
      {result && (
        <InfoSection title="Test result">
          <dl>
            <InfoRow label="Test">{String(result.data?.test ?? '')}</InfoRow>
            <InfoRow label="Outcome">
              <Badge variant={result.data?.failed ? 'destructive' : 'secondary'}>
                {result.data?.failed ? `failed, ${result.data?.failures} failure${result.data?.failures === 1 ? '' : 's'}` : 'passed'}
              </Badge>
            </InfoRow>
            <InfoRow label="Duration" mono>{formatTime(Number(result.data?.duration_ms ?? 0))}</InfoRow>
          </dl>
        </InfoSection>
      )}

      {failures.length > 0 && (
        <InfoSection title="Failures" count={failures.length}>
          <ul className="flex flex-col gap-1.5 px-3 pb-1">
            {failures.map(f => (
              <li key={f.i}>
                <button type="button" className="w-full rounded-md border border-destructive/30 bg-destructive/[0.06] px-2.5 py-2 text-left hover:bg-destructive/10" onClick={() => seek(f.i)}>
                  <span className="tabular font-mono text-[11px] text-dim">
                    {`#${f.i} · ${formatTime(f.at)}${f.source ? ` · ${formatSource(f.source)}` : ''}`}
                  </span>
                  <span className="mt-0.5 block overflow-x-auto font-mono text-xs leading-relaxed whitespace-pre scrollbar-thin">{String(f.data?.message ?? '')}</span>
                </button>
              </li>
            ))}
          </ul>
        </InfoSection>
      )}

      {start && (
        <InfoSection title="Harness">
          <dl>
            {Object.entries(start.data ?? {}).map(([k, v]) => <InfoRow key={k} label={k} mono>{fmt(v)}</InfoRow>)}
          </dl>
        </InfoSection>
      )}

      <InfoSection title="Cast header">
        <dl>
          <InfoRow label="Title">{h.title || '–'}</InfoRow>
          <InfoRow label="Size" mono>{`${h.cols}×${h.rows}`}</InfoRow>
          <InfoRow label="Scrollback" mono>{`${h.scrollback} lines`}</InfoRow>
          {!!h.scrollback_bytes && <InfoRow label="Scrollback memory" mono>{h.scrollback_bytes}</InfoRow>}
          <InfoRow label="Skip pristine">{h.skip_pristine ? 'yes' : 'no'}</InfoRow>
          {!!h.cell_width && <InfoRow label="Cell size" mono>{`${h.cell_width}×${h.cell_height} px`}</InfoRow>}
          {!!h.kitty_storage && <InfoRow label="Kitty storage" mono>{h.kitty_storage}</InfoRow>}
          {h.cursor_blink && <InfoRow label="Cursor blink" mono>on</InfoRow>}
          {h.no_grapheme_clusters && <InfoRow label="Grapheme clusters" mono>off</InfoRow>}
          {colors.map(([k, v]) => (
            <InfoRow key={k} label={k} mono>
              <span className="flex items-center gap-1.5">
                <span className="size-3 rounded-[3px] border border-border-strong" style={{ background: v }} />
                {v}
              </span>
            </InfoRow>
          ))}
        </dl>
      </InfoSection>

      {effects.length > 0 && (
        <InfoSection title="Export effects" count={effects.length}>
          <dl>
            {effects.map(e => (
              <InfoRow key={e.i} label={String(e.data?.effect ?? 'effect')} mono>
                {fmt(Object.fromEntries(Object.entries(e.data ?? {}).filter(([k]) => k !== 'effect')))}
              </InfoRow>
            ))}
          </dl>
        </InfoSection>
      )}
    </div>
  )
}
