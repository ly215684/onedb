import { currentWindow, isMyGo } from 'mygo-runtime'
import type {
  Catalog,
  ConnectionConfig,
  CreateTableSpec,
  DbObject,
  ImportOptions,
  ImportPreview,
  ImportResult,
  MongoDocResult,
  MongoIndexDef,
  PendingChange,
  QueryHistoryEntry,
  QueryRequest,
  QueryResult,
  RedisCommandResult,
  RedisKeyInfo,
  RedisValue,
  SchemaChange,
  SqlSnippet,
  TableSchema,
  TestResult,
  UpdateState
} from './mygo'
import { App, Conn, Db, Import, Mongo, Redis, Settings, Sql, Tree, Updater, Workspace, events } from './mygo'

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
    indexes: (id: string, db: string, col: string): Promise<string[]> => Tree.indexes(id, db, col),
    objects: (id: string, db: string, schema: string | undefined, kind: string): Promise<DbObject[]> =>
      Tree.objects(id, db, schema ?? '', kind),
    search: (id: string, db: string, schema: string | undefined, keyword: string): Promise<DbObject[]> =>
      Tree.search(id, db, schema ?? '', keyword)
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
    er: (id: string, db: string, schema?: string) => Sql.er(id, db, schema ?? ''),
    explain: (id: string, db: string, schema: string | undefined, statement: string): Promise<QueryResult> =>
      Sql.explain(id, db, schema ?? '', statement),
    catalog: (id: string, db: string, schema?: string): Promise<Catalog> => Sql.catalog(id, db, schema ?? ''),
    objectDDL: (id: string, db: string, schema: string | undefined, kind: string, name: string): Promise<string> =>
      Sql.objectDDL(id, db, schema ?? '', kind, name),
    dropObject: (id: string, db: string, schema: string | undefined, kind: string, name: string): Promise<void> =>
      Sql.dropObject(id, db, schema ?? '', kind, name),
    execDDL: (id: string, db: string, schema: string | undefined, statements: string[]): Promise<void> =>
      Sql.execDDL(id, db, schema ?? '', statements),
    previewData: (
      id: string,
      db: string,
      schema: string | undefined,
      table: string,
      changes: PendingChange[]
    ): Promise<string[]> => Sql.previewData(id, db, schema ?? '', table, changes),
    diffSchema: (
      id: string,
      db: string,
      schema: string | undefined,
      fromTable: string,
      toTable: string
    ): Promise<string[]> => Sql.diffSchema(id, db, schema ?? '', fromTable, toTable)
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
    dropDatabase: (id: string, db: string): Promise<void> => Mongo.dropDatabase(id, db),
    replace: (id: string, db: string, col: string, docId: string, docJson: string): Promise<number> =>
      Mongo.replace(id, db, col, docId, docJson),
    indexes: (id: string, db: string, col: string): Promise<MongoIndexDef[]> => Mongo.indexes(id, db, col),
    createIndex: (id: string, db: string, col: string, keysJson: string, unique: boolean): Promise<void> =>
      Mongo.createIndex(id, db, col, keysJson, unique),
    dropIndex: (id: string, db: string, col: string, name: string): Promise<void> =>
      Mongo.dropIndex(id, db, col, name),
    aggregate: (id: string, db: string, col: string, pipelineJson: string, limit: number): Promise<QueryResult> =>
      Mongo.aggregate(id, db, col, pipelineJson, limit)
  },
  redis: {
    scan: (id: string, db: number, pattern: string): Promise<RedisKeyInfo[]> => Redis.scan(id, db, pattern),
    value: (id: string, db: number, key: string): Promise<RedisValue> => Redis.value(id, db, key),
    set: (id: string, db: number, key: string, val: string, ttl?: number): Promise<void> =>
      Redis.set(id, db, key, val, ttl ?? 0),
    delete: (id: string, db: number, key: string): Promise<number> => Redis.delete(id, db, key),
    stats: (id: string, db: number): Promise<{ keys: number; memory: string }> => Redis.stats(id, db),
    command: (id: string, db: number, command: string): Promise<RedisCommandResult> => Redis.command(id, db, command),
    rename: (id: string, db: number, key: string, newKey: string): Promise<void> => Redis.rename(id, db, key, newKey),
    expire: (id: string, db: number, key: string, ttl: number): Promise<void> => Redis.expire(id, db, key, ttl),
    hashSet: (id: string, db: number, key: string, field: string, value: string): Promise<void> =>
      Redis.hashSet(id, db, key, field, value),
    hashDelete: (id: string, db: number, key: string, field: string): Promise<void> =>
      Redis.hashDelete(id, db, key, field),
    listPush: (id: string, db: number, key: string, value: string): Promise<void> => Redis.listPush(id, db, key, value),
    listSet: (id: string, db: number, key: string, index: number, value: string): Promise<void> =>
      Redis.listSet(id, db, key, index, value),
    listRemove: (id: string, db: number, key: string, index: number): Promise<void> =>
      Redis.listRemove(id, db, key, index),
    setAdd: (id: string, db: number, key: string, member: string): Promise<void> =>
      Redis.setAdd(id, db, key, member),
    setRemove: (id: string, db: number, key: string, member: string): Promise<void> =>
      Redis.setRemove(id, db, key, member),
    zAdd: (id: string, db: number, key: string, member: string, score: number): Promise<void> =>
      Redis.zAdd(id, db, key, member, score),
    zRemove: (id: string, db: number, key: string, member: string): Promise<void> =>
      Redis.zRemove(id, db, key, member),
    deletePattern: (id: string, db: number, pattern: string): Promise<number> =>
      Redis.deletePattern(id, db, pattern)
  },
  workspace: {
    history: (): Promise<QueryHistoryEntry[]> => Workspace.history(),
    appendHistory: (entry: QueryHistoryEntry): Promise<boolean> => Workspace.appendHistory(entry),
    clearHistory: (): Promise<boolean> => Workspace.clearHistory(),
    snippets: (): Promise<SqlSnippet[]> => Workspace.snippets(),
    saveSnippet: (snippet: SqlSnippet): Promise<SqlSnippet> => Workspace.saveSnippet(snippet),
    deleteSnippet: (id: string): Promise<boolean> => Workspace.deleteSnippet(id)
  },
  import: {
    pickFile: (): Promise<string> => Import.pickFile(),
    preview: (opts: ImportOptions): Promise<ImportPreview> => Import.preview(opts),
    run: (id: string, db: string, schema: string | undefined, table: string, opts: ImportOptions): Promise<ImportResult> =>
      Import.run(id, db, schema ?? '', table, opts)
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