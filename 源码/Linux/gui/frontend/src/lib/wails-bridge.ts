import { Events, Window } from '@wailsio/runtime'
import * as CoreService from '../../bindings/zerolstun_gui/coreservice'

/**
 * 把前端调用的 window.zerolstun 适配到 Wails v3 运行时，
 * 让 React 组件（TitleBar、App、Dialogs）统一走这一层桥接。
 */
export function installWailsBridge() {
  if (typeof window === 'undefined' || window.zerolstun) return
  window.zerolstun = {
    platform: 'win32',
    window: {
      minimize: async () => {
        await Window.Minimise()
      },
      toggleMaximize: async () => {
        await Window.ToggleMaximise()
        return Window.IsMaximised()
      },
      close: async () => {
        await Window.Close()
      },
      isMaximized: () => Window.IsMaximised(),
      onMaximized: (fn) =>
        Events.On('window:maximized', (event: any) => {
          fn(!!event?.data)
        }),
    },
    theme: {
      set: (theme) => CoreService.SetTheme(theme),
    },
    app: {
      version: () => CoreService.AppVersion(),
      openExternal: async (url) => {
        await CoreService.OpenExternal(url)
      },
    },
    core: {
      snapshot: () => CoreService.Snapshot() as Promise<any>,
      brandIcon: () => CoreService.BrandIcon() as Promise<any>,
      pickBrandIcon: () => CoreService.PickBrandIcon() as Promise<any>,
      command: (type, payload) => CoreService.Command(type, (payload ?? {}) as any),
      openPath: (kind) => CoreService.OpenPath(kind),
      exportDiagnostics: () => CoreService.ExportDiagnostics() as Promise<any>,
      onEvent: (fn) =>
        Events.On('core:event', (event: any) => {
          const payload = event?.data || {}
          fn({ type: payload.type, data: payload.data })
        }),
    },
  }
}
