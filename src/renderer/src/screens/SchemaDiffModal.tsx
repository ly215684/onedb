import { useEffect, useState } from 'react'
import { Copy, GitCompare } from 'lucide-react'
import { useApp } from '../store/useApp'
import { useT } from '../lib/i18n'
import { Button, Modal, Select, Spinner } from '../components/ui/primitives'

export interface DiffTarget {
  connectionId: string
  database?: string
  schema?: string
  table?: string
}

/** 结构对比：以另一张表为基准生成 DDL（不执行）。 */
export function SchemaDiffModal({ target, onClose }: { target: DiffTarget; onClose: () => void }): React.JSX.Element {
  const app = useApp()
  const t = useT()
  const [tables, setTables] = useState<string[]>([])
  const [compareTo, setCompareTo] = useState('')
  const [statements, setStatements] = useState<string[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!target.connectionId || !target.database) return
    window.onedb.tree
      .tables(target.connectionId, target.database, target.schema)
      .then((list) => {
        const rest = list.filter((x) => x !== target.table)
        setTables(rest)
        setCompareTo(rest[0] ?? '')
      })
      .catch((e) => setError((e as Error).message))
  }, [target])

  async function run(): Promise<void> {
    if (!target.connectionId || !target.database || !target.table || !compareTo) return
    setBusy(true)
    setError(null)
    try {
      const ddl = await window.onedb.sql.diffSchema(
        target.connectionId,
        target.database,
        target.schema,
        target.table,
        compareTo
      )
      setStatements(ddl.filter((d) => !d.trim().startsWith('--')))
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      title={t.diff.title}
      onClose={onClose}
      width={680}
      footer={
        <>
          <Button onClick={onClose}>{t.common.close}</Button>
          <Button variant="primary" icon={<GitCompare size={13} />} onClick={() => void run()} disabled={busy || !compareTo}>
            {t.diff.run}
          </Button>
        </>
      }
    >
      <p className="mb-3 text-[13px] text-fg-muted">{t.diff.desc.replace('{table}', target.table ?? '')}</p>
      <div className="mb-3 flex items-center gap-2">
        <span className="text-xs text-fg-muted">{t.diff.target}</span>
        <div className="w-56">
          <Select value={compareTo} onChange={setCompareTo} options={tables.map((x) => ({ value: x, label: x }))} />
        </div>
        {statements.length > 0 && (
          <Button
            size="sm"
            variant="ghost"
            icon={<Copy size={13} />}
            className="ml-auto"
            onClick={() => {
              void navigator.clipboard
                .writeText(statements.join('\n'))
                .then(() => app.toast('success', t.common.copied))
                .catch((e) => app.toast('error', (e as Error).message))
            }}
          >
            {t.diff.copy}
          </Button>
        )}
      </div>
      {error && <div className="mb-2 rounded-md border border-bad/40 bg-bad/10 px-3 py-2 text-xs text-bad">{error}</div>}
      <div className="rounded-md border border-line bg-code-bg p-3">
        {busy ? (
          <div className="flex items-center gap-2 text-xs text-fg-muted">
            <Spinner /> {t.ddl.loading}
          </div>
        ) : statements.length === 0 ? (
          <div className="text-xs text-fg-faint">{t.diff.noDiff}</div>
        ) : (
          <pre className="max-h-[45vh] overflow-auto font-code text-xs text-code-fg">{statements.join('\n')}</pre>
        )}
      </div>
    </Modal>
  )
}