/** SQL 标识符 / 字面量 / 条件拼接，供数据网格与结构编辑复用。 */

export type SqlDialect = string | undefined

export function quoteIdent(name: string, dialect?: string): string {
  if (dialect === 'mysql') return '`' + name.replace(/`/g, '``') + '`'
  return '"' + name.replace(/"/g, '""') + '"'
}

export function fullTable(table: string, dialect?: string, schema?: string): string {
  if (dialect === 'postgres' && schema && schema !== 'public') {
    return `${quoteIdent(schema, dialect)}.${quoteIdent(table, dialect)}`
  }
  return quoteIdent(table, dialect)
}

export function sqlLiteral(value: unknown, dialect?: string): string {
  if (value === null || value === undefined) return 'NULL'
  if (typeof value === 'number') return String(value)
  if (typeof value === 'boolean') return dialect === 'postgres' ? (value ? 'TRUE' : 'FALSE') : value ? '1' : '0'
  return "'" + String(value).replace(/'/g, "''") + "'"
}

export type FilterOp = '=' | '!=' | '>' | '>=' | '<' | '<=' | 'LIKE' | 'NOT LIKE' | 'IS NULL' | 'IS NOT NULL'

export interface Filter {
  column: string
  op: FilterOp
  value: string
}

export const FILTER_OPS: FilterOp[] = ['=', '!=', '>', '>=', '<', '<=', 'LIKE', 'NOT LIKE', 'IS NULL', 'IS NOT NULL']

export function buildFilter(filter: Filter, dialect?: string): string {
  const column = quoteIdent(filter.column, dialect)
  if (filter.op === 'IS NULL' || filter.op === 'IS NOT NULL') return `${column} ${filter.op}`
  if (filter.op === 'LIKE' || filter.op === 'NOT LIKE') {
    return `${column} ${filter.op} ${sqlLiteral(`%${filter.value}%`, dialect)}`
  }
  return `${column} ${filter.op} ${sqlLiteral(filter.value, dialect)}`
}

export function buildWhere(filters: Filter[], dialect?: string): string {
  const parts = filters
    .filter((f) => f.column && f.op && (f.op === 'IS NULL' || f.op === 'IS NOT NULL' || f.value !== ''))
    .map((f) => buildFilter(f, dialect))
  return parts.length ? ' WHERE ' + parts.join(' AND ') : ''
}