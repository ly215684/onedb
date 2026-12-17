import React from 'react'
import ReactDOM from 'react-dom/client'
import './assets/main.css'
import '@xyflow/react/dist/style.css'
import App from './App'
import { onedb } from './lib/api'

// 首屏外观预置：读取上次应用的外观缓存，避免深色/非默认风格启动时闪白
function primeAppearance(): void {
  try {
    const raw = localStorage.getItem('onedb.appearance')
    if (!raw) return
    const cached = JSON.parse(raw) as { theme?: string; style?: string }
    const root = document.documentElement
    if (cached.theme === 'light' || cached.theme === 'dark') root.setAttribute('data-theme', cached.theme)
    if (cached.style === 'cool' || cached.style === 'warm' || cached.style === 'contrast') {
      root.setAttribute('data-style', cached.style)
    }
  } catch {
    /* 缓存非法时忽略 */
  }
}
primeAppearance()

// 把 MyGo 绑定包装成原有 window.onedb 形状，业务代码无需改动
window.onedb = onedb

ReactDOM.createRoot(document.getElementById('root') as HTMLElement).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>
)