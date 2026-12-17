import { useRef } from 'react'
import { cx } from './ui/primitives'

/** 侧栏 / 结果区拖拽分隔条，拖拽时回调尺寸，结束时提交持久化。 */
export function ResizeHandle({
  axis,
  size,
  min,
  max,
  defaultValue,
  onChange,
  onCommit,
  className
}: {
  axis: 'x' | 'y'
  size: number
  min: number
  max: number
  defaultValue: number
  onChange: (size: number) => void
  onCommit?: (size: number) => void
  className?: string
}): React.JSX.Element {
  const drag = useRef<{ start: number; base: number } | null>(null)
  const latest = useRef(size)
  latest.current = size

  const commit = (value: number): void => {
    onChange(value)
    onCommit?.(value)
  }

  return (
    <div
      role="separator"
      aria-orientation={axis === 'x' ? 'vertical' : 'horizontal'}
      onPointerDown={(e) => {
        e.preventDefault()
        drag.current = { start: axis === 'x' ? e.clientX : e.clientY, base: size }
        e.currentTarget.setPointerCapture(e.pointerId)
      }}
      onPointerMove={(e) => {
        const d = drag.current
        if (!d) return
        const pos = axis === 'x' ? e.clientX : e.clientY
        const next = Math.min(max, Math.max(min, d.base + (pos - d.start)))
        latest.current = next
        onChange(next)
      }}
      onPointerUp={() => {
        if (!drag.current) return
        drag.current = null
        onCommit?.(latest.current)
      }}
      onDoubleClick={() => commit(defaultValue)}
      className={cx(
        'touch-none shrink-0 bg-transparent transition-colors hover:bg-accent/40',
        axis === 'x' ? 'w-1 cursor-col-resize' : 'h-1 cursor-row-resize',
        className
      )}
    />
  )
}