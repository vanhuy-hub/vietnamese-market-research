import { useEffect, useId, useRef, useState } from 'react'
import { isAssistantAnswer } from '../../api/assistantApi'
import type { AssistantAnswer } from '../../api/assistantApi'
import { sendSignedMessage, SignedChatError, signedChatRequest } from '../../api/signedChatApi'
import type { SignedConversation, SignedHistory, SignedMessage } from '../../api/signedChatApi'
import { AnswerContent } from '../legal-chat/LegalChatWidget'
import '../legal-chat/LegalChatWidget.css'

type Pending = { id: string; text: string; conversationID: string | null }
type DisplayMessage = SignedMessage & { answer?: AssistantAnswer }

// Persisted history currently returns plain content and citations, but not
// assistant_result/status or claim-to-citation mappings. Keep legacy content
// intact and show validated sources without inventing a historical status.
function historicalAnswer(item: SignedMessage): AssistantAnswer | undefined {
  if (item.role !== 'assistant' || !Array.isArray(item.citations) || item.citations.length === 0) return undefined
  const view = { status: 'answered', message: item.content, evidence: item.citations }
  return isAssistantAnswer(view) ? view : undefined
}

export function SignedChatWidget({ onExpired }: { onExpired: () => void }) {
  const titleID = useId()
  const [open, setOpen] = useState(true)
  const [conversations, setConversations] = useState<SignedConversation[]>([])
  const [id, setId] = useState<string | null>(null)
  const [display, setDisplay] = useState<DisplayMessage[]>([])
  const [draft, setDraft] = useState('')
  const [before, setBefore] = useState<string>()
  const [pending, setPending] = useState<Pending | null>(null)
  const [error, setError] = useState('')
  const [reading, setReading] = useState(false)
  const [sending, setSending] = useState(false)
  const sendController = useRef<AbortController | null>(null)
  const viewController = useRef<AbortController | null>(null)

  const busy = sending || reading
  useEffect(() => () => {
    sendController.current?.abort()
    viewController.current?.abort()
  }, [])

  useEffect(() => {
    if (!open) return
    const controller = new AbortController()
    void signedChatRequest<{ items: SignedConversation[] }>('', controller.signal)
      .then(({ items }) => { if (!controller.signal.aborted) setConversations(items ?? []) })
      .catch((cause: unknown) => {
        if (controller.signal.aborted) return
        if (cause instanceof SignedChatError && cause.status === 401) onExpired()
        else setError(cause instanceof Error ? cause.message : 'Không tải được lịch sử.')
      })
    return () => controller.abort()
  }, [onExpired, open])

  async function load(conversationID: string | null) {
    viewController.current?.abort()
    setId(conversationID)
    setDisplay([])
    setBefore(undefined)
    setPending(null)
    setError('')
    setReading(false)
    if (!conversationID) return
    const controller = new AbortController()
    viewController.current = controller
    setReading(true)
    try {
      const history = await signedChatRequest<SignedHistory>('/' + encodeURIComponent(conversationID) + '/messages', controller.signal)
      if (!controller.signal.aborted) {
        setDisplay(history.items ?? [])
        setBefore(history.has_more ? history.next_before_id : undefined)
      }
    } catch (cause) {
      if (!controller.signal.aborted && cause instanceof SignedChatError && cause.status === 401) { onExpired(); return }
      if (!controller.signal.aborted) setError(cause instanceof Error ? cause.message : 'Không tải được tin nhắn.')
    } finally {
      if (viewController.current === controller) {
        viewController.current = null
        setReading(false)
      }
    }
  }

  async function loadOlder() {
    if (!id || before === undefined || busy) return
    const controller = new AbortController()
    viewController.current = controller
    setReading(true)
    setError('')
    try {
      const older = await signedChatRequest<SignedHistory>(
        '/' + encodeURIComponent(id) + '/messages?before_id=' + encodeURIComponent(before), controller.signal)
      if (!controller.signal.aborted) {
        setDisplay(items => [...(older.items ?? []), ...items])
        setBefore(older.has_more ? older.next_before_id : undefined)
      }
    } catch (cause) {
      if (!controller.signal.aborted) setError(cause instanceof Error ? cause.message : 'Không tải thêm được lịch sử.')
    } finally {
      if (viewController.current === controller) {
        viewController.current = null
        setReading(false)
      }
    }
  }

  async function submit(turn: Pending) {
    if (sendController.current) return
    const controller = new AbortController()
    sendController.current = controller
    setSending(true)
    setPending(turn)
    setError('')
    const timer = window.setTimeout(() => controller.abort('timeout'), 70_000)
    let destination = turn.conversationID
    try {
      if (!destination) {
        const created = await signedChatRequest<SignedConversation>('', controller.signal, {})
        destination = created.id
        if (!destination) throw new Error('Không đọc được mã cuộc trò chuyện.')
        setId(destination)
        setPending({ ...turn, conversationID: destination })
        setConversations(items => [created, ...items.filter(item => item.id !== created.id)])
      }
      const result = await sendSignedMessage(destination, turn.text, turn.id, controller.signal)
      if (controller.signal.aborted) return
      const text = [result.message, ...(result.claims ?? []).map(claim => claim.text)].filter(Boolean).join('\n')
      setDisplay(items => [...items, { id: turn.id, role: 'user', content: turn.text },
        { id: turn.id + '-answer', role: 'assistant', content: text, answer: result }])
      setPending(null)
    } catch (cause) {
      if (sendController.current !== controller) return
      if (cause instanceof SignedChatError && cause.status === 401) { onExpired(); return }
      setError(controller.signal.reason === 'timeout' ? 'Tra cứu quá thời gian. Hãy thử lại cùng lượt gửi.'
        : controller.signal.aborted ? 'Đã dừng chờ. Bạn có thể thử lại cùng lượt gửi.'
          : cause instanceof Error ? cause.message : 'Không gửi được tin nhắn.')
    } finally {
      window.clearTimeout(timer)
      if (sendController.current === controller) {
        sendController.current = null
        setSending(false)
      }
    }
  }

  return <div className="legal-chat">
    {!open ? <button type="button" className="legal-chat__launcher" aria-label="Mở trợ lý" onClick={() => setOpen(true)}>Chat</button>
      : <section className="legal-chat__panel" role="dialog" aria-labelledby={titleID}>
        <header className="legal-chat__header">
          <div className="legal-chat__header-copy"><h2 id={titleID}>Trợ lý thị trường</h2><p>Cuộc trò chuyện được lưu trong tài khoản</p></div>
          <button type="button" onClick={() => setOpen(false)} aria-label="Đóng chat">×</button>
        </header>
        <div className="legal-chat__thread">
          <label>Cuộc trò chuyện <select value={id ?? ''} disabled={sending || pending !== null} onChange={event => void load(event.target.value || null)}>
            <option value="">Cuộc trò chuyện mới</option>
            {conversations.map(item => <option key={item.id} value={item.id}>{item.title || 'Cuộc trò chuyện'}</option>)}
          </select></label>
          {before !== undefined && <button type="button" disabled={busy} onClick={() => void loadOlder()}>Tin nhắn cũ hơn</button>}
          <div role="log" aria-label="Hội thoại">
            {display.map((item) => {
              const structured = item.role === 'assistant' ? item.answer ?? historicalAnswer(item) : undefined
              return <article key={item.id} className={'legal-chat__message legal-chat__message--' + item.role}>
                <span className="legal-chat__speaker">{item.role === 'user' ? 'Bạn' : 'Trợ lý thị trường'}</span>
                {structured ? <AnswerContent answer={structured} /> : <p>{item.content}</p>}
              </article>
            })}
            {pending && <article className="legal-chat__message legal-chat__message--user"><p>{pending.text}</p></article>}
          </div>
          {busy && <p role="status">{reading ? 'Đang tải lịch sử…' : 'Đang tra cứu…'}</p>}
          {error && <p role="alert">{error}</p>}
          {pending && !sending && <button type="button" onClick={() => void submit(pending)}>Thử lại cùng lượt gửi</button>}
        </div>
        <form className="legal-chat__composer" onSubmit={event => {
          event.preventDefault()
          const text = draft.trim()
          if (!text || busy || pending) return
          setDraft('')
          void submit({ text, id: crypto.randomUUID(), conversationID: id })
        }}>
          <label>Câu hỏi<textarea rows={2} maxLength={2000} value={draft} onChange={event => setDraft(event.target.value)} /></label>
          {sending ? <button type="button" onClick={() => sendController.current?.abort()}>Dừng</button>
            : <button type="submit" disabled={!draft.trim() || busy || pending !== null}>Gửi</button>}
        </form>
      </section>}
  </div>
}
