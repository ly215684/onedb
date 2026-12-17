import { useCallback, useEffect, useState } from 'react'
import { History, Trash2, BookmarkPlus, X, Play } from 'lucide-react'
import { useApp } from '../store/useApp'
import { useT } from '../lib/i18n'
import { Button, cx } from './ui/primitives'
import { ConfirmDialog, PromptDialog } from './ui/dialogs'
import type { QueryHistoryEntry, SqlSnippet } from '@/lib/mygo'

/** 查询历史与 SQL 片段抽屉。 */
export function QueryHistoryPanel({
  connectionId,
  onInsert,
  onClose
}: {
  connectionId?: string
  onInsert: (sql: string) => void
  onClose: () => void
}): React.JSX.Element {
  const t = useT()
  const app = useApp()
  const [tab, setTab] = useState<'history' | 'snippets'>('history')
  const [history, setHistory] = useState<QueryHistoryEntry[]>([])
  const [snippets, setSnippets] = useState<SqlSnippet[]>([])
  const [saving, setSaving] = useState<QueryHistoryEntry | null>(null)
  const [clearOpen, setClearOpen] = useState(false)

  const load = useCallback(async (): Promise<void> => {
    const [h, s] = await Promise.all([
      window.onedb.workspace.history().catch(() => []),
      window.onedb.workspace.snippets().catch(() => [])
    ])
    setHistory(h)
    setSnippets(s)
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const visible = history.filter((h) => !connectionId || h.connectionId === connectionId)

  return (
    <div className="flex h-full w-80 shrink-0 flex-col border-l border-line bg-surface">
      <div className="flex h-9 shrink-0 items-center gap-2 border-b border-line px-2.5">
        <History size={13} className="text-accent" />
        <span className="text-xs font-semibold text-fg">{t.history.title}</span>
        <button className="ml-auto flex h-6 w-6 items-center justify-center rounded text-fg-muted hover:bg-chrome-hover" onClick={onClose}>
          <X size={13} />
        </button>
      </div>
      <div className="flex shrink-0 items-center gap-1 border-b border-line px-2 py-1.5">
        {(['history', 'snippets'] as const).map((k) => (
          <button
            key={k}
            onClick={() => setTab(k)}
            className={cx('rounded px-2 py-1 text-xs', tab === k ? 'bg-accent-soft text-accent' : 'text-fg-muted hover:bg-chrome-hover')}
          >
            {k === 'history' ? t.history.title : t.history.snippets}
          </button>
        ))}
        {tab === 'history' && (
          <Button size="sm" variant="ghost" icon={<Trash2 size={12} />} className="ml-auto" onClick={() => setClearOpen(true)}>
            {t.history.clear}
          </Button>
        )}
      </div>

      <div className="min-h-0 flex-1 overflow-auto p-1.5">
        {tab === 'history' ? (
          visible.length === 0 ? (
            <div className="p-6 text-center text-xs text-fg-faint">{t.history.empty}</div>
          ) : (
            visible.map((h) => (
              <div key={h.id} className="group mb-1 rounded-md border border-line-soft bg-canvas px-2 py-1.5">
                <div className="flex items-center gap-1.5 text-[10px] text-fg-faint">
                  <span className={h.ok ? 'text-ok' : 'text-bad'}>{h.ok ? t.history.ok : t.history.failed}</span>
                  <span>{h.durationMs} ms</span>
                  {h.database && <span>{h.database}</span>}
                  <span className="ml-auto opacity-0 transition-opacity group-hover:opacity-100">
                    <button
                      title={t.history.saveSnippet}
                      className="mr-1 text-fg-faint hover:text-accent"
                      onClick={() => setSaving(h)}
                    >
                      <BookmarkPlus size={12} />
                    </button>
                    <button title={t.history.inserted} className="text-fg-faint hover:text-accent" onClick={() => onInsert(h.sql)}>
                      <Play size={12} />
                    </button>
                  </span>
                </div>
                <pre
                  className="mt-1 line-clamp-3 cursor-pointer whitespace-pre-wrap break-all font-code text-[11px] text-fg"
                  onClick={() => onInsert(h.sql)}
                >
                  {h.sql}
                </pre>
              </div>
            ))
          )
        ) : snippets.length === 0 ? (
          <div className="p-6 text-center text-xs text-fg-faint">{t.history.emptySnippets}</div>
        ) : (
          snippets.map((s) => (
            <div key={s.id} className="group mb-1 rounded-md border border-line-soft bg-canvas px-2 py-1.5">
              <div className="flex items-center gap-1.5">
                <span className="truncate text-[11px] font-medium text-fg">{s.name}</span>
                <button
                  className="ml-auto text-fg-faint opacity-0 hover:text-bad group-hover:opacity-100"
                  onClick={async () => {
                    await window.onedb.workspace.deleteSnippet(s.id).catch(() => {})
                    await load()
                  }}
                >
                  <Trash2 size={12} />
                </button>
              </div>
              <pre
                className="mt-1 line-clamp-3 cursor-pointer whitespace-pre-wrap break-all font-code text-[11px] text-fg-muted"
                onClick={() => onInsert(s.sql)}
              >
                {s.sql}
              </pre>
            </div>
          ))
        )}
      </div>

      {saving && (
        <PromptDialog
          title={t.history.saveSnippet}
          label={t.history.snippetName}
          initial={saving.sql.trim().split('\n')[0].slice(0, 40)}
          confirmText={t.common.save}
          onSubmit={async (name) => {
            await window.onedb.workspace.saveSnippet({ id: '', name, sql: saving.sql, connectionId: saving.connectionId, createdAt: 0 })
            await load()
            setTab('snippets')
          }}
          onClose={() => setSaving(null)}
        />
      )}

      {clearOpen && (
        <ConfirmDialog
          title={t.history.clear}
          message={t.history.clearConfirm}
          confirmText={t.history.clear}
          danger
          onConfirm={async () => {
            await window.onedb.workspace.clearHistory()
            await load()
            app.toast('success', t.settings.historyCleared)
          }}
          onClose={() => setClearOpen(false)}
        />
      )}
    </div>
  )
}