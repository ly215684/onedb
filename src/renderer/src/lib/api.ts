import { currentWindow, isMyGo } from 'mygo-runtime'
import type {
  ConnectionConfig,
  CreateTableSpec,
  MongoDocResult,
  PendingChange,
  QueryRequest,
  QueryResult,
  RedisKeyInfo,
  RedisValue,
  SchemaChange,
  TableSchema,
  TestResult,
  UpdateState
} from './mygo'
import { App, Conn, Db, Mongo, Redis, Settings, Sql, Tree, Updater, events } from './mygo'

/**
 * 把 `mygo generate` 生成的绑定包装成原有 `window.onedb` 形状，
 * 让业务页面无需关心底层是 `mygo generate` 生成的绑定还是其他实现。
 */
export const onedb = {
  win: {
    minimize: (): void => {
      if (isMyGo()) void currentWindow.minimize()
    },
    maximize: (): void => {
      if (isMyGo()) void currentWindow.toggleMaximize()
    },
    close: (): void => {
      if (isMyGo()) void currentWindow.close()
    }
  },
  conn: {
    list: (): Promise<ConnectionConfig[]> => Conn.list(),
    save: (list: ConnectionConfig[]): Promise<boolean> => Conn.save(list),
    test: (config: ConnectionConfig): Promise<TestResult> => Conn.test(config),
    connect: (config: ConnectionConfig): Promise<{ version: string }> => Conn.connect(config),
    disconnect: (id: string): Promise<boolean> => Conn.disconnect(id),
    isConnected: (id: string): Promise<boolean> => Conn.isConnected(id)
  },
  tree: {
    databases: (id: string): Promise<string[]> => Tree.databases(id),
    schemas: (id: string, db: string): Promise<string[]> => Tree.schemas(id, db),
    tables: (id: string, db: string, schema?: string): Promise<string[]> => Tree.tables(id, db, schema ?? ''),
    collections: (id: string, db: string): Promise<string[]> => Tree.collections(id, db),
    indexes: (id: string, db: string, col: string): Promise<string[]> => Tree.indexes(id, db, col)
  },
  db: {
    createDatabase: (id: string, name: string): Promise<void> => Db.createDatabase(id, name),
    dropDatabase: (id: string, db: string): Promise<void> => Db.dropDatabase(id, db),
    createTable: (id: string, db: string, schema: string | undefined, spec: CreateTableSpec): Promise<void> =>
      Db.createTable(id, db, schema ?? '', spec),
    dropTable: (id: string, db: string, schema: string | undefined, table: string): Promise<void> =>
      Db.dropTable(id, db, schema ?? '', table),
    truncateTable: (id: string, db: string, schema: string | undefined, table: string): Promise<void> =>
      Db.truncateTable(id, db, schema ?? '', table),
    renameTable: (id: string, db: string, schema: string | undefined, oldName: string, newName: string): Promise<void> =>
      Db.renameTable(id, db, schema ?? '', oldName, newName)
  },
  sql: {
    query: (id: string, req: QueryRequest): Promise<QueryResult> => Sql.query(id, req),
    schema: (id: string, db: string, schema: string | undefined, table: string): Promise<TableSchema> =>
      Sql.schema(id, db, schema ?? '', table),
    applySchema: (id: string, change: SchemaChange): Promise<string[]> => Sql.applySchema(id, change),
    applyData: (
      id: string,
      db: string,
      schema: string | undefined,
      table: string,
      changes: PendingChange[]
    ): Promise<number> => Sql.applyData(id, db, schema ?? '', table, changes),
    er: (id: string, db: string, schema?: string) => Sql.er(id, db, schema ?? '')
  },
  mongo: {
    find: (
      id: string,
      db: string,
      col: string,
      filter: string | undefined,
      page: number,
      size: number
    ): Promise<MongoDocResult> => Mongo.find(id, db, col, filter ?? '', page, size),
    count: (id: string, db: string, col: string): Promise<number> => Mongo.count(id, db, col),
    insert: (id: string, db: string, col: string, doc: string): Promise<string> => Mongo.insert(id, db, col, doc),
    updateField: (
      id: string,
      db: string,
      col: string,
      docId: string,
      field: string,
      valueJson: string
    ): Promise<number> => Mongo.updateField(id, db, col, docId, field, valueJson),
    delete: (id: string, db: string, col: string, docId: string): Promise<number> =>
      Mongo.delete(id, db, col, docId),
    createCollection: (id: string, db: string, name: string): Promise<void> => Mongo.createCollection(id, db, name),
    dropCollection: (id: string, db: string, name: string): Promise<void> => Mongo.dropCollection(id, db, name),
    clearCollection: (id: string, db: string, name: string): Promise<void> => Mongo.clearCollection(id, db, name),
    renameCollection: (id: string, db: string, oldName: string, newName: string): Promise<void> =>
      Mongo.renameCollection(id, db, oldName, newName),
    dropDatabase: (id: string, db: string): Promise<void> => Mongo.dropDatabase(id, db)
  },
  redis: {
    scan: (id: string, db: number, pattern: string): Promise<RedisKeyInfo[]> => Redis.scan(id, db, pattern),
    value: (id: string, db: number, key: string): Promise<RedisValue> => Redis.value(id, db, key),
    set: (id: string, db: number, key: string, val: string, ttl?: number): Promise<void> =>
      Redis.set(id, db, key, val, ttl ?? 0),
    delete: (id: string, db: number, key: string): Promise<number> => Redis.delete(id, db, key),
    stats: (id: string, db: number): Promise<{ keys: number; memory: string }> => Redis.stats(id, db)
  },
  settings: {
    load: () => Settings.load(),
    save: (s: Parameters<typeof Settings.save>[0]): Promise<boolean> => Settings.save(s)
  },
  app: {
    version: (): Promise<string> => App.version()
  },
  updater: {
    state: (): Promise<UpdateState> => Updater.state(),
    check: (): Promise<UpdateState> => Updater.check(),
    download: (): Promise<UpdateState> => Updater.download(),
    install: (): Promise<boolean> => Updater.install(),
    /** 订阅主进程推送的更新状态；返回取消订阅函数 */
    onChanged: (cb: (s: UpdateState) => void): (() => void) => events.updateChanged.on(cb)
  }
}

export type OneDBApi = typeof onedb