import { useEffect, useState } from 'react'
import { useApp, useActiveTab } from './store/useApp'
import { useT } from './lib/i18n'
import { TitleBar } from './components/TitleBar'
import { IconRail } from './components/IconRail'
import { TreePanel } from './components/TreePanel'
import { TabBar } from './components/TabBar'
import { StatusBar } from './components/StatusBar'
import { Toaster } from './components/Toaster'
import { ResizeHandle } from './components/ResizeHandle'
import { CommandPalette } from './components/CommandPalette'
import { QuickConnectModal } from './screens/QuickConnectModal'
import { HomeScreen } from './screens/HomeScreen'
import { SqlEditorScreen } from './screens/SqlEditorScreen'
import { DataGridScreen } from './screens/DataGridScreen'
import { MongoScreen } from './screens/MongoScreen'
import { RedisScreen } from './screens/RedisScreen'
import { StructureEditorScreen } from './screens/StructureEditorScreen'
import { ErDiagramScreen } from './screens/ErDiagramScreen'
import { SettingsScreen } from './screens/SettingsScreen'

function ScreenRouter(): React.JSX.Element {
  const tab = useActiveTab()
  switch (tab?.kind) {
    case 'sql':
      return <SqlEditorScreen key={tab.id} tab={tab} />
    case 'data':
      return <DataGridScreen key={tab.id} tab={tab} />
    case 'mongo':
      return <MongoScreen key={tab.id} tab={tab} />
    case 'redis':
      return <RedisScreen key={tab.id} tab={tab} />
    case 'structure':
      return <StructureEditorScreen key={tab.id} tab={tab} />
    case 'er':
      return <ErDiagramScreen key={tab.id} tab={tab} />
    case 'settings':
      return <SettingsScreen />
    default:
      return <HomeScreen />
  }
}

export default function App(): React.JSX.Element {
  const init = useApp((s) => s.init)
  const ready = useApp((s) => s.ready)
  const quick = useApp((s) => s.quickConnect)
  const themeMode = useApp((s) => s.settings.theme)
  const savedSidebarWidth = useApp((s) => s.settings.sidebarWidth)
  const saveSettings = useApp((s) => s.saveSettings)
  const tabs = useApp((s) => s.tabs)
  const activeTabId = useApp((s) => s.activeTabId)
  const closeTab = useApp((s) => s.closeTab)
  const setActiveTab = useApp((s) => s.setActiveTab)
  const reopenClosedTab = useApp((s) => s.reopenClosedTab)
  const t = useT()
  const [palette, setPalette] = useState(false)
  const [sidebarWidth, setSidebarWidth] = useState(savedSidebarWidth || 280)

  useEffect(() => {
    void init()
  }, [init])

  useEffect(() => {
    setSidebarWidth(savedSidebarWidth || 280)
  }, [savedSidebarWidth])

  // 跟随系统：监听主题变化
  useEffect(() => {
    if (themeMode !== 'system') return
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    const handler = (): void => {
      const s = useApp.getState()
      s.applyTheme(s.settings)
    }
    mq.addEventListener('change', handler)
    return () => mq.removeEventListener('change', handler)
  }, [themeMode])

  // 全局快捷键
  useEffect(() => {
    const onKey = (e: KeyboardEvent): void => {
      const mod = e.ctrlKey || e.metaKey
      if (mod && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setPalette((v) => !v)
        return
      }
      // 输入框内不拦截其他快捷键
      const target = e.target as HTMLElement | null
      if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable)) return
      if (mod && e.key.toLowerCase() === 'w') {
        e.preventDefault()
        closeTab(useApp.getState().activeTabId)
        return
      }
      if (mod && e.shiftKey && e.key.toLowerCase() === 't') {
        e.preventDefault()
        reopenClosedTab()
        return
      }
      if (mod && e.key === 'Tab') {
        e.preventDefault()
        const list = useApp.getState().tabs
        if (list.length < 2) return
        const idx = list.findIndex((x) => x.id === useApp.getState().activeTabId)
        const next = (idx + (e.shiftKey ? -1 : 1) + list.length) % list.length
        setActiveTab(list[next].id)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [closeTab, reopenClosedTab, setActiveTab, tabs, activeTabId])

  if (!ready) {
    return (
      <div className="flex h-full items-center justify-center bg-canvas text-sm text-fg-muted">{t.common.starting}</div>
    )
  }

  return (
    <div className="flex h-full flex-col overflow-hidden bg-canvas">
      <TitleBar />
      <div className="flex min-h-0 flex-1">
        <IconRail />
        <TreePanel width={sidebarWidth} />
        <ResizeHandle
          axis="x"
          size={sidebarWidth}
          min={200}
          max={520}
          defaultValue={280}
          onChange={setSidebarWidth}
          onCommit={(w) => void saveSettings({ sidebarWidth: w })}
        />
        <main className="flex min-w-0 flex-1 flex-col">
          <TabBar />
          <div className="min-h-0 flex-1 overflow-hidden bg-canvas">
            <ScreenRouter />
          </div>
        </main>
      </div>
      <StatusBar />
      <Toaster />
      {quick.open && <QuickConnectModal />}
      {palette && <CommandPalette onClose={() => setPalette(false)} />}
    </div>
  )
}