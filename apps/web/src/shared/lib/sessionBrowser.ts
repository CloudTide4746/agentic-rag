/** Browser-only coordination. No credentials or user data enter storage/events. */
type SessionEvent = 'login' | 'logout'
const marker = 'teamflow:logged-out'
let blocked = false

export function isRecoveryBlocked(): boolean {
  try { return blocked || sessionStorage.getItem(marker) === '1' }
  catch { return blocked } // Restricted storage still keeps this tab logged out.
}

export function blockRecovery(value: boolean): boolean {
  blocked = value
  try {
    if (value) sessionStorage.setItem(marker, '1')
    else sessionStorage.removeItem(marker)
    return true
  } catch {
    return false // Caller can distinguish an in-memory guard from a stored one.
  }
}

export async function withSessionLock<T>(operation: () => Promise<T>): Promise<T> {
  if (typeof navigator !== 'undefined' && navigator.locks) {
    return navigator.locks.request('teamflow-auth-cookie', operation)
  }
  return operation()
}

export function sessionChannel(onEvent: (event: SessionEvent) => void): {
  send: (event: SessionEvent) => void; close: () => void
} {
  if (typeof BroadcastChannel === 'undefined') return { send: () => undefined, close: () => undefined }
  const channel = new BroadcastChannel('teamflow-session')
  channel.onmessage = ({ data }: MessageEvent<unknown>) => {
    if (data === 'login' || data === 'logout') onEvent(data)
  }
  return { send: event => channel.postMessage(event), close: () => channel.close() }
}
