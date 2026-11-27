import { FolderOpenIcon, XIcon } from 'lucide-react'
import { useRef } from 'react'
import { FilePicker } from '@/components/FilePicker'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/misc'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { booting, close, useInspector } from '@/inspector'
import { formatBytes, formatTime } from '@/lib/format'

function Progress() {
  const { loaded, total } = useInspector(s => s.wasmProgress)
  if (!loaded)
    return null
  return total ? `${Math.round((loaded / total) * 100)}%` : formatBytes(loaded)
}

export function TopBar() {
  const summary = useInspector(s => s.summary)
  const fileName = useInspector(s => s.fileName)
  const fileSize = useInspector(s => s.fileSize)
  const loading = useInspector(s => s.loading)
  const isBooting = useInspector(booting)
  const picker = useRef<HTMLInputElement>(null)

  const facts = summary
    ? [
        { label: 'Size', value: `${summary.header.cols}×${summary.header.rows}` },
        { label: 'Length', value: formatTime(summary.duration) },
        { label: 'Events', value: summary.events.length.toLocaleString() },
        { label: 'File', value: formatBytes(fileSize) },
      ]
    : []

  return (
    <header className="flex h-11 shrink-0 items-center gap-3 border-b bg-background px-3">
      <a
        href="./"
        className="flex items-center gap-2 pr-1"
        onClick={(e) => {
          e.preventDefault()
          close()
        }}
      >
        <img src={`${import.meta.env.BASE_URL}favicon.svg`} alt="" className="size-5" />
        <span className="text-[13px] font-semibold tracking-tight">reel</span>
        <span className="text-[13px] text-muted-foreground">inspector</span>
      </a>

      {summary && (
        <>
          <span className="text-border-strong">/</span>
          <span className="max-w-72 truncate font-medium" title={fileName}>{fileName}</span>
          {summary.header.title && summary.header.title !== fileName && (
            <span className="max-w-56 truncate text-muted-foreground">{summary.header.title}</span>
          )}
          <dl className="ml-2 hidden items-center gap-4 lg:flex">
            {facts.map(f => (
              <div key={f.label} className="flex items-baseline gap-1.5">
                <dt className="text-dim">{f.label}</dt>
                <dd className="tabular font-mono text-xs text-muted-foreground">{f.value}</dd>
              </div>
            ))}
          </dl>
        </>
      )}

      <div className="ml-auto flex items-center gap-2">
        {isBooting
          ? (
              <span className="flex items-center gap-2 text-xs text-muted-foreground">
                <Spinner />
                Loading reel
                {' '}
                <Progress />
              </span>
            )
          : loading && (
            <span className="flex items-center gap-2 text-xs text-muted-foreground">
              <Spinner />
              Replaying
            </span>
          )}
        <FilePicker ref={picker} />
        {summary && (
          <>
            <Button variant="outline" size="sm" onClick={() => picker.current?.click()}>
              <FolderOpenIcon data-icon="inline-start" />
              Open
            </Button>
            <Tooltip>
              <TooltipTrigger render={<Button variant="ghost" size="icon-sm" aria-label="Close cast" onClick={() => close()} />}>
                <XIcon />
              </TooltipTrigger>
              <TooltipContent>Close cast</TooltipContent>
            </Tooltip>
          </>
        )}
      </div>
    </header>
  )
}
