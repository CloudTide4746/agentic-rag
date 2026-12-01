import type { Document } from '../types'
import { StatusBadge } from './StatusBadge'
export function DocumentRow({ doc, busy, onChunks, onDelete, onRetry }: { doc: Document; busy: boolean; onChunks: () => void; onDelete: () => void; onRetry: () => void }) {
  const processing = doc.status !== 'ready' && doc.status !== 'failed'
  return <li className="tf-document-row">
    <div className="min-w-0"><h3 className="break-all">{doc.file_name}</h3><p>{doc.file_type.toUpperCase()} · {doc.chunk_count} 个切片</p><StatusBadge status={doc.status} />
      {doc.error_msg ? <p role="status">{doc.error_msg}</p> : null}
    </div>
    <div className="flex flex-wrap items-center gap-3">
      <button type="button" disabled={busy || doc.status !== 'ready'} onClick={onChunks}>查看切片</button>
      {doc.status === 'failed' ? <button type="button" disabled={busy} onClick={onRetry}>重试处理</button> : null}
      {processing ? <details><summary>处理未更新？</summary><p>若服务重启导致任务中断，可核对后恢复；仍在运行的任务会拒绝重复操作。</p><button type="button" disabled={busy} onClick={onRetry}>核对并恢复</button></details> : null}
      <button type="button" disabled={busy || processing} onClick={onDelete}>删除</button>
    </div>
  </li>
}
