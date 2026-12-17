import { useState } from 'react'
import { X, Home, Terminal, Table2, FileJson, Hash, Wrench, Workflow, Settings } from 'lucide-react'
import { useApp, type Tab } from '../store/useApp'
import { useShowDbColor, useT } from '../lib/i18n'
import { dbColor } from '../lib/dbMeta'
import { cx } from './ui/primitives'
import { ContextMenu, type MenuEntry } from './ui/ContextMenu'

const KIND_ICON: Record<Tab['kind'], React.ReactNode> = {
  home: <Home size={13} />,
  sql: <Terminal size={13} />,
  data: <Table2 size={13} />,
  mongo: <FileJson size={13} />,
  redis: <Hash size={13} />,
  structure: <Wrench size={13} />,
  er: <Workflow size={13} />,
  settings: <Settings size={13} />
}

export function TabBar(): React.JSX.Element {
  const { tabs, activeTabId, setActiveTab, closeTab, closeOtherTabs, closeTabsToRight } = useApp()
  const showColor = useShowDbColor()
  const tt = useT()
  const [menu, setMenu] = useState<{ x: number; y: number; id: string } | null>(null)

  function titleOf(tab: Tab): string {
    return tab.kind === 'home' ? tt.nav.overview : tab.kind === 'settings' ? tt.nav.settings : tab.title
  }

  function entriesFor(id: string): MenuEntry[] {
    const tab = tabs.find((x) => x.id === id)
    if (!tab) return []
    return [
      {
        label: tt.tabs.close,
        disabled: !tab.closable,
        onSelect: () => {
          setMenu(null)
          closeTab(id)
        }
      },
      {
        label: tt.tabs.closeOthers,
        onSelect: () => {
          setMenu(null)
          closeOtherTabs(id)
        }
      },
      {
        label: tt.tabs.closeRight,
        onSelect: () => {
          setMenu(null)
          closeTabsToRight(id)
        }
      },
      { separator: true },
      {
        label: tt.tabs.copyTitle,
        onSelect: () => {
          setMenu(null)
          void navigator.clipboard.writeText(titleOf(tab)).catch(() => {})
        }
      }
    ]
  }

  return (
    <div className="flex h-10 shrink-0 items-stretch overflow-x-auto border-b border-line bg-chrome">
      {tabs.map((t) => {
        const active = t.id === activeTabId
        return (
          <div
            key={t.id}
            onClick={() => setActiveTab(t.id)}
            onAuxClick={(e) => {
              if (e.button === 1 && t.closable) {
                e.preventDefault()
                closeTab(t.id)
              }
            }}
            onContextMenu={(e) => {
              e.preventDefault()
              setMenu({ x: e.clientX, y: e.clientY, id: t.id })
            }}
            className={cx(
              'group flex min-w-0 cursor-pointer items-center gap-2 border-r border-line px-3 text-[13px] transition-colors',
              active ? 'bg-canvas text-fg' : 'text-fg-muted hover:bg-chrome-hover'
            )}
          >
            {showColor && t.dbType && (
              <span className="h-2 w-2 shrink-0 rounded-full" style={{ background: dbColor(t.dbType) }} />
            )}
            <span className={cx('shrink-0', active && 'text-accent')}>{KIND_ICON[t.kind]}</span>
            <span className="max-w-40 truncate">{titleOf(t)}</span>
            {t.closable && (
              <button
                onClick={(e) => {
                  e.stopPropagation()
                  closeTab(t.id)
                }}
                className="ml-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded text-fg-faint opacity-70 hover:bg-line hover:text-fg hover:opacity-100"
              >
                <X size={12} />
              </button>
            )}
          </div>
        )
      })}
      {menu && <ContextMenu x={menu.x} y={menu.y} entries={entriesFor(menu.id)} onClose={() => setMenu(null)} />}
    </div>
  )
}