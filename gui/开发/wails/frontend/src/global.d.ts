export {}

interface CoreApi {
  snapshot: () => Promise<any>
  brandIcon: () => Promise<{ name: string; dataUrl: string }>
  pickBrandIcon: () => Promise<{ canceled: boolean; name?: string; dataUrl?: string }>
  command: (type: string, payload?: unknown) => Promise<any>
  openPath: (kind: 'logs' | 'data' | 'config' | 'root') => Promise<string>
  exportDiagnostics: () => Promise<{ canceled: boolean; path?: string; files?: number }>
  onEvent: (fn: (event: { type: string; data: any }) => void) => () => void
}

declare global {
  interface Window {
    zerolstun?: {
      platform: string
      window: {
        minimize: () => Promise<void>
        toggleMaximize: () => Promise<boolean>
        close: () => Promise<void>
        isMaximized: () => Promise<boolean>
        onMaximized: (fn: (value: boolean) => void) => () => void
      }
      theme: { set: (theme: string) => Promise<string> }
      app: {
        version: () => Promise<string>
        openExternal: (url: string) => Promise<void>
      }
      core: CoreApi
    }
  }
}
