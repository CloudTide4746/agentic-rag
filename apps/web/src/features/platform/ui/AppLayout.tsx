import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Link, NavLink, Outlet, useLocation, useParams } from 'react-router'
import './minimal.css'
import { useAuth } from '../../auth'
import { NotificationBell } from '../../notification'
import { BaseButton } from '../../../shared/ui/BaseButton'

export interface AppLayoutProps { children?: ReactNode }

function AppNavigation({ onNavigate }: { onNavigate: () => void }) {
  const { teamId, projectId } = useParams()
  const teamPath = teamId ? `/app/teams/${teamId}` : undefined
  const projectPath = teamId ? `/app/teams/${teamId}/projects` : undefined

  return <nav aria-label="应用导航" className="tf-navigation">
    <p className="tf-nav-label">工作空间</p>
    <NavLink to="/app" end onClick={onNavigate} className={({ isActive }) => `tf-nav-link${isActive ? ' is-active' : ''}`}>
      <span className="tf-nav-index" aria-hidden="true">01</span>工作台
    </NavLink>
    <NavLink to="/app/teams" onClick={onNavigate} className={({ isActive }) => `tf-nav-link${isActive ? ' is-active' : ''}`}>
      <span className="tf-nav-index" aria-hidden="true">02</span>团队
    </NavLink>
    <NavLink to="/chat" onClick={onNavigate} className={({ isActive }) => `tf-nav-link${isActive ? ' is-active' : ''}`}>智能问答</NavLink>
    {teamPath && projectPath ? <>
      <p className="tf-nav-label tf-nav-context">当前团队</p>
      <NavLink to={teamPath} end onClick={onNavigate} className={({ isActive }) => `tf-nav-link tf-nav-sub${isActive ? ' is-active' : ''}`}>
        团队概览
      </NavLink>
      <NavLink to={projectPath} onClick={onNavigate} className={({ isActive }) => `tf-nav-link tf-nav-sub${isActive ? ' is-active' : ''}`}>
        项目
      </NavLink>
      {projectId ? <NavLink to={`${projectPath}/${projectId}/tasks`} onClick={onNavigate} className={({ isActive }) => `tf-nav-link tf-nav-sub${isActive ? ' is-active' : ''}`}>
        项目任务
      </NavLink> : null}
    </> : null}
    <details className="tf-demo-navigation">
      <summary>功能演示</summary>
      <NavLink to="/admin/kb" className="tf-nav-link" onClick={onNavigate}>知识库演示</NavLink>
      <NavLink to="/admin/datasources" className="tf-nav-link" onClick={onNavigate}>数据源演示</NavLink>
      <NavLink to="/admin/playground" className="tf-nav-link" onClick={onNavigate}>检索测试演示</NavLink>
      <NavLink to="/admin/logs" className="tf-nav-link" onClick={onNavigate}>决策日志演示</NavLink>
    </details>
  </nav>
}

export function AppLayout({ children }: AppLayoutProps) {
  const { user, logout, notice, retryRecovery } = useAuth()
  const location = useLocation()
  const preview = location.pathname.startsWith('/admin/')
  const [menuOpen, setMenuOpen] = useState(false)
  const menuButton = useRef<HTMLButtonElement>(null)
  const closeMenu = () => setMenuOpen(false)
  useEffect(() => {
    if (!menuOpen) return
    const escape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') { setMenuOpen(false); menuButton.current?.focus() }
    }
    document.addEventListener('keydown', escape)
    return () => document.removeEventListener('keydown', escape)
  }, [menuOpen])

  return <div className="tf-app">
    <a className="tf-skip-link" href="#main-content">跳转到主要内容</a>
    <aside className="tf-sidebar">
      <Link to="/app" className="tf-brand" aria-label="TeamFlow 工作台" onClick={closeMenu}>
        <span className="tf-brand-mark" aria-hidden="true">T</span>
        <span><strong>TeamFlow</strong><small>协作工作空间</small></span>
      </Link>
      <AppNavigation onNavigate={closeMenu} />
      <div className="tf-sidebar-foot">
        <span className="tf-sidebar-dot" aria-hidden="true" />
        <span>协作平台</span>
      </div>
    </aside>

    <div className="tf-main-column">
      <header className="tf-topbar">
        <button
          ref={menuButton}
          className="tf-menu-button"
          type="button"
          aria-label={menuOpen ? '关闭侧边导航' : '打开侧边导航'}
          aria-expanded={menuOpen}
          aria-controls="mobile-app-navigation"
          onClick={() => setMenuOpen(open => !open)}
        >
          <span aria-hidden="true">{menuOpen ? '×' : '☰'}</span>
        </button>
        <Link to="/app" className="tf-mobile-brand">TeamFlow</Link>
        <div className="tf-topbar-context">
          <span className="tf-topbar-kicker">TEAMFLOW</span>
          <span className="tf-topbar-divider" aria-hidden="true">/</span>
          <span>{preview ? '功能演示' : location.pathname === '/chat' ? '智能问答' : '协作平台'}</span>
        </div>
        <div className="tf-user-menu">{user ? <>
          <NotificationBell userId={user.id} />
          <span title={user.username}>{user.nickname || user.username}</span>
          <BaseButton onClick={() => void logout()}>退出登录</BaseButton>
        </> : <Link className="tf-button" to="/login">登录</Link>}</div>
      </header>

      {menuOpen ? <>
        <button className="tf-nav-backdrop" type="button" aria-label="关闭侧边导航" onClick={closeMenu} />
        <div id="mobile-app-navigation" className="tf-mobile-navigation">
          <AppNavigation onNavigate={closeMenu} />
        </div>
      </> : null}

      {notice && user ? <div className="tf-session-notice" role="status">{notice} <BaseButton onClick={retryRecovery}>重试连接</BaseButton></div> : null}
      {preview ? <p className="tf-preview-notice">功能演示 · <span>静态示例内容，不连接业务数据</span></p> : null}
      <main id="main-content" className={`tf-main-content${preview ? ' tf-demo' : ''}`}>{children ?? <Outlet />}</main>
    </div>
  </div>
}
