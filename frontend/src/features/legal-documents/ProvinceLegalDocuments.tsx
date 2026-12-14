import { useEffect, useRef, useState } from 'react'
import { askAssistant } from '../../api/assistantApi'
import type { AssistantAnswer, LegalEvidence } from '../../api/assistantApi'
import { readLegalDocument } from '../../api/legalDocumentsApi'
import type { LegalDocument, LegalDocumentDetail, LegalDocumentList, LegalOutlineItem, LegalSection } from '../../api/legalDocumentsApi'
import { AnswerContent } from '../legal-chat/LegalChatWidget'
import './ProvinceLegalDocuments.css'

type Load<T> = { value?: T; error?: string; retry: () => void }

function useLegalResource<T>(suffix: string | null): Load<T> {
  const [attempt, setAttempt] = useState(0)
  const key = JSON.stringify([suffix, attempt])
  const [state, setState] = useState<{ key: string; value?: T; error?: string }>()
  useEffect(() => {
    if (suffix === null) return
    const request = new AbortController()
    void readLegalDocument<T>(suffix, request.signal).then(value => {
      if (!request.signal.aborted) setState({ key, value })
    }).catch((error: unknown) => {
      if (!request.signal.aborted) setState({ key, error: error instanceof Error ? error.message : 'Không tải được dữ liệu.' })
    })
    return () => request.abort()
  }, [key, suffix])
  return { ...(state?.key === key ? state : {}), retry: () => setAttempt(n => n + 1) }
}

function Loading({ error, retry }: { error?: string; retry: () => void }) {
  return error ? <p role="alert">{error} <button type="button" onClick={retry}>Thử lại</button></p> : <p role="status">Đang tải…</p>
}

function dateLabel(value: string) {
  return /^\d{4}-\d{2}-\d{2}$/.test(value) ? value.split('-').reverse().join('/') : value
}

function sourceURL(value?: string) {
  if (!value) return undefined
  try {
    const url = new URL(value)
    return ['https:', 'http:'].includes(url.protocol) ? url.href : undefined
  } catch { return undefined }
}

const validityLabel: Record<string, string> = {
  active: 'Còn hiệu lực', effective: 'Còn hiệu lực', expired: 'Hết hiệu lực',
  repealed: 'Đã bãi bỏ', partially_effective: 'Hiệu lực một phần', not_yet_effective: 'Chưa có hiệu lực',
}

function DocumentMetadata({ document }: { document: LegalDocument }) {
  return <p className="province-legal__meta">
    {[
      document.issuer,
      document.issued_at && 'Ban hành ' + dateLabel(document.issued_at),
      document.effective_from && 'Hiệu lực từ ' + dateLabel(document.effective_from),
      validityLabel[document.validity ?? ''] ?? 'Chưa xác minh tình trạng hiệu lực',
    ].filter(Boolean).join(' · ')}
  </p>
}

function sectionForCitation(evidence: LegalEvidence, detail: LegalDocumentDetail) {
  const number = (value: string) => value.normalize('NFC').trim().replace(/\s+/g, '').toUpperCase()
  if (number(evidence.document_number) !== number(detail.document.number)) return undefined
  const article = evidence.article?.trim().match(/^(?:điều\s+)?([0-9]+[a-z]?)$/i)?.[1]?.toLowerCase()
  if (article) {
    const exact = detail.outline.find(item => item.key === 'a-' + article)
    if (exact) return exact
  }
  return detail.outline.find(item => item.key === 'p-' + evidence.page_from)
}

