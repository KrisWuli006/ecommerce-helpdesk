import type { HistoryPage, Message } from '../../api/support/index'

export function mergePublic(rows: Message[], patch: Message[], replaceFrom = 0) {
  const byID = new Map<number, Message>()
  for (const m of rows) if (!replaceFrom || m.id < replaceFrom) byID.set(m.id, m)
  for (const m of patch) byID.set(m.id, m)
  return [...byID.values()].sort((a, b) => a.created_at - b.created_at || a.id - b.id)
}

// The latest 20 events may no longer overlap the loaded history after a
// background tab resumes. Reset both cursors so "earlier" can fill that gap.
export function resetHistoryWindow(
  before: number,
  after: number,
  page: Pick<HistoryPage, 'before' | 'more'>,
) {
  return !before || !page.more || !page.before || before >= page.before || page.before > after
}

export function mask(text: string) {
  return text
    .replace(/[\w.%+-]+@[\w.-]+\.[a-z]{2,}/gi, '[邮箱]')
    .replace(/(?:订单号?|运单|单号|order|tracking)[\s：:#-]*[a-z0-9-]{4,}/gi, '[单号]')
    .replace(/(?:\+?86[- ]?)?1[3-9](?:[ -]?\d){9}(?!\d)|\d{7,}/g, '[编号]')
    .replace(/(?:地址[为是：: ]*|寄往|收件人[：: ]*)[^，。；;,\n]+/g, '[地址]')
    .trim()
    .slice(0, 300)
}

export function insertText(before: string, from: number, to: number, fragment: string) {
  const start = Math.max(0, Math.min(from, before.length))
  const end = Math.max(start, Math.min(to, before.length))
  const value = before.slice(0, start) + fragment + before.slice(end)
  if (Array.from(value).length > 2000) return null
  return { value, cursor: start + fragment.length }
}

export function requestID() {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  const b = crypto.getRandomValues(new Uint8Array(16))
  b[6] = (b[6]! & 15) | 64
  b[8] = (b[8]! & 63) | 128
  return Array.from(
    b,
    (n, i) => ([4, 6, 8, 10].includes(i) ? '-' : '') + n.toString(16).padStart(2, '0'),
  ).join('')
}
export function nextDelay(failures: number, retryAfter: number) {
  if (retryAfter > 0) return Math.min(retryAfter * 1000, 2147483000)
  if (!failures) return 5000
  return Math.min(60000, 5000 * 2 ** Math.min(4, failures - 1)) + Math.floor(Math.random() * 500)
}
export const formatTime = (t: number, full = false) => {
  if (!t) return ''
  const d = new Date(t * 1000),
    today = new Date()
  const clock = [d.getHours(), d.getMinutes()].map((n) => String(n).padStart(2, '0')).join(':')
  if (d.toDateString() === today.toDateString() && !full) return clock
  return (
    (today.getFullYear() === d.getFullYear() ? '' : d.getFullYear() + '/') +
    (d.getMonth() + 1) +
    '/' +
    d.getDate() +
    ' ' +
    clock
  )
}
export function errorCode(error: unknown) {
  const e = error as { error?: { code?: string }; status?: number; retry_after?: number }
  return {
    status: e?.status ?? 0,
    code: e?.error?.code ?? '',
    retry: Math.max(0, Number(e?.retry_after) || 0),
  }
}
export function avatarColor(name: string) {
  let seed = 0
  for (const letter of name) seed = (seed * 33 + letter.codePointAt(0)!) % 65521
  return ['indigo', 'moss', 'clay', 'lake', 'violet'][seed % 5]
}
