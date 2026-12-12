/// <reference types="vite/client" />

import type { OneDBApi } from './lib/api'

declare global {
  interface Window {
    onedb: OneDBApi
  }
}

export {}