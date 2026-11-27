import { useEffect } from 'react'
import { EventList } from '@/components/EventList'
import { FrameView } from '@/components/FrameView'
import { SidePanel } from '@/components/SidePanel'
import { Timeline } from '@/components/Timeline'
import { Resizable, ResizableHandle, ResizablePanel } from '@/components/ui/resizable'
import { getState, jump, seek, step, togglePlay } from '@/inspector'
import { severity } from '@/lib/lanes'
import { cn } from '@/lib/utils'

const back = new Set(['ArrowLeft', 'ArrowUp', 'k'])
const forward = new Set(['ArrowRight', 'ArrowDown', 'j'])

// Keys work anywhere but in fields and widgets with their own arrow keys:
// arrows (or j/k) step through events, with shift between marks and with
// alt between failures and warnings; space plays; Home and End go to the
// ends. A key a widget has handled, such as an arrow in a popup's list, is
// left to it.
function onKeyDown(e: KeyboardEvent) {
  const t = e.target instanceof Element ? e.target : document.body
  if (e.defaultPrevented || e.ctrlKey || e.metaKey || t.closest('input, textarea, select, [contenteditable=true], [role=tablist], [role=menu], [role=slider], [data-slot^=select-]'))
    return
  const dir = forward.has(e.key) ? 1 : back.has(e.key) ? -1 : 0
  if (dir) {
    e.preventDefault()
    if (e.shiftKey)
      jump(dir, ev => ev.type === 'mark')
    else if (e.altKey)
      jump(dir, ev => severity(ev) !== undefined)
    else
      step(dir)
    return
  }
  // Space plays from the event list's rows too, which are buttons, but not
  // from other buttons, which it presses.
  if (e.key === ' ' && !t.closest('button:not([role=option])')) {
    e.preventDefault()
    togglePlay()
  }
  else if (e.key === 'Home') {
    e.preventDefault()
    seek(-1)
  }
  else if (e.key === 'End') {
    e.preventDefault()
    seek((getState().summary?.events.length ?? 0) - 1)
  }
}

export function Workspace({ className }: { className?: string }) {
  useEffect(() => {
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])

  return (
    <Resizable orientation="vertical" autoSaveId="reel-inspector-v" className={cn('bg-background', className)}>
      <ResizablePanel id="main" defaultSize={64} minSize={30}>
        <Resizable orientation="horizontal" autoSaveId="reel-inspector-h">
          <ResizablePanel id="events" defaultSize={24} minSize={14} className="bg-panel">
            <EventList />
          </ResizablePanel>
          <ResizableHandle aria-label="Resize the event list" />
          <ResizablePanel id="frame" defaultSize={48} minSize={25}>
            <FrameView />
          </ResizablePanel>
          <ResizableHandle aria-label="Resize the inspector" />
          <ResizablePanel id="side" defaultSize={28} minSize={18} className="bg-panel">
            <SidePanel />
          </ResizablePanel>
        </Resizable>
      </ResizablePanel>
      <ResizableHandle aria-label="Resize the timeline" />
      <ResizablePanel id="timeline" defaultSize={36} minSize={16} className="bg-panel">
        <Timeline />
      </ResizablePanel>
    </Resizable>
  )
}
