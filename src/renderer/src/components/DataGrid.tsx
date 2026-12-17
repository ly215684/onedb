import { useEffect, useRef, useState } from 'react'
import { Copy, ClipboardList, FileCode2, X } from 'lucide-react'
import { fmtCell } from '../lib/dbMeta'
import { useT } from '../lib/i18n'
import { useApp } from '../store/useApp'
import { formatRows } from '../lib/export'
import { useColumnSelect } from './useColumnSelect'
import { cx } from './ui/primitives'

const ROW_H = 28
const VIRTUAL_THRESHOLD = 100
const OVERSCAN = 8

interface CellMenuState {
  x: number
  y: number
  row: number
  col: number
}

/** 只读结果集表格：列选中、列宽拖拽、单元格右键、虚拟滚动。 */
export function DataGrid({
  columns,
  rows,
  maxHeight,
  resizable,
  storageKey,
  table,
  dialect
}: {
  columns: string[]
  rows: unknown[][]
  maxHeight?: number
  resizable?: boolean
  storageKey?: string
  table?: string
  dialect?: string
}): React.JSX.Element {
  const t = useT()
  const app = useApp()
  const virtualEnabled = useApp((s) => s.settings.virtualScroll)
  const containerRef = useRef<HTMLDivElement>(null)
  const dragRef = useRef<{ col: number; startX: number; width: number } | null>(null)
  const [scrollTop, setScrollTop] = useState(0)
  const [viewport, setViewport] = useState(0)
  const [widths, setWidths] = useState<Record<string, number>>({})
  const [cellMenu, setCellMenu] = useState<CellMenuState | null>(null)

  const colSel = useColumnSelect(
    (c) => rows.map((r) => fmtCell(r[c])),
    (c) => columns[c]
  )

  // 列宽持久化
  useEffect(() => {
    if (!storageKey) return
    try {
      const raw = localStorage.getItem(storageKey)
      setWidths(raw ? (JSON.parse(raw) as Record<string, number>) : {})
    } catch {
      setWidths({})
    }
  }, [storageKey])

  // 可视高度
  useEffect(() => {
    const el = containerRef.current
    if (!el) return
    const observer = new ResizeObserver(() => setViewport(el.clientHeight))
    observer.observe(el)
    setViewport(el.clientHeight)
    return () => observer.disconnect()
  }, [])

  useEffect(() => {
    if (!cellMenu) return
    const close = (): void => setCellMenu(null)
    const onKey = (e: KeyboardEvent): void => {
      if (e.key === 'Escape') close()
    }
    window.addEventListener('pointerdown', close)
    window.addEventListener('keydown', onKey)
    return () => {
      window.removeEventListener('pointerdown', close)
      window.removeEventListener('keydown', onKey)
    }
  }, [cellMenu])

  function saveWidth(col: number, width: number): void {
    const name = columns[col]
    setWidths((prev) => {
      const next = { ...prev, [name]: width }
      if (storageKey) localStorage.setItem(storageKey, JSON.stringify(next))
      return next
    })
  }

  async function copy(text: string): Promise<void> {
    try {
      await navigator.clipboard.writeText(text)
      app.toast('success', t.common.copied)
    } catch (e) {
      app.toast('error', (e as Error).message)
    }
  }

  if (columns.length === 0) {
    return <div className="flex h-full items-center justify-center text-xs text-fg-faint">{t.sql.noResultSet}</div>
  }

  const virtual = virtualEnabled && rows.length > VIRTUAL_THRESHOLD
  const start = virtual ? Math.max(0, Math.floor(scrollTop / ROW_H) - OVERSCAN) : 0
  const end = virtual ? Math.min(rows.length, Math.ceil((scrollTop + Math.max(viewport, ROW_H)) / ROW_H) + OVERSCAN) : rows.length
  const topPad = start * ROW_H
  const bottomPad = Math.max(0, (rows.length - end) * ROW_H)

  return (
    <div
      ref={containerRef}
      className="h-full overflow-auto"
      style={maxHeight ? { maxHeight } : undefined}
      onScroll={(e) => setScrollTop(e.currentTarget.scrollTop)}
    >
      <table className="w-full border-separate border-spacing-0 bg-[var(--grid-row-bg)] text-[12.5px]" onContextMenu={colSel.onContextMenu}>
        <thead className="sticky top-0 z-10">
          <tr className="bg-[var(--grid-head-bg)]">
            <th className="w-10 border-b border-r border-line bg-[var(--grid-head-bg)] px-2 py-1.5 text-right font-mono text-[11px] font-normal text-fg-faint">
              #
            </th>
            {columns.map((c, j) => (
              <th
                key={`${j}-${c}`}
                onClick={() => colSel.selectCol(j)}
                style={widths[c] ? { width: widths[c], minWidth: widths[c] } : undefined}
                className={cx(
                  'relative cursor-pointer select-none whitespace-nowrap border-b border-r border-line bg-[var(--grid-head-bg)] px-2.5 py-1.5 text-left font-semibold text-fg',
                  colSel.selectedCol === j && '!bg-[var(--grid-col-selected)] text-accent'
                )}
              >
                {c}
                {resizable && (
                  <span
                    className="absolute right-0 top-0 h-full w-1 cursor-col-resize bg-transparent hover:bg-accent/40"
                    onPointerDown={(e) => {
                      e.stopPropagation()
                      dragRef.current = { col: j, startX: e.clientX, width: widths[c] ?? 160 }
                      e.currentTarget.setPointerCapture(e.pointerId)
                    }}
                    onPointerMove={(e) => {
                      const d = dragRef.current
                      if (!d || d.col !== j) return
                      saveWidth(j, Math.max(60, d.width + e.clientX - d.startX))
                    }}
                    onPointerUp={() => {
                      dragRef.current = null
                    }}
                    onDoubleClick={(e) => {
                      e.stopPropagation()
                      saveWidth(j, 160)
                    }}
                  />
                )}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {topPad > 0 && (
            <tr style={{ height: topPad }}>
              <td colSpan={columns.length + 1} className="border-0 p-0" />
            </tr>
          )}
          {rows.slice(start, end).map((r, offset) => {
            const i = start + offset
            return (
              <tr
                key={i}
                style={virtual ? { height: ROW_H } : undefined}
                className={cx('hover:bg-[var(--grid-row-hover)]', i % 2 === 1 && 'bg-[var(--grid-row-alt)]')}
              >
                <td className="border-b border-r border-line-soft px-2 py-1 text-right font-mono text-[11px] text-fg-faint">
                  {i + 1}
                </td>
                {r.map((cell, j) => {
                  const nullish = cell === null || cell === undefined
                  return (
                    <td
                      key={j}
                      title={fmtCell(cell)}
                      onContextMenu={(e) => {
                        e.preventDefault()
                        e.stopPropagation()
                        setCellMenu({
                          x: Math.min(e.clientX, window.innerWidth - 190),
                          y: Math.min(e.clientY, window.innerHeight - 180),
                          row: i,
                          col: j
                        })
                      }}
                      style={widths[columns[j]] ? { width: widths[columns[j]], maxWidth: widths[columns[j]] } : undefined}
                      className={cx(
                        'max-w-[280px] truncate border-b border-r border-line-soft px-2.5 py-1',
                        nullish ? 'italic text-fg-faint' : 'font-code text-fg',
                        colSel.selectedCol === j && 'bg-[var(--grid-col-selected)]'
                      )}
                    >
                      {fmtCell(cell)}
                    </td>
                  )
                })}
              </tr>
            )
          })}
          {bottomPad > 0 && (
            <tr style={{ height: bottomPad }}>
              <td colSpan={columns.length + 1} className="border-0 p-0" />
            </tr>
          )}
        </tbody>
      </table>

      {colSel.menu}

      {cellMenu && (
        <div
          className="fixed z-[60] min-w-[180px] rounded-md border border-line bg-raised py-1 shadow-xl"
          style={{ left: cellMenu.x, top: cellMenu.y }}
          onPointerDown={(e) => e.stopPropagation()}
        >
          <MenuItem
            icon={<Copy size={13} />}
            label={t.data.copyCell}
            onClick={() => {
              const value = rows[cellMenu.row]?.[cellMenu.col]
              setCellMenu(null)
              void copy(fmtCell(value))
            }}
          />
          <MenuItem
            icon={<ClipboardList size={13} />}
            label={t.data.copyRow}
            onClick={() => {
              const row = rows[cellMenu.row] ?? []
              setCellMenu(null)
              void copy(row.map(fmtCell).join('\t'))
            }}
          />
          <MenuItem
            icon={<FileCode2 size={13} />}
            label={t.data.copyInsert}
            onClick={() => {
              const row = rows[cellMenu.row] ?? []
              setCellMenu(null)
              void copy(formatRows('insert', columns, [row], { table: table ?? 'table', dialect }))
            }}
          />
          <div className="my-1 h-px bg-line" />
          <MenuItem
            icon={<X size={13} />}
            label={t.common.close}
            onClick={() => setCellMenu(null)}
          />
        </div>
      )}
    </div>
  )
}

function MenuItem({ icon, label, onClick }: { icon: React.ReactNode; label: string; onClick: () => void }): React.JSX.Element {
  return (
    <button
      onClick={onClick}
      className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-fg hover:bg-accent-soft hover:text-accent"
    >
      <span className="flex h-4 w-4 items-center justify-center">{icon}</span>
      <span>{label}</span>
    </button>
  )
}