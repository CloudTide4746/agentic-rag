import type { Document } from '../types'
const labels: Record<Document['status'], string> = { parsing: '解析中', chunking: '切片中', embedding: '向量化中', ready: '已入库', failed: '处理失败' }
export function StatusBadge({ status }: { status: Document['status'] }) { return <span className="tf-status">{labels[status]}</span> }
