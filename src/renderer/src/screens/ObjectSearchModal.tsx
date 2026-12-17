import { useEffect, useState } from 'react'
import { Search } from 'lucide-react'
import { useApp } from '../store/useApp'
import { useT } from '../lib/i18n'
import { Button, Input, Modal, Select, Spinner } from '../components/ui/primitives'
import { DdlViewer } from '../components/DdlViewer'
import type { DbObject } from '@/lib/mygo'

/** 跨库对象搜索弹窗。 */
export function ObjectSearchModal({ onClose }: { onClose: () => void }): React.JSX.Element {
  const app = useApp()
  const t = useT()
  const active = app.tabs.find((x) => x.id === app.activeTabId)
  const [connectionId, setConnectionId] = useState(active?.connectionId ?? '')
  const [databases, setDatabases] = useState<string[]>([])
  const [schemas, setSchemas] = useState<string[]>([])
  const [database, setDatabase] = useState(active?.database ?? '')
  const [schema, setSchema] = useState(active?.schema ?? '')
  const [keyword, setKeyword] = useState('')
  const [results, setResults] = useState<DbObject[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [ddl, setDdl] = useState<{ title: string; text: string } | null>(null)

  const conn = app.connections.find((c) => c.id === connectionId)

  useEffect(() => {
    if (!connectionId) return
    window.onedb.tree
      .databases(connectionId)
      .then((list) => {
        setDatabases(list)
        setDatabase((cur) => (cur && list.includes(cur) ? cur : list[0] ?? ''))
      })
      .catch((e) => setError((e as Error).message))
  }, [connectionId])

  useEffect(() => {
    if (!connectionId || !database || conn?.type !== 'postgres') return
    window.onedb.tree.schemas(connectionId, database).then(setSchemas).catch(() => {})
  }, [connectionId, database, conn?.type])

  async function search(): Promise<void> {
    if (!connectionId || !database) return
    setBusy(true)
    setError(null)
    try {
      setResults(await window.onedb.tree.search(connectionId, database, schema || undefined, keyword.trim()))
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  function kindLabel(kind: string): string {
    switch (kind) {
      case 'view':
        return t.objects.kindView
      case 'procedure':
        return t.objects.kindProcedure
      case 'function':
        return t.objects.kindFunction
      case 'trigger':
        return t.objects.kindTrigger
      default:
        return t.objects.kindTable
    }
  }

  async function openObject(o: DbObject): Promise<void> {
    if (!connectionId) return
    if (o.kind === 'table' || o.kind === 'view') {
      app.openTab({
        kind: 'data',
        title: o.name,
        connectionId,
        dbType: conn?.type,
        database,
        schema: o.schema || schema || undefined,
        table: o.name
      })
      onClose()
      return
    }
    try {
      const text = await window.onedb.sql.objectDDL(connectionId, database, o.schema || schema || undefined, o.kind, o.name)
      setDdl({ title: o.name, text })
    } catch (e) {
      setError((e as Error).message)
    }
  }

  return (
    <Modal
      title={t.objects.searchTitle}
      onClose={onClose}
      width={680}
      footer={
        <>
          <Button onClick={onClose}>{t.common.close}</Button>
          <Button variant="primary" icon={<Search size={13} />} onClick={() => void search()} disabled={busy || !connectionId || !database}>
            {t.objects.search}
          </Button>
        </>
      }
    >
      <div className="mb-3 grid grid-cols-4 gap-2">
        <Select
          value={connectionId}
          onChange={(v) => {
            setConnectionId(v)
            setResults([])
          }}
          options={app.connections.map((c) => ({ value: c.id, label: c.name }))}
        />
        <Select
          value={database}
          onChange={(v) => {
            setDatabase(v)
            setResults([])
          }}
          options={databases.map((d) => ({ value: d, label: d }))}
        />
        {conn?.type === 'postgres' ? (
          <Select value={schema} onChange={setSchema} options={[{ value: '', label: 'public' }, ...schemas.map((s) => ({ value: s, label: s }))]} />
        ) : (
          <div />
        )}
        <Input
          value={keyword}
          placeholder={t.objects.keyword}
          onChange={(e) => setKeyword(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') void search()
          }}
        />
      </div>
      {error && <div className="mb-2 rounded-md border border-bad/40 bg-bad/10 px-3 py-2 text-xs text-bad">{error}</div>}
      <div className="max-h-[45vh] overflow-auto rounded-md border border-line">
        {busy ? (
          <div className="flex items-center gap-2 p-4 text-xs text-fg-muted">
            <Spinner /> {t.ddl.loading}
          </div>
        ) : results.length === 0 ? (
          <div className="p-6 text-center text-xs text-fg-faint">{t.objects.empty}</div>
        ) : (
          results.map((o, i) => (
            <button
              key={`${o.kind}-${o.name}-${i}`}
              onClick={() => void openObject(o)}
              className="flex w-full items-center gap-2 border-b border-line-soft px-3 py-1.5 text-left text-xs last:border-0 hover:bg-chrome-hover"
            >
              <span className="rounded bg-accent-soft px-1.5 py-0.5 text-[10px] text-accent">{kindLabel(o.kind)}</span>
              <span className="font-code text-fg">{o.name}</span>
              {o.detail && <span className="truncate text-fg-faint">{o.detail}</span>}
              <span className="ml-auto text-fg-faint">{o.schema || database}</span>
            </button>
          ))
        )}
      </div>
      {ddl && <DdlViewer title={ddl.title} ddl={ddl.text} onClose={() => setDdl(null)} />}
    </Modal>
  )
}