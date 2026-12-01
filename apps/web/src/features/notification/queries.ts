import { useEffect, useRef } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getInbox, getUnread, markRead } from './api'

export const notificationKeys = {
  all: (user: string) => ['notifications', user] as const,
  lists: (user: string) => [...notificationKeys.all(user), 'list'] as const,
  page: (user: string, page: number) => [...notificationKeys.lists(user), page] as const,
  unread: (user: string) => [...notificationKeys.all(user), 'unread'] as const,
}
export function useInbox(user: string, page: number) {
  return useQuery({ queryKey: notificationKeys.page(user, page), queryFn: ({ signal }) => getInbox(page, signal), retry: false })
}
export function useUnread(user: string) {
  return useQuery({ queryKey: notificationKeys.unread(user), queryFn: ({ signal }) => getUnread(signal), retry: false })
}
export function useReadNotifications(user: string) {
  const client = useQueryClient()
  const pending = useRef(new Set<AbortController>())
  useEffect(() => {
    const requests = pending.current
    return () => { requests.forEach(controller => controller.abort()); requests.clear() }
  }, [user])
  return useMutation({
    mutationFn: async (ids: string[]) => {
      const controller = new AbortController(); pending.current.add(controller)
      try { await markRead(ids, controller.signal); controller.signal.throwIfAborted() }
      finally { pending.current.delete(controller) }
    },
    onSuccess: async () => { await client.invalidateQueries({ queryKey: notificationKeys.all(user) }) },
    retry: false,
  })
}
