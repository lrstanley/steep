import type { RefObject } from 'react'
import { useLayoutEffect, useState } from 'react'

// useElementSize returns the content box of ref's element, as it resizes.
export function useElementSize(ref: RefObject<HTMLElement | null>) {
  const [size, setSize] = useState({ width: 0, height: 0 })
  useLayoutEffect(() => {
    const el = ref.current
    if (!el)
      return
    const ro = new ResizeObserver(([entry]) => {
      const box = entry!.contentRect
      setSize(s => (s.width === box.width && s.height === box.height ? s : { width: box.width, height: box.height }))
    })
    ro.observe(el)
    return () => ro.disconnect()
  }, [ref])
  return size
}
