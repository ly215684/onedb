import { useEffect, useMemo, useRef, useState } from 'react'
import CodeMirror from '@uiw/react-codemirror'
import { sql, MySQL, PostgreSQL, SQLite } from '@codemirror/lang-sql'
import { editorTheme } from '../lib/editorTheme'
import { Play, Loader2, Table2, Wrench, Workflow, Braces, Wand2, History, ListTree } from 'lucide-react'
import { useApp, type Tab } from '../store/useApp'
import { useT } from '../lib/i18n'
import { DataGrid } from '../components/DataGrid'
import { ExportMenu } from '../components/ExportMenu'
import { QueryHistoryPanel } from '../components/QueryHistoryPanel'
import { ResizeHandle } from '../components/ResizeHandle'
import { Button, Select, cx } from '../components/ui/primitives'
import { formatSql } from '../lib/sqlFormat'
import type { Catalog, QueryResult } from '@/lib/mygo'

export function SqlEditorScreen({ tab }: { tab: Tab }): React.JSX.Element {
  const app = useApp()
  const t = useT()
  const dark = app.resolvedTheme === 'dark'
  const conn = app.connections.find((c) => c.id === tab.connectionId)

  const [databases, setDatabases] = useState<string[]>([])
  const [schemas, setSchemas] = useState<string[]>([])
  const [database, setDatabase] = useState<string | undefined>(tab.database)
  const [schema, setSchema] = useState<string | undefined>(tab.schema)
  const [text, setText] = useState(tab.sqlText ?? `-- ${conn?.name ?? 'SQL'}\nSELECT 1 AS hello;`)
  const [limit, setLimit] = useState(app.settings.defaultLimit)
  const [running, setRunning] = useState(false)
  const [res, setRes] = useState<QueryResult | null>(null)
  const [plan, setPlan] = useState<QueryResult | null>(null)
  const [showPlan, setShowPlan] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const [catalog, setCatalog] = useState<Catalog | null>(null)
  const [historyOpen, setHistoryOpen] = useState(false)
  const [resultHeight, setResultHeight] = useState(app.settings.resultPaneHeight || 44)
  const viewRef = useRef<{
    state: { selection: { main: { from: number; to: number; empty: boolean } }; sliceDoc: (from: number, to: number) => string }
  } | null>(null)

  useEffect(() => {
    if (!tab.connectionId) return
    window.onedb.tree
      .databases(tab.connectionId)
      .then((d) => {
        setDatabases(d)
        setDatabase((cur) => cur ?? d[0])
      })
      .catch((e) => setErr((e as Error).message))
  }, [tab.connectionId])

  useEffect(() => {
    if (!tab.connectionId || !database || conn?.type !== 'postgres') return
    window.onedb.tree.schemas(tab.connectionId, database).then(setSchemas).catch(() => {})
  }, [tab.connectionId, database, conn?.type])

  // 元数据补全：库 / 模式变化时刷新
  useEffect(() => {
    if (!tab.connectionId || !database) return
    window.onedb.sql
      .catalog(tab.connectionId, database, schema)
      .then(setCatalog)
      .catch(() => setCatalog(null))
  }, [tab.connectionId, database, schema])

  const extensions = useMemo(() => {
    const dialect = conn?.type === 'postgres' ? PostgreSQL : conn?.type === 'sqlite' ? SQLite : MySQL
    const schemaConfig = catalog
      ? Object.fromEntries(catalog.tables.map((tb) => [tb, catalog.columns[tb] ?? []]))
      : undefined
    return [sql({ dialect, schema: schemaConfig })]
  }, [conn?.type, catalog])

  const theme = useMemo(() => editorTheme(dark), [dark])

  function currentStatement(): string {
    const view = viewRef.current
    if (view) {
      const sel = view.state.selection.main
      if (!sel.empty) return view.state.sliceDoc(sel.from, sel.to)
    }
    return text
  }

  function appendHistory(statement: string, ok: boolean, durationMs: number): void {
    if (!tab.connectionId || !statement.trim()) return
    void window.onedb.workspace
      .appendHistory({
        id: '',
        connectionId: tab.connectionId,
        database,
        schema,
        sql: statement,
        ok,
        durationMs,
        createdAt: Date.now()
      })
      .catch(() => {})
  }

  async function run(): Promise<void> {
    if (!tab.connectionId) return
    const statement = currentStatement()
    if (!statement.trim()) return
    setRunning(true)
    setErr(null)
    setShowPlan(false)
    try {
      const r = await window.onedb.sql.query(tab.connectionId, {
        connectionId: tab.connectionId,
        database,
        schema,
        sql: statement,
        limit
      })
      setRes(r)
      appendHistory(statement, true, r.durationMs)
    } catch (e) {
      setErr((e as Error).message)
      setRes(null)
      appendHistory(statement, false, 0)
    } finally {
      setRunning(false)
    }
  }

  async function explain(): Promise<void> {
    if (!tab.connectionId) return
    const statement = currentStatement()
    if (!statement.trim()) return
    setRunning(true)
    setErr(null)
    try {
      setPlan(await window.onedb.sql.explain(tab.connectionId, database ?? '', schema, statement))
      setShowPlan(true)
    } catch (e) {
      setErr((e as Error).message)
      setPlan(null)
    } finally {
      setRunning(false)
    }
  }

  function format(): void {
    try {
      setText(formatSql(text, conn?.type))
    } catch (e) {
      app.toast('error', (e as Error).message)
    }
  }

  useEffect(() => {
    const h = (e: KeyboardEvent): void => {
      if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
        e.preventDefault()
        void run()
      }
    }
    window.addEventListener('keydown', h)
    return () => window.removeEventListener('keydown', h)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [text, database, schema, limit, tab.connectionId])

  if (!conn) return <div className="p-6 text-sm text-fg-muted">{t.sql.connInvalid}</div>

  const goTable = (kind: 'data' | 'structure' | 'er'): void => {
    app.openTab({
      kind,
      title: kind === 'er' ? `${t.sql.erPrefix} · ${database}` : `${database ?? ''} · ${kind === 'data' ? t.sql.dataBrowse : t.sql.structureDesign}`,
      connectionId: conn.id,
      dbType: conn.type,
      database,
      schema
    })
  }

  const active = showPlan ? plan : res

  return (
    <div className="flex h-full">
      <div className="flex min-w-0 flex-1 flex-col">
        {/* 工具条 */}
        <div className="flex h-11 shrink-0 items-center gap-2 border-b border-line bg-chrome px-3">
          <Select className="w-36" value={database ?? ''} onChange={(v) => setDatabase(v)} options={databases.map((d) => ({ value: d, label: d }))} />
          {conn.type === 'postgres' && (
            <Select
              className="w-32"
              value={schema ?? 'public'}
              onChange={(v) => setSchema(v)}
              options={schemas.length ? schemas.map((d) => ({ value: d, label: d })) : [{ value: 'public', label: 'public' }]}
            />
          )}
          <Select
            className="w-24"
            value={String(limit)}
            onChange={(v) => setLimit(Number(v))}
            options={[50, 100, 200, 500, 1000].map((n) => ({ value: String(n), label: `${t.common.limit} ${n}` }))}
          />
          <Button
            variant="primary"
            icon={running ? <Loader2 size={14} className="animate-spin" /> : <Play size={14} />}
            onClick={() => void run()}
            disabled={running}
          >
            {t.sql.execute}
            <kbd className="ml-1 rounded bg-kbd px-1 text-[10px]">Ctrl↵</kbd>
          </Button>
          <Button size="sm" variant="ghost" icon={<Wand2 size={13} />} onClick={format} title={t.sql.format}>
            {t.sql.format}
          </Button>
          <Button size="sm" variant="ghost" icon={<ListTree size={13} />} onClick={() => void explain()} disabled={running} title={t.sql.explain}>
            {t.sql.explain}
          </Button>
          <Button
            size="sm"
            variant={historyOpen ? 'soft' : 'ghost'}
            icon={<History size={13} />}
            onClick={() => setHistoryOpen((v) => !v)}
          >
            {t.sql.history}
          </Button>
          <div className="ml-auto flex items-center gap-1">
            <ExportMenu
              columns={active?.columns ?? []}
              rows={active?.rows ?? []}
              filename={`${database ?? 'query'}-result`}
              dialect={conn.type}
            />
          </div>
        </div>

        <div className="flex h-8 shrink-0 items-center gap-1 border-b border-line bg-chrome px-3">
          <Button size="sm" variant="ghost" icon={<Table2 size={13} />} onClick={() => goTable('data')} disabled={!database}>
            {t.sql.dataBrowse}
          </Button>
          <Button size="sm" variant="ghost" icon={<Wrench size={13} />} onClick={() => goTable('structure')} disabled={!database}>
            {t.sql.structureDesign}
          </Button>
          <Button size="sm" variant="ghost" icon={<Workflow size={13} />} onClick={() => goTable('er')} disabled={!database}>
            {t.sql.erDiagram}
          </Button>
        </div>

        {/* 编辑器 */}
        <div className={cx('min-h-0 flex-1 overflow-hidden', !app.settings.editorLigatures && 'code-ligatures-off')}>
          <CodeMirror
            value={text}
            height="100%"
            theme={theme}
            extensions={extensions}
            onChange={setText}
            onCreateEditor={(view) => {
              viewRef.current = view
            }}
            className="h-full bg-[var(--code-bg)] !font-code text-[13px]"
            style={{ fontSize: 13 }}
          />
        </div>

        <ResizeHandle
          axis="y"
          size={resultHeight}
          min={15}
          max={80}
          defaultValue={44}
          onChange={setResultHeight}
          onCommit={(v) => void app.saveSettings({ resultPaneHeight: v })}
        />

        {/* 结果区 */}
        <div className="flex min-h-0 shrink-0 flex-col border-t border-line" style={{ height: `${resultHeight}%` }}>
          <div className="flex h-8 shrink-0 items-center gap-3 bg-chrome px-3 text-[11px] text-fg-muted">
            {showPlan ? <ListTree size={13} /> : <Braces size={13} />} {showPlan ? t.sql.explain : t.sql.result}
            {active && (
              <span className="flex items-center gap-3">
                <span className="text-fg">{active.rowCount} {t.common.rows}</span>
                {active.affectedRows != null && <span className="text-info">{t.sql.affected} {active.affectedRows}</span>}
                <span>{active.durationMs} ms</span>
              </span>
            )}
            {(plan || res) && (
              <div className="ml-auto flex items-center gap-1">
                {plan && (
                  <button className={cx('rounded px-1.5 py-0.5', showPlan ? 'bg-accent-soft text-accent' : 'hover:bg-chrome-hover')} onClick={() => setShowPlan(true)}>
                    {t.sql.explain}
                  </button>
                )}
                {res && (
                  <button className={cx('rounded px-1.5 py-0.5', !showPlan ? 'bg-accent-soft text-accent' : 'hover:bg-chrome-hover')} onClick={() => setShowPlan(false)}>
                    {t.sql.result}
                  </button>
                )}
              </div>
            )}
          </div>
          <div className="min-h-0 flex-1 overflow-hidden bg-surface">
            {err ? (
              <div className={cx('m-3 rounded-md border border-bad/40 bg-bad/10 p-3 font-code text-xs text-bad')}>{err}</div>
            ) : active ? (
              <DataGrid columns={active.columns} rows={active.rows} resizable storageKey={`onedb.colw.result.${tab.id}`} dialect={conn.type} />
            ) : (
              <div className="flex h-full items-center justify-center text-xs text-fg-faint">{t.sql.emptyResult}</div>
            )}
          </div>
        </div>
      </div>

      {historyOpen && (
        <QueryHistoryPanel
          connectionId={tab.connectionId}
          onInsert={(statement) => setText(statement)}
          onClose={() => setHistoryOpen(false)}
        />
      )}
    </div>
  )
}