import { Link } from 'react-router'
import { useUnread } from './queries'

export function NotificationBell({ userId }: { userId: string }) {
  const unread = useUnread(userId)
  const count = unread.data
  return <Link to="/app/notifications" className="tf-notification-bell" aria-label={unread.isError ? '通知，暂时无法获取未读数' : `通知${count === undefined ? '' : `，${count} 条未读`}`}>
    <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="1.7" aria-hidden="true"><path d="M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9M10 21h4" strokeLinecap="round" strokeLinejoin="round" /></svg>
    <span>通知</span>
    {unread.isError ? <span aria-hidden="true">暂不可用</span> : count !== undefined && count > 0 ? <span className="tf-notification-count">{count > 99 ? '99+' : count}</span> : null}
  </Link>
}
