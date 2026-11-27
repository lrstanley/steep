import type { Ref } from 'react'
import { openFile } from '@/inspector'

// A hidden file input; click it, through ref, to choose a cast.
export function FilePicker({ ref }: { ref: Ref<HTMLInputElement> }) {
  return (
    <input
      ref={ref}
      type="file"
      accept=".cast,application/x-asciicast,application/json,text/plain"
      className="hidden"
      onChange={(e) => {
        const file = e.currentTarget.files?.[0]
        if (file)
          void openFile(file)
        e.currentTarget.value = ''
      }}
    />
  )
}
