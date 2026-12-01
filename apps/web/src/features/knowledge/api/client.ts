import { request } from '../../../lib/api/list'
import type { Chunk, Document, KnowledgeBase, Page } from '../types'

function record(value: unknown): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) throw new TypeError('无效对象')
  return value as Record<string, unknown>
}
function text(value: unknown): string { if (typeof value !== 'string') throw new TypeError('无效文本'); return value }
function count(value: unknown): number { if (typeof value !== 'number' || !Number.isSafeInteger(value) || value < 0) throw new TypeError('无效计数'); return value }
function list<T>(value: unknown, decode: (value: unknown) => T): T[] { if (!Array.isArray(value)) throw new TypeError('无效列表'); return value.map(decode) }
function page<T>(value: unknown, decode: (value: unknown) => T): Page<T> {
  const v = record(value)
  const result = { items: list(v.items, decode), total: count(v.total), page: count(v.page), page_size: count(v.page_size) }
  if (!result.page || !result.page_size) throw new TypeError('无效分页')
  return result
}
function base(value: unknown): KnowledgeBase {
  const v = record(value)
  const status = v.status
  if (status !== 'creating' && status !== 'active' && status !== 'pending' && status !== 'failed') throw new TypeError('无效知识库状态')
  return { id: text(v.id), name: text(v.name), description: text(v.description), status, doc_count: count(v.doc_count), chunk_count: count(v.chunk_count), created_at: text(v.created_at), updated_at: text(v.updated_at) }
}
function document(value: unknown): Document {
  const v = record(value)
  const status = v.status
  if (status !== 'parsing' && status !== 'chunking' && status !== 'embedding' && status !== 'ready' && status !== 'failed') throw new TypeError('无效文档状态')
  return { id: text(v.id), file_name: text(v.file_name), file_type: text(v.file_type), status, chunk_count: count(v.chunk_count), error_msg: v.error_msg === undefined ? undefined : text(v.error_msg), created_at: text(v.created_at), updated_at: text(v.updated_at) }
}
function chunk(value: unknown): Chunk {
  const v = record(value)
  return { id: text(v.id), chunk_no: count(v.chunk_no), section_path: text(v.section_path), content: text(v.content), token_count: count(v.token_count) }
}
function path(id: string): string { return `/knowledge-bases/${encodeURIComponent(id)}` }

export async function listBases(pageNumber: number, signal?: AbortSignal): Promise<Page<KnowledgeBase>> {
  return (await request(`/knowledge-bases?page=${pageNumber}&page_size=20`, { signal }, value => page(value, base))).data
}
export async function createBase(name: string, description: string, signal?: AbortSignal): Promise<KnowledgeBase> {
  return (await request('/knowledge-bases', { method: 'POST', body: JSON.stringify({ name, description }), signal }, base)).data
}
export async function reconcileBase(id: string, signal?: AbortSignal): Promise<KnowledgeBase> {
  return (await request(`${path(id)}/reconcile`, { method: 'POST', signal }, base)).data
}
export async function listDocuments(id: string, signal?: AbortSignal): Promise<Document[]> {
  return (await request(`${path(id)}/documents`, { signal }, value => list(value, document))).data
}
export async function uploadDocument(id: string, file: File, signal?: AbortSignal): Promise<Document> {
  const body = new FormData(); body.append('file', file)
  return (await request(`${path(id)}/documents`, { method: 'POST', body, signal }, document)).data
}
export async function deleteDocument(id: string, docId: string, signal?: AbortSignal): Promise<void> {
  await request(`${path(id)}/documents/${encodeURIComponent(docId)}`, { method: 'DELETE', signal }, value => {
    if (Object.keys(record(value)).length !== 0) throw new TypeError('无效删除结果')
  })
}
export async function retryDocument(id: string, docId: string, signal?: AbortSignal): Promise<Document> {
  return (await request(`${path(id)}/documents/${encodeURIComponent(docId)}/retry`, { method: 'POST', signal }, document)).data
}
export async function listChunks(id: string, docId: string, pageNumber: number, signal?: AbortSignal): Promise<Page<Chunk>> {
  return (await request(`${path(id)}/documents/${encodeURIComponent(docId)}/chunks?page=${pageNumber}&page_size=8`, { signal }, value => page(value, chunk))).data
}
