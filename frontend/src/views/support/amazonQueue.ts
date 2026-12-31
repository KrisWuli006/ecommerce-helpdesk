import type { Binding, ConversationPage, SupportChat } from '@/api/support'

export type AmazonBinding = Binding & { amazon: NonNullable<Binding['amazon']> }
export type MailRow = { key: string; box: AmazonBinding; chat: SupportChat }
export type QueueFilter = 'all' | 'unassigned' | 'mine' | 'due' | 'returns' | 'shipping' | 'product' | 'order'
export type QueueIntent = 'returns' | 'shipping' | 'product' | 'order'

export function queueIntent(chat: SupportChat): QueueIntent | 'other' {
  const text = (chat.preview + ' ' + (chat.labels || []).join(' ')).toLowerCase()
  if (/换货|退货|退款|售后|return|refund|exchange/.test(text)) return 'returns'
  if (/物流|配送|发货|运费|invoice|shipping|delivery|tracking/.test(text)) return 'shipping'
  if (/订单|order|购买|买了|sku|asin|payment|付款/.test(text)) return 'order'
  if (/尺码|尺寸|规格|产品|商品|包装|size|product|packaging/.test(text)) return 'product'
  return 'other'
}

export type StorePage = { box: AmazonBinding; rows: MailRow[]; more: boolean; error: boolean; page: number }
export function deadline(row: MailRow) {
  return row.chat.waiting_since > 0
    ? (row.chat.waiting_since + row.box.amazon.response_hours * 3600) * 1000
    : Infinity
}
export function priority(row: MailRow, now: number) {
  const left = deadline(row) - now
  return left <= 0 ? 'late' : left <= 4 * 3600_000 ? 'due' : Number.isFinite(left) ? 'open' : 'idle'
}
export function dueText(row: MailRow, now: number, zh: boolean) {
  const ms = deadline(row) - now
  if (!Number.isFinite(ms)) return zh ? '无等待计时' : 'Not waiting'
  const minutes = Math.max(1, Math.ceil(Math.abs(ms) / 60000))
  const text =
    minutes < 60
      ? minutes + (zh ? ' 分钟' : 'm')
      : Math.floor(minutes / 60) + (zh ? ' 小时' : 'h') + ' ' + (minutes % 60) + (zh ? ' 分钟' : 'm')
  return ms <= 0 ? (zh ? '已超 ' : 'Over by ') + text : (zh ? '还剩 ' : 'Due in ') + text
}
export function displayRows(records: MailRow[], scope: QueueFilter, now: number, keyword: string) {
  const q = keyword.trim().toLowerCase()
  return records
    .filter((row) => {
      if (scope === 'mine' && !row.chat.mine) return false
      if (scope === 'unassigned' && !row.chat.unassigned) return false
      if (scope === 'due' && deadline(row) - now > 4 * 3600_000) return false
      if (['returns', 'shipping', 'product', 'order'].includes(scope) && queueIntent(row.chat) !== scope)
        return false
      return (
        !q ||
        [
          row.box.name,
          row.box.amazon.site,
          row.chat.customer,
          row.chat.preview,
          row.chat.assignee,
          '#' + row.chat.id,
        ]
          .join(' ')
          .toLowerCase()
          .includes(q)
      )
    })
    .sort(
      (a, b) =>
        deadline(a) - deadline(b) ||
        b.chat.last_activity_at - a.chat.last_activity_at ||
        a.key.localeCompare(b.key),
    )
}
export function mergeStorePage(box: AmazonBinding, reply: ConversationPage, prior?: StorePage): StorePage {
  const rows = new Map<string, MailRow>()
  if (prior?.box.id === box.id) for (const r of prior.rows) rows.set(r.key, r)
  for (const c of reply.conversations)
    if (c.status === 'open' && c.channel === 'Email' && Number.isSafeInteger(c.id) && c.id > 0)
      rows.set(box.id + ':' + c.id, { key: box.id + ':' + c.id, box, chat: c })
  return { box, rows: [...rows.values()], more: reply.more, page: reply.page, error: false }
}
type List = (
  box: string,
  scope: 'all',
  status: 'open',
  page: number,
  signal: AbortSignal,
) => Promise<ConversationPage>
export async function loadStores(boxes: AmazonBinding[], list: List, signal: AbortSignal) {
  const result: StorePage[] = []
  let cursor = 0
  async function worker() {
    while (!signal.aborted && cursor < boxes.length) {
      const index = cursor++
      const box = boxes[index]!
      try {
        const r = await list(box.id, 'all', 'open', 1, signal)
        if (!signal.aborted) result[index] = mergeStorePage(box, r)
      } catch {
        if (!signal.aborted) result[index] = { box, rows: [], more: false, page: 0, error: true }
      }
    }
  }
  await Promise.all(Array.from({ length: Math.min(3, boxes.length) }, worker))
  return signal.aborted ? [] : result
}
