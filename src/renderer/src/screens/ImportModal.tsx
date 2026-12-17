import { useEffect, useState } from 'react'
import { FileUp, Upload, Loader2 } from 'lucide-react'
import { useT } from '../lib/i18n'
import { useApp } from '../store/useApp'
import { Badge, Button, Field, Input, Modal, Select, Toggle, cx } from '../components/ui/primitives'
import { ConfirmDialog } from '../components/ui/dialogs'
import type { ColumnDef, ImportOptions, ImportPreview, ImportResult } from '@/lib/mygo'

/** CSV / Excel 整表导入弹窗。 */
export function ImportModal({
  connectionId,
  database,
  schema,
  table,
  onClose,
  onImported
}: {
  connectionId: string
  database: string
  schema?: string
  table: string
  onClose: () => void
  onImported?: () => void
}): React.JSX.Element {
  const t = useT()
  const app = useApp()
  const [columns, setColumns] = useState<ColumnDef[]>([])
  const [path, setPath] = useState('')
  const [sheets, setSheets] = useState<string[]>([])
  const [sheet, setSheet] = useState('')
  const [hasHeader, setHasHeader] = useState(true)
  const [delimiter, setDelimiter] = useState(',')
  const [encoding, setEncoding] = useState('utf-8')
  const [emptyAsNull, setEmptyAsNull] = useState(false)
  const [preview, setPreview] = useState<ImportPreview | null>(null)
  const [mapping, setMapping] = useState<Record<number, string>>({})
  const [mode, setMode] = useState<'append' | 'truncate'>('append')
  const [confirmTruncate, setConfirmTruncate] = useState(false)
  const [busy, setBusy] = useState(false)
  const [running, setRunning] = useState(false)
  const [result, setResult] = useState<ImportResult | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    window.onedb.sql
      .schema(connectionId, database, schema, table)
      .then((s) => setColumns(s.columns))
      .catch((e) => setError((e as Error).message))
  }, [connectionId, database, schema, table])

  function buildOptions(filePath = path): ImportOptions {
    return {
      path: filePath,
      sheet,
      hasHeader,
      delimiter,
      encoding,
      emptyAsNull,
      mode,
      mapping: Object.entries(mapping)
        .filter(([, target]) => target)
        .map(([source, target]) => ({ source: Number(source), target }))
    }
  }

  async function previewFile(filePath = path): Promise<void> {
    if (!filePath) {
      setError(t.import.needFile)
      return
    }
    setBusy(true)
    setError(null)
    setResult(null)
    try {
      const p = await window.onedb.import.preview(buildOptions(filePath))
      setPreview(p)
      if (p.sheets && p.sheets.length) {
        setSheets(p.sheets)
        setSheet((cur) => (cur && p.sheets!.includes(cur) ? cur : p.sheets![0]))
      }
      const next: Record<number, string> = {}
      p.headers.forEach((header, i) => {
        const match = columns.find((c) => c.name.toLowerCase() === header.trim().toLowerCase())
        if (match) next[i] = match.name
      })
      setMapping(next)
    } catch (e) {
      setError((e as Error).message)
      setPreview(null)
    } finally {
      setBusy(false)
    }
  }

  async function pick(): Promise<void> {
    try {
      const picked = await window.onedb.import.pickFile()
      if (!picked) return
      setPath(picked)
      await previewFile(picked)
    } catch (e) {
      setError((e as Error).message)
    }
  }

  async function run(): Promise<void> {
    const opts = buildOptions()
    if (!opts.mapping.length) {
      setError(t.import.needMapping)
      return
    }
    if (!preview) {
      setError(t.import.needFile)
      return
    }
    setRunning(true)
    setError(null)
    try {
      const r = await window.onedb.import.run(connectionId, database, schema, table, opts)
      setResult(r)
      if (r.imported > 0) onImported?.()
      if (r.failed > 0) {
        app.toast('error', t.import.result.replace('{total}', String(r.total)).replace('{imported}', String(r.imported)).replace('{failed}', String(r.failed)))
      } else {
        app.toast('success', t.import.result.replace('{total}', String(r.total)).replace('{imported}', String(r.imported)).replace('{failed}', String(r.failed)))
      }
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setRunning(false)
    }
  }

  const ext = path.split('.').pop()?.toLowerCase()
  const isExcel = ext === 'xlsx' || ext === 'xlsm'

  return (
    <Modal
      title={`${t.import.title} · ${table}`}
      onClose={() => {
        if (!running) onClose()
      }}
      width={780}
      footer={
        <>
          <Button onClick={onClose} disabled={running}>
            {t.common.close}
          </Button>
          <Button
            variant="primary"
            icon={running ? <Loader2 size={13} className="animate-spin" /> : <Upload size={13} />}
            disabled={running || !preview || !Object.values(mapping).some(Boolean)}
            onClick={() => {
              if (mode === 'truncate') setConfirmTruncate(true)
              else void run()
            }}
          >
            {running ? t.import.running : t.import.run}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="flex items-end gap-2">
          <div className="flex-1">
            <Field label={t.import.path}>
              <Input value={path} readOnly placeholder="…" />
            </Field>
          </div>
          <Button icon={<FileUp size={13} />} onClick={() => void pick()} disabled={busy}>
            {t.import.pick}
          </Button>
        </div>

        <div className="grid grid-cols-4 items-end gap-3">
          {isExcel && (
            <Field label={t.import.sheet}>
              <Select value={sheet} onChange={setSheet} options={sheets.map((s) => ({ value: s, label: s }))} />
            </Field>
          )}
          {!isExcel && (
            <>
              <Field label={t.import.delimiter}>
                <Input value={delimiter} maxLength={1} onChange={(e) => setDelimiter(e.target.value)} />
              </Field>
              <Field label={t.import.encoding}>
                <Select
                  value={encoding}
                  onChange={setEncoding}
                  options={[
                    { value: 'utf-8', label: 'UTF-8' },
                    { value: 'gbk', label: 'GBK' }
                  ]}
                />
              </Field>
            </>
          )}
          <div className="flex flex-col gap-1">
            <span className="text-xs font-medium text-fg-muted">{t.import.hasHeader}</span>
            <Toggle checked={hasHeader} onChange={setHasHeader} />
          </div>
          <div className="flex flex-col gap-1">
            <span className="text-xs font-medium text-fg-muted">{t.import.emptyAsNull}</span>
            <Toggle checked={emptyAsNull} onChange={setEmptyAsNull} />
          </div>
          <Button size="sm" icon={busy ? <Loader2 size={13} className="animate-spin" /> : undefined} onClick={() => void previewFile()} disabled={busy || !path}>
            {busy ? t.import.previewing : t.import.preview}
          </Button>
        </div>

        {error && <div className="rounded-md border border-bad/40 bg-bad/10 px-3 py-2 text-xs text-bad">{error}</div>}

        {preview && (
          <>
            <div className="flex items-center gap-2 text-xs text-fg-muted">
              <Badge color="var(--info)">{t.import.rowsFound.replace('{n}', String(preview.totalRows))}</Badge>
              <span>{t.import.mapping}</span>
            </div>

            <div className="max-h-64 overflow-auto rounded-md border border-line">
              <table className="w-full border-separate border-spacing-0 text-[12px]">
                <thead className="sticky top-0 bg-raised">
                  <tr>
                    {preview.headers.map((header, i) => (
                      <th key={i} className="border-b border-r border-line px-2 py-1 text-left font-semibold text-fg">
                        <div className="mb-1 truncate text-[11px] text-fg-muted">{header || `#${i + 1}`}</div>
                        <Select
                          value={mapping[i] ?? ''}
                          onChange={(v) => setMapping((prev) => ({ ...prev, [i]: v }))}
                          options={[{ value: '', label: t.import.ignore }, ...columns.map((c) => ({ value: c.name, label: c.name }))]}
                          className="h-7 text-[11px]"
                        />
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {preview.rows.map((row, r) => (
                    <tr key={r} className={cx(r % 2 === 1 && 'bg-canvas/40')}>
                      {preview.headers.map((_, c) => (
                        <td key={c} className="max-w-[180px] truncate border-b border-r border-line-soft px-2 py-1 font-code text-fg">
                          {row[c] ?? ''}
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            <div className="flex items-center gap-3">
              <span className="text-xs text-fg-muted">{t.import.mode}</span>
              {(['append', 'truncate'] as const).map((m) => (
                <label key={m} className="flex cursor-pointer items-center gap-1.5 text-xs text-fg">
                  <input type="radio" checked={mode === m} onChange={() => setMode(m)} />
                  {m === 'append' ? t.import.append : t.import.truncate}
                </label>
              ))}
            </div>
          </>
        )}

        {result && (
          <div className="rounded-md border border-line bg-canvas p-3 text-xs text-fg">
            <div>
              {t.import.result
                .replace('{total}', String(result.total))
                .replace('{imported}', String(result.imported))
                .replace('{failed}', String(result.failed))}
            </div>
            {result.errors && result.errors.length > 0 && (
              <div className="mt-2">
                <div className="mb-1 text-[11px] font-medium text-fg-muted">{t.import.errors}</div>
                <div className="max-h-32 overflow-auto font-code text-[11px] text-bad">{result.errors.join('\n')}</div>
              </div>
            )}
          </div>
        )}
      </div>

      {confirmTruncate && (
        <ConfirmDialog
          title={t.import.truncate}
          message={t.import.truncateConfirm.replace('{table}', table)}
          confirmText={t.import.run}
          danger
          onConfirm={run}
          onClose={() => setConfirmTruncate(false)}
        />
      )}
    </Modal>
  )
}