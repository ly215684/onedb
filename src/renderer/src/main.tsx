import React from 'react'
import ReactDOM from 'react-dom/client'
import './assets/main.css'
import '@xyflow/react/dist/style.css'
import App from './App'
import { onedb } from './lib/api'

// 把 MyGo 绑定包装成原有 window.onedb 形状，业务代码无需改动
window.onedb = onedb

ReactDOM.createRoot(document.getElementById('root') as HTMLElement).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>
)