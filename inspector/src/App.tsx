import type { DragEvent } from 'react'
import { useRef, useState } from 'react'
import { Landing } from '@/components/Landing'
import { TopBar } from '@/components/TopBar'
import { Workspace } from '@/components/Workspace'
import { Toaster } from '@/components/ui/toaster'
import { keepFile, openFile, useInspector } from '@/inspector'

export function App() {
  const open = useInspector(s => !!s.summary)

  const [dragging, setDragging] = useState(false)
  const depth = useRef(0)

  function onDragEnter(e: DragEvent) {
    e.preventDefault()
    if (!e.dataTransfer.types.includes('Files'))
      return
    depth.current++
    setDragging(true)
  }

  function onDragLeave() {
    depth.current = Math.max(0, depth.current - 1)
    if (depth.current === 0)
      setDragging(false)
  }

  function onDrop(e: DragEvent) {
    e.preventDefault()
    depth.current = 0
    setDragging(false)
    // Open the first file dropped, and keep any others with the recent casts.
    const [first, ...rest] = [...e.dataTransfer.files]
    if (first)
      void openFile(first)
    for (const f of rest)
      void keepFile(f)
  }

  return (
    <>
      <div
        className="flex h-full flex-col overflow-hidden"
        onDragEnter={onDragEnter}
        onDragOver={e => e.preventDefault()}
        onDragLeave={onDragLeave}
        onDrop={onDrop}
      >
        <TopBar />
        {open ? <Workspace className="min-h-0 flex-1" /> : <Landing className="min-h-0 flex-1" />}
        {dragging && (
          <div className="pointer-events-none fixed inset-3 z-50 flex items-center justify-center rounded-xl border border-dashed border-primary bg-primary/5 backdrop-blur-[2px]">
            <p className="text-base font-medium">Drop to open the cast</p>
          </div>
        )}
      </div>
      <Toaster />
    </>
  )
}
