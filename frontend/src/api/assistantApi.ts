import { getStoredBoundaryCode } from './geographyApi'
import { OSM_SNAPSHOT_PARAM, readTemporalScope } from '../utils/temporalSelection'

export type LegalEvidence = {
  document_number: string
  document_title: string
  article?: string
  clause?: string
  page_from?: number
  page_to?: number
  content: string
  effective_from?: string
  source_url?: string
  pdf_url?: string
}

export type AreaEvidence = {
  code: string
  name: string
  full_name: string
  boundary_code?: string
  boundary_name?: string
  parent_name?: string
  admin_level?: number
}

export type IndicatorEvidence = {
  indicator_name: string
  year: number
  value: number
  unit: string
  source?: { name?: string; database?: string; table?: string; data_origin?: string }
}

export type AssistantEvidence = {
  id: string
  kind: string
  legal?: LegalEvidence
  area?: AreaEvidence
  observation?: IndicatorEvidence
  catalog_text?: string
  source_url?: string
  display_value?: string
  osm?: { feature_type: string; label: string; feature_count: number; length_km?: number; area_km2?: number; source_snapshot?: string; feature_url?: string; feature_id?: number; is_feature?: boolean }
}

export type DocumentChoice = {
  id: string
  title: string
  number: string
  effective_on_date: boolean
}

export type ConversationState = Record<string, unknown>
export type TemporalScope = ReturnType<typeof readTemporalScope>

export type AssistantClaim = {
  text: string
  evidence_ids: string[]
  section?: string
  label?: string
  value?: string
}

export type AssistantAnswer = {
  choices?: DocumentChoice[]
  planning_options?: string[]
  links?: Array<{ label: string; url: string }>
  conversation_state?: ConversationState
  status: 'answered' | 'partial_answer' | 'answered_from_evidence' | 'lookup_only' | 'insufficient_evidence' | 'needs_clarification' | 'needs_selection' | 'ambiguous_document' | 'unsupported' | 'planner_unavailable'
  intent?: 'legal_lookup' | 'area_snapshot' | 'area_profile' | 'geography_lookup' | 'indicator_series' | 'indicator_comparison' | 'osm_fact'
    | 'indicator_ranking' | 'indicator_coverage' | 'indicator_definition' | 'area_screening' | 'area_highlights'
    | 'osm_feature_list' | 'osm_feature_detail' | 'osm_nearby' | 'osm_distance' | 'osm_ranking' | 'admin_area_children'
    | 'indicator_available_years' | 'indicator_catalog' | 'locality_neighbors' | 'locality_overview'
    | 'investment_advisory' | 'area_versions_comparison' | 'boundary_coverage' | 'product_help' | 'province_directory' | 'province_mergers'
  message?: string
  as_of?: string
  temporal_scope?: TemporalScope
  areas?: AreaEvidence[]
  available_years?: number[]
  claims?: AssistantClaim[]
  evidence?: AssistantEvidence[]
}

const validStatuses = new Set<string>([
  'answered', 'partial_answer', 'answered_from_evidence', 'lookup_only', 'insufficient_evidence', 'needs_clarification', 'needs_selection', 'ambiguous_document', 'unsupported', 'planner_unavailable',
])

