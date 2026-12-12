import { defineConfig } from 'mygo-cli'

export default defineConfig({
  name: 'OneDB',
  slug: 'onedb',
  identifier: 'com.onedb.desktop',
  version: '0.2.0',
  copyright: '© 2026 OneDB',
  publisher: 'OneDB',
  devUrl: 'http://localhost:5173',
  devCommand: 'pnpm dev:web',
  buildCommand: 'pnpm build:web',
  frontendDist: 'dist',
  bindings: 'src/renderer/src/lib/mygo.ts',
  out: 'release',
  updates: {
    publicKey: 'nSMocxxBlp8WTLEILTjZPx2aZ2VIYhhi+mfR9TfiMU8=',
    github: 'ly215684/onedb'
  },
  macos: {
    minimumSystemVersion: '12.0'
  },
  linux: {
    maintainer: 'OneDB',
    comment: '多数据库管理工具',
    categories: ['Development', 'Database']
  }
})