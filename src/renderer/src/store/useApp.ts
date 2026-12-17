import { create } from 'zustand'
import type { AppSettings, ConnectionConfig, DbType, UpdateState } from '@/lib/mygo'
import { uid } from '../lib/dbMeta'

export type TabKind = 'home' | 'sql' | 'data' | 'mongo' | 'redis' | 'structure' | 'er' | 'settings'

export interface Tab {
  id: string
  kind: TabKind
  title: string
  connectionId?: string
  dbType?: DbType
  database?: string
  schema?: string
  table?: string
  collection?: string
  redisDb?: number
  key?: string
  /** 打开 SQL 标签时预填的语句 */
  sqlText?: string
  closable: boolean
}

export interface Toast {
  id: string
  kind: 'success' | 'error' | 'info'
  msg: string
}

const DEFAULT_SETTINGS: AppSettings = {
  theme: 'light',
  themeStyle: 'cool',
  accent: '#3A66E2',
  density: 'comfy',
  language: 'zh',
  editorLigatures: true,
  showDbColorLabels: true,
  defaultLimit: 200,
  defaultPageSize: 100,
  sidebarWidth: 280,
  resultPaneHeight: 44,
  pinnedConnections: [],
  virtualScroll: true
}

interface AppState {
  ready: boolean
  appVersion: string
  settings: AppSettings
  resolvedTheme: 'light' | 'dark'
  connections: ConnectionConfig[]
  connected: Record<string, string | undefined> // id -> serverVersion
  tabs: Tab[]
  activeTabId: string
  closedTabs: Tab[]
  recentConnections: string[]
  quickConnect: { open: boolean; editing: ConnectionConfig | null; presetType: DbType | null }
  toasts: Toast[]
  update: UpdateState

  init: () => Promise<void>
  applyTheme: (s: AppSettings) => void
  saveSettings: (patch: Partial<AppSettings>) => Promise<void>

  upsertConnection: (c: ConnectionConfig) => Promise<void>
  removeConnection: (id: string) => Promise<void>
  connect: (id: string) => Promise<void>
  disconnect: (id: string) => Promise<void>

  openQuickConnect: (presetType?: DbType, editing?: ConnectionConfig | null) => void
  closeQuickConnect: () => void

  openTab: (t: Omit<Tab, 'id' | 'closable'> & { id?: string; closable?: boolean }) => string
  closeTab: (id: string) => void
  closeOtherTabs: (id: string) => void
  closeTabsToRight: (id: string) => void
  reopenClosedTab: () => void
  togglePinned: (id: string) => Promise<void>
  setActiveTab: (id: string) => void
  updateTab: (id: string, patch: Partial<Tab>) => void

  checkUpdate: () => Promise<void>
  downloadUpdate: () => Promise<void>
  installUpdate: () => Promise<void>

  toast: (kind: Toast['kind'], msg: string) => void
  dismissToast: (id: string) => void
}

function systemDark(): boolean {
  return window.matchMedia('(prefers-color-scheme: dark)').matches
}

// 更新事件订阅（init 可能被重复调用，保留单份订阅）与已提示版本
let unsubscribeUpdate: (() => void) | undefined
let notifiedVersion: string | undefined

export const useApp = create<AppState>((set, get) => ({
  ready: false,
  appVersion: '',
  settings: DEFAULT_SETTINGS,
  resolvedTheme: 'light',
  connections: [],
  connected: {},
  tabs: [{ id: 'home', kind: 'home', title: '连接总览', closable: false }],
  activeTabId: 'home',
  closedTabs: [],
  recentConnections: ((): string[] => {
    try {
      return JSON.parse(localStorage.getItem('onedb.recent-connections') ?? '[]') as string[]
    } catch {
      return []
    }
  })(),
  quickConnect: { open: false, editing: null, presetType: null },
  toasts: [],
  update: { status: 'idle', currentVersion: '' },

  async init() {
    const [settings, connections, appVersion, initialState] = await Promise.all([
      window.onedb.settings.load().catch(() => DEFAULT_SETTINGS),
      window.onedb.conn.list().catch(() => []),
      window.onedb.app.version().catch(() => ''),
      window.onedb.updater.state().catch(() => null)
    ])
    // 恢复仍在线的连接
    const connected: Record<string, string | undefined> = {}
    await Promise.all(
      connections.map(async (c) => {
        const ok = await window.onedb.conn.isConnected(c.id).catch(() => false)
        if (ok) connected[c.id] = undefined
      })
    )
    // 旧版本设置可能缺少新增字段，这里与默认值合并
    const mergedSettings: AppSettings = {
      ...DEFAULT_SETTINGS,
      ...settings,
      themeStyle: settings.themeStyle || 'cool',
      pinnedConnections: settings.pinnedConnections ?? [],
      virtualScroll: settings.virtualScroll ?? true
    }
    unsubscribeUpdate?.()
    unsubscribeUpdate = window.onedb.updater.onChanged((s) => {
      set({ update: s })
      // 自动检查发现新版本时提示用户（同一版本只提示一次）
      if (s.status === 'available' && s.latestVersion && s.latestVersion !== notifiedVersion) {
        notifiedVersion = s.latestVersion
        const zh = get().settings.language === 'zh'
        get().toast(
          'info',
          zh
            ? `发现新版本 v${s.latestVersion}，可在设置中下载更新`
            : `New version v${s.latestVersion} available — download it in Settings`
        )
      }
    })
    get().applyTheme(mergedSettings)
    set({
      settings: mergedSettings,
      connections,
      connected,
      ready: true,
      appVersion,
      update: initialState ?? { status: 'idle', currentVersion: appVersion }
    })
  },

  applyTheme(s) {
    const resolved = s.theme === 'system' ? (systemDark() ? 'dark' : 'light') : s.theme
    const style = s.themeStyle || 'cool'
    const root = document.documentElement
    root.setAttribute('data-theme', resolved)
    root.setAttribute('data-style', style)
    root.setAttribute('data-density', s.density)
    root.style.setProperty('--accent', s.accent)
    set({ resolvedTheme: resolved })
    // 首屏外观缓存：仅用于启动时预置属性，避免深色/非默认风格闪白
    try {
      localStorage.setItem('onedb.appearance', JSON.stringify({ theme: resolved, style }))
    } catch {
      /* 忽略写入失败 */
    }
  },

  async saveSettings(patch) {
    const next = { ...get().settings, ...patch }
    get().applyTheme(next)
    set({ settings: next })
    await window.onedb.settings.save(next).catch(() => {})
  },

  async upsertConnection(c) {
    const list = [...get().connections]
    const i = list.findIndex((x) => x.id === c.id)
    if (i >= 0) list[i] = c
    else list.push(c)
    set({ connections: list })
    await window.onedb.conn.save(list).catch(() => {})
  },

  async removeConnection(id) {
    const list = get().connections.filter((c) => c.id !== id)
    await window.onedb.conn.disconnect(id).catch(() => {})
    const connected = { ...get().connected }
    delete connected[id]
    const tabs = get().tabs.filter((t) => t.connectionId !== id)
    set({ connections: list, connected, tabs: tabs.length ? tabs : get().tabs })
    await window.onedb.conn.save(list).catch(() => {})
  },

  async connect(id) {
    const c = get().connections.find((x) => x.id === id)
    if (!c) return
    try {
      const { version } = await window.onedb.conn.connect(c)
      const recent = [id, ...get().recentConnections.filter((x) => x !== id)].slice(0, 8)
      localStorage.setItem('onedb.recent-connections', JSON.stringify(recent))
      set({ connected: { ...get().connected, [id]: version }, recentConnections: recent })
      get().toast('success', `${c.name} · ${version}`)
    } catch (e) {
      get().toast('error', (e as Error).message)
    }
  },

  async disconnect(id) {
    await window.onedb.conn.disconnect(id).catch(() => {})
    const connected = { ...get().connected }
    delete connected[id]
    set({ connected })
  },

  openQuickConnect(presetType, editing = null) {
    set({ quickConnect: { open: true, editing, presetType: presetType ?? null } })
  },
  closeQuickConnect() {
    set({ quickConnect: { open: false, editing: null, presetType: null } })
  },

  openTab(t) {
    // home / settings 单例
    const singleton = t.kind === 'home' || t.kind === 'settings'
    if (singleton) {
      const existing = get().tabs.find((x) => x.kind === t.kind)
      if (existing) {
        set({ activeTabId: existing.id })
        return existing.id
      }
    }
    // data/mongo/redis/structure/er 若已存在同目标则聚焦
    if (!singleton && t.connectionId && (t.table || t.collection || t.key)) {
      const dup = get().tabs.find(
        (x) =>
          x.kind === t.kind &&
          x.connectionId === t.connectionId &&
          x.database === t.database &&
          x.table === t.table &&
          x.collection === t.collection &&
          x.key === t.key
      )
      if (dup) {
        set({ activeTabId: dup.id })
        return dup.id
      }
    }
    const id = t.id ?? uid()
    const tab: Tab = { closable: t.kind !== 'home', ...t, id }
    set({ tabs: [...get().tabs, tab], activeTabId: id })
    return id
  },

  closeTab(id) {
    const tabs = get().tabs
    const idx = tabs.findIndex((t) => t.id === id)
    if (idx < 0 || !tabs[idx].closable) return
    const next = tabs.filter((t) => t.id !== id)
    let active = get().activeTabId
    if (active === id) {
      active = next[Math.min(idx, next.length - 1)]?.id ?? 'home'
    }
    set({
      tabs: next.length ? next : get().tabs,
      activeTabId: active,
      closedTabs: [tabs[idx], ...get().closedTabs].slice(0, 20)
    })
  },

  closeOtherTabs(id) {
    const tabs = get().tabs
    const target = tabs.find((t) => t.id === id)
    if (!target) return
    const next = tabs.filter((t) => t.id === id || !t.closable)
    set({ tabs: next, activeTabId: id })
  },

  closeTabsToRight(id) {
    const tabs = get().tabs
    const idx = tabs.findIndex((t) => t.id === id)
    if (idx < 0) return
    const next = tabs.filter((t, i) => i <= idx || !t.closable)
    set({ tabs: next, activeTabId: id })
  },

  reopenClosedTab() {
    const [tab, ...rest] = get().closedTabs
    if (!tab) return
    set({ closedTabs: rest })
    get().openTab({ ...tab, id: undefined })
  },

  async togglePinned(id) {
    const pinned = get().settings.pinnedConnections ?? []
    const next = pinned.includes(id) ? pinned.filter((x) => x !== id) : [...pinned, id]
    await get().saveSettings({ pinnedConnections: next })
  },

  setActiveTab(id) {
    set({ activeTabId: id })
  },

  updateTab(id, patch) {
    set({ tabs: get().tabs.map((t) => (t.id === id ? { ...t, ...patch } : t)) })
  },

  async checkUpdate() {
    try {
      set({ update: { ...get().update, status: 'checking', error: undefined } })
      const s = await window.onedb.updater.check()
      set({ update: s })
    } catch (e) {
      get().toast('error', (e as Error).message)
    }
  },

  async downloadUpdate() {
    try {
      set({ update: { ...get().update, status: 'downloading', percent: 0, error: undefined } })
      const s = await window.onedb.updater.download()
      set({ update: s })
    } catch (e) {
      get().toast('error', (e as Error).message)
    }
  },

  async installUpdate() {
    try {
      await window.onedb.updater.install()
    } catch (e) {
      get().toast('error', (e as Error).message)
    }
  },

  toast(kind, msg) {
    const id = uid()
    set({ toasts: [...get().toasts, { id, kind, msg }] })
    setTimeout(() => get().dismissToast(id), 3600)
  },

  dismissToast(id) {
    set({ toasts: get().toasts.filter((t) => t.id !== id) })
  }
}))

/** 连接是否在线：connected 中只要存在该 id 即视为在线（版本号可能未知） */
export function isOnline(connected: Record<string, string | undefined>, id?: string): boolean {
  return !!id && Object.prototype.hasOwnProperty.call(connected, id)
}

export function useActiveTab(): Tab | undefined {
  return useApp((s) => s.tabs.find((t) => t.id === s.activeTabId))
}

export function useConnection(id?: string): ConnectionConfig | undefined {
  return useApp((s) => (id ? s.connections.find((c) => c.id === id) : undefined))
}
