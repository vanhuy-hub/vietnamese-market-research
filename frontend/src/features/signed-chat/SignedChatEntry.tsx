import { useCallback, useEffect, useId, useRef, useState } from 'react'
import { loginSignedChat, SignedChatError, signedChatRequest } from '../../api/signedChatApi'
import { SignedChatWidget } from './SignedChatWidget'
import { LegalChatWidget } from '../legal-chat/LegalChatWidget'
import '../legal-chat/LegalChatWidget.css'

export function SignedChatEntry() {
  const titleID = useId()
  const [open, setOpen] = useState(false)
  const [guestOpen, setGuestOpen] = useState(false)
  const [signed, setSigned] = useState(false)
  const [checking, setChecking] = useState(false)
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [failure, setFailure] = useState('')
  const request = useRef<AbortController | null>(null)
  const onExpired = useCallback(() => {
    setFailure('Phiên đăng nhập đã hết hạn. Hãy đăng nhập lại.')
    setOpen(false)
    setGuestOpen(true)
    setSigned(false)
  }, [])
  useEffect(() => () => { request.current?.abort(); request.current = null }, [])

  async function authorize(operation: (signal: AbortSignal) => Promise<unknown>, silentUnauthorized = false) {
    if (request.current) return
    setFailure('')
    setChecking(true)
    const controller = new AbortController()
    request.current = controller
    const timer = window.setTimeout(() => controller.abort('timeout'), 12_000)
    try {
      await operation(controller.signal)
      if (!controller.signal.aborted) setSigned(true)
    } catch (cause) {
      if (request.current !== controller) return
      if (silentUnauthorized && cause instanceof SignedChatError && cause.status === 401) return
      setFailure(controller.signal.reason === 'timeout' ? 'Kết nối mất quá nhiều thời gian. Hãy thử lại.'
        : cause instanceof Error ? cause.message : 'Không đăng nhập được.')
    } finally {
      window.clearTimeout(timer)
      if (request.current === controller) {
        request.current = null
        setChecking(false)
        setPassword('')
      }
    }
  }

  if (signed) return <SignedChatWidget onExpired={onExpired} />
  if (!open) return <LegalChatWidget initialOpen={guestOpen} onSignIn={() => {
    setGuestOpen(true)
    setOpen(true)
    void authorize(signal => signedChatRequest('', signal), true)
  }} />
  return <div className="legal-chat">
      <section className="legal-chat__panel" role="dialog" aria-labelledby={titleID}>
        <header className="legal-chat__header">
          <div className="legal-chat__header-copy"><h2 id={titleID}>Trợ lý thị trường</h2><p>Đăng nhập tùy chọn để lưu lịch sử trong tài khoản</p></div>
          <button type="button" onClick={() => {
            request.current?.abort()
            request.current = null
            setChecking(false)
            setPassword('')
            setOpen(false)
          }} aria-label="Đóng chat">×</button>
        </header>
        <form className="legal-chat__thread" onSubmit={event => {
          event.preventDefault()
          void authorize(signal => loginSignedChat(email.trim(), password, signal))
        }}>
          <p><label>Email <input required type="email" autoComplete="username" value={email} onChange={event => setEmail(event.target.value)} /></label></p>
          <p><label>Mật khẩu <input required type="password" autoComplete="current-password" minLength={8} maxLength={72}
            value={password} onChange={event => setPassword(event.target.value)} /></label></p>
          <button type="submit" disabled={checking}>Đăng nhập</button>
          <button type="button" onClick={() => {
            request.current?.abort()
            request.current = null
            setChecking(false)
            setPassword('')
            setOpen(false)
          }}>Tiếp tục chat với tư cách khách</button>
          {checking && <p role="status">Đang kiểm tra phiên đăng nhập…</p>}
          {failure && <p role="alert">{failure}</p>}
        </form>
      </section>
  </div>
}
