import { request } from '../../lib/api/list'

export interface NotificationItem {
  id: string; event_id: string; type: 'task.assigned.v1'; title: string
  task_id: string; project_id: string; team_id: string; created_at: string; read_at: string | null
}
export interface InboxPage { items: NotificationItem[]; total: number; page: number; page_size: number }
export function record(value: unknown): Record<string, unknown> {
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw new TypeError('通知数据无效')
  return value as Record<string, unknown>
}
function id(value: unknown): string {
  if (typeof value !== 'string' || !/^[1-9]\d*$/.test(value)) throw new TypeError('通知标识无效')
  return value
}
function date(value: unknown): string {
  if (typeof value !== 'string' || !Number.isFinite(Date.parse(value))) throw new TypeError('通知时间无效')
  return value
}
function integer(value: unknown): number {
  if (typeof value !== 'number' || !Number.isSafeInteger(value) || value < 0) throw new TypeError('通知数量无效')
  return value
}
export function decodeNotification(value: unknown): NotificationItem {
  const v = record(value)
  if (v.type !== 'task.assigned.v1' || typeof v.title !== 'string' || v.title.length > 200 || typeof v.event_id !== 'string' || !/^[A-Za-z0-9_-]{16,64}$/.test(v.event_id)) throw new TypeError('通知类型无效')
  return { id: id(v.id), event_id: v.event_id, type: v.type, title: v.title,
    task_id: id(v.task_id), project_id: id(v.project_id), team_id: id(v.team_id),
    created_at: date(v.created_at), read_at: v.read_at === null ? null : date(v.read_at) }
}
export function getInbox(page: number, signal: AbortSignal): Promise<InboxPage> {
  return request(`/notifications?page=${page}&page_size=20`, { signal }, value => {
    const v = record(value)
    if (!Array.isArray(v.items) || v.items.length > 20) throw new TypeError('通知列表无效')
    return { items: v.items.map(decodeNotification), total: integer(v.total), page: integer(v.page), page_size: integer(v.page_size) }
  }).then(response => response.data)
}
export function getUnread(signal: AbortSignal): Promise<number> {
  return request('/notifications/unread-count', { signal }, value => integer(record(value).count)).then(response => response.data)
}
export async function markRead(ids: string[], signal: AbortSignal): Promise<void> {
  if (ids.length === 1) await request(`/notifications/${id(ids[0])}/read`, { method: 'PUT', signal }, record)
  else await request('/notifications/read-batch', { method: 'PUT', body: JSON.stringify({ ids: ids.map(id) }), signal }, record)
}
