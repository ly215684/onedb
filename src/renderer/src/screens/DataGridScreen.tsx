import { useCallback, useEffect, useState } from 'react'
import {
  RefreshCw,
  Plus,
  Trash2,
  Upload,
  Undo2,
  Loader2,
  Table2,
  ArrowUp,
  ArrowDown,
  ArrowUpDown,
  Filter as FilterIcon,
  Search,
  FileUp,
  X
} from 'lucide-react'
import { useApp, type Tab } from '../store/useApp'
import { useT } from '../lib/i18n'
import { Button, cx, Badge, Input, Select } from '../components/ui/primitives'
import { Pagination } from '../components/ui/Pagination'
import { useColumnSelect } from '../components/useColumnSelect'
import { ContextMenu, type MenuEntry } from '../components/ui/ContextMenu'
import { SqlPreviewModal } from '../components/SqlPreviewModal'
import { ExportMenu } from '../components/ExportMenu'
import { ImportModal } from '../screens/ImportModal'
import { fmtCell } from '../lib/dbMeta'
import { FILTER_OPS, buildWhere, fullTable, quoteIdent, sqlLiteral, type Filter, type FilterOp } from '../lib/sql'
import { formatRows } from '../lib/export'
import type { PendingChange, TableSchema } from '@/lib/mygo'

interface CellEdit {
  row: number
  col: string
  value: string
}

type SortState = { column: string; dir: 'asc' | 'desc' } | null

