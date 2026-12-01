import { useEffect } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { prepareRealtimeSession, realtimeCredential, subscribeCredentials } from '../../lib/api/list'
import { decodeNotification, record, type InboxPage } from './api'
import { notificationKeys } from './queries'

/** One socket per tab. Server data remains exclusively in Query. */
export function useNotificationConnection(user: string | undefined): void {
  const cache = useQueryClient()
  useEffect(() => {
    if (!user) return
    const userId = user
    let socket: WebSocket | undefined
    let reconnect: ReturnType<typeof setTimeout> | undefined
    let refresh: ReturnType<typeof setTimeout> | undefined
    let stopped = false
    let attempts = 0
    let generation = 0
    let authRejected = false
    const resync = () => { if (document.visibilityState === 'visible') void cache.invalidateQueries({ queryKey: notificationKeys.all(userId) }) }
    const disconnect = () => {
      generation++
      clearTimeout(reconnect); clearTimeout(refresh)
      if (socket) { socket.onclose = null; socket.onopen = null; socket.onmessage = null; socket.close(); socket = undefined }
    }
    const schedule = () => {
      if (stopped) return
      const delay = Math.min(30_000, 1000 * 2 ** Math.min(attempts++, 5))
      reconnect = setTimeout(connect, Math.max(1000, delay * (0.5 + Math.random() * 0.5)))
    }
    function connect() {
      disconnect()
      const credential = realtimeCredential()
      if (stopped || authRejected || !credential || credential.expiresAt <= Date.now()) return
      const current = generation
      const url = new URL('/api/v1/ws', window.location.href)
      url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:'
      const ws = new WebSocket(url)
      socket = ws
      ws.onopen = () => { if (current === generation) ws.send(JSON.stringify({ v: 1, type: 'auth', access_token: credential.token })) }
      ws.onmessage = event => {
        if (current !== generation) return
        try {
          if (typeof event.data !== 'string' || new TextEncoder().encode(event.data).length > 16 * 1024) throw new Error('通知帧无效')
          const frame = record(JSON.parse(event.data) as unknown)
          if (frame.v !== 1) throw new Error('通知协议版本无效')
          if (frame.type === 'ready') { attempts = 0; resync() }
          else if (frame.type === 'resync_required') resync()
          else if (frame.type === 'notification') {
            const item = decodeNotification(frame.data)
            cache.setQueryData<InboxPage>(notificationKeys.page(userId, 1), previous => {
              if (!previous) return previous
              const exists = previous.items.some(row => row.id === item.id)
              // A duplicate wakeup must not resurrect a stale unread state or
              // reorder historical events. HTTP recalibrates the count/page.
              if (exists) return previous
              const items = [item, ...previous.items].sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at) || (BigInt(b.id) > BigInt(a.id) ? 1 : -1)).slice(0, 20)
              return { ...previous, items }
            })
            resync()
          } else throw new Error('未知通知帧')
        } catch {
          // HTTP remains the recovery path for malformed or future frames.
          resync(); ws.close(1002, 'invalid notification frame')
        }
      }
      ws.onclose = event => {
        if (current !== generation) return
        if (event.code === 4401 || event.code === 4403) authRejected = true
        else schedule()
      }
      if (Number.isFinite(credential.expiresAt)) {
        refresh = setTimeout(() => {
          void prepareRealtimeSession().catch(() => { if (!stopped && current === generation) { resync(); schedule() } })
        }, Math.max(1000, credential.expiresAt - Date.now() - 29_000))
      }
    }
    const changed = () => { attempts = 0; authRejected = false; connect() }
    const visible = () => { if (document.visibilityState === 'visible') { resync(); if (!socket || socket.readyState === WebSocket.CLOSED) connect() } }
    const remove = subscribeCredentials(changed)
    const calibration = setInterval(resync, 60_000)
    document.addEventListener('visibilitychange', visible)
    window.addEventListener('online', visible)
    connect()
    return () => {
      stopped = true; disconnect(); remove(); clearInterval(calibration)
      document.removeEventListener('visibilitychange', visible); window.removeEventListener('online', visible)
    }
  }, [user, cache])
}