function Reader({ detail, boundaryCode }: { detail: LegalDocumentDetail; boundaryCode: string }) {
  const [selected, setSelected] = useState('')
  const current = detail.outline.find(item => item.key === selected) ?? detail.outline[0]
  const path = '/' + encodeURIComponent(detail.document.key)
  const section = useLegalResource<LegalSection>(current ? path + '/sections/' + encodeURIComponent(current.key) : null)
  const reading = useRef<HTMLDivElement>(null)
  const [draft, setDraft] = useState('')
  const [result, setResult] = useState<AssistantAnswer>()
  const [failure, setFailure] = useState('')
  const [question, setQuestion] = useState('')
  const [busy, setBusy] = useState(false)
  const requestRef = useRef<AbortController | null>(null)
  useEffect(() => () => {
    requestRef.current?.abort()
    requestRef.current = null
  }, [])

  async function ask(text: string, mode: 'ask_document' | 'summarize') {
    const trimmed = text.trim()
    if (!trimmed || requestRef.current) return
    const controller = new AbortController()
    requestRef.current = controller
    setBusy(true)
    setResult(undefined)
    setFailure('')
    setQuestion(trimmed)
    if (mode === 'ask_document') setDraft('')
    const timeout = window.setTimeout(() => controller.abort('timeout'), 70_000)
    try {
      const answer = await askAssistant(trimmed, controller.signal, undefined, {
        documentKey: detail.document.key, boundaryCode, mode,
      })
      if (requestRef.current === controller && !controller.signal.aborted) setResult(answer)
    } catch (error) {
      if (requestRef.current !== controller) return
      setFailure(controller.signal.reason === 'timeout' ? 'Tra cứu quá thời gian. Bạn có thể gửi lại câu hỏi.' : controller.signal.aborted ? 'Đã dừng tra cứu.' :
        error instanceof Error ? error.message : 'Không tra cứu được văn bản.')
    } finally {
      window.clearTimeout(timeout)
      if (requestRef.current === controller) {
        requestRef.current = null
        setBusy(false)
      }
    }
  }

  function jump(item: LegalOutlineItem) {
    setSelected(item.key)
    reading.current?.scrollIntoView({ block: 'nearest' })
    reading.current?.focus({ preventScroll: true })
  }

  const web = sourceURL(detail.document.source_url)
  const pdf = sourceURL(detail.document.pdf_url)
  return <article className="province-legal__reader">
    <header>
      <h3>{detail.document.number} · {detail.document.title}</h3>
      <DocumentMetadata document={detail.document} />
      <div className="province-legal__actions">
        {web && <a href={web} target="_blank" rel="noopener noreferrer">Trang nguồn ↗</a>}
        {pdf && <a href={pdf} target="_blank" rel="noopener noreferrer">PDF ↗</a>}
      </div>
    </header>
    <div className="province-legal__layout">
      <nav aria-label="Mục lục văn bản" className="province-legal__outline">
        {detail.outline.map(item => <button key={item.key} type="button" aria-current={item.key === current?.key ? 'true' : undefined} onClick={() => jump(item)}>
          {item.label}{item.title && item.title !== item.label ? ' · ' + item.title : ''}
        </button>)}
      </nav>
      <div className="province-legal__reading" ref={reading} tabIndex={-1}>
        {!current ? <p>Chưa có nội dung đọc trong kho. Hãy xem tài liệu nguồn nếu có.</p> : !section.value ? <Loading error={section.error} retry={section.retry} /> : <>
          <h4>{section.value.section.label}{section.value.section.title && section.value.section.title !== section.value.section.label ? ' · ' + section.value.section.title : ''}</h4>
          {section.value.segments.length === 0 && <p>Chưa có văn bản trích xuất cho mục này.</p>}
          {section.value.segments.map(segment => <article key={segment.id}>
            {segment.page_from && <small>Trang {segment.page_from}{segment.page_to && segment.page_to > segment.page_from ? '–' + segment.page_to : ''}</small>}
            <p>{segment.content}</p>
          </article>)}
        </>}
      </div>
    </div>
    <section className="province-legal__ask" aria-label="Hỏi về văn bản đang đọc">
      <h4>Hỏi về văn bản này</h4>
      <p>Trợ lý chỉ tra cứu văn bản đang mở. Bản tóm tắt không thay thế việc đọc văn bản gốc.</p>
      <div className="province-legal__actions">
        <button type="button" disabled={busy} onClick={() => void ask('Tóm tắt văn bản này.', 'summarize')}>Tóm tắt</button>
        {detail.sample_questions.map(sample => <button key={sample} type="button" disabled={busy} onClick={() => void ask(sample, 'ask_document')}>{sample}</button>)}
      </div>
      <form onSubmit={event => { event.preventDefault(); void ask(draft, 'ask_document') }}>
        <label>Nhập câu hỏi<textarea rows={2} maxLength={2000} value={draft} onChange={event => setDraft(event.target.value)} /></label>
        {busy ? <button type="button" onClick={() => requestRef.current?.abort()}>Dừng</button> : <button type="submit" disabled={!draft.trim()}>Gửi</button>}
      </form>
      {question && <p><strong>Câu hỏi:</strong> {question}</p>}
      {busy && <p role="status">Đang tra cứu trong văn bản…</p>}
      {failure && <p role="alert">{failure}</p>}
      {result && <div className="province-legal__answer legal-chat__message legal-chat__message--assistant" aria-live="polite">
        <AnswerContent answer={result} evidenceJump={evidence => {
          const item = sectionForCitation(evidence, detail)
          return item ? () => jump(item) : undefined
        }} />
      </div>}
    </section>
  </article>
}

export function ProvinceLegalDocuments({ provinceCode, boundaryCode }: { provinceCode: string; boundaryCode: string }) {
  const filters = '?' + new URLSearchParams({ province_code: provinceCode, boundary_code: boundaryCode }).toString()
  const { value, error, retry } = useLegalResource<LegalDocumentList>(filters)
  const [chosen, setChosen] = useState('')
  const detail = useLegalResource<LegalDocumentDetail>(chosen ? '/' + encodeURIComponent(chosen) : null)
  const groups = [
    { title: 'Văn bản địa phương', items: value?.local ?? [] },
    { title: 'Văn bản toàn quốc', items: value?.national ?? [] },
  ]
  return <section className="province-legal content-section" aria-labelledby="province-legal-heading">
    <div className="section-heading"><span className="eyebrow">Nguồn pháp lý</span><h2 id="province-legal-heading">Văn bản pháp luật</h2></div>
    {!value ? <Loading error={error} retry={retry} /> : groups.map(group => <section key={group.title} className="province-legal__group">
      <h3>{group.title}</h3>
      {group.items.length === 0 ? <p>Chưa có văn bản trong kho.</p> : <ul>{group.items.map(document => <li key={document.key}>
        <button type="button" aria-pressed={chosen === document.key} onClick={() => setChosen(chosen === document.key ? '' : document.key)}>{document.number} · {document.title}</button>
        <DocumentMetadata document={document} />
      </li>)}</ul>}
    </section>)}
    {chosen && (!detail.value ? <Loading error={detail.error} retry={detail.retry} /> : <Reader key={chosen} detail={detail.value} boundaryCode={boundaryCode} />)}
  </section>
}
