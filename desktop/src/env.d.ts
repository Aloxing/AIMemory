/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_DEV_API_BASE?: string
  readonly VITE_DEV_TOKEN?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}

interface Window {
  __TAURI_INTERNALS__?: unknown
}
