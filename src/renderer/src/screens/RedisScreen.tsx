import { useCallback, useEffect, useState } from 'react'
import { RefreshCw, Trash2, Hash, Search, Save, KeyRound, Plus, Terminal, Pencil, Eraser } from 'lucide-react'
import { useApp, type Tab } from '../store/useApp'
import { useT } from '../lib/i18n'
import { Button, Badge, Input, Select, cx } from '../components/ui/primitives'
import { ConfirmDialog, PromptDialog } from '../components/ui/dialogs'
import type { RedisCommandResult, RedisKeyInfo, RedisValue } from '@/lib/mygo'

const TYPE_COLOR: Record<string, string> = {
  string: 'var(--db-redis)',
  hash: '#8A2EDD',
  list: '#22A2D9',
  set: '#2EB25E',
  zset: '#E1A125'
}

export function RedisScreen({ tab }: { tab: Tab }): React.JSX.Element {
  const app = useApp()
  const t = useT()
  const conn = app.connections.find((c) => c.id === tab.connectionId)
  const db = tab.redisDb ?? 0

  const [pattern, setPattern] = useState('*')
  const [keys, setKeys] = useState<RedisKeyInfo[]>([])
  const [stats, setStats] = useState<{ keys: number; memory: string } | null>(null)
  const [sel, setSel] = useState<string | null>(tab.key ?? null)
  const [detail, setDetail] = useState<RedisValue | null>(null)
  const [draft, setDraft] = useState('')
  const [ttl, setTtl] = useState('0')
  const [loading, setLoading] = useState(false)
  const [err, setErr] = useState<string | null>(null)

  const [newKeyOpen, setNewKeyOpen] = useState(false)
  const [newKey, setNewKey] = useState({ name: '', type: 'string', value: '' })
  const [renameOpen, setRenameOpen] = useState(false)
  const [bulkOpen, setBulkOpen] = useState(false)
  const [consoleOpen, setConsoleOpen] = useState(false)
  const [command, setCommand] = useState('')
  const [commandResult, setCommandResult] = useState<RedisCommandResult | null>(null)
  const [addField, setAddField] = useState({ field: '', value: '' })
  const [pushValue, setPushValue] = useState('')
  const [member, setMember] = useState({ member: '', score: '0' })

  const loadKeys = useCallback(async (): Promise<void> => {
    if (!conn) return
    setLoading(true)
    try {
      const [k, s] = await Promise.all([
        window.onedb.redis.scan(conn.id, db, pattern || '*'),
        window.onedb.redis.stats(conn.id, db)
      ])
      setKeys(k)
      setStats(s)
    } catch (e) {
      setErr((e as Error).message)
    } finally {
      setLoading(false)
    }
  }, [conn, db, pattern])

  useEffect(() => {
    void loadKeys()
  }, [loadKeys])

  const openKey = useCallback(
    async (key: string): Promise<void> => {
      if (!conn) return
      setSel(key)
      setDetail(null)
      try {
        const v = await window.onedb.redis.value(conn.id, db, key)
        setDetail(v)
        setDraft(typeof v.value === 'string' ? v.value : JSON.stringify(v.value, null, 2))
        setTtl(String(v.ttl > 0 ? v.ttl : 0))
      } catch (e) {
        setErr((e as Error).message)
      }
    },
    [conn, db]
  )

  useEffect(() => {
    if (sel) void openKey(sel)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sel])

  async function saveString(): Promise<void> {
    if (!conn || !detail) return
    try {
      await window.onedb.redis.set(conn.id, db, detail.key, draft)
      app.toast('success', t.redis.updated)
      await openKey(detail.key)
    } catch (e) {
      app.toast('error', (e as Error).message)
    }
  }

  async function del(key: string): Promise<void> {
    if (!conn) return
    try {
      await window.onedb.redis.delete(conn.id, db, key)
      app.toast('success', `${t.redis.deleted} ${key}`)
      if (sel === key) {
        setSel(null)
        setDetail(null)
      }
      await loadKeys()
    } catch (e) {
      app.toast('error', (e as Error).message)
    }
  }

  async function afterWrite(refreshKey = true): Promise<void> {
    if (refreshKey && sel) await openKey(sel)
    await loadKeys()
  }

  async function createKey(): Promise<void> {
    if (!conn || !newKey.name.trim()) return
    try {
      const key = newKey.name.trim()
      if (newKey.type === 'string') {
        await window.onedb.redis.set(conn.id, db, key, newKey.value)
      } else if (newKey.type === 'hash') {
        await window.onedb.redis.hashSet(conn.id, db, key, addField.field || 'field', newKey.value)
      } else if (newKey.type === 'list') {
        await window.onedb.redis.listPush(conn.id, db, key, newKey.value)
      } else if (newKey.type === 'set') {
        await window.onedb.redis.setAdd(conn.id, db, key, newKey.value)
      } else {
        await window.onedb.redis.zAdd(conn.id, db, key, newKey.value, Number(newKey.value) || 0)
      }
      app.toast('success', t.redis.created)
      setNewKeyOpen(false)
      setNewKey({ name: '', type: 'string', value: '' })
      await loadKeys()
      setSel(key)
    } catch (e) {
      app.toast('error', (e as Error).message)
    }
  }

  async function saveTtl(): Promise<void> {
    if (!conn || !sel) return
    try {
      await window.onedb.redis.expire(conn.id, db, sel, Number(ttl) || 0)
      app.toast('success', t.redis.ttlSaved)
      await afterWrite()
    } catch (e) {
      app.toast('error', (e as Error).message)
    }
  }

  async function runCommand(): Promise<void> {
    if (!conn || !command.trim()) return
    try {
      setCommandResult(await window.onedb.redis.command(conn.id, db, command))
      await loadKeys()
      if (sel) await openKey(sel)
    } catch (e) {
      setCommandResult({ type: 'string', value: (e as Error).message })
    }
  }

  if (!conn) return <div className="p-6 text-sm text-fg-muted">{t.sql.connInvalid}</div>

  const map = detail && typeof detail.value === 'object' && !Array.isArray(detail.value) ? (detail.value as Record<string, string>) : null
  const list = detail && Array.isArray(detail.value) ? (detail.value as unknown[]).map(String) : null
  const zsetPairs: { member: string; score: string }[] = []
  if (list && detail?.type === 'zset') {
    for (let i = 0; i + 1 < list.length; i += 2) zsetPairs.push({ member: list[i], score: list[i + 1] })
  }

  return (
    <div className="flex h-full">
      {/* 键列表 */}
      <div className="flex w-72 shrink-0 flex-col border-r border-line bg-surface">
        <div className="flex items-center gap-2 border-b border-line p-2.5">
          <Hash size={15} className="text-redis" />
          <span className="text-[13px] font-semibold text-fg">db{db}</span>
          {stats && (
            <span className="ml-auto text-[11px] text-fg-faint">
              {stats.keys} {t.redis.keys} · {stats.memory}
            </span>
          )}
        </div>
        <div className="flex items-center gap-1.5 border-b border-line px-2.5 py-2">
          <div className="flex h-7 flex-1 items-center gap-1.5 rounded-md border border-line bg-canvas px-2">
            <Search size={12} className="text-fg-faint" />
            <input
              value={pattern}
              onChange={(e) => setPattern(e.target.value)}
              placeholder={t.redis.matchPh}
              className="w-full bg-transparent font-code text-xs text-fg outline-none placeholder:text-fg-faint"
            />
          </div>
          <button className="flex h-7 w-7 items-center justify-center rounded text-fg-muted hover:bg-chrome-hover" onClick={() => void loadKeys()}>
            <RefreshCw size={13} className={cx(loading && 'animate-spin')} />
          </button>
        </div>
        <div className="flex items-center gap-1 border-b border-line px-2.5 py-1.5">
          <Button size="sm" variant="ghost" icon={<Plus size={12} />} onClick={() => setNewKeyOpen(true)}>
            {t.redis.newKey}
          </Button>
          <Button size="sm" variant="ghost" icon={<Eraser size={12} />} onClick={() => setBulkOpen(true)}>
            {t.redis.bulkDelete}
          </Button>
        </div>
        <div className="min-h-0 flex-1 overflow-auto">
          {err && <div className="m-2 rounded bg-bad/10 p-2 text-[11px] text-bad">{err}</div>}
          {keys.length === 0 && !err && <div className="p-6 text-center text-xs text-fg-faint">{t.redis.noKeys}</div>}
          {keys.map((k) => (
            <div
              key={k.key}
              onClick={() => setSel(k.key)}
              className={cx(
                'group flex cursor-pointer items-center gap-2 border-b border-line-soft px-2.5 py-1.5 text-xs hover:bg-chrome-hover',
                sel === k.key && 'bg-accent-soft'
              )}
            >
              <KeyRound size={12} style={{ color: TYPE_COLOR[k.type] ?? 'var(--text-secondary)' }} className="shrink-0" />
              <span className="truncate font-code text-fg">{k.key}</span>
              <span className="ml-auto flex shrink-0 items-center gap-1">
                <Badge color={TYPE_COLOR[k.type] ?? undefined}>{k.type}</Badge>
                <button
                  className="hidden text-fg-faint hover:text-bad group-hover:block"
                  onClick={(e) => {
                    e.stopPropagation()
                    void del(k.key)
                  }}
                >
                  <Trash2 size={12} />
                </button>
              </span>
            </div>
          ))}
        </div>
        <button
          className={cx('flex h-8 shrink-0 items-center gap-1.5 border-t border-line px-2.5 text-[11px] text-fg-muted hover:bg-chrome-hover', consoleOpen && 'bg-accent-soft text-accent')}
          onClick={() => setConsoleOpen((v) => !v)}
        >
          <Terminal size={12} /> {t.redis.command}
        </button>
      </div>

      {/* 详情 */}
      <div className="flex min-w-0 flex-1 flex-col bg-canvas">
        {!sel ? (
          <div className="flex h-full items-center justify-center text-sm text-fg-faint">{t.redis.selectKey}</div>
        ) : (
          <>
            <div className="flex flex-wrap items-center gap-2 border-b border-line bg-surface px-3 py-2">
              <span className="font-code text-[13px] text-fg">{sel}</span>
              {detail && <Badge color={TYPE_COLOR[detail.type] ?? undefined}>{detail.type}</Badge>}
              <span className="ml-2 text-[11px] text-fg-faint">{t.redis.ttlSeconds}</span>
              <Input className="h-7 w-24 text-xs" value={ttl} onChange={(e) => setTtl(e.target.value)} />
              <Button size="sm" variant="ghost" icon={<Save size={12} />} onClick={() => void saveTtl()}>
                {t.redis.saveTtl}
              </Button>
              <Button size="sm" variant="ghost" icon={<Pencil size={12} />} onClick={() => setRenameOpen(true)}>
                {t.redis.rename}
              </Button>
              <div className="ml-auto flex items-center gap-1">
                {detail?.type === 'string' && (
                  <Button size="sm" variant="primary" icon={<Save size={13} />} onClick={() => void saveString()}>
                    {t.common.save}
                  </Button>
                )}
                <Button size="sm" variant="ghost" icon={<Trash2 size={13} />} onClick={() => sel && void del(sel)}>
                  {t.common.delete}
                </Button>
              </div>
            </div>
            <div className="min-h-0 flex-1 overflow-auto p-3">
              {!detail ? (
                <div className="text-xs text-fg-faint">{t.redis.loading}</div>
              ) : detail.type === 'string' ? (
                <textarea
                  value={draft}
                  onChange={(e) => setDraft(e.target.value)}
                  className="h-full min-h-40 w-full resize-none rounded-md border border-line bg-code-bg p-3 font-code text-xs text-code-fg outline-none focus:border-accent"
                />
              ) : detail.type === 'hash' && map ? (
                <div className="overflow-hidden rounded-lg border border-line bg-surface">
                  {Object.entries(map).map(([field, value]) => (
                    <div key={field} className="group flex items-center gap-2 border-b border-line-soft px-2 py-1 last:border-0">
                      <span className="w-40 shrink-0 truncate font-code text-xs text-accent">{field}</span>
                      <input
                        defaultValue={value}
                        onBlur={async (e) => {
                          if (e.target.value === value) return
                          await window.onedb.redis.hashSet(conn.id, db, detail.key, field, e.target.value)
                          await afterWrite()
                        }}
                        className="flex-1 bg-transparent font-code text-xs text-fg outline-none"
                      />
                      <button
                        className="text-fg-faint opacity-0 hover:text-bad group-hover:opacity-100"
                        onClick={async () => {
                          await window.onedb.redis.hashDelete(conn.id, db, detail.key, field)
                          await afterWrite()
                        }}
                      >
                        <Trash2 size={12} />
                      </button>
                    </div>
                  ))}
                  <div className="flex items-center gap-2 border-t border-line px-2 py-1.5">
                    <input
                      placeholder={t.redis.field}
                      value={addField.field}
                      onChange={(e) => setAddField({ ...addField, field: e.target.value })}
                      className="w-40 rounded border border-line bg-canvas px-2 py-1 font-code text-xs text-fg outline-none"
                    />
                    <input
                      placeholder={t.redis.value}
                      value={addField.value}
                      onChange={(e) => setAddField({ ...addField, value: e.target.value })}
                      className="flex-1 rounded border border-line bg-canvas px-2 py-1 font-code text-xs text-fg outline-none"
                    />
                    <Button
                      size="sm"
                      variant="ghost"
                      icon={<Plus size={12} />}
                      onClick={async () => {
                        if (!addField.field) return
                        await window.onedb.redis.hashSet(conn.id, db, detail.key, addField.field, addField.value)
                        setAddField({ field: '', value: '' })
                        await afterWrite()
                      }}
                    >
                      {t.redis.add}
                    </Button>
                  </div>
                </div>
              ) : detail.type === 'list' && list ? (
                <div className="overflow-hidden rounded-lg border border-line bg-surface">
                  {list.map((value, i) => (
                    <div key={i} className="group flex items-center gap-2 border-b border-line-soft px-2 py-1 last:border-0">
                      <span className="w-10 shrink-0 font-mono text-[11px] text-fg-faint">[{i}]</span>
                      <input
                        defaultValue={value}
                        onBlur={async (e) => {
                          if (e.target.value === value) return
                          await window.onedb.redis.listSet(conn.id, db, detail.key, i, e.target.value)
                          await afterWrite()
                        }}
                        className="flex-1 bg-transparent font-code text-xs text-fg outline-none"
                      />
                      <button
                        className="text-fg-faint opacity-0 hover:text-bad group-hover:opacity-100"
                        onClick={async () => {
                          await window.onedb.redis.listRemove(conn.id, db, detail.key, i)
                          await afterWrite()
                        }}
                      >
                        <Trash2 size={12} />
                      </button>
                    </div>
                  ))}
                  <div className="flex items-center gap-2 border-t border-line px-2 py-1.5">
                    <input
                      placeholder={t.redis.element}
                      value={pushValue}
                      onChange={(e) => setPushValue(e.target.value)}
                      className="flex-1 rounded border border-line bg-canvas px-2 py-1 font-code text-xs text-fg outline-none"
                    />
                    <Button
                      size="sm"
                      variant="ghost"
                      icon={<Plus size={12} />}
                      onClick={async () => {
                        await window.onedb.redis.listPush(conn.id, db, detail.key, pushValue)
                        setPushValue('')
                        await afterWrite()
                      }}
                    >
                      {t.redis.push}
                    </Button>
                  </div>
                </div>
              ) : (detail.type === 'set' || detail.type === 'zset') && list ? (
                <div className="overflow-hidden rounded-lg border border-line bg-surface">
                  {(detail.type === 'zset' ? zsetPairs : list.map((m) => ({ member: m, score: '' }))).map((item) => (
                    <div key={item.member} className="group flex items-center gap-2 border-b border-line-soft px-3 py-1.5 last:border-0">
                      <span className="flex-1 truncate font-code text-xs text-fg">{item.member}</span>
                      {item.score !== '' && <span className="font-mono text-[11px] text-fg-faint">{item.score}</span>}
                      <button
                        className="text-fg-faint opacity-0 hover:text-bad group-hover:opacity-100"
                        onClick={async () => {
                          if (detail.type === 'zset') await window.onedb.redis.zRemove(conn.id, db, detail.key, item.member)
                          else await window.onedb.redis.setRemove(conn.id, db, detail.key, item.member)
                          await afterWrite()
                        }}
                      >
                        <Trash2 size={12} />
                      </button>
                    </div>
                  ))}
                  <div className="flex items-center gap-2 border-t border-line px-2 py-1.5">
                    <input
                      placeholder={t.redis.member}
                      value={member.member}
                      onChange={(e) => setMember({ ...member, member: e.target.value })}
                      className="flex-1 rounded border border-line bg-canvas px-2 py-1 font-code text-xs text-fg outline-none"
                    />
                    {detail.type === 'zset' && (
                      <input
                        placeholder={t.redis.score}
                        value={member.score}
                        onChange={(e) => setMember({ ...member, score: e.target.value })}
                        className="w-20 rounded border border-line bg-canvas px-2 py-1 font-code text-xs text-fg outline-none"
                      />
                    )}
                    <Button
                      size="sm"
                      variant="ghost"
                      icon={<Plus size={12} />}
                      onClick={async () => {
                        if (!member.member) return
                        if (detail.type === 'zset') await window.onedb.redis.zAdd(conn.id, db, detail.key, member.member, Number(member.score) || 0)
                        else await window.onedb.redis.setAdd(conn.id, db, detail.key, member.member)
                        setMember({ member: '', score: '0' })
                        await afterWrite()
                      }}
                    >
                      {t.redis.add}
                    </Button>
                  </div>
                </div>
              ) : null}
            </div>

            {consoleOpen && (
              <div className="flex h-56 shrink-0 flex-col border-t border-line bg-surface">
                <div className="flex items-center gap-2 border-b border-line px-3 py-1.5">
                  <Terminal size={12} className="text-accent" />
                  <span className="text-[11px] font-medium text-fg">{t.redis.command}</span>
                  <div className="ml-auto">
                    <Button size="sm" variant="primary" onClick={() => void runCommand()}>
                      {t.redis.run}
                    </Button>
                  </div>
                </div>
                <input
                  value={command}
                  onChange={(e) => setCommand(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') void runCommand()
                  }}
                  placeholder={t.redis.commandPh}
                  className="h-8 shrink-0 border-b border-line bg-canvas px-3 font-code text-xs text-fg outline-none placeholder:text-fg-faint"
                />
                <pre className="min-h-0 flex-1 overflow-auto bg-code-bg p-2 font-code text-[11px] text-code-fg">
                  {commandResult ? JSON.stringify(commandResult.value, null, 2) : t.redis.result}
                </pre>
              </div>
            )}
          </>
        )}
      </div>

      {newKeyOpen && (
        <ConfirmDialog
          title={t.redis.newKey}
          message={`${t.redis.keyName} / ${t.redis.type}`}
          confirmText={t.redis.create}
          onConfirm={createKey}
          onClose={() => setNewKeyOpen(false)}
          body={
            <div className="space-y-2">
              <Input value={newKey.name} placeholder={t.redis.keyName} onChange={(e) => setNewKey({ ...newKey, name: e.target.value })} />
              <Select
                value={newKey.type}
                onChange={(v) => setNewKey({ ...newKey, type: v })}
                options={['string', 'hash', 'list', 'set', 'zset'].map((v) => ({ value: v, label: v }))}
              />
              <Input value={newKey.value} placeholder={t.redis.value} onChange={(e) => setNewKey({ ...newKey, value: e.target.value })} />
            </div>
          }
        />
      )}

      {renameOpen && sel && (
        <PromptDialog
          title={t.redis.rename}
          label={t.redis.newName}
          initial={sel}
          confirmText={t.redis.rename}
          onSubmit={async (value) => {
            await window.onedb.redis.rename(conn.id, db, sel, value)
            app.toast('success', t.redis.renamed)
            setSel(value)
            await loadKeys()
          }}
          onClose={() => setRenameOpen(false)}
        />
      )}

      {bulkOpen && (
        <ConfirmDialog
          title={t.redis.bulkDelete}
          message={t.redis.bulkConfirm.replace('{pattern}', pattern)}
          confirmText={t.redis.bulkDelete}
          danger
          onConfirm={async () => {
            const n = await window.onedb.redis.deletePattern(conn.id, db, pattern)
            app.toast('success', t.redis.deletedCount.replace('{n}', String(n)))
            setSel(null)
            setDetail(null)
            await loadKeys()
          }}
          onClose={() => setBulkOpen(false)}
        />
      )}
    </div>
  )
}