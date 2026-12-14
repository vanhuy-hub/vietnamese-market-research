import { isAssistantAnswer } from '../../api/assistantApi'
import type { AssistantAnswer } from '../../api/assistantApi'

export type Reply =
  | { state: 'pending' }
  | { state: 'answer'; answer: AssistantAnswer }
  | { state: 'error' | 'stopped'; text: string }

export type Turn = { id: number; question: string; reply: Reply }

export const maxGuestTurns = 40
const storageKey = 'market-atlas:assistant:guest:v1'
const maxAge = 30 * 24 * 60 * 60 * 1000
const maxChars = 500_000

function restoreTurn(value: unknown): Turn | null {
  if (!value || typeof value !== 'object') return null
  const { id, question, reply } = value as Turn
  if (!Number.isSafeInteger(id) || id < 1 || id >= Number.MAX_SAFE_INTEGER || typeof question !== 'string'
      || !question.trim() || question.length > 4000 || !reply) return null

  if (reply.state === 'answer' && isAssistantAnswer(reply.answer)) return { id, question, reply }
  if ((reply.state === 'error' || reply.state === 'stopped') && typeof reply.text === 'string') {
    return { id, question, reply: { state: reply.state, text: reply.text.slice(0, 800) } }
  }
  return { id, question, reply: { state: 'stopped', text: 'Lượt tra cứu bị gián đoạn. Bạn có thể thử lại.' } }
}

export function loadGuestTurns(): Turn[] {
  try {
    const raw = window.localStorage.getItem(storageKey)
    if (!raw || raw.length > maxChars) return []
    const saved = JSON.parse(raw) as { savedAt?: number; turns?: unknown[] } | null
    if (!saved || typeof saved.savedAt !== 'number' || Date.now() - saved.savedAt > maxAge
        || !Array.isArray(saved.turns)) return []
    const seen = new Set<number>()
    return saved.turns.slice(-maxGuestTurns).flatMap((value) => {
      const turn = restoreTurn(value)
      if (!turn || seen.has(turn.id)) return []
      seen.add(turn.id)
      return [turn]
    })
  } catch {
    return []
  }
}

export function saveGuestTurns(turns: Turn[]) {
  try {
    if (turns.length === 0) {
      window.localStorage.removeItem(storageKey)
      return
    }

    const savedAt = Date.now()
    let retained = turns.slice(-maxGuestTurns)
    let raw = JSON.stringify({ savedAt, turns: retained })
    while (raw.length > maxChars && retained.length > 1) {
      retained = retained.slice(1)
      raw = JSON.stringify({ savedAt, turns: retained })
    }
    if (raw.length > maxChars) {
      retained = retained.map((turn) => ({
        ...turn, reply: { state: 'stopped', text: 'Phản hồi vượt giới hạn lưu trên trình duyệt. Bạn có thể tra lại.' },
      }))
      raw = JSON.stringify({ savedAt, turns: retained })
    }
    window.localStorage.setItem(storageKey, raw)
  } catch {
    // Storage may be disabled or full. Keep the current chat available in memory.
  }
}