export function isAssistantAnswer(value: unknown): value is AssistantAnswer {
  if (!value || typeof value !== 'object') return false
  const a = value as AssistantAnswer
  return validStatuses.has(a.status)
    && (a.conversation_state === undefined || (a.conversation_state !== null
      && typeof a.conversation_state === 'object' && !Array.isArray(a.conversation_state)))
    && (a.choices === undefined || (Array.isArray(a.choices) && a.choices.every((choice) =>
      choice && typeof choice.id === 'string' && typeof choice.title === 'string' && typeof choice.number === 'string')))
    && (a.planning_options === undefined || (Array.isArray(a.planning_options)
      && a.planning_options.length <= 6 && a.planning_options.every((option) =>
        typeof option === 'string' && option.trim() && Array.from(option).length <= 2000)))
    && (a.links === undefined || (Array.isArray(a.links) && a.links.length <= 8
      && a.links.every((link) => link && typeof link.label === 'string' && typeof link.url === 'string')))
    && (a.message === undefined || typeof a.message === 'string')
    && (a.as_of === undefined || typeof a.as_of === 'string')
    && (a.temporal_scope === undefined || (a.temporal_scope !== null
      && typeof a.temporal_scope === 'object' && !Array.isArray(a.temporal_scope)
      && [a.temporal_scope.boundary_code, a.temporal_scope.boundary_as_of, a.temporal_scope.data_as_of]
        .every((field) => field === undefined || typeof field === 'string')
      && (a.temporal_scope.snapshot_id === undefined || Number.isSafeInteger(a.temporal_scope.snapshot_id))))
    && (a.areas === undefined || (Array.isArray(a.areas) && a.areas.every((area) =>
      area && typeof area.name === 'string' && typeof area.full_name === 'string')))
    && (a.available_years === undefined || (Array.isArray(a.available_years) && a.available_years.every(Number.isInteger)))
    && (a.claims === undefined || (Array.isArray(a.claims) && a.claims.every((c) =>
      c && typeof c.text === 'string' && Array.isArray(c.evidence_ids)
      && c.evidence_ids.every((id) => typeof id === 'string')
      && [c.section, c.label, c.value].every((text) => text === undefined || typeof text === 'string'))))
    && (a.evidence === undefined || (Array.isArray(a.evidence) && a.evidence.every((e) =>
      e && typeof e.id === 'string' && typeof e.kind === 'string'
      && (e.catalog_text === undefined || typeof e.catalog_text === 'string')
      && (e.display_value === undefined || typeof e.display_value === 'string')
      && (e.legal === undefined || (e.legal && typeof e.legal.content === 'string'))
      && (e.area === undefined || (e.area && typeof e.area.name === 'string'))
      && (e.osm === undefined || (e.osm && typeof e.osm.label === 'string' && Number.isSafeInteger(e.osm.feature_count)))
      && (e.observation === undefined || (e.observation && typeof e.observation.indicator_name === 'string'
        && Number.isFinite(e.observation.value) && Number.isInteger(e.observation.year))))))
}

function chosenBoundary() {
  try { return getStoredBoundaryCode() } catch { return '' }
}

export interface DocumentAssistantScope {
  documentKey: string
  boundaryCode: string
  mode: 'ask_document' | 'summarize'
}

export async function askAssistant(question: string, signal: AbortSignal, state?: ConversationState, document?: DocumentAssistantScope, guest = false): Promise<AssistantAnswer> {
  const base = (import.meta.env.VITE_API_URL?.trim() || window.location.origin).replace(/\/+$/, '')
  const search = document ? '' : window.location.search
  const temporalScope = readTemporalScope(search, document?.boundaryCode ?? chosenBoundary())
  const params = new URLSearchParams(search)
  if ((params.has(OSM_SNAPSHOT_PARAM) || params.has('data_as_of'))
    && !temporalScope.snapshot_id && !temporalScope.data_as_of) {
    throw new Error('Mốc OpenStreetMap trong URL không hợp lệ. Hãy chọn lại hoặc bỏ mốc này.')
  }
  if (params.has('boundary_as_of') && !temporalScope.boundary_as_of) {
    throw new Error('Ngày địa giới trong URL không hợp lệ. Hãy sửa hoặc bỏ mốc này.')
  }
  const response = await fetch(base + (guest ? '/api/v1/assistant/guest/messages' : '/api/v1/assistant/messages'), {
    method: 'POST',
    headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
    cache: 'no-store',
    credentials: guest ? 'omit' : 'same-origin',
    signal,
    body: JSON.stringify({
      question,
      conversation_state: document ? undefined : state,
      document_key: document?.documentKey,
      mode: document?.mode,
      boundary_code: temporalScope.boundary_code,
      temporal_scope: temporalScope,
      keyword_only: import.meta.env.VITE_ASSISTANT_KEYWORD_ONLY === 'true',
    }),
  })
  const payload = (await response.json().catch(() => null)) as { data?: unknown; error?: { code?: string } } | null
  if (!response.ok) {
    if (payload?.error?.code === 'BOUNDARY_SET_NOT_FOUND') throw new Error('Không tìm thấy phiên bản địa giới. Hãy chọn lại địa giới rồi thử lại.')
    if (response.status === 404) throw new Error('API trợ lý chưa được bật hoặc chưa đúng địa chỉ.')
    if (response.status === 429) throw new Error('Có nhiều lượt tra cứu. Bạn thử lại sau vài giây nhé.')
    if (response.status === 504) throw new Error('Tra cứu mất nhiều thời gian hơn dự kiến. Bạn có thể thử lại.')
    if (response.status === 400 || response.status === 413 || response.status === 422) throw new Error('Thông tin tra cứu không hợp lệ hoặc quá dài.')
    throw new Error('Máy chủ chưa hoàn tất tra cứu. Bạn có thể thử lại.')
  }
  if (!isAssistantAnswer(payload?.data)) {
    throw new Error('Không đọc được phản hồi. Kiểm tra địa chỉ API trợ lý rồi thử lại.')
  }
  return payload.data
}
