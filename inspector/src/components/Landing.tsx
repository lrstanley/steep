import { FileUpIcon, FlaskConicalIcon, HistoryIcon, XIcon } from 'lucide-react'
import { useRef } from 'react'
import { FilePicker } from '@/components/FilePicker'
import { Button } from '@/components/ui/button'
import { Alert, AlertDescription, AlertTitle, Spinner } from '@/components/ui/misc'
import { forget, openStored, openUrl, useInspector } from '@/inspector'
import { formatBytes } from '@/lib/format'
import { cn } from '@/lib/utils'

const samples = [
  { file: 'showcase.cast', title: 'Showcase', about: 'A steep test of a full dashboard: live charts, theme fades, deploys, program status, and every message.' },
  { file: 'failing-wait.cast', title: 'Failing wait', about: 'A steep test whose Wait("Atlantis") times out.' },
  { file: 'table-navigation.cast', title: 'Table navigation', about: 'A passing steep test that moves through a table with the arrow keys.' },
]

function openSample(file: string) {
  void openUrl(`${import.meta.env.BASE_URL}samples/${file}`)
}

const rtf = new Intl.RelativeTimeFormat('en', { numeric: 'auto' })
function ago(t: number) {
  const mins = Math.round((t - Date.now()) / 60_000)
  if (Math.abs(mins) < 60)
    return rtf.format(mins, 'minute')
  const hours = Math.round(mins / 60)
  if (Math.abs(hours) < 24)
    return rtf.format(hours, 'hour')
  return rtf.format(Math.round(hours / 24), 'day')
}

export function Landing({ className }: { className?: string }) {
  const loading = useInspector(s => s.loading)
  const fatal = useInspector(s => s.fatal)
  const recent = useInspector(s => s.recent)
  const picker = useRef<HTMLInputElement>(null)

  return (
    <main className={cn('overflow-y-auto scrollbar-thin', className)}>
      <div className="mx-auto flex max-w-2xl flex-col gap-10 px-6 py-16">
        <section className="flex flex-col gap-3">
          <h1 className="text-3xl font-semibold tracking-tight text-balance">
            Replay a terminal recording, one event at a time.
          </h1>
          <p className="max-w-xl text-[15px] leading-relaxed text-muted-foreground">
            Open a
            {' '}
            <code className="font-mono text-[13px] text-foreground">.cast</code>
            {' '}
            file from reel or a steep test.
            The inspector decodes it with reel itself, compiled to WebAssembly, so every frame is drawn
            exactly as an export draws it. Files never leave your browser.
          </p>
        </section>

        {fatal && (
          <Alert>
            <AlertTitle>reel failed to start</AlertTitle>
            <AlertDescription>{fatal}</AlertDescription>
          </Alert>
        )}

        <button
          type="button"
          className="group flex flex-col items-center gap-3 rounded-xl border border-dashed border-border-strong bg-card px-6 py-12 text-center transition-colors hover:border-primary/60 hover:bg-primary/[0.03] focus-visible:outline-2 focus-visible:outline-ring disabled:opacity-60"
          disabled={loading}
          onClick={() => picker.current?.click()}
        >
          <span className="flex size-10 items-center justify-center rounded-lg border bg-muted text-muted-foreground group-hover:text-foreground">
            {loading ? <Spinner /> : <FileUpIcon className="size-5" />}
          </span>
          <span className="text-sm font-medium">{loading ? 'Replaying…' : 'Drop a .cast file, or choose one'}</span>
          <span className="text-xs text-muted-foreground">asciicast v2 or v3, with reel's annotations if it has them</span>
        </button>
        <FilePicker ref={picker} />

        <section className="flex flex-col gap-2">
          <h2 className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
            <FlaskConicalIcon className="size-3.5" />
            Samples
          </h2>
          <div className="grid gap-2 sm:grid-cols-3">
            {samples.map(s => (
              <button
                key={s.file}
                type="button"
                className="flex flex-col gap-1 rounded-lg border bg-card px-3.5 py-3 text-left transition-colors hover:border-border-strong hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring"
                disabled={loading}
                onClick={() => openSample(s.file)}
              >
                <span className="font-medium">{s.title}</span>
                <span className="text-xs leading-snug text-muted-foreground">{s.about}</span>
              </button>
            ))}
          </div>
        </section>

        {recent.length > 0 && (
          <section className="flex flex-col gap-2">
            <h2 className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
              <HistoryIcon className="size-3.5" />
              Recently opened
            </h2>
            <ul className="flex flex-col overflow-hidden rounded-lg border bg-card">
              {recent.map(r => (
                <li key={r.id} className="group flex items-center gap-3 border-b px-3.5 last:border-b-0 hover:bg-muted">
                  <button type="button" className="flex min-w-0 flex-1 items-center gap-3 py-2.5 text-left" disabled={loading} onClick={() => void openStored(r.id)}>
                    <span className="truncate font-medium">{r.name}</span>
                    <span className="tabular ml-auto shrink-0 font-mono text-xs text-dim">{formatBytes(r.size)}</span>
                    <span className="w-24 shrink-0 text-right text-xs text-muted-foreground">{ago(r.opened)}</span>
                  </button>
                  <Button variant="ghost" size="icon-xs" className="opacity-0 group-hover:opacity-100 focus-visible:opacity-100" aria-label={`Forget ${r.name}`} onClick={() => void forget(r.id)}>
                    <XIcon />
                  </Button>
                </li>
              ))}
            </ul>
          </section>
        )}

        <section className="flex flex-col gap-2 border-t pt-6">
          <h2 className="text-xs font-medium text-muted-foreground">Recording a cast</h2>
          <p className="text-xs leading-relaxed text-muted-foreground">
            Any steep test writes one without changes. With
            {' '}
            <code className="font-mono">failure</code>
            , only failing tests do:
          </p>
          <pre className="overflow-x-auto rounded-md border bg-card px-3 py-2 font-mono text-xs text-foreground scrollbar-thin">{`STEEP_EXPORT_MODE=failure STEEP_EXPORT='{name}.cast' go test -artifacts ./...`}</pre>
          <p className="text-xs leading-relaxed text-muted-foreground">
            Link straight to one with
            {' '}
            <code className="font-mono">?url=https://…/test.cast</code>
            {' '}
            if the host allows cross-origin requests.
          </p>
        </section>
      </div>
    </main>
  )
}
