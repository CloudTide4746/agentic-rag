export interface KnowledgeBase {
  id: string
  name: string
  description: string
  status: 'creating' | 'active' | 'pending' | 'failed'
  doc_count: number
  chunk_count: number
  created_at: string
  updated_at: string
}

export interface Document {
  id: string
  file_name: string
  file_type: string
  status: 'parsing' | 'chunking' | 'embedding' | 'ready' | 'failed'
  chunk_count: number
  error_msg?: string
  created_at: string
  updated_at: string
}

export interface Chunk {
  id: string
  chunk_no: number
  section_path: string
  content: string
  token_count: number
}

export interface Page<T> { items: T[]; total: number; page: number; page_size: number }
