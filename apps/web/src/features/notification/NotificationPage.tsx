import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useAuth } from '../auth'
import { useInbox, useReadNotifications, useUnread } from './queries'
import './notification.css'

export function NotificationPage() {
  const { user } = useAuth()
  return user ? <Inbox key={user.id} userId={user.id} /> : null
}
function Inbox({ userId }: { userId: string }) {
  const [search, setSearch] = useSearchParams()
  const rawPage = search.get('page') ?? '1'
  const page = /^[1-9]\d*$/.test(rawPage) && Number(rawPage) <= 100000 ? Number(rawPage) : 1
  const inbox = useInbox(userId, page)
  const unread = useUnread(userId)
  const read = useReadNotifications(userId)
  const [selected, setSelected] = useState<string[]>([])
  const items = inbox.data?.items ?? []
  const selectedIds = selected.filter(id => items.some(item => item.id === id && item.read_at === null))
  const changePage = (next: number) => { setSelected([]); read.reset(); setSearch({ page: String(next) }) }
  const mark = (ids: string[]) => { if (ids.length) read.mutate(ids, { onSuccess: () => setSelected([]) }) }
  return <div className="tf-page tf-notifications">
    <header className="tf-notification-header"><div><h1>通知</h1><p>查看任务分配记录。打开任务可确认当前负责人。</p></div>
      <button type="button" className="tf-button" disabled={inbox.isFetching} onClick={() => { void inbox.refetch(); void unread.refetch() }}>{inbox.isFetching ? '正在刷新…' : '刷新通知'}</button>
    </header>
    <div className="tf-notification-tools"><p aria-live="polite">{unread.isError ? '未读数暂不可用' : unread.data === undefined ? '正在获取未读数…' : `${unread.data} 条未读`}</p>
      <button type="button" className="tf-button" disabled={selectedIds.length === 0 || read.isPending} onClick={() => mark(selectedIds)}>{read.isPending ? '正在标记…' : `将所选标为已读${selectedIds.length ? `（${selectedIds.length}）` : ''}`}</button>
    </div>
    {read.isError ? <p role="alert">标记失败：{read.error.message}。请刷新后重试。</p> : null}
    {inbox.isPending ? <p role="status">正在加载通知…</p> : inbox.isError ? <div role="alert"><p>通知暂时无法加载：{inbox.error.message}</p><button type="button" className="tf-button" onClick={() => void inbox.refetch()}>重试</button></div> : items.length === 0 ? <div className="tf-notification-empty"><h2>暂无可查看的通知</h2><p>其他成员将任务分配给你后，记录会出现在这里。</p></div> : <ul className="tf-notification-list">
      {items.map(item => <li key={item.id} className={item.read_at ? '' : 'is-unread'}>
        <label className="tf-notification-select"><input type="checkbox" disabled={item.read_at !== null || read.isPending} checked={selectedIds.includes(item.id)} onChange={event => setSelected(previous => event.target.checked ? [...previous, item.id] : previous.filter(id => id !== item.id))} /><span className="sr-only">选择任务 {item.task_id} 的通知</span></label>
        <div className="tf-notification-content"><p><strong>{item.title}</strong><span className="tf-notification-state">{item.read_at ? '已读' : '未读'}</span></p>
          <Link to={`/app/teams/${item.team_id}/projects/${item.project_id}/tasks/${item.task_id}`}>查看任务 #{item.task_id}</Link>
          <time dateTime={item.created_at}>{new Date(item.created_at).toLocaleString()}</time>
        </div>
        <button type="button" className="tf-button" disabled={item.read_at !== null || read.isPending} onClick={() => mark([item.id])}>{item.read_at ? '已读' : '标为已读'}</button>
      </li>)}
    </ul>}
    {inbox.data ? <nav className="tf-pagination" aria-label="通知分页"><button className="tf-button" type="button" disabled={page <= 1 || inbox.isFetching || read.isPending} onClick={() => changePage(page - 1)}>上一页</button><span>第 {page} 页 · 共 {inbox.data.total} 条</span><button className="tf-button" type="button" disabled={page * 20 >= inbox.data.total || inbox.isFetching || read.isPending} onClick={() => changePage(page + 1)}>下一页</button></nav> : null}
  </div>
}
