import type { UiState } from '../types'

export function hasCore(): boolean {
  return !!window.zerolstun?.core
}

export function subscribeCore(fn: (type: string, data: any) => void): () => void {
  return window.zerolstun?.core.onEvent((event) => fn(event.type, event.data)) || (() => undefined)
}

export async function coreSnapshot(): Promise<UiState> {
  const snap = await window.zerolstun!.core.snapshot()
  return snap as UiState
}

export async function coreCommand<T = unknown>(type: string, payload?: unknown): Promise<T> {
  return window.zerolstun!.core.command(type, payload)
}

export function errorText(err: unknown): string {
  let text = err instanceof Error ? err.message : String(err ?? '未知错误')
  text = text.replace(/^Error invoking remote method '[^']+':\s*/i, '')
  text = text.replace(/^Error:\s*/i, '')
  return text
}
