export interface LegalDocument {
  key: string
  number: string
  title: string
  type: string
  issuer: string
  issued_at?: string
  effective_from?: string
  validity?: string
  source_url?: string
  pdf_url?: string
}

export interface LegalOutlineItem {
  key: string
  label: string
  title: string
  page_from?: number
}

export interface LegalDocumentDetail {
  document: LegalDocument
  outline: LegalOutlineItem[]
  sample_questions: string[]
}

export interface LegalSection {
  section: LegalOutlineItem
  segments: { id: string; content: string; page_from?: number; page_to?: number }[]
}

export interface LegalDocumentList {
  local: LegalDocument[]
  national: LegalDocument[]
}

export async function readLegalDocument<T>(suffix: string, signal: AbortSignal): Promise<T> {
  const base = (import.meta.env.VITE_API_URL?.trim() || window.location.origin).replace(/\/+$/, '')
  const response = await fetch(base + '/api/v1/legal/documents' + suffix, { signal, headers: { Accept: 'application/json' } })
  if (!response.ok) {
    if (response.status === 404) throw new Error('Văn bản hoặc phần nội dung này không còn trong kho.')
    throw new Error('Không tải được văn bản. Vui lòng thử lại.')
  }
  return (await response.json() as { data: T }).data
}
