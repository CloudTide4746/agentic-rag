import { useAuth } from '../model/AuthProvider'

export function SessionRecovery() {
  const { status, notice, retryRecovery, logout } = useAuth()
  return <main className="tf-auth-page">
    <section className="tf-auth-card" aria-busy={status === 'restoring'}>
      <span className="tf-brand-mark" aria-hidden="true">T</span>
      <h1>{status === 'restoring' ? '正在恢复登录…' : '暂时无法连接'}</h1>
      {status === 'restoring' ? <p role="status">正在确认会话，请稍候。</p> : <>
        <p role="alert">{notice}</p>
        <button type="button" className="tf-button tf-button-primary" onClick={retryRecovery}>重试连接</button>
        <button type="button" className="tf-button" onClick={() => void logout()}>返回登录</button>
      </>}
    </section>
  </main>
}
