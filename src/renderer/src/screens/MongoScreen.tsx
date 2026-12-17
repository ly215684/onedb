import { Fragment, useCallback, useEffect, useMemo, useState } from 'react'
import { RefreshCw, Plus, Trash2, FileJson, ChevronRight, Search, ChevronDown, Upload, Undo2, Loader2, Pencil, Workflow, Layers, Download } from 'lucide-react'
import { useApp, type Tab } from '../store/useApp'
import { useT } from '../lib/i18n'
import { Button, Input, Modal, Toggle, cx } from '../components/ui/primitives'
import { Pagination } from '../components/ui/Pagination'
import { useColumnSelect } from '../components/useColumnSelect'
import { DataGrid } from '../components/DataGrid'
import { ConfirmDialog } from '../components/ui/dialogs'
import { downloadText } from '../lib/export'
import type { MongoDoc, MongoIndexDef, QueryResult } from '@/lib/mygo'

export function MongoScreen({ tab }: { tab: Tab }): React.JSX.Element {
  const app = useApp()
  const t = useT()
  const conn = app.connections.find((c) => c.id === tab.connectionId)
  const db = tab.database ?? ''
  const col = tab.collection ?? ''

  const [docs, setDocs] = useState<MongoDoc[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(0)
  const [pageSize, setPageSize] = useState(app.settings.defaultPageSize)
  const [filter, setFilter] = useState('')
  const [loading, setLoading] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const [expanded, setExpanded] = useState<Set<string>>(new Set())
  const [insertOpen, setInsertOpen] = useState(false)
  const [draft, setDraft] = useState('{\n  \n}')
  const [editing, setEditing] = useState<{ id: string; field: string; value: string } | null>(null)
  const [pending, setPending] = useState<Record<string, { id: string; field: string; value: string }>>({})
  const [docEdit, setDocEdit] = useState<{ id: string; raw: string } | null>(null)
  const [indexesOpen, setIndexesOpen] = useState(false)
  const [indexes, setIndexes] = useState<MongoIndexDef[]>([])
  const [dropIndexName, setDropIndexName] = useState<string | null>(null)
  const [newIndex, setNewIndex] = useState({ keys: '{"field": 1}', unique: false })
  const [aggregateOpen, setAggregateOpen] = useState(false)
  const [pipeline, setPipeline] = useState('[{ "$limit": 20 }]')
  const [aggResult, setAggResult] = useState<QueryResult | null>(null)
  const [busy, setBusy] = useState(false)

  const load = useCallback(async (): Promise<void> => {
    if (!conn) return
    setLoading(true)
    setErr(null)
    try {
      const r = await window.onedb.mongo.find(conn.id, db, col, filter.trim() || undefined, page + 1, pageSize)
      setDocs(r.docs)
      setTotal(r.total)
      setEditing(null)
      setPending({})
      colSel.clear()
    } catch (e) {
      setErr((e as Error).message)
    } finally {
      setLoading(false)
    }
  }, [conn, db, col, filter, page, pageSize])

  useEffect(() => {
    void load()
  }, [load])

  // 表格列：_id + 当前页文档出现过的所有顶层字段（按首次出现顺序）
  const columns = useMemo(() => {
    const set: string[] = []
    for (const d of docs) for (const k of Object.keys(d.preview)) if (!set.includes(k)) set.push(k)
    return set
  }, [docs])

  // 0 号为 _id，之后依次对应 columns
  const colSel = useColumnSelect(
    (c) => docs.map((d) => (c === 0 ? d._id : String(d.preview[columns[c - 1]] ?? ''))),
    (c) => (c === 0 ? '_id' : columns[c - 1])
  )

  function toggle(id: string): void {
    setExpanded((p) => {
      const n = new Set(p)
      if (n.has(id)) n.delete(id)
      else n.add(id)
      return n
    })
  }

  async function del(id: string): Promise<void> {
    if (!conn) return
    try {
      await window.onedb.mongo.delete(conn.id, db, col, id)
      app.toast('success', t.mongo.deleted)
      await load()
    } catch (e) {
      app.toast('error', (e as Error).message)
    }
  }

  async function insert(): Promise<void> {
    if (!conn) return
    try {
      JSON.parse(draft)
      const id = await window.onedb.mongo.insert(conn.id, db, col, draft)
      app.toast('success', `${t.mongo.inserted} ${id}`)
      setInsertOpen(false)
      await load()
    } catch (e) {
      app.toast('error', (e as Error).message)
    }
  }

  const pendingCount = Object.keys(pending).length

  function commitEdit(): void {
    if (!editing) return
    const { id, field, value } = editing
    const cur = docs.find((d) => d._id === id)?.preview[field] ?? ''
    if (cur !== value) {
      setPending((p) => ({ ...p, [`${id}|${field}`]: { id, field, value } }))
      setDocs((prev) => prev.map((d) => (d._id === id ? { ...d, preview: { ...d.preview, [field]: value } } : d)))
    }
    setEditing(null)
  }

  async function submitEdits(): Promise<void> {
    if (!conn) return
    const list = Object.values(pending)
    if (!list.length) return
    setLoading(true)
    try {
      let n = 0
      for (const ch of list) n += await window.onedb.mongo.updateField(conn.id, db, col, ch.id, ch.field, ch.value)
      app.toast('success', `${t.mongo.saved} ${list.length} · ${t.data.affectedRows} ${n}`)
      setPending({})
      await load()
    } catch (e) {
      app.toast('error', (e as Error).message)
    } finally {
      setLoading(false)
    }
  }

  function discardEdits(): void {
    setPending({})
    void load()
  }

  async function saveDoc(): Promise<void> {
    if (!conn || !docEdit) return
    try {
      JSON.parse(docEdit.raw)
      const n = await window.onedb.mongo.replace(conn.id, db, col, docEdit.id, docEdit.raw)
      app.toast('success', `${t.mongo.saved} ${n}`)
      setDocEdit(null)
      await load()
    } catch (e) {
      app.toast('error', (e as Error).message)
    }
  }

  async function loadIndexes(): Promise<void> {
    if (!conn) return
    setBusy(true)
    try {
      setIndexes(await window.onedb.mongo.indexes(conn.id, db, col))
    } catch (e) {
      app.toast('error', (e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  async function runAggregate(): Promise<void> {
    if (!conn) return
    setBusy(true)
    try {
      setAggResult(await window.onedb.mongo.aggregate(conn.id, db, col, pipeline, 500))
    } catch (e) {
      app.toast('error', (e as Error).message)
      setAggResult(null)
    } finally {
      setBusy(false)
    }
  }

  function exportDocs(): void {
    const text = '[\n' + docs.map((d) => d.raw).join(',\n') + '\n]'
    downloadText(`${col}-docs`, text, 'json')
  }

  if (!conn) return <div className="p-6 text-sm text-fg-muted">{t.sql.connInvalid}</div>
  // 表头 + 展开列 + 操作列
  const colSpan = columns.length + 3

  return (
    <div className="flex h-full flex-col">
      <div className="flex h-11 shrink-0 items-center gap-2 border-b border-line bg-chrome px-3">
        <FileJson size={15} className="text-mongo" />
        <span className="font-code text-[13px] text-fg">
          {db}.{col}
        </span>
        <span className="text-xs text-fg-faint">{total} {t.mongo.docs}</span>
        <div className="ml-3 flex h-7 w-64 items-center gap-1.5 rounded-md border border-line bg-canvas px-2">
          <Search size={12} className="text-fg-faint" />
          <input
            value={filter}
            onChange={(e) => {
              setFilter(e.target.value)
              setPage(0)
            }}
            placeholder={t.mongo.filterPh}
            className="w-full bg-transparent font-code text-xs text-fg outline-none placeholder:text-fg-faint"
          />
        </div>
        <Button size="sm" variant="ghost" icon={<RefreshCw size={13} className={cx(loading && 'animate-spin')} />} onClick={() => void load()}>
          {t.common.refresh}
        </Button>
        <Button size="sm" variant="ghost" icon={<Workflow size={13} />} onClick={() => setAggregateOpen(true)}>
          {t.mongo.aggregate}
        </Button>
        <Button
          size="sm"
          variant="ghost"
          icon={<Layers size={13} />}
          onClick={() => {
            setIndexesOpen(true)
            void loadIndexes()
          }}
        >
          {t.mongo.indexes}
        </Button>
        <Button size="sm" variant="ghost" icon={<Download size={13} />} onClick={exportDocs}>
          {t.mongo.export}
        </Button>
        <div className="ml-auto flex items-center gap-1.5">
          {pendingCount > 0 && (
            <>
              <span className="text-xs text-fg-muted">{t.data.pending} {pendingCount}</span>
              <Button size="sm" variant="ghost" icon={<Undo2 size={13} />} onClick={discardEdits} disabled={loading}>
                {t.data.discard}
              </Button>
              <Button size="sm" variant="primary" icon={loading ? <Loader2 size={13} className="animate-spin" /> : <Upload size={13} />} onClick={() => void submitEdits()} disabled={loading}>
                {t.data.submit}
              </Button>
            </>
          )}
          <Button size="sm" variant="primary" icon={<Plus size={13} />} onClick={() => setInsertOpen(true)}>
            {t.mongo.insertDoc}
          </Button>
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-auto bg-canvas">
        {err ? (
          <div className="m-3 rounded-md border border-bad/40 bg-bad/10 p-3 font-code text-xs text-bad">{err}</div>
        ) : docs.length === 0 ? (
          <div className="flex h-full items-center justify-center text-sm text-fg-faint">{t.mongo.empty}</div>
        ) : (
          <table className="w-full border-separate border-spacing-0 text-xs" onContextMenu={colSel.onContextMenu}>
            <thead className="sticky top-0 z-10">
              <tr className="bg-[var(--grid-head-bg)] text-left">
                <th className="w-8 border-b border-line bg-[var(--grid-head-bg)]" />
                <th
                  onClick={() => colSel.selectCol(0)}
                  className={cx(
                    'cursor-pointer select-none whitespace-nowrap border-b border-line bg-[var(--grid-head-bg)] px-3 py-1.5 font-code font-medium text-fg-muted',
                    colSel.selectedCol === 0 && 'bg-accent-soft text-accent'
                  )}
                >
                  _id
                </th>
                {columns.map((k, j) => (
                  <th
                    key={`${j}-${k}`}
                    onClick={() => colSel.selectCol(j + 1)}
                    className={cx(
                      'cursor-pointer select-none whitespace-nowrap border-b border-line bg-[var(--grid-head-bg)] px-3 py-1.5 font-code font-medium text-fg-muted',
                      colSel.selectedCol === j + 1 && 'bg-accent-soft text-accent'
                    )}
                  >
                    {k}
                  </th>
                ))}
                <th className="w-10 border-b border-line bg-[var(--grid-head-bg)]" />
              </tr>
            </thead>
            <tbody>
              {docs.map((d) => {
                const open = expanded.has(d._id)
                return (
                  <Fragment key={d._id}>
                    <tr className={cx('border-b border-line hover:bg-raised', open && 'bg-raised')}>
                      <td className="px-1 align-top">
                        <button
                          className="flex h-6 w-6 items-center justify-center rounded text-fg-faint hover:text-fg"
                          onClick={() => toggle(d._id)}
                          title={open ? t.mongo.collapse : t.mongo.expand}
                        >
                          {open ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                        </button>
                      </td>
                      <td
                        className={cx(
                          'max-w-[220px] truncate px-3 py-1.5 font-code text-fg',
                          colSel.selectedCol === 0 && 'bg-accent-soft/70'
                        )}
                        title={d._id}
                      >
                        {d._id}
                      </td>
                      {columns.map((k, j) => {
                        const dirty = `${d._id}|${k}` in pending
                        const isEditing = editing?.id === d._id && editing?.field === k
                        return (
                          <td
                            key={k}
                            onDoubleClick={() => setEditing({ id: d._id, field: k, value: d.preview[k] ?? '' })}
                            className={cx(
                              'max-w-[280px] cursor-cell truncate px-3 py-1.5 font-code text-fg-muted',
                              dirty && 'bg-accent-soft font-medium text-fg ring-1 ring-inset ring-accent/40',
                              colSel.selectedCol === j + 1 && 'bg-accent-soft/70'
                            )}
                            title={t.mongo.cellEdit}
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
                              d.preview[k] ?? ''
                            )}
                          </td>
                        )
                      })}
                      <td className="px-1 align-top">
                        <button
                          className="flex h-6 w-6 items-center justify-center rounded text-fg-muted hover:bg-bad/10 hover:text-bad"
                          onClick={() => void del(d._id)}
                          title={t.home.delete}
                        >
                          <Trash2 size={13} />
                        </button>
                      </td>
                    </tr>
                    {open && (
                      <tr className="border-b border-line">
                        <td colSpan={colSpan} className="bg-code-bg p-0">
                          <div className="flex items-center justify-end gap-1 border-b border-line px-2 py-1">
                            <Button
                              size="sm"
                              variant="ghost"
                              icon={<Pencil size={12} />}
                              onClick={() => setDocEdit({ id: d._id, raw: d.raw })}
                            >
                              {t.mongo.editDoc}
                            </Button>
                          </div>
                          <pre className="max-h-80 overflow-auto p-3 font-code text-xs text-code-fg">{d.raw}</pre>
                        </td>
                      </tr>
                    )}
                  </Fragment>
                )
              })}
            </tbody>
          </table>
        )}
      </div>

      {/* 分页 */}
      <div className="flex h-11 shrink-0 items-center border-t border-line bg-chrome px-3">
        <Pagination
          page={page}
          pageSize={pageSize}
          total={total}
          pageSizeOptions={[10, 20, 50, 100, 200, 500, 1000]}
          disabled={pendingCount > 0}
          onPageChange={setPage}
          onPageSizeChange={(s) => {
            setPage(0)
            setPageSize(s)
          }}
        />
      </div>

      {insertOpen && (
        <Modal
          title={t.mongo.insertDoc}
          onClose={() => setInsertOpen(false)}
          footer={
            <>
              <Button onClick={() => setInsertOpen(false)}>{t.common.cancel}</Button>
              <Button variant="primary" onClick={() => void insert()}>
                {t.mongo.insert}
              </Button>
            </>
          }
        >
          <div className="mb-2 text-xs text-fg-muted">{t.mongo.insertHint}</div>
          <textarea
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            className="h-64 w-full resize-none rounded-md border border-line bg-code-bg p-3 font-code text-xs text-code-fg outline-none focus:border-accent"
            spellCheck={false}
          />
        </Modal>
      )}

      {docEdit && (
        <Modal
          title={`${t.mongo.editDoc} · ${docEdit.id}`}
          onClose={() => setDocEdit(null)}
          width={720}
          footer={
            <>
              <Button onClick={() => setDocEdit(null)}>{t.common.cancel}</Button>
              <Button variant="primary" onClick={() => void saveDoc()}>
                {t.mongo.saveDoc}
              </Button>
            </>
          }
        >
          <textarea
            value={docEdit.raw}
            onChange={(e) => setDocEdit({ ...docEdit, raw: e.target.value })}
            className="h-80 w-full resize-none rounded-md border border-line bg-code-bg p-3 font-code text-xs text-code-fg outline-none focus:border-accent"
            spellCheck={false}
          />
        </Modal>
      )}

      {indexesOpen && (
        <Modal
          title={`${t.mongo.indexes} · ${col}`}
          onClose={() => setIndexesOpen(false)}
          width={640}
          footer={<Button onClick={() => setIndexesOpen(false)}>{t.common.close}</Button>}
        >
          <div className="mb-3 overflow-hidden rounded-md border border-line">
            {indexes.length === 0 ? (
              <div className="p-4 text-center text-xs text-fg-faint">{t.mongo.noIndexes}</div>
            ) : (
              indexes.map((idx) => (
                <div key={idx.name} className="flex items-center gap-2 border-b border-line-soft px-3 py-1.5 text-xs last:border-0">
                  <span className="font-code text-fg">{idx.name}</span>
                  {idx.unique && <span className="rounded bg-accent-soft px-1 text-[10px] text-accent">{t.mongo.unique}</span>}
                  <span className="truncate font-code text-fg-faint">{idx.keys}</span>
                  {idx.name !== '_id_' && (
                    <button className="ml-auto text-fg-faint hover:text-bad" onClick={() => setDropIndexName(idx.name)}>
                      <Trash2 size={12} />
                    </button>
                  )}
                </div>
              ))
            )}
          </div>
          <div className="flex items-end gap-2">
            <div className="flex-1">
              <div className="mb-1 text-[11px] text-fg-muted">{t.mongo.indexKeys}</div>
              <Input value={newIndex.keys} onChange={(e) => setNewIndex({ ...newIndex, keys: e.target.value })} />
            </div>
            <div className="flex flex-col items-center gap-1">
              <span className="text-[11px] text-fg-muted">{t.mongo.unique}</span>
              <Toggle checked={newIndex.unique} onChange={(v) => setNewIndex({ ...newIndex, unique: v })} />
            </div>
            <Button
              variant="primary"
              disabled={busy}
              onClick={async () => {
                if (!conn) return
                try {
                  await window.onedb.mongo.createIndex(conn.id, db, col, newIndex.keys, newIndex.unique)
                  app.toast('success', t.mongo.createIndex)
                  await loadIndexes()
                } catch (e) {
                  app.toast('error', (e as Error).message)
                }
              }}
            >
              {t.mongo.createIndex}
            </Button>
          </div>
        </Modal>
      )}

      {aggregateOpen && (
        <Modal
          title={`${t.mongo.aggregate} · ${col}`}
          onClose={() => setAggregateOpen(false)}
          width={900}
          footer={
            <>
              <Button onClick={() => setAggregateOpen(false)}>{t.common.close}</Button>
              <Button variant="primary" icon={busy ? <Loader2 size={13} className="animate-spin" /> : <Workflow size={13} />} onClick={() => void runAggregate()} disabled={busy}>
                {t.mongo.runAggregate}
              </Button>
            </>
          }
        >
          <div className="mb-1 text-[11px] text-fg-muted">{t.mongo.pipeline}</div>
          <textarea
            value={pipeline}
            placeholder={t.mongo.pipelinePh}
            onChange={(e) => setPipeline(e.target.value)}
            className="h-32 w-full resize-none rounded-md border border-line bg-code-bg p-3 font-code text-xs text-code-fg outline-none focus:border-accent"
            spellCheck={false}
          />
          <div className="mt-3 h-72 overflow-hidden rounded-md border border-line">
            {aggResult ? (
              <DataGrid columns={aggResult.columns} rows={aggResult.rows} resizable storageKey={`onedb.colw.agg.${col}`} />
            ) : (
              <div className="flex h-full items-center justify-center text-xs text-fg-faint">{t.sql.emptyResult}</div>
            )}
          </div>
        </Modal>
      )}

      {dropIndexName && conn && (
        <ConfirmDialog
          title={t.mongo.dropIndex}
          message={t.mongo.dropIndexConfirm.replace('{name}', dropIndexName)}
          confirmText={t.mongo.dropIndex}
          danger
          onConfirm={async () => {
            await window.onedb.mongo.dropIndex(conn.id, db, col, dropIndexName)
            setDropIndexName(null)
            await loadIndexes()
          }}
          onClose={() => setDropIndexName(null)}
        />
      )}

      {colSel.menu}
    </div>
  )
}
