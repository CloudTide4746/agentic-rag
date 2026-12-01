import { useEffect, useRef, useState } from 'react'
import { BaseModal } from '../../../shared/ui/BaseModal'
import { ErrorMessage } from '../../../shared/ui/Crud'

interface Entry { file: File; state: 'waiting' | 'sending' | 'accepted' | 'failed'; error?: string }
export function UploadModal({ onClose, onUpload }: { onClose: () => void; onUpload: (file: File) => Promise<unknown> }) {
  const [entries, setEntries] = useState<Entry[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>(null)
  const alive = useRef(true)
  useEffect(() => { alive.current = true; return () => { alive.current = false } }, [])
  function add(files: FileList | null) {
    if (!files || busy) return
    const incoming = Array.from(files).map((file): Entry => {
      const valid = /\.(md|txt|pdf|docx)$/i.test(file.name) && file.size > 0 && file.size <= 20 * 1024 * 1024
      return { file, state: valid ? 'waiting' : 'failed', error: valid ? undefined : '仅支持非空 md/txt/pdf/docx，单文件不超过 20 MiB。' }
    })
    setEntries(previous => [...previous, ...incoming])
  }
  async function upload() {
    if (busy) return
    setBusy(true); setError(null)
    try {
      for (let index = 0; index < entries.length; index += 1) {
        const entry = entries[index]
        if (!alive.current || !entry || entry.state !== 'waiting') continue
        setEntries(previous => previous.map((item, i) => i === index ? { ...item, state: 'sending' } : item))
        try {
          await onUpload(entry.file)
          if (alive.current) setEntries(previous => previous.map((item, i) => i === index ? { ...item, state: 'accepted' } : item))
        } catch (cause) {
          if (!alive.current) break
          const message = cause instanceof Error ? cause.message : '上传失败，请先刷新核对是否已经受理。'
          setEntries(previous => previous.map((item, i) => i === index ? { ...item, state: 'failed', error: message } : item))
        }
      }
    } catch (cause) { if (alive.current) setError(cause) }
    finally { if (alive.current) setBusy(false) }
  }
  const labels = { waiting: '等待上传', sending: '上传中', accepted: '已接受处理', failed: '未成功提交' }
  return <BaseModal open title="上传文档" onClose={onClose} busy={busy}>
    <p>支持 md、txt、pdf、docx，单文件不超过 20 MiB。上传后继续解析、切片和入库。</p>
    <div className="tf-upload-area" onDragOver={event => event.preventDefault()} onDrop={event => { event.preventDefault(); add(event.dataTransfer.files) }}>
      <label className="tf-field"><span>选择文件，也可以拖到此处</span><input type="file" multiple accept=".md,.txt,.pdf,.docx" disabled={busy} onChange={event => { add(event.target.files); event.target.value = '' }} /></label>
    </div>
    <ul aria-live="polite" className="space-y-3">{entries.map((entry, index) => <li key={`${entry.file.name}-${index}`}>
      <p className="break-all">{entry.file.name} · {labels[entry.state]}</p>{entry.error ? <p>{entry.error}</p> : null}
      {entry.state !== 'accepted' ? <button type="button" disabled={busy} onClick={() => setEntries(previous => previous.filter((_, i) => i !== index))}>移除</button> : null}
    </li>)}</ul>
    <ErrorMessage error={error} />
    <p>网络超时可能已受理，请先关闭此窗口并刷新文档列表，再决定是否重新选择文件。</p>
    <button type="button" className="tf-button tf-button-primary" disabled={busy || !entries.some(entry => entry.state === 'waiting')} onClick={() => void upload()}>{busy ? '正在上传…' : '上传待提交文件'}</button>
  </BaseModal>
}
