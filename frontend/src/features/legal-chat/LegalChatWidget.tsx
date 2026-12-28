import { useEffect, useId, useRef, useState } from 'react'
import type { FormEvent, KeyboardEvent } from 'react'

import { askAssistant } from '../../api/assistantApi'
import type { AssistantAnswer, AssistantClaim, AssistantEvidence, ConversationState, LegalEvidence } from '../../api/assistantApi'
import { loadGuestTurns, maxGuestTurns, saveGuestTurns } from './guestChatStorage'
import type { Reply, Turn } from './guestChatStorage'
import './LegalChatWidget.css'

type IconName = 'chat' | 'close' | 'send' | 'arrow' | 'stop' | 'source' | 'retry'

const paths: Record<IconName, string> = {
  chat: 'M21 11.5a8.4 8.4 0 0 1-9 8.5 9.9 9.9 0 0 1-3.2-.5L4 21l1.3-4a8.1 8.1 0 0 1-2.3-5.5A8.4 8.4 0 0 1 12 3a8.4 8.4 0 0 1 9 8.5ZM8 11.5h.01m4 0h.01m4 0h.01',
  close: 'm6 6 12 12M18 6 6 18',
  send: 'M12 20V4m-6 6 6-6 6 6',
  arrow: 'M4 12h15m-5-5 5 5-5 5',
  stop: 'M8 8h8v8H8z',
  source: 'M6 3h9l4 4v14H6zm8 0v5h5M9 12h7m-7 4h7',
  retry: 'M3 12a9 9 0 1 1 2.6 6.4M3 12V5m0 7h7',
}

function Icon({ name }: { name: IconName }) {
  return (
    <svg aria-hidden="true" width="22" height="22" viewBox="0 0 24 24" fill="none">
      <path d={paths[name]} stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

// Server pháp lý có tối đa 60 giây; chừa thêm thời gian nhận phản hồi.
const ASSISTANT_REQUEST_TIMEOUT_MS = 70_000

const suggestedQuestions = [
  'Mã tỉnh Bắc Ninh sau sáp nhập?',
  'Dân số Hà Nội năm 2025 là bao nhiêu?',
  'Khi nào được điều chỉnh cục bộ quy hoạch tỉnh?',
] as const

const intentLabel: Record<NonNullable<AssistantAnswer['intent']>, string> = {
  legal_lookup: 'Pháp luật',
  investment_advisory: 'Sàng lọc đầu tư',
  area_snapshot: 'Chỉ tiêu thị trường',
  area_profile: 'Hồ sơ địa phương',
  indicator_series: 'Chuỗi thời gian',
  indicator_comparison: 'So sánh chỉ tiêu',
  osm_fact: 'Dữ liệu bản đồ',
  geography_lookup: 'Địa giới hành chính',
  admin_area_children: 'Đơn vị cấp xã',
  indicator_ranking: 'Xếp hạng chỉ tiêu',
  indicator_coverage: 'Độ phủ chỉ tiêu',
  indicator_available_years: 'Năm có dữ liệu',
  indicator_catalog: 'Danh mục chỉ tiêu',
  locality_neighbors: 'Địa bàn tiếp giáp',
  locality_overview: 'Tổng quan địa phương',
  area_versions_comparison: 'So sánh phiên bản địa giới',
  boundary_coverage: 'Độ phủ dữ liệu địa giới',
  product_help: 'Hướng dẫn sử dụng',
  province_directory: 'Danh bạ tỉnh, thành phố',
  province_mergers: 'Đối chiếu địa giới',
  indicator_definition: 'Giải thích chỉ tiêu',
  area_screening: 'Lọc địa bàn',
  area_highlights: 'Điểm nổi bật',
  osm_feature_list: 'Danh sách trên bản đồ',
  osm_feature_detail: 'Chi tiết trên bản đồ',
  osm_nearby: 'Tìm quanh địa điểm',
  osm_distance: 'Khoảng cách trên bản đồ',
  osm_ranking: 'Xếp hạng trên bản đồ',
}

const statusLabel: Record<Exclude<AssistantAnswer['status'], 'answered'>, string> = {
  partial_answer: 'Kết quả một phần',
  answered_from_evidence: 'Kết quả từ dữ liệu đã tra cứu',
  lookup_only: 'Kết quả tra cứu',
  needs_clarification: 'Cần làm rõ',
  needs_selection: 'Chọn văn bản',
  ambiguous_document: 'Cần chọn văn bản',
  insufficient_evidence: 'Chưa đủ căn cứ',
  unsupported: 'Ngoài phạm vi tra cứu',
  planner_unavailable: 'Chưa thể phân tích yêu cầu',
}

const indicatorNumber = new Intl.NumberFormat('vi-VN', { maximumFractionDigits: 2 })
const countNumber = new Intl.NumberFormat('vi-VN', { maximumFractionDigits: 0 })
const countUnits = new Set([
  'người', 'cái', 'doanh nghiệp', 'hộ', 'hộ dân', 'hộ gia đình', 'đối tượng', 'địa điểm',
  'đơn vị', 'cơ sở', 'dự án', 'tỉnh', 'thành phố', 'xã', 'phường', 'trường', 'trường học',
  'bệnh viện', 'cụm', 'khu', 'chiếc', 'tòa nhà', 'căn', 'căn hộ', 'giấy phép',
])

function displayIndicator(value: number, unit?: string) {
  const key = unit?.trim().toLocaleLowerCase('vi-VN').replace(/\s+/g, ' ')
  const formatter = key && countUnits.has(key) ? countNumber : indicatorNumber
  return formatter.format(Object.is(value, -0) ? 0 : value)
}

function groupAnswerClaims(claims: AssistantClaim[]) {
  const groups: Array<{ section?: string; claims: AssistantClaim[] }> = []
  for (const claim of claims) {
    const section = claim.section?.trim() || undefined
    const previous = groups.at(-1)
    if (previous && previous.section === section) previous.claims.push(claim)
    else groups.push({ section, claims: [claim] })
  }
  return groups
}

function displayDate(value: string) {
  const match = /^(\d{4})-(\d{2})-(\d{2})/.exec(value)
  return match ? [match[3], match[2], match[1]].join('/') : value
}

function legalRef(label: string, value?: string) {
  if (!value) return ''
  return value.toLocaleLowerCase('vi').startsWith(label.toLocaleLowerCase('vi') + ' ')
    ? value
    : label + ' ' + value
}

// Keep answer content as plain text; only legal references become styled nodes.
function emphasizeLegalArticles(text: string) {
  const parts = text.split(/((?<![\p{L}\p{N}])Điều[ \t]+\d+[a-zđ]?(?:[ \t]*,[ \t]*khoản[ \t]+\d+[a-zđ]?)?(?![\p{L}\p{N}]))/giu)
  return parts.length === 1 ? text : parts.map((part, index) => (
    index % 2 === 1 ? <strong className="legal-chat__article-ref" key={index}>{part}</strong> : part
  ))
}

function sourceLink(value?: string) {
  if (!value) return undefined
  try {
    const url = new URL(value)
    return url.protocol === 'https:' || url.protocol === 'http:' ? url.href : undefined
  } catch {
    return undefined
  }
}

function SourceContent({ source }: { source: AssistantEvidence }) {
  const { legal, area, observation, osm, catalog_text, display_value } = source
  if (catalog_text) {
    const url = sourceLink(source.source_url)
    return <>{display_value && <strong>{display_value}</strong>}<p>{catalog_text}</p>
      {url && <div className="legal-chat__source-links"><a href={url} target="_blank" rel="noopener noreferrer">Mở nguồn tra cứu ↗</a></div>}
    </>
  }
  if (osm) {
    const url = sourceLink(osm.feature_url)
    return (
      <>
        <strong>{[osm.label, area?.name, area?.parent_name].filter(Boolean).join(' · ')}</strong>
        {!osm.is_feature && <p>{display_value || `${countNumber.format(osm.feature_count)} đối tượng được lập bản đồ`}</p>}
        {url && <p><a href={url} target="_blank" rel="noopener noreferrer">Mở đối tượng trên OpenStreetMap ↗</a></p>}
        {osm.source_snapshot && <p>Bản dữ liệu: {osm.source_snapshot}</p>}
        <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noopener noreferrer">© OpenStreetMap contributors</a>
      </>
    )
  }
  if (legal) {
    const web = sourceLink(legal.source_url)
    const pdf = sourceLink(legal.pdf_url)
    return (
      <>
        {legal.document_title && <strong>{legal.document_title}</strong>}
        {legal.effective_from && <p className="legal-chat__source-date">Hiệu lực từ {displayDate(legal.effective_from)}</p>}
        {legal.page_from ? <p className="legal-chat__source-date">
          Trang nguồn: {legal.page_from}{legal.page_to && legal.page_to > legal.page_from ? '–' + legal.page_to : ''}
        </p> : null}
        <blockquote>{legal.content}</blockquote>
        {(web || pdf) && <div className="legal-chat__source-links">
          {web && <a href={web} target="_blank" rel="noopener noreferrer">Trang nguồn ↗</a>}
          {pdf && <a href={pdf} target="_blank" rel="noopener noreferrer">Xem PDF ↗</a>}
        </div>}
      </>
    )
  }
  if (observation) {
    return (
      <>
        <strong>{display_value || `${displayIndicator(observation.value, observation.unit)} ${observation.unit}`.trim()}</strong>
        <p>{area?.full_name || area?.name} · Năm {observation.year}</p>
        {observation.source?.name && <p>Nguồn: {observation.source.name}</p>}
        {observation.source?.table && <p>Bảng: {[observation.source.database, observation.source.table].filter(Boolean).join(' · ')}</p>}
        {area?.boundary_code && <p>Địa giới: {area.boundary_code}</p>}
      </>
    )
  }
  if (area) {
    return (
      <>
        <strong>Mã hành chính: {area.code}</strong>
        <p>Nguồn: Danh mục địa giới Market Atlas</p>
        {area.boundary_code && <p>Địa giới: {area.boundary_code}</p>}
      </>
    )
  }
  return null
}

export function AnswerContent({ answer, onChoice, evidenceJump }: {
  answer: AssistantAnswer
  onChoice?: (choice: string) => void
  evidenceJump?: (evidence: LegalEvidence) => (() => void) | undefined
}) {
  const id = useId()
  const sources = (answer.evidence ?? []).filter((item) => item.legal || item.area || item.observation || item.osm || item.catalog_text)
  const sourceNumbers = new Map(sources.map((item, index) => [item.id, index + 1]))
  const legalSourceIDs = new Set(sources.filter((item) => item.legal).map((item) => item.id))
  const isLegalAnswer = answer.intent === 'legal_lookup'
  const groups = groupAnswerClaims(answer.claims ?? [])
  const completeAnswer = answer.status === 'answered' || answer.status === 'answered_from_evidence'
  const planningOptions = answer.status === 'needs_clarification' || answer.status === 'partial_answer' || completeAnswer
    ? [...new Set(answer.planning_options?.map((option) => option.trim()))]
    : []
  const isProvinceList = answer.intent === 'province_directory' || answer.intent === 'province_mergers'
  const links = (answer.links ?? []).flatMap(({ label, url }) => {
    const href = /^\/(?!\/)/.test(url) && !url.includes('\\') ? url : sourceLink(url)
    return href ? [{ label, href }] : []
  })
  const isOverview = answer.intent === 'locality_overview' && groups.some(({ section }) => section)
  const [overviewTitle, ...overviewNotes] = isOverview && answer.message ? answer.message.split(' · ') : []

  function openSource(number: number) {
    const legal = sources[number - 1]?.legal
    const jump = legal && evidenceJump?.(legal)
    if (jump) {
      jump()
      return
    }
    const details = document.getElementById(id + '-source-' + number)
    if (!(details instanceof HTMLDetailsElement)) return
    const sourceList = document.getElementById(id + '-sources')
    if (sourceList instanceof HTMLDetailsElement) sourceList.open = true
    details.open = true
    details.querySelector('summary')?.focus({ preventScroll: true })
    details.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }

  return (
    <>
      {answer.status !== 'answered' && (
        <div className="legal-chat__answer-meta">
          <span className={'legal-chat__badge' + (completeAnswer ? '' : ' legal-chat__badge--neutral')}>{statusLabel[answer.status]}</span>
          {answer.intent && intentLabel[answer.intent] && <span>{intentLabel[answer.intent]}</span>}
          {answer.as_of && <time dateTime={answer.as_of}>Tra cứu ngày {displayDate(answer.as_of)}</time>}
        </div>
      )}
      {(answer.temporal_scope?.boundary_as_of || answer.temporal_scope?.data_as_of || answer.temporal_scope?.snapshot_id) && (
        <div className="legal-chat__answer-meta">
          {answer.temporal_scope.boundary_as_of && (
            <time dateTime={answer.temporal_scope.boundary_as_of}>
              Mốc địa giới: {displayDate(answer.temporal_scope.boundary_as_of)}
            </time>
          )}
          {answer.temporal_scope.data_as_of ? (
            <time dateTime={answer.temporal_scope.data_as_of}>
              Mốc dữ liệu yêu cầu: {displayDate(answer.temporal_scope.data_as_of)}
            </time>
          ) : answer.temporal_scope.snapshot_id ? (
            <span>Bản chụp dữ liệu yêu cầu: #{answer.temporal_scope.snapshot_id}</span>
          ) : null}
        </div>
      )}
      {overviewTitle ? (
        <div className="legal-chat__overview-intro">
          <strong>{overviewTitle}</strong>
          {overviewNotes.length > 0 && <p>{overviewNotes.join(' · ')}</p>}
        </div>
      ) : answer.message ? <p>{isLegalAnswer ? emphasizeLegalArticles(answer.message) : answer.message}</p> : null}
      {links.length > 0 && <div className="legal-chat__source-links">
        {links.map(({ label, href }) => (
          <a key={href} href={href} target="_blank" rel="noopener noreferrer">{label} ↗</a>
        ))}
      </div>}
      {planningOptions.length > 0 && (
        <ul className="legal-chat__suggestions" aria-label={completeAnswer ? 'Câu hỏi mẫu' : 'Hướng tra cứu gợi ý'}>
          {planningOptions.map((option) => (
            <li key={option}>
              <button type="button" disabled={!onChoice} onClick={() => onChoice?.(option)}>
                <span>{option}</span><Icon name="arrow" />
              </button>
            </li>
          ))}
        </ul>
      )}
      {answer.choices?.length ? (
        <ol className="legal-chat__suggestions">
          {answer.choices.map((choice, i) => <li key={choice.id}>
            <button type="button" disabled={!onChoice} onClick={() => onChoice?.(String(i + 1))}>
              <span><strong>{i + 1}. {choice.number}</strong> · {choice.title}</span><Icon name="arrow" />
            </button>
          </li>)}
        </ol>
      ) : null}
	  {answer.areas?.length ? (
        <ol className="legal-chat__suggestions">
          {answer.areas.map((area, i) => {
            const label = [area.full_name || area.name, area.parent_name].filter(Boolean).join(' · ')
            return <li key={area.code + ':' + i}><button type="button" disabled={!onChoice} onClick={() => onChoice?.(String(i + 1))}>
              <span>{i + 1}. {label}</span><Icon name="arrow" />
            </button></li>
          })}
        </ol>
      ) : null}
      {answer.available_years?.length && (answer.intent !== 'indicator_available_years' || !answer.claims?.length)
        ? <p>Năm có dữ liệu: {answer.available_years.join(', ')}.</p> : null}
      {groups.map(({ section, claims }, groupIndex) => (
        <div className={section ? 'legal-chat__claim-group' : undefined} key={groupIndex}>
          {section && <h4>{section}</h4>}
          {isProvinceList && claims.length > 10 ? (
            <details className="legal-chat__province-list">
              <summary>Xem danh sách đầy đủ ({claims.length})</summary>
              <ul className="legal-chat__claims">
                {claims.map((claim, index) => <li key={index}>{claim.text}</li>)}
              </ul>
            </details>
          ) : (
          <ul className={section ? 'legal-chat__claims legal-chat__claims--grouped' : 'legal-chat__claims'}>
            {claims.map((claim, index) => {
              const isLegalClaim = isLegalAnswer || claim.evidence_ids.some((id) => legalSourceIDs.has(id))
              const citations = [...new Set(claim.evidence_ids)]
                .flatMap((sourceID) => {
                  const number = sourceNumbers.get(sourceID)
                  return number === undefined ? [] : [number]
                })
              return (
                <li key={index}>
                  <span className="legal-chat__claim-text">
                    {claim.label && claim.value
                      ? <>{claim.label}: <strong className="legal-chat__claim-value">{claim.value}</strong></>
                      : isLegalClaim ? emphasizeLegalArticles(claim.text) : claim.text}
                  </span>
                  {citations.length > 0 && (
                    <span className="legal-chat__citations">
                      {citations.map((number) => (
                        <button type="button" key={number} className="legal-chat__citation"
                          onClick={() => openSource(number)} aria-label={'Xem nguồn ' + number}>
                          {number}
                        </button>
                      ))}
                    </span>
                  )}
                </li>
              )
            })}
          </ul>
          )}
        </div>
      ))}
      {!answer.message && !answer.claims?.length && sources.length === 0 && planningOptions.length === 0 && (
        <p>{answer.status === 'planner_unavailable'
          ? 'Tạm thời chưa thể phân tích yêu cầu này. Bạn có thể thử lại hoặc đặt câu hỏi cụ thể hơn.'
          : 'Chưa tìm thấy dữ liệu phù hợp để trả lời câu hỏi này.'}</p>
      )}
      {answer.status === 'answered' && answer.as_of && (
        <div className="legal-chat__answer-meta">
          <time dateTime={answer.as_of}>Tra cứu ngày {displayDate(answer.as_of)}</time>
        </div>
      )}
      {sources.length > 0 && (
        <details className="legal-chat__sources" id={id + '-sources'}>
          <summary className="legal-chat__sources-toggle">
            <Icon name="source" /> <span>Nguồn tra cứu</span><small>{sources.length}</small>
          </summary>
          <div className="legal-chat__sources-list">
          {sources.map((source, index) => {
            const { legal, area, observation, osm } = source
            const jump = legal && evidenceJump?.(legal)
            const ref = legal ? [legalRef('Khoản', legal.clause), legalRef('Điều', legal.article)].filter(Boolean).join(', ') : ''
            const heading = legal
              ? [ref, legal.document_number].filter(Boolean).join(' · ') || legal.document_title
              : observation
                ? observation.indicator_name + ' · ' + observation.year
                : osm?.label || area?.name || source.catalog_text
            return (
              <details key={source.id} id={id + '-source-' + (index + 1)}>
                <summary>
                  <span className="legal-chat__source-number">{index + 1}</span>
                  <span>{heading || 'Nguồn dữ liệu'}</span>
                </summary>
                <div className="legal-chat__source-body">
                  {jump && <button type="button" onClick={jump}>Mở mục trong văn bản</button>}
                  <SourceContent source={source} />
                </div>
              </details>
            )
          })}
          </div>
        </details>
      )}
    </>
  )
}

export function LegalChatWidget({ initialOpen = false }: { initialOpen?: boolean; onSignIn?: () => void } = {}) {
  const panelId = useId()
  const titleId = useId()
  const inputId = useId()
  const [open, setOpen] = useState(initialOpen)
  const [draft, setDraft] = useState('')
  const [turns, setTurns] = useState<Turn[]>(loadGuestTurns)
  const [clearing, setClearing] = useState(false)
  const launcher = useRef<HTMLButtonElement>(null)
  const restoreLauncherFocus = useRef(false)
  const title = useRef<HTMLHeadingElement>(null)
  const thread = useRef<HTMLDivElement>(null)
  const composer = useRef<HTMLTextAreaElement>(null)
  const active = useRef<{ controller: AbortController; id: number } | null>(null)
  const followThread = useRef(true)
  const nextID = useRef(turns.reduce((id, turn) => Math.max(id, turn.id), 0))
  const busy = turns.some(({ reply }) => reply.state === 'pending')

  useEffect(() => () => {
    active.current?.controller.abort()
    active.current = null
  }, [])

  useEffect(() => {
    if (open) {
      title.current?.focus({ preventScroll: true })
    } else if (restoreLauncherFocus.current) {
      restoreLauncherFocus.current = false
      launcher.current?.focus({ preventScroll: true })
    }
  }, [open])

  useEffect(() => {
    if (open && followThread.current && thread.current) {
      thread.current.scrollTop = thread.current.scrollHeight
    }
  }, [open, turns])

  useEffect(() => {
    saveGuestTurns(turns)
  }, [turns])

  function clearHistory() {
    const request = active.current
    active.current = null
    request?.controller.abort()
    saveGuestTurns([])
    setTurns([])
    setDraft('')
    setClearing(false)
    composer.current?.focus({ preventScroll: true })
  }

  function close() {
    setClearing(false)
    restoreLauncherFocus.current = true
    setOpen(false)
  }

  function updateReply(id: number, reply: Reply) {
    setTurns((current) => current.map((turn) => turn.id === id ? { ...turn, reply } : turn))
  }

  function stateBefore(id: number): ConversationState | undefined {
    for (const turn of [...turns].reverse()) {
      if (turn.id < id && turn.reply.state === 'answer' && turn.reply.answer.conversation_state) {
        return turn.reply.answer.conversation_state
      }
    }
    return undefined
  }

  async function lookup(id: number, question: string, state?: ConversationState) {
    const controller = new AbortController()
    const request = { controller, id }
    active.current = request
    const timeout = window.setTimeout(() => controller.abort('timeout'), ASSISTANT_REQUEST_TIMEOUT_MS)
    try {
      const answer = await askAssistant(question, controller.signal, state, undefined, true)
      if (active.current === request) updateReply(id, { state: 'answer', answer })
    } catch (error) {
      if (active.current !== request) return
      const text = controller.signal.reason === 'timeout'
        ? 'Tra cứu mất nhiều thời gian hơn dự kiến. Bạn có thể thử lại.'
        : error instanceof Error && !(error instanceof TypeError)
          ? error.message
          : 'Không kết nối được máy chủ. Kiểm tra kết nối rồi thử lại.'
      updateReply(id, { state: 'error', text })
    } finally {
      window.clearTimeout(timeout)
      if (active.current === request) active.current = null
    }
  }

  function send(question: string) {
    const text = question.trim()
    if (active.current || !text || Array.from(text).length > 2000) return
    const id = ++nextID.current
    followThread.current = true
    const turn: Turn = { id, question: text, reply: { state: 'pending' } }
    setTurns((current) => [...current, turn].slice(-maxGuestTurns))
    setDraft('')
    composer.current?.focus({ preventScroll: true })
    void lookup(id, text, stateBefore(id))
  }

  function retry(turn: Turn) {
    if (active.current || turns[turns.length - 1]?.id !== turn.id || (turn.reply.state !== 'error' && turn.reply.state !== 'stopped')) return
    followThread.current = turns[turns.length - 1]?.id === turn.id
    updateReply(turn.id, { state: 'pending' })
    void lookup(turn.id, turn.question, stateBefore(turn.id))
  }

  function stop() {
    const request = active.current
    if (!request) return
    active.current = null
    request.controller.abort()
    updateReply(request.id, { state: 'stopped', text: 'Đã dừng tra cứu.' })
    composer.current?.focus({ preventScroll: true })
  }

  function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    send(draft)
  }

  function onComposerKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key !== 'Enter' || event.shiftKey || event.nativeEvent.isComposing) return
    event.preventDefault()
    send(draft)
  }

  return (
    <div className="legal-chat">
      {open && (
        <section className="legal-chat__panel" id={panelId} aria-labelledby={titleId} role="dialog"
          onKeyDown={(event) => {
            if (event.key !== 'Escape') return
            event.stopPropagation()
            close()
          }}>
          <header className="legal-chat__header">
            <span className="legal-chat__mark"><Icon name="source" /></span>
            <div className="legal-chat__header-copy">
              <h2 ref={title} tabIndex={-1} id={titleId}>Trợ lý thị trường</h2>
              <p>Địa giới · Số liệu · Pháp luật</p>
            </div>
            <button className="legal-chat__icon-button" type="button" onClick={close} aria-label="Đóng chat">
              <Icon name="close" />
            </button>
          </header>

          <div className="legal-chat__thread" ref={thread} onScroll={(event) => {
            const el = event.currentTarget
            followThread.current = el.scrollHeight - el.clientHeight - el.scrollTop < 80
          }}>
            {turns.length === 0 && (
              <div className="legal-chat__welcome">
                <div className="legal-chat__welcome-icon"><Icon name="chat" /></div>
                <p className="legal-chat__eyebrow">MARKET ATLAS</p>
                <h3>Bạn muốn tìm hiểu gì?</h3>
                <p>Hỏi về địa giới, chỉ tiêu của một tỉnh hoặc quy định pháp luật.</p>
                <ul className="legal-chat__suggestions">
                  {suggestedQuestions.map((question) => (
                    <li key={question}><button type="button" onClick={() => send(question)}>
                      <span>{question}</span><Icon name="arrow" />
                    </button></li>
                  ))}
                </ul>
              </div>
            )}
            <div role="log" aria-label="Hội thoại" aria-relevant="additions text">
              {turns.map((turn) => (
                <div key={turn.id} className="legal-chat__turn">
                  <article className="legal-chat__message legal-chat__message--user">
                    <span className="legal-chat__speaker">Bạn</span><p>{turn.question}</p>
                  </article>
                  <div className="legal-chat__assistant-row">
                    <span className="legal-chat__avatar"><Icon name="source" /></span>
                    <article className={'legal-chat__message legal-chat__message--assistant' + (turn.reply.state === 'pending' ? ' legal-chat__message--pending' : '')}>
                      <span className="legal-chat__speaker">Trợ lý thị trường</span>
                      {turn.reply.state === 'pending' ? (
                        <div className="legal-chat__typing" role="status">
                          <span className="legal-chat__dots" aria-hidden="true"><i /><i /><i /></span>
                          <span>Đang tìm kiếm…</span>
                        </div>
                      ) : turn.reply.state === 'answer' ? (
                        <AnswerContent answer={turn.reply.answer} onChoice={!busy && turn.id === turns[turns.length - 1]?.id ? send : undefined} />
                      ) : (
                        <>
                          <p>{turn.reply.text}</p>
                          <button type="button" className="legal-chat__retry" disabled={busy || turn.id !== turns[turns.length - 1]?.id} onClick={() => retry(turn)}>
                            <Icon name="retry" /> Thử lại
                          </button>
                        </>
                      )}
                    </article>
                  </div>
                </div>
              ))}
            </div>
          </div>

          <form className="legal-chat__composer" onSubmit={onSubmit}>
            <div className="legal-chat__input-row">
              <label className="legal-chat__sr-only" htmlFor={inputId}>Câu hỏi nghiên cứu thị trường</label>
              <textarea ref={composer} id={inputId} rows={2} maxLength={2000} placeholder="Hỏi về địa giới, số liệu hoặc pháp luật…" value={draft}
                onChange={(event) => setDraft(event.target.value)} onKeyDown={onComposerKeyDown} />
              {busy ? (
                <button className="legal-chat__stop" type="button" aria-label="Dừng tra cứu" title="Dừng tra cứu" onClick={stop}>
                  <Icon name="stop" />
                </button>
              ) : (
                <button className="legal-chat__send" type="submit" aria-label="Gửi câu hỏi" title="Gửi câu hỏi" disabled={!draft.trim()}>
                  <Icon name="send" />
                </button>
              )}
            </div>
            {(clearing || turns.length > 0) && (
              <div className="legal-chat__footer">
                {clearing ? (
                  <div className="legal-chat__clear" role="group" aria-label="Xác nhận xóa lịch sử">
                    <span>Xóa cuộc chat trên thiết bị này?</span>
                    <button type="button" onClick={clearHistory}>Xóa</button>
                    <button type="button" onClick={() => setClearing(false)}>Hủy</button>
                  </div>
                ) : (
                  <button type="button" className="legal-chat__clear-link" onClick={() => setClearing(true)}>Xóa lịch sử</button>
                )}
              </div>
            )}
          </form>
        </section>
      )}

      {!open && (
        <button ref={launcher} className="legal-chat__launcher" type="button"
          aria-label="Mở chat Trợ lý thị trường" title="Trợ lý thị trường" aria-haspopup="dialog"
          onClick={() => {
            followThread.current = true
            setOpen(true)
          }}>
          <Icon name="chat" />
        </button>
      )}
    </div>
  )
}
