import { useEffect, useMemo, useState } from 'react'
import { Search } from 'lucide-react'
import { isOnline, useApp } from '../store/useApp'
import { useT } from '../lib/i18n'
import { cx } from './ui/primitives'
import type { SqlSnippet } from '@/lib/mygo'

interface PaletteItem {
  id: string
  label: string
  hint: string
  group: string
  run: () => void
}

/** 命令面板：连接、标签页、片段与常用动作。 */
export function CommandPalette({ onClose }: { onClose: () => void }): React.JSX.Element {
  const app = useApp()
  const t = useT()
  const [query, setQuery] = useState('')
  const [snippets, setSnippets] = useState<SqlSnippet[]>([])
  const [active, setActive] = useState(0)

  useEffect(() => {
    window.onedb.workspace.snippets().then(setSnippets).catch(() => {})
  }, [])

  const items = useMemo<PaletteItem[]>(() => {
    const list: PaletteItem[] = []
    for (const c of app.connections) {
      const online = isOnline(app.connected, c.id)
      list.push({
        id: `conn-${c.id}`,
        label: c.name,
        hint: online ? t.palette.disconnect : t.palette.connect,
        group: t.palette.connections,
        run: () => {
          void (online ? app.disconnect(c.id) : app.connect(c.id))
          onClose()
        }
      })
    }
    for (const tab of app.tabs) {
      list.push({
        id: `tab-${tab.id}`,
        label: tab.title,
        hint: t.palette.tabsGroup,
        group: t.palette.tabsGroup,
        run: () => {
          app.setActiveTab(tab.id)
          onClose()
        }
      })
    }
    for (const s of snippets) {
      list.push({
        id: `snip-${s.id}`,
        label: s.name,
        hint: t.palette.snippetsGroup,
        group: t.palette.snippetsGroup,
        run: () => {
          app.openTab({ kind: 'sql', title: s.name, sqlText: s.sql })
          onClose()
        }
      })
    }
    list.push(
      {
        id: 'action-new-conn',
        label: t.palette.newConnection,
        hint: t.palette.actions,
        group: t.palette.actions,
        run: () => {
          app.openQuickConnect()
          onClose()
        }
      },
      {
        id: 'action-settings',
        label: t.palette.settings,
        hint: t.palette.actions,
        group: t.palette.actions,
        run: () => {
          app.openTab({ kind: 'settings', title: t.nav.settings })
          onClose()
        }
      },
      {
        id: 'action-theme',
        label: t.palette.toggleTheme,
        hint: t.palette.actions,
        group: t.palette.actions,
        run: () => {
          void app.saveSettings({ theme: app.resolvedTheme === 'dark' ? 'light' : 'dark' })
          onClose()
        }
      },
      {
        id: 'action-refresh',
        label: t.palette.refresh,
        hint: t.palette.actions,
        group: t.palette.actions,
        run: () => {
          window.location.reload()
        }
      }
    )
    return list
  }, [app, t, onClose, snippets])

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    if (!q) return items
    return items.filter((item) => item.label.toLowerCase().includes(q) || item.hint.toLowerCase().includes(q))
  }, [items, query])

  useEffect(() => {
    setActive(0)
  }, [query])

  const grouped = useMemo(() => {
    const map = new Map<string, PaletteItem[]>()
    for (const item of filtered) {
      const arr = map.get(item.group) ?? []
      arr.push(item)
      map.set(item.group, arr)
    }
    return [...map.entries()]
  }, [filtered])

  const flat = grouped.flatMap(([, list]) => list)

  return (
    <div className="fixed inset-0 z-[80] flex items-start justify-center bg-overlay p-24" onClick={onClose}>
      <div
        className="flex max-h-[60vh] w-[560px] flex-col overflow-hidden rounded-xl border border-line bg-raised shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex h-11 shrink-0 items-center gap-2 border-b border-line px-3">
          <Search size={14} className="text-fg-faint" />
          <input
            autoFocus
            value={query}
            placeholder={t.palette.placeholder}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'ArrowDown') {
                e.preventDefault()
                setActive((v) => Math.min(flat.length - 1, v + 1))
              } else if (e.key === 'ArrowUp') {
                e.preventDefault()
                setActive((v) => Math.max(0, v - 1))
              } else if (e.key === 'Enter') {
                e.preventDefault()
                flat[active]?.run()
              } else if (e.key === 'Escape') {
                onClose()
              }
            }}
            className="w-full bg-transparent text-[13px] text-fg outline-none placeholder:text-fg-faint"
          />
        </div>
        <div className="min-h-0 flex-1 overflow-auto p-1.5">
          {flat.length === 0 && <div className="p-6 text-center text-xs text-fg-faint">{t.palette.empty}</div>}
          {grouped.map(([group, list]) => (
            <div key={group} className="mb-1">
              <div className="px-2 py-1 text-[10px] font-semibold uppercase tracking-wider text-fg-faint">{group}</div>
              {list.map((item) => {
                const index = flat.indexOf(item)
                return (
                  <button
                    key={item.id}
                    onMouseEnter={() => setActive(index)}
                    onClick={() => item.run()}
                    className={cx(
                      'flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-[13px]',
                      index === active ? 'bg-accent-soft text-accent' : 'text-fg hover:bg-chrome-hover'
                    )}
                  >
                    <span className="truncate">{item.label}</span>
                    <span className="ml-auto shrink-0 text-[11px] text-fg-faint">{item.hint}</span>
                  </button>
                )
              })}
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}