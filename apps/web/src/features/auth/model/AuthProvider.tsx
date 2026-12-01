import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import {
  acceptAuthSession, ApiError, clearAccessToken, installSessionRenewal,
  login as loginRequest, logoutSession, refreshSession, subscribeAuthenticationExpired,
  type LoginReq, type User,
} from '../../../lib/api/list'
import { blockRecovery, isRecoveryBlocked, sessionChannel } from '../../../shared/lib/sessionBrowser'

type AuthStatus = 'restoring' | 'authenticated' | 'anonymous' | 'error'
interface AuthContextValue {
  user: User | null
  status: AuthStatus
  notice: string
  retryRecovery: () => void
  login: (credentials: LoginReq, signal?: AbortSignal) => Promise<void>
  logout: () => Promise<void>
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children, onSessionEnd }: {
  children: ReactNode; onSessionEnd?: () => void
}): ReactNode {
  const queryClient = useQueryClient()
  const [user, setUser] = useState<User | null>(null)
  const [status, setStatus] = useState<AuthStatus>('restoring')
  const [notice, setNotice] = useState('')
  const identity = useRef<User | null>(null)
  const operation = useRef(0)
  const channel = useRef<ReturnType<typeof sessionChannel> | null>(null)

  const clearData = useCallback(() => {
    void queryClient.cancelQueries()
    queryClient.clear()
    onSessionEnd?.()
  }, [queryClient, onSessionEnd])

  const clearLocal = useCallback(() => {
    operation.current += 1
    clearAccessToken()
    identity.current = null
    setUser(null)
    setStatus('anonymous')
    clearData()
  }, [clearData])

  const renew = useCallback(async (): Promise<void> => {
    if (isRecoveryBlocked()) { setStatus('anonymous'); return }
    const version = operation.current
    try {
      const { data } = await refreshSession()
      if (version !== operation.current) return
      if (identity.current && identity.current.id !== data.user.id) {
        clearAccessToken()
        clearData()
      }
      acceptAuthSession(data)
      identity.current = data.user
      setUser(data.user)
      setStatus('authenticated')
      setNotice('')
    } catch (error) {
      if (version !== operation.current) throw error
      if (error instanceof ApiError && error.code === 'UNAUTHENTICATED') {
        const hadIdentity = identity.current !== null
        clearLocal()
        setNotice(hadIdentity ? '登录已失效，请重新登录。' : '')
      } else if (!(error instanceof DOMException && error.name === 'AbortError')) {
        if (!identity.current) setStatus('error')
        setNotice('暂时无法恢复登录，请检查网络或服务后重试。')
      }
      throw error
    }
  }, [clearData, clearLocal])

  const retryRecovery = useCallback(() => {
    if (!identity.current) setStatus('restoring')
    // renew publishes failures to the recovery page/banner.
    void renew().catch(() => undefined)
  }, [renew])

  const logout = useCallback(async (): Promise<void> => {
    const guardStored = blockRecovery(true)
    clearLocal()
    const version = operation.current
    setNotice('正在退出…')
    channel.current?.send('logout')
    try {
      await logoutSession()
      if (version === operation.current) setNotice('已退出登录。')
    } catch {
      if (version === operation.current) setNotice('本地已退出，远端退出未确认。请重试退出，或重新登录。' +
        (guardStored ? '' : '浏览器无法记录退出标记，请关闭此页面，避免刷新后恢复会话。'))
    }
  }, [clearLocal])

  const login = useCallback(async (credentials: LoginReq, signal?: AbortSignal): Promise<void> => {
    blockRecovery(true)
    clearLocal()
    const version = operation.current
    setNotice('')
    try {
      const { data } = await loginRequest(credentials, signal)
      signal?.throwIfAborted()
      if (version !== operation.current) throw new DOMException('登录已取消', 'AbortError')
      blockRecovery(false)
      acceptAuthSession(data)
      identity.current = data.user
      setUser(data.user)
      setStatus('authenticated')
      channel.current?.send('login')
    } catch (error) {
      if (version === operation.current) clearAccessToken()
      throw error
    }
  }, [clearLocal])

  useEffect(() => {
    const removeRenewal = installSessionRenewal(renew)
    const removeExpired = subscribeAuthenticationExpired(() => {
      clearLocal()
      setNotice('登录已失效，请重新登录。')
    })
    const events = sessionChannel(event => {
      clearLocal()
      blockRecovery(event === 'logout')
      if (event === 'login') retryRecovery()
      else setNotice('已在其他标签页退出。')
    })
    channel.current = events
    retryRecovery()
    const visible = () => {
      if (document.visibilityState === 'visible' && identity.current) retryRecovery()
    }
    document.addEventListener('visibilitychange', visible)
    return () => {
      operation.current += 1
      clearAccessToken()
      clearData()
      removeRenewal()
      removeExpired()
      events.close()
      channel.current = null
      document.removeEventListener('visibilitychange', visible)
    }
  }, [renew, clearLocal, clearData, retryRecovery])

  return <AuthContext.Provider value={{ user, status, notice, retryRecovery, login, logout }}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthContextValue {
  const context = useContext(AuthContext)
  if (!context) throw new Error('useAuth 必须在 AuthProvider 内使用')
  return context
}
