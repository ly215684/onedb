import { useEffect, useRef, useState } from 'react'
import { ChevronDown, Clipboard, Download } from 'lucide-react'
import { useT } from '../lib/i18n'
import { useApp } from '../store/useApp'
import { EXPORT_FORMATS, copyText, downloadText, formatRows, type ExportFormat } from '../lib/export'
import { Button } from './ui/primitives'

/** 结果集导出菜单：CSV / JSON / Markdown / INSERT，支持复制与下载。 */
export function ExportMenu({
  columns,
  rows,
  filename,
  table,
  dialect
}: {
  columns: string[]
  rows: unknown[][]
  filename: string
  table?: string
  dialect?: string
}): React.JSX.Element {
  const t = useT()
  const app = useApp()
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const onDown = (e: MouseEvent): void => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false)
    }
    window.addEventListener('mousedown', onDown)
    return () => window.removeEventListener('mousedown', onDown)
  }, [open])

  const label: Record<ExportFormat, string> = {
    csv: t.export.csv,
    json: t.export.json,
    markdown: t.export.markdown,
    insert: t.export.insert
  }

  function build(format: ExportFormat): string {
    return formatRows(format, columns, rows, { table, dialect })
  }

  async function onCopy(format: ExportFormat): Promise<void> {
    setOpen(false)
    if (!columns.length || !rows.length) {
      app.toast('info', t.export.empty)
      return
    }
    try {
      await copyText(build(format))
      app.toast('success', t.export.copied)
    } catch (e) {
      app.toast('error', (e as Error).message)
    }
  }

  function onDownload(format: ExportFormat): void {
    setOpen(false)
    if (!columns.length || !rows.length) {
      app.toast('info', t.export.empty)
      return
    }
    downloadText(filename, build(format), format)
  }

  return (
    <div className="relative" ref={ref}>
      <Button size="sm" variant="ghost" icon={<Download size={13} />} onClick={() => setOpen((v) => !v)}>
        {t.sql.export}
        <ChevronDown size={12} />
      </Button>
      {open && (
        <div className="absolute right-0 top-8 z-50 w-56 rounded-md border border-line bg-raised p-1 shadow-xl">
          {EXPORT_FORMATS.map((format) => (
            <div key={format} className="flex items-center gap-1 rounded px-1 hover:bg-accent-soft">
              <span className="flex-1 px-2 py-1 text-xs text-fg">{label[format]}</span>
              <button
                title={t.export.copy}
                className="flex h-6 w-6 items-center justify-center rounded text-fg-muted hover:text-accent"
                onClick={() => void onCopy(format)}
              >
                <Clipboard size={12} />
              </button>
              <button
                title={t.export.download}
                className="flex h-6 w-6 items-center justify-center rounded text-fg-muted hover:text-accent"
                onClick={() => onDownload(format)}
              >
                <Download size={12} />
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}