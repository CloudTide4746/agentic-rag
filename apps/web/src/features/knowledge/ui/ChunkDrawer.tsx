import { useState } from 'react'
import { useAuth } from '../../auth'
import { BaseDrawer } from '../../../shared/ui/BaseDrawer'
import { Pagination, RequestState } from '../../../shared/ui/Crud'
import { useChunks } from '../api/queries'
export function ChunkDrawer({ kbId, docId, onClose }: { kbId: string; docId: string; onClose: () => void }) {
  const { user } = useAuth()
  const [page, setPage] = useState(1)
  const query = useChunks(user?.id, kbId, docId, page)
  return <BaseDrawer open title="文档切片" onClose={onClose}>
    <RequestState pending={query.isPending} error={query.error} retry={() => query.refetch()} />
    {query.data ? <><ol className="space-y-5">{query.data.items.map(chunk => <li key={chunk.id}><h3>切片 {chunk.chunk_no} · {chunk.section_path || '正文'}</h3><p>{chunk.token_count} token</p><pre className="whitespace-pre-wrap break-words">{chunk.content}</pre></li>)}</ol>
      {!query.data.items.length ? <p>暂无切片。</p> : null}<Pagination page={page} total={query.data.total} pageSize={8} onPage={setPage} /></> : null}
  </BaseDrawer>
}
