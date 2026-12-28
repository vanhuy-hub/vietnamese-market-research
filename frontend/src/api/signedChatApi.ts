import { isAssistantAnswer } from './assistantApi'
import type { AssistantAnswer } from './assistantApi'

export type SignedConversation = { id: string; title?: string }
export type SignedMessage = { id: string | number; role: 'user' | 'assistant'; content: string; citations?: unknown; created_at?: string }
export type SignedHistory = { conversation: SignedConversation; items: SignedMessage[]; has_more: boolean; next_before_id?: string }

export class SignedChatError extends Error {
  readonly status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

export async function signedChatRequest<T>(
  path: string, signal: AbortSignal, body?: object,
): Promise<T> {
  const base = (import.meta.env.VITE_API_URL?.trim() || window.location.origin).replace(/\/+$/, '')
  const response = await fetch(base + '/api/v1/chat/conversations' + path, {
    signal, cache: 'no-store', credentials: 'include',
    method: body ? 'POST' : 'GET',
    headers: { Accept: 'application/json',
      ...(body ? { 'Content-Type': 'application/json' } : {}) },
    body: body ? JSON.stringify(body) : undefined,
  })
  const payload = await response.json().catch(() => null) as { data?: T } | null
  if (!response.ok || !payload?.data) {
    const message = response.status === 401 ? 'Phiên đăng nhập đã hết hạn. Hãy đăng nhập lại.'
      : response.status === 409 ? 'Lượt gửi này đang xử lý. Thử lại sau.'
      : response.status === 429 ? 'Có quá nhiều yêu cầu. Hãy thử lại sau.'
      : 'Không hoàn tất được yêu cầu. Hãy thử lại.'
    throw new SignedChatError(response.status, message)
  }
  return payload.data
}

export async function sendSignedMessage(id: string, content: string, clientMessageId: string, signal: AbortSignal): Promise<AssistantAnswer> {
  const result = await signedChatRequest<unknown>('/' + encodeURIComponent(id) + '/messages', signal,
    { content, client_message_id: clientMessageId })
  if (!isAssistantAnswer(result)) throw new Error('Không đọc được câu trả lời.')
  return result
}

export async function loginSignedChat(email: string, password: string, signal: AbortSignal): Promise<void> {
  const base = (import.meta.env.VITE_API_URL?.trim() || window.location.origin).replace(/\/+$/, '')
  const response = await fetch(base + '/api/v1/auth/login', {
    credentials: 'include', cache: 'no-store', method: 'POST', signal,
    headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password }),
  })
  if (!response.ok) {
    throw new SignedChatError(response.status, response.status === 429
      ? 'Quá nhiều lần đăng nhập. Hãy thử lại sau.'
      : response.status === 401 ? 'Email hoặc mật khẩu không đúng.'
        : 'Không đăng nhập được. Hãy kiểm tra tài khoản rồi thử lại.')
  }
  // Verify the browser actually accepted the HttpOnly cookie before mounting chat.
  await signedChatRequest<{ items: SignedConversation[] }>('', signal)
}
