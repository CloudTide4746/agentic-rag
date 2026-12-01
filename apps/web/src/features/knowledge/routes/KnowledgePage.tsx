import { useState, type FormEvent } from 'react'
import { useSearchParams } from 'react-router'
import { useAuth } from '../../auth'
import { BaseModal } from '../../../shared/ui/BaseModal'
import { ErrorMessage, Pagination, RequestState, usePage } from '../../../shared/ui/Crud'
import { useDocuments, useKnowledgeActions, useKnowledgeBases } from '../api/queries'
import { ChunkDrawer } from '../ui/ChunkDrawer'
import { DocumentRow } from '../ui/DocumentRow'
import { UploadModal } from '../ui/UploadModal'
import type { Document } from '../types'
import '../ui/knowledge.css'

export default function KnowledgePage() {
  const { user } = useAuth()
  const [params, setParams] = useSearchParams()
  const [page, setPage] = usePage()
  const bases = useKnowledgeBases(user?.id, page)
  const selected = bases.data?.items.find(base => base.id === params.get('kb')) ?? (!params.has('kb') ? bases.data?.items[0] : undefined)
  const kbId = selected?.id ?? ''
  const documents = useDocuments(user?.id, kbId, selected?.status === 'active')
  const actions = useKnowledgeActions(user?.id, kbId)
  const [creating, setCreating] = useState(false)
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [uploading, setUploading] = useState(false)
  const [viewing, setViewing] = useState<string | null>(null)
  const [deleting, setDeleting] = useState<Document | null>(null)
  const [error, setError] = useState<unknown>(null)
  const busy = actions.create.isPending || actions.reconcile.isPending || actions.remove.isPending || actions.retry.isPending || actions.upload.isPending

  function choose(id: string) {
    setError(null); setViewing(null); setDeleting(null)
    setParams(previous => { const next = new URLSearchParams(previous); next.set('kb', id); return next })
  }
  async function create(event: FormEvent) {
    event.preventDefault()
    if (busy || !name.trim()) return
    setError(null)
    try {
      const result = await actions.create.mutateAsync({ name, description })
      setPage(1); choose(result.id); setCreating(false); setName(''); setDescription('')
    } catch (cause) { setError(cause) }
  }
  async function remove() {
    if (!deleting || busy) return
    setError(null)
    try { await actions.remove.mutateAsync(deleting.id); setDeleting(null) } catch (cause) { setError(cause) }
  }
  async function retry(id: string) {
    if (busy) return
    setError(null)
    try { await actions.retry.mutateAsync(id) } catch (cause) { setError(cause) }
  }
  async function reconcile() {
    if (!kbId || busy) return
    setError(null)
    try { await actions.reconcile.mutateAsync(kbId) } catch (cause) { setError(cause) }
  }

  return <div className="tf-page">
    <header className="tf-page-heading-row"><div><p className="tf-eyebrow">资料管理</p><h1>知识库</h1><p className="tf-page-description">管理你的文档，查看处理进度和原文切片。</p></div>
      <button type="button" className="tf-button tf-button-primary" onClick={() => { setError(null); setCreating(true) }}>新建知识库</button>
    </header>
    <ErrorMessage error={error} />
    <div className="tf-knowledge-grid">
      <aside className="tf-panel p-5" aria-label="知识库列表">
        <RequestState pending={bases.isPending} error={bases.error} retry={() => bases.refetch()} />
        {bases.data?.items.length === 0 ? <p>还没有知识库，点击“新建知识库”开始。</p> : null}
        <ul className="space-y-2">{bases.data?.items.map(base => <li key={base.id}>
          <button type="button" className="tf-kb-choice" aria-pressed={base.id === kbId} disabled={busy} onClick={() => choose(base.id)}>
            <strong className="break-all">{base.name}</strong><span>{base.status === 'active' ? `${base.doc_count} 个文档 · ${base.chunk_count} 个切片` : '创建结果需确认'}</span>
          </button>
        </li>)}</ul>
        {bases.data ? <Pagination page={page} total={bases.data.total} pageSize={20} onPage={next => { setViewing(null); setParams(previous => { const value = new URLSearchParams(previous); value.set('page', String(next)); value.delete('kb'); return value }) }} /> : null}
      </aside>
      <section className="tf-panel" aria-label="文档管理">
        <header className="tf-panel-heading"><div><h2>{selected?.name || '选择知识库'}</h2><p>{selected?.description || '上传后可查看入库状态和原文切片。'}</p></div>
          <button type="button" className="tf-button" disabled={!selected || selected.status !== 'active' || busy} onClick={() => setUploading(true)}>上传文档</button>
        </header>
        <div className="p-5 space-y-4">
          {!selected ? <p>请从左侧选择知识库。{params.has('kb') ? '链接中的知识库不在当前页或不可访问。' : ''}</p> : selected.status !== 'active' ? <div>
            <p>创建结果尚未确认。核对同一次操作，不会重复建库。</p><button type="button" className="tf-button" disabled={busy} onClick={() => void reconcile()}>核对并恢复创建</button>
          </div> : <>
            <button type="button" className="tf-text-link" disabled={documents.isFetching} onClick={() => { void documents.refetch(); void bases.refetch() }}>刷新状态</button>
            <RequestState pending={documents.isPending} error={documents.error} retry={() => documents.refetch()} />
            {documents.data?.length === 0 ? <p>还没有文档，上传一份资料开始。</p> : null}
            <ul>{documents.data?.map(doc => <DocumentRow key={doc.id} doc={doc} busy={busy} onChunks={() => setViewing(doc.id)} onDelete={() => { setError(null); setDeleting(doc) }} onRetry={() => void retry(doc.id)} />)}</ul>
            {documents.data?.some(doc => doc.status !== 'ready' && doc.status !== 'failed') ? <p role="status">正在自动更新处理状态。服务重启后可能需要手动核对并恢复。</p> : null}
          </>}
        </div>
      </section>
    </div>
    {creating ? <BaseModal open title="新建知识库" busy={actions.create.isPending} onClose={() => setCreating(false)}>
      <form className="space-y-4" onSubmit={event => void create(event)}>
        <label className="tf-field"><span>名称</span><input required maxLength={64} value={name} onChange={event => setName(event.target.value)} /></label>
        <label className="tf-field"><span>描述（可选）</span><textarea maxLength={255} value={description} onChange={event => setDescription(event.target.value)} /></label>
        <ErrorMessage error={error} />
        <button type="submit" className="tf-button tf-button-primary" disabled={busy || !name.trim()}>{actions.create.isPending ? '正在创建…' : '创建'}</button>
      </form>
    </BaseModal> : null}
    {uploading && kbId ? <UploadModal onClose={() => setUploading(false)} onUpload={file => actions.upload.mutateAsync(file)} /> : null}
    {viewing && kbId ? <ChunkDrawer key={`${kbId}-${viewing}`} kbId={kbId} docId={viewing} onClose={() => setViewing(null)} /> : null}
    {deleting ? <BaseModal open title="删除文档" busy={actions.remove.isPending} onClose={() => setDeleting(null)}>
      <p className="break-all">确定删除“{deleting.file_name}”？成功后将移除文档和检索切片。</p><ErrorMessage error={error} />
      <button type="button" className="tf-button tf-button-danger" disabled={busy} onClick={() => void remove()}>{actions.remove.isPending ? '正在删除…' : '确认删除'}</button>
    </BaseModal> : null}
  </div>
}
