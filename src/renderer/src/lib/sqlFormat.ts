import { format } from 'sql-formatter'

/** 按连接类型选择 SQL 方言并格式化。 */
export function formatSql(statement: string, dialect?: string): string {
  const language = dialect === 'postgres' ? 'postgresql' : dialect === 'sqlite' ? 'sqlite' : 'mysql'
  return format(statement, { language })
}