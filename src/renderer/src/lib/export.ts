import { quoteIdent, sqlLiteral } from './sql'

/** 结果集导出：CSV / JSON / Markdown / INSERT 语句。 */

export type ExportFormat = 'csv' | 'json' | 'markdown' | 'insert'

export const EXPORT_FORMATS: ExportFormat[] = ['csv', 'json', 'markdown', 'insert']

function cellText(value: unknown): string {
  if (value === null || value === undefined) return ''
  if (typeof value === 'object') return JSON.stringify(value)
  return String(value)
}

function csvCell(text: string): string {
  if (/[",\n\r]/.test(text)) return '"' + text.replace(/"/g, '""') + '"'
  return text
}

export function formatRows(
  format: ExportFormat,
  columns: string[],
  rows: unknown[][],
  opts?: { table?: string; dialect?: string }
): string {
  if (format === 'csv') {
    const lines = [columns.map(csvCell).join(',')]
    for (const row of rows) lines.push(row.map((v) => csvCell(cellText(v))).join(','))
    return lines.join('\n')
  }
  if (format === 'json') {
    const list = rows.map((row) => {
      const item: Record<string, unknown> = {}
      columns.forEach((c, i) => {
        item[c] = row[i] === undefined ? null : row[i]
      })
      return item
    })
    return JSON.stringify(list, null, 2)
  }
  if (format === 'markdown') {
    const lines = ['| ' + columns.join(' | ') + ' |', '| ' + columns.map(() => '---').join(' | ') + ' |']
    for (const row of rows) {
      lines.push('| ' + row.map((v) => cellText(v).replace(/\|/g, '\\|').replace(/\n/g, ' ')).join(' | ') + ' |')
    }
    return lines.join('\n')
  }
  const table = opts?.table ?? 'table'
  const columnList = columns.map((c) => quoteIdent(c, opts?.dialect)).join(', ')
  return rows
    .map(
      (row) =>
        `INSERT INTO ${table} (${columnList}) VALUES (${row
          .map((v) => sqlLiteral(v, opts?.dialect))
          .join(', ')});`
    )
    .join('\n')
}

const EXT: Record<ExportFormat, string> = { csv: 'csv', json: 'json', markdown: 'md', insert: 'sql' }

export async function copyText(text: string): Promise<void> {
  await navigator.clipboard.writeText(text)
}

export function downloadText(filename: string, text: string, format: ExportFormat): void {
  const base = filename.replace(/\.[^.]+$/, '')
  const blob = new Blob([text], { type: 'text/plain;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `${base}.${EXT[format]}`
  a.click()
  URL.revokeObjectURL(url)
}