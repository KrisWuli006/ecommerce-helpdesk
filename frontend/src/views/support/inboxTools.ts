import type { Snippet, SupportChat } from '../../api/support'

export type SortMode = 'recent' | 'waiting' | 'oldest'

export function isWaiting(row: SupportChat) {
  return row.status === 'open' && row.waiting_since > 0
}

export function queueRows(rows: SupportChat[], order: SortMode, waitingOnly: boolean) {
  const copy = rows.filter((c) => !waitingOnly || isWaiting(c))
  return copy.sort((a, b) => {
    if (order === 'waiting') {
      if (isWaiting(a) !== isWaiting(b)) return isWaiting(a) ? -1 : 1
      if (isWaiting(a) && a.waiting_since !== b.waiting_since) return a.waiting_since - b.waiting_since
    }
    const delta = a.last_activity_at - b.last_activity_at || a.id - b.id
    return order === 'oldest' ? delta : -delta
  })
}

export function waitingLabel(start: number, now: number, zh: boolean) {
  const minutes = Math.max(0, Math.floor((now / 1000 - start) / 60))
  if (minutes < 1) return zh ? '刚刚' : 'now'
  const value =
    minutes < 60 ? minutes : minutes < 1440 ? Math.floor(minutes / 60) : Math.floor(minutes / 1440)
  const unit = minutes < 60 ? (zh ? ' 分钟' : 'm') : minutes < 1440 ? (zh ? ' 小时' : 'h') : zh ? ' 天' : 'd'
  return value + unit
}

export function matchesSnippet(rows: Snippet[], value: string) {
  const terms = value.trim().replace(/^\//, '').toLocaleLowerCase().split(/\s+/).filter(Boolean)
  return rows.filter((r) => terms.every((word) => (r.code + ' ' + r.text).toLocaleLowerCase().includes(word)))
}

// Use a single-key navigation model outside text fields. Never interpret IME
// conversion, screen-reader shortcuts, AltGr or modified keys as a desk action.
export function deskKey(
  event: Pick<
    KeyboardEvent,
    | 'key'
    | 'ctrlKey'
    | 'altKey'
    | 'metaKey'
    | 'shiftKey'
    | 'isComposing'
    | 'defaultPrevented'
    | 'repeat'
    | 'keyCode'
  >,
  editing: boolean,
) {
  if (
    event.defaultPrevented ||
    event.isComposing ||
    event.keyCode === 229 ||
    event.repeat ||
    event.altKey ||
    event.metaKey ||
    event.ctrlKey
  )
    return ''
  if (event.key === 'Escape') return 'escape'
  if (editing || (event.shiftKey && event.key !== '?')) return ''
  switch (event.key.toLowerCase()) {
    case '/':
      return 'search'
    case 'j':
      return 'next'
    case 'k':
      return 'previous'
    case 'r':
      return 'reply'
    case 'b':
      return 'knowledge'
    case '?':
      return 'help'
    default:
      return ''
  }
}

export function stepConversation(rows: SupportChat[], active: number, delta: 1 | -1) {
  const index = rows.findIndex((c) => c.id === active)
  const next = index < 0 ? (delta === 1 ? 0 : rows.length - 1) : index + delta
  return rows[next]?.id ?? 0
}

export function previewLine(item: SupportChat, fallback: string) {
  return item.preview.replace(/\s+/g, ' ').trim() || fallback
}
