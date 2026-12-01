import { useEffect, useRef } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as api from './client'

export const knowledgeKeys = {
  scope: (userId?: string) => ['knowledge', userId] as const,
  bases: (userId?: string) => [...knowledgeKeys.scope(userId), 'bases'] as const,
  documents: (userId: string | undefined, kbId: string) => [...knowledgeKeys.scope(userId), 'documents', kbId] as const,
}
export function useKnowledgeBases(userId: string | undefined, page: number) {
  return useQuery({ queryKey: [...knowledgeKeys.bases(userId), page], queryFn: ({ signal }) => api.listBases(page, signal), enabled: Boolean(userId), retry: false })
}
export function useDocuments(userId: string | undefined, id: string, enabled: boolean) {
  return useQuery({
    queryKey: knowledgeKeys.documents(userId, id), queryFn: ({ signal }) => api.listDocuments(id, signal), enabled: Boolean(userId && id && enabled), retry: false,
    refetchInterval: query => query.state.error ? false : query.state.data?.some(doc => doc.status !== 'ready' && doc.status !== 'failed') ? 2500 : false,
  })
}
export function useChunks(userId: string | undefined, id: string, docId: string | null, page: number) {
  return useQuery({ queryKey: [...knowledgeKeys.scope(userId), 'chunks', id, docId, page], queryFn: ({ signal }) => {
    if (!docId) throw new Error('请选择文档')
    return api.listChunks(id, docId, page, signal)
  }, enabled: Boolean(userId && id && docId), retry: false })
}
export function useKnowledgeActions(userId: string | undefined, id: string) {
  const client = useQueryClient()
  const pending = useRef(new Set<AbortController>())
  useEffect(() => {
    const controllers = pending.current
    return () => { controllers.forEach(controller => controller.abort()); controllers.clear() }
  }, [userId, id])
  async function run<T>(action: (signal: AbortSignal) => Promise<T>): Promise<T> {
    const controller = new AbortController(); pending.current.add(controller)
    try { return await action(controller.signal) } finally { pending.current.delete(controller) }
  }
  async function refresh() { await client.invalidateQueries({ queryKey: knowledgeKeys.scope(userId) }) }
  const create = useMutation({ mutationFn: ({ name, description }: { name: string; description: string }) => run(signal => api.createBase(name, description, signal)), onSettled: refresh, retry: false })
  const reconcile = useMutation({ mutationFn: (kbId: string) => run(signal => api.reconcileBase(kbId, signal)), onSettled: refresh, retry: false })
  const upload = useMutation({ mutationFn: (file: File) => run(signal => api.uploadDocument(id, file, signal)), onSettled: refresh, retry: false })
  const remove = useMutation({ mutationFn: (docId: string) => run(signal => api.deleteDocument(id, docId, signal)), onSettled: refresh, retry: false })
  const retry = useMutation({ mutationFn: (docId: string) => run(signal => api.retryDocument(id, docId, signal)), onSettled: refresh, retry: false })
  return { create, reconcile, upload, remove, retry }
}