export function DataGridScreen({ tab }: { tab: Tab }): React.JSX.Element {
  const app = useApp()
  const t = useT()
  const conn = app.connections.find((c) => c.id === tab.connectionId)
  const table = tab.table ?? ''
  const type = conn?.type ?? 'mysql'

  const [schema, setSchema] = useState<TableSchema | null>(null)
  const [columns, setColumns] = useState<string[]>([])
  const [rows, setRows] = useState<unknown[][]>([])
  // 加载时的原始行，用于定位主键（编辑允许改主键列，WHERE 必须用旧值）
  const [origRows, setOrigRows] = useState<unknown[][]>([])
  const [pageSize, setPageSize] = useState(app.settings.defaultPageSize)
  const [page, setPage] = useState(0)
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(false)
  const [err, setErr] = useState<string | null>(null)

  const [edits, setEdits] = useState<Record<string, string | null>>({}) // `${row}|${col}` -> value
  const [deletes, setDeletes] = useState<Set<number>>(new Set())
  const [newRows, setNewRows] = useState<Record<string, string>[]>([])
  const [editing, setEditing] = useState<CellEdit | null>(null)
  const [sort, setSort] = useState<SortState>(null)
  const [filters, setFilters] = useState<Filter[]>([])
  const [keyword, setKeyword] = useState('')
  const [showFilters, setShowFilters] = useState(false)
  const [menu, setMenu] = useState<{ x: number; y: number; row: number; col: number } | null>(null)
  const [preview, setPreview] = useState<{ statements: string[]; changes: PendingChange[] } | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const [importOpen, setImportOpen] = useState(false)
  const [widths, setWidths] = useState<Record<string, number>>({})

  const storageKey = `onedb.colw.${conn?.id}.${tab.database}.${tab.schema ?? ''}.${table}`
  const colSel = useColumnSelect(
    (c) => rows.map((r) => fmtCell(r[c])),
    (c) => columns[c]
  )
  const colIndex = useCallback((name: string) => columns.indexOf(name), [columns])

  const idxOfPk = (schema?.columns ?? []).filter((c) => c.isPrimary).map((c) => c.name)
  const editable = idxOfPk.length > 0 && !!conn

  useEffect(() => {
    try {
      const raw = localStorage.getItem(storageKey)
      setWidths(raw ? (JSON.parse(raw) as Record<string, number>) : {})
    } catch {
      setWidths({})
    }
  }, [storageKey])

  const saveWidth = (name: string, width: number): void => {
    setWidths((prev) => {
      const next = { ...prev, [name]: width }
      localStorage.setItem(storageKey, JSON.stringify(next))
      return next
    })
  }

  async function load(): Promise<void> {
    if (!conn) return
    setLoading(true)
    setErr(null)
    try {
      const s = await window.onedb.sql.schema(conn.id, tab.database!, tab.schema, table)
      setSchema(s)
      const base = fullTable(table, type, tab.schema)
      let where = buildWhere(filters, type)
      const textColumns = s.columns
        .filter((c) => /char|text|json|clob/i.test(c.type))
        .map((c) => c.name)
      if (keyword.trim() && textColumns.length) {
        const like = sqlLiteral(`%${keyword.trim()}%`, type)
        const expr = textColumns.map((c) => `${quoteIdent(c, type)} LIKE ${like}`).join(' OR ')
        where += where ? ` AND (${expr})` : ` WHERE (${expr})`
      }
      const pkCols = s.columns.filter((c) => c.isPrimary).map((c) => c.name)
      let order = ''
      if (sort) {
        order = ` ORDER BY ${quoteIdent(sort.column, type)} ${sort.dir === 'asc' ? 'ASC' : 'DESC'}`
      } else if (pkCols.length) {
        order = ` ORDER BY ${pkCols.map((p) => quoteIdent(p, type)).join(', ')}`
      }
      const offset = page * pageSize
      const r = await window.onedb.sql.query(conn.id, {
        connectionId: conn.id,
        database: tab.database,
        schema: tab.schema,
        sql: `SELECT * FROM ${base}${where}${order} LIMIT ${pageSize} OFFSET ${offset}`
      })
      setColumns(r.columns)
      setRows(r.rows)
      setOrigRows(r.rows)
      setEdits({})
      setDeletes(new Set())
      setNewRows([])
      colSel.clear()
      try {
        const cnt = await window.onedb.sql.query(conn.id, {
          connectionId: conn.id,
          database: tab.database,
          schema: tab.schema,
          sql: `SELECT COUNT(*) FROM ${base}${where}`
        })
        setTotal(Number(cnt.rows[0]?.[0] ?? offset + r.rowCount))
      } catch {
        setTotal(offset + r.rowCount)
      }
    } catch (e) {
      setErr((e as Error).message)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [table, pageSize, page, tab.database, tab.schema, sort, filters, keyword])

  // 导入完成后刷新
  useEffect(() => {
    const handler = (e: Event): void => {
      const detail = (e as CustomEvent).detail as { connectionId?: string; table?: string } | undefined
      if (detail?.connectionId === tab.connectionId && detail?.table === table) void load()
    }
    window.addEventListener('onedb:table-imported', handler)
    return () => window.removeEventListener('onedb:table-imported', handler)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab.connectionId, table, page, pageSize, filters, keyword, sort])

  function pkFor(rowIdx: number): Record<string, unknown> {
    const pk: Record<string, unknown> = {}
    for (const p of idxOfPk) pk[p] = origRows[rowIdx]?.[colIndex(p)]
    return pk
  }

  const pendingCount = Object.keys(edits).length + deletes.size + newRows.length

  function buildChanges(): PendingChange[] {
    const changes: PendingChange[] = []
    for (const [key, value] of Object.entries(edits)) {
      const [rStr, col] = key.split('|')
      const r = Number(rStr)
      changes.push({ id: key, kind: 'update', table, pk: pkFor(r), column: col, value })
    }
    for (const r of deletes) changes.push({ id: `del-${r}`, kind: 'delete', table, pk: pkFor(r) })
    for (let i = 0; i < newRows.length; i++) {
      const row: Record<string, unknown> = {}
      for (const c of columns) if (newRows[i][c] !== undefined && newRows[i][c] !== '') row[c] = newRows[i][c]
      changes.push({ id: `new-${i}`, kind: 'insert', table, pk: {}, row })
    }
    return changes
  }

  async function previewSubmit(): Promise<void> {
    if (!conn) return
    const changes = buildChanges()
    if (!changes.length) return
    setLoading(true)
    try {
      const statements = await window.onedb.sql.previewData(conn.id, tab.database!, tab.schema, table, changes)
      setPreview({ statements, changes })
    } catch (e) {
      app.toast('error', (e as Error).message)
    } finally {
      setLoading(false)
    }
  }

  async function applyChanges(changes: PendingChange[]): Promise<void> {
    if (!conn) return
    setSubmitting(true)
    try {
      const n = await window.onedb.sql.applyData(conn.id, tab.database!, tab.schema, table, changes)
      app.toast('success', `${t.data.submitted} ${changes.length} · ${t.data.affectedRows} ${n} ${t.common.rows}`)
      setPreview(null)
      await load()
    } catch (e) {
      app.toast('error', (e as Error).message)
    } finally {
      setSubmitting(false)
    }
  }

  function discard(): void {
    setEdits({})
    setDeletes(new Set())
    setNewRows([])
  }

  function commitEdit(): void {
    if (!editing) return
    const { row, col, value } = editing
    setEdits((prev) => ({ ...prev, [`${row}|${col}`]: value }))
    setRows((prev) => prev.map((r, i) => (i === row ? r.map((c, j) => (columns[j] === col ? value : c)) : r)))
    setEditing(null)
  }

  function patchCell(row: number, col: string, value: string | null): void {
    setEdits((prev) => ({ ...prev, [`${row}|${col}`]: value }))
    setRows((prev) => prev.map((r, i) => (i === row ? r.map((c, j) => (columns[j] === col ? value : c)) : r)))
  }

  function cycleSort(column: string): void {
    setPage(0)
    setSort((prev) => {
      if (!prev || prev.column !== column) return { column, dir: 'asc' }
      if (prev.dir === 'asc') return { column, dir: 'desc' }
      return null
    })
  }

  function addFilter(): void {
    const column = columns[0] ?? ''
    setFilters((prev) => [...prev, { column, op: '=', value: '' }])
    setShowFilters(true)
    setPage(0)
  }

  function patchFilter(index: number, patch: Partial<Filter>): void {
    setFilters((prev) => prev.map((f, i) => (i === index ? { ...f, ...patch } : f)))
    setPage(0)
  }

  function cellMenuEntries(): MenuEntry[] {
    if (!menu) return []
    const row = rows[menu.row] ?? []
    const column = columns[menu.col]
    const value = row[menu.col]
    const entries: MenuEntry[] = [
      {
        label: t.data.copyCell,
        onSelect: () => {
          setMenu(null)
          void navigator.clipboard.writeText(fmtCell(value)).catch(() => {})
        }
      },
      {
        label: t.data.copyRow,
        onSelect: () => {
          setMenu(null)
          void navigator.clipboard.writeText(row.map(fmtCell).join('\t')).catch(() => {})
        }
      },
      {
        label: t.data.copyInsert,
        onSelect: () => {
          const single = rows[menu.row] ?? []
          setMenu(null)
          void navigator.clipboard
            .writeText(formatRows('insert', columns, [single], { table: fullTable(table, type, tab.schema), dialect: type }))
            .catch(() => {})
        }
      },
      { separator: true },
      {
        label: t.data.filterByValue,
        onSelect: () => {
          setMenu(null)
          setFilters((prev) => [
            ...prev,
            { column, op: value === null || value === undefined ? 'IS NULL' : '=', value: fmtCell(value) }
          ])
          setShowFilters(true)
          setPage(0)
        }
      },
      {
        label: t.data.excludeValue,
        onSelect: () => {
          setMenu(null)
          setFilters((prev) => [
            ...prev,
            { column, op: value === null || value === undefined ? 'IS NOT NULL' : '!=', value: fmtCell(value) }
          ])
          setShowFilters(true)
          setPage(0)
        }
      }
    ]
    if (editable) {
      entries.push(
        { separator: true },
        {
          label: t.data.setNull,
          disabled: deletes.has(menu.row),
          onSelect: () => {
            patchCell(menu.row, column, null)
            setMenu(null)
          }
        },
        {
          label: t.data.duplicateRow,
          onSelect: () => {
            const draft: Record<string, string> = {}
            columns.forEach((c, i) => {
              if (row[i] !== null && row[i] !== undefined) draft[c] = String(row[i])
            })
            setNewRows((prev) => [...prev, draft])
            setMenu(null)
          }
        },
        {
          label: t.data.deleteRow,
          danger: true,
          disabled: deletes.has(menu.row),
          onSelect: () => {
            setDeletes((prev) => new Set(prev).add(menu.row))
            setMenu(null)
          }
        }
      )
    }
    return entries
  }

  if (!conn) return <div className="p-6 text-sm text-fg-muted">{t.sql.connInvalid}</div>

  const visibleRows = rows
  const hiddenRows = new Set(deletes)

  return (
    <div className="flex h-full flex-col">
      {/* 工具条 */}
      <div className="flex h-11 shrink-0 items-center gap-2 border-b border-line bg-chrome px-3">
        <Table2 size={15} className="text-accent" />
        <span className="font-code text-[13px] text-fg">
          {tab.database}
          {tab.schema ? `.${tab.schema}` : ''}.{table}
        </span>
        {!editable && <Badge color="var(--warning)">{t.data.noPkReadonly}</Badge>}
        <Button size="sm" variant="ghost" icon={<RefreshCw size={13} className={cx(loading && 'animate-spin')} />} onClick={() => void load()}>
          {t.common.refresh}
        </Button>
        <Button size="sm" variant="ghost" icon={<FileUp size={13} />} onClick={() => setImportOpen(true)}>
          {t.data.import}
        </Button>
        <ExportMenu
          columns={columns}
          rows={visibleRows}
          filename={`${table}`}
          table={fullTable(table, type, tab.schema)}
          dialect={type}
        />
        <div className="ml-auto flex items-center gap-1.5">
          {pendingCount > 0 && (
            <>
              <span className="text-xs text-fg-muted">{t.data.pending} {pendingCount}</span>
              <Button size="sm" variant="ghost" icon={<Undo2 size={13} />} onClick={discard} disabled={loading}>
                {t.data.discard}
              </Button>
              <Button
                size="sm"
                variant="primary"
                icon={loading ? <Loader2 size={13} className="animate-spin" /> : <Upload size={13} />}
                onClick={() => void previewSubmit()}
                disabled={loading}
              >
                {t.data.submit}
              </Button>
            </>
          )}
        </div>
      </div>

      {/* 筛选条 */}
      <div className="flex shrink-0 flex-wrap items-center gap-1.5 border-b border-line bg-chrome px-3 py-1.5">
        <div className="flex h-7 w-56 items-center gap-1.5 rounded-md border border-line bg-canvas px-2">
          <Search size={12} className="text-fg-faint" />
          <input
            value={keyword}
            onChange={(e) => {
              setKeyword(e.target.value)
              setPage(0)
            }}
            placeholder={t.data.searchPlaceholder}
            className="w-full bg-transparent text-xs text-fg outline-none placeholder:text-fg-faint"
          />
        </div>
        <Button size="sm" variant="ghost" icon={<FilterIcon size={12} />} onClick={addFilter}>
          {t.data.filterAdd}
        </Button>
        {showFilters && filters.length > 0 && (
          <Button size="sm" variant="ghost" icon={<X size={12} />} onClick={() => setFilters([])}>
            {t.data.filterClear}
          </Button>
        )}
        {filters.map((f, i) => (
          <div key={i} className="flex items-center gap-1 rounded-md border border-line bg-canvas px-1 py-0.5">
            <Select
              className="h-6 w-32 text-[11px]"
              value={f.column}
              onChange={(v) => patchFilter(i, { column: v })}
              options={columns.map((c) => ({ value: c, label: c }))}
            />
            <Select
              className="h-6 w-24 text-[11px]"
              value={f.op}
              onChange={(v) => patchFilter(i, { op: v as FilterOp })}
              options={FILTER_OPS.map((op) => ({ value: op, label: op }))}
            />
            {f.op !== 'IS NULL' && f.op !== 'IS NOT NULL' && (
              <Input
                className="h-6 w-32 text-[11px]"
                value={f.value}
                onChange={(e) => patchFilter(i, { value: e.target.value })}
              />
            )}
            <button className="text-fg-faint hover:text-bad" onClick={() => setFilters((prev) => prev.filter((_, j) => j !== i))}>
              <X size={12} />
            </button>
          </div>
        ))}
      </div>

      {/* 网格 */}
      <div className="min-h-0 flex-1 overflow-auto bg-[var(--grid-row-bg)]">
        {err ? (
          <div className="m-3 rounded-md border border-bad/40 bg-bad/10 p-3 font-code text-xs text-bad">{err}</div>
        ) : (
          <table className="w-full border-separate border-spacing-0 bg-[var(--grid-row-bg)] text-[12.5px]" onContextMenu={colSel.onContextMenu}>
            <thead className="sticky top-0 z-10">
              <tr className="bg-[var(--grid-head-bg)]">
                <th className="w-16 border-b border-r border-line bg-[var(--grid-head-bg)] px-2 py-1.5 text-center text-[11px] text-fg-faint">{t.data.op}</th>
                <th className="w-10 border-b border-r border-line bg-[var(--grid-head-bg)] px-2 py-1.5 text-right font-mono text-[11px] text-fg-faint">#</th>
                {columns.map((c, j) => {
                  const isPk = idxOfPk.includes(c)
                  const selected = colSel.selectedCol === j
                  const sorted = sort?.column === c ? sort.dir : null
                  return (
                    <th
                      key={c}
                      onClick={() => colSel.selectCol(j)}
                      style={widths[c] ? { width: widths[c], minWidth: widths[c] } : undefined}
                      className={cx(
                        'group relative cursor-pointer select-none whitespace-nowrap border-b border-r border-line bg-[var(--grid-head-bg)] px-2.5 py-1.5 text-left font-semibold text-fg',
                        selected && '!bg-[var(--grid-col-selected)] text-accent'
                      )}
                    >
                      <span className="flex items-center gap-1">
                        {isPk && <span className="text-warn">🔑</span>}
                        <span className="truncate">{c}</span>
                        <button
                          className={cx('ml-0.5 text-fg-faint hover:text-accent', sorted && 'text-accent')}
                          title={t.data.sort}
                          onClick={(e) => {
                            e.stopPropagation()
                            cycleSort(c)
                          }}
                        >
                          {sorted === 'asc' ? <ArrowUp size={11} /> : sorted === 'desc' ? <ArrowDown size={11} /> : <ArrowUpDown size={11} />}
                        </button>
                      </span>
                      <span
                        className="absolute right-0 top-0 h-full w-1 cursor-col-resize bg-transparent hover:bg-accent/40"
                        onPointerDown={(e) => {
                          e.stopPropagation()
                          const startX = e.clientX
                          const baseWidth = widths[c] ?? 160
                          e.currentTarget.setPointerCapture(e.pointerId)
                          const move = (ev: PointerEvent): void => saveWidth(c, Math.max(60, baseWidth + ev.clientX - startX))
                          const up = (): void => {
                            window.removeEventListener('pointermove', move)
                            window.removeEventListener('pointerup', up)
                          }
                          window.addEventListener('pointermove', move)
                          window.addEventListener('pointerup', up)
                        }}
                        onDoubleClick={(e) => {
                          e.stopPropagation()
                          saveWidth(c, 160)
                        }}
                      />
                    </th>
                  )
                })}
              </tr>
            </thead>
            <tbody>
              {visibleRows.map((r, i) => {
                const del = hiddenRows.has(i)
                return (
                  <tr
                    key={i}
                    className={cx('group', del ? 'bg-bad/10' : 'bg-[var(--grid-row-bg)] hover:bg-[var(--grid-row-hover)]')}
                  >
                    <td className="border-b border-r border-line-soft px-2 py-0.5 text-center">
                      {editable && !del && (
                        <button
                          className="text-fg-faint opacity-0 hover:text-bad group-hover:opacity-100"
                          onClick={() => setDeletes((p) => new Set(p).add(i))}
                          title={t.data.deleteRow}
                        >
                          <Trash2 size={13} />
                        </button>
                      )}
                      {del && (
                        <button
                          className="text-bad"
                          onClick={() =>
                            setDeletes((p) => {
                              const n = new Set(p)
                              n.delete(i)
                              return n
                            })
                          }
                        >
                          <Undo2 size={13} />
                        </button>
                      )}
                    </td>
                    <td className={cx('border-b border-r border-line-soft px-2 py-0.5 text-right font-mono text-[11px]', del ? 'text-bad line-through' : 'text-fg-faint')}>
                      {i + 1}
                    </td>
                    {columns.map((c, j) => {
                      const key = `${i}|${c}`
                      const dirty = key in edits
                      const isEditing = editing?.row === i && editing?.col === c
                      return (
                        <td
                          key={c}
                          onDoubleClick={() => editable && !del && setEditing({ row: i, col: c, value: String(r[j] ?? '') })}
                          onContextMenu={(e) => {
                            e.preventDefault()
                            e.stopPropagation()
                            setMenu({
                              x: Math.min(e.clientX, window.innerWidth - 200),
                              y: Math.min(e.clientY, window.innerHeight - 220),
                              row: i,
                              col: j
                            })
                          }}
                          style={widths[c] ? { width: widths[c], maxWidth: widths[c] } : undefined}
                          className={cx(
                            'max-w-[260px] cursor-cell truncate border-b border-r border-line-soft px-2.5 py-0.5',
                            del && 'bg-bad/10 text-fg-faint line-through',
                            dirty && 'bg-accent-soft font-medium text-fg ring-1 ring-inset ring-accent/40',
                            colSel.selectedCol === j && !del && 'bg-[var(--grid-col-selected)]',
                            !dirty && (r[j] === null || r[j] === undefined ? 'italic text-fg-faint' : 'font-code')
                          )}
                          title={t.data.doubleClickEdit}
                        >
                          {isEditing ? (
                            <input
                              autoFocus
                              value={editing.value}
                              onChange={(e) => setEditing({ ...editing, value: e.target.value })}
                              onBlur={commitEdit}
                              onKeyDown={(e) => {
                                if (e.key === 'Enter') commitEdit()
                                if (e.key === 'Escape') setEditing(null)
                              }}
                              className="w-full bg-surface font-code text-fg outline-none"
                            />
                          ) : (
                            fmtCell(r[j])
                          )}
                        </td>
                      )
                    })}
                  </tr>
                )
              })}

              {/* 新增行 */}
              {newRows.map((nr, k) => (
                <tr key={`new-${k}`} className="bg-ok/10">
                  <td className="border-b border-r border-line-soft px-2 py-0.5 text-center">
                    <button className="text-ok" onClick={() => setNewRows((p) => p.filter((_, i) => i !== k))} title={t.data.undoInsert}>
                      <Undo2 size={13} />
                    </button>
                  </td>
                  <td className="border-b border-r border-line-soft px-2 py-0.5 text-right font-mono text-[11px] text-ok">{t.data.newTag}</td>
                  {columns.map((c) => (
                    <td key={c} className="border-b border-r border-line-soft px-1 py-0.5">
                      <input
                        value={nr[c] ?? ''}
                        placeholder="—"
                        onChange={(e) => setNewRows((p) => p.map((row, i) => (i === k ? { ...row, [c]: e.target.value } : row)))}
                        className="w-full bg-transparent font-code text-fg outline-none placeholder:text-fg-faint"
                      />
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      {/* 底栏 */}
      <div className="flex h-11 shrink-0 items-center justify-between border-t border-line bg-chrome px-3">
        <Pagination
          page={page}
          pageSize={pageSize}
          total={total}
          pageSizeOptions={[20, 50, 100, 200, 500, 1000]}
          disabled={pendingCount > 0}
          onPageChange={setPage}
          onPageSizeChange={(s) => {
            setPage(0)
            setPageSize(s)
          }}
        />
        {editable && (
          <button className="flex items-center gap-1 text-accent hover:underline" onClick={() => setNewRows((p) => [...p, {}])}>
            <Plus size={13} /> {t.data.addRow}
          </button>
        )}
      </div>

      {colSel.menu}
      {menu && <ContextMenu x={menu.x} y={menu.y} entries={cellMenuEntries()} onClose={() => setMenu(null)} />}
      {preview && (
        <SqlPreviewModal
          statements={preview.statements}
          busy={submitting}
          onClose={() => setPreview(null)}
          onConfirm={() => applyChanges(preview.changes)}
        />
      )}
      {importOpen && (
        <ImportModal
          connectionId={conn.id}
          database={tab.database!}
          schema={tab.schema}
          table={table}
          onClose={() => setImportOpen(false)}
          onImported={() => void load()}
        />
      )}
    </div>
  )
}