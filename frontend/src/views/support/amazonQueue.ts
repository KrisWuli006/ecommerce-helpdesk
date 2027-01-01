import type {
  Binding,
  ConversationPage,
  SupportChat,
  QueueConditions,
  QueueIntent,
  QueueView,
  CaseTopic,
} from '@/api/support'

export type AmazonBinding = Binding & { amazon: NonNullable<Binding['amazon']> }
export type MailRow = { key: string; box: AmazonBinding; chat: SupportChat }
export type QueueFilter = 'all' | 'unassigned' | 'mine' | 'due' | QueueIntent
export type StorePage = {
  box: AmazonBinding
  rows: MailRow[]
  more: boolean
  error: boolean
  page: number
  views: QueueView[]
}
export const intentLabels: Record<QueueIntent, [string, string]> = {
  returns: ['退换售后', 'Returns'],
  shipping: ['物流配送', 'Shipping'],
  product: ['商品规格', 'Product'],
  invoice: ['发票', 'Invoice'],
  order: ['订单支付', 'Orders'],
  other: ['待分类', 'Other'],
}
export const intents = Object.keys(intentLabels) as QueueIntent[]
export const initialConditions = (): QueueConditions => ({
  intent: 'any',
  ownership: 'any',
  urgency: 'any',
  handoff: 'any',
  ordering: 'deadline',
})
const fromTopic: Record<CaseTopic, QueueIntent> = {
  exchange: 'returns',
  return: 'returns',
  product: 'product',
  invoice: 'invoice',
  shipping: 'shipping',
}
export function queueIntent(chat: SupportChat): QueueIntent {
  if (chat.triage?.topic) return fromTopic[chat.triage.topic] ?? 'other'
  const text = [chat.triage && !chat.triage.inbound ? '' : chat.preview, ...(chat.labels ?? [])]
    .join(' ')
    .toLowerCase()
  if (/换货|调换|退货|退款|售后|寄回|\b(?:returns?|refunds?|exchanges?|swap|replacement)\b/.test(text))
    return 'returns'
  if (
    /物流|配送|发货|运费|快递|运输|包裹|\b(?:shipping|delivery|tracking|shipped|dispatch|parcel)\b/.test(text)
  )
    return 'shipping'
  if (/发票|开票|\b(?:invoices?|receipt)\b/.test(text)) return 'invoice'
  if (
    /尺码|尺寸|规格|产品|商品|包装|\b(?:sizes?|sizing|measurements?|chest|length|product|packaging|colour|color)\b/.test(
      text,
    )
  )
    return 'product'
  if (/订单|购买|买了|付款|支付|\b(?:orders?|sku|asin|payment)\b/.test(text)) return 'order'
  return 'other'
}
export function suggestedRecipe(chat: SupportChat): CaseTopic | undefined {
  if (chat.triage?.topic) return chat.triage.topic
  const kind = queueIntent(chat)
  if (kind === 'returns')
    return /换货|调换|\b(exchange|swap|replacement)\b/i.test(chat.preview) ? 'exchange' : 'return'
  if (kind === 'product' || kind === 'shipping' || kind === 'invoice') return kind
  return undefined
}
export function actionable(row: MailRow) {
  return row.chat.mine && row.chat.status === 'open' && !!row.chat.can_draft && row.chat.triage !== undefined
}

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
  if (ms === 0) return zh ? '刚刚到期' : 'Due now'
  if (ms < 0 && ms > -60000) return zh ? '已逾期不足 1 分钟' : 'Overdue <1m'
  const minutes = Math.max(1, ms > 0 ? Math.ceil(ms / 60000) : Math.floor(-ms / 60000))
  const text =
    minutes < 60
      ? minutes + (zh ? ' 分钟' : 'm')
      : Math.floor(minutes / 60) + (zh ? ' 小时' : 'h') + ' ' + (minutes % 60) + (zh ? ' 分钟' : 'm')
  return ms <= 0 ? (zh ? '已超 ' : 'Over by ') + text : (zh ? '还剩 ' : 'Due in ') + text
}
export function filterRows(records: MailRow[], filter: QueueConditions, now: number, keyword = '') {
  const q = keyword.trim().toLowerCase()
  const filtered = records.filter((row) => {
    const { chat } = row
    if (
      (filter.ownership === 'mine' && !chat.mine) ||
      (filter.ownership === 'unassigned' && !chat.unassigned)
    )
      return false
    const bucket = priority(row, now)
    if (
      (filter.urgency === 'late' && bucket !== 'late') ||
      (filter.urgency === 'soon' && bucket !== 'due') ||
      (filter.urgency === 'due' && bucket !== 'due' && bucket !== 'late') ||
      (filter.urgency === 'waiting' && bucket === 'idle')
    )
      return false
    if (filter.intent !== 'any' && queueIntent(chat) !== filter.intent) return false
    if (
      (filter.handoff === 'pending' && !chat.triage?.pending.length) ||
      (filter.handoff === 'review' && !chat.triage?.review) ||
      (filter.handoff === 'missing' && chat.triage?.pins !== 0)
    )
      return false
    return (
      !q ||
      [
        row.box.name,
        row.box.amazon.site,
        chat.customer,
        chat.preview,
        chat.assignee,
        '#' + chat.id,
        ...(chat.labels ?? []),
      ]
        .join(' ')
        .toLowerCase()
        .includes(q)
    )
  })
  return filtered.sort((a, b) => {
    const sort =
      filter.ordering === 'recent'
        ? b.chat.last_activity_at - a.chat.last_activity_at
        : filter.ordering === 'waiting'
          ? (a.chat.waiting_since || Infinity) - (b.chat.waiting_since || Infinity)
          : deadline(a) - deadline(b)
    return sort || b.chat.last_activity_at - a.chat.last_activity_at || a.key.localeCompare(b.key)
  })
}
export function displayRows(records: MailRow[], scope: QueueFilter, now: number, keyword: string) {
  const f = initialConditions()
  if (scope === 'due') f.urgency = 'due'
  else if (scope === 'mine' || scope === 'unassigned') f.ownership = scope
  else if (scope !== 'all') f.intent = scope
  return filterRows(records, f, now, keyword)
}
export function nextQueueRow(records: MailRow[], now: number, mineOnly = false) {
  const rank = (row: MailRow) => {
    const bucket = priority(row, now)
    return bucket === 'late' ? 0 : bucket === 'due' ? 1 : bucket === 'open' ? 2 : 3
  }
  return records
    .filter((row) => row.chat.status === 'open' && (!mineOnly || row.chat.mine) && (row.chat.can_draft || row.chat.can_reply || row.chat.can_claim))
    .sort((a, b) => {
      const urgency = rank(a) - rank(b)
      if (urgency) return urgency
      const pending = Number(!!b.chat.triage?.pending.length) - Number(!!a.chat.triage?.pending.length)
      if (pending) return pending
      return deadline(a) - deadline(b) || b.chat.last_activity_at - a.chat.last_activity_at || a.key.localeCompare(b.key)
    })[0]
}
export function workload(records: MailRow[], now: number) {
  const counts = {
    total: records.length,
    late: 0,
    soon: 0,
    waiting: 0,
    unassigned: 0,
    mine: 0,
    pending: 0,
    review: 0,
  }
  for (const row of records) {
    const b = priority(row, now)
    if (b === 'late') counts.late++
    if (b === 'due') counts.soon++
    if (b !== 'idle') counts.waiting++
    if (row.chat.unassigned) counts.unassigned++
    if (row.chat.mine) counts.mine++
    if (row.chat.triage?.pending.length) counts.pending++
    if (row.chat.triage?.review) counts.review++
  }
  return counts
}
export function viewLabel(f: QueueConditions, zh: boolean) {
  const local = (pair: readonly [string, string]) => pair[zh ? 0 : 1]
  return (
    [
      f.ownership === 'any'
        ? ''
        : f.ownership === 'mine'
          ? local(['我的', 'Mine'])
          : local(['待接手', 'Unassigned']),
      f.urgency === 'any'
        ? ''
        : local(
            (
              {
                due: ['优先', 'Urgent'],
                late: ['已逾期', 'Overdue'],
                soon: ['4 小时内', 'Due soon'],
                waiting: ['等待中', 'Waiting'],
              } as const
            )[f.urgency],
          ),
      f.intent === 'any' ? '' : local(intentLabels[f.intent]),
      f.handoff === 'any'
        ? ''
        : local(
            (
              {
                pending: ['有待办', 'Pending'],
                review: ['复查', 'Review'],
                missing: ['未关联原文', 'No pins'],
              } as const
            )[f.handoff],
          ),
      f.ordering === 'deadline'
        ? ''
        : f.ordering === 'recent'
          ? local(['最新', 'Newest'])
          : local(['久候优先', 'Oldest wait']),
    ]
      .filter(Boolean)
      .join(' · ') || local(['全部待办', 'All open'])
  )
}
export function mergeStorePage(box: AmazonBinding, reply: ConversationPage, prior?: StorePage): StorePage {
  const rows = new Map<string, MailRow>()
  if (prior?.box.id === box.id) for (const r of prior.rows) rows.set(r.key, r)
  for (const c of reply.conversations)
    if (c.status === 'open' && c.channel === 'Email' && Number.isSafeInteger(c.id) && c.id > 0)
      rows.set(box.id + ':' + c.id, { key: box.id + ':' + c.id, box, chat: c })
  return {
    box,
    rows: [...rows.values()],
    more: reply.more,
    page: reply.page,
    error: false,
    views: reply.page === 1 ? (reply.views ?? []) : (prior?.views ?? []),
  }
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
        if (!signal.aborted) result[index] = { box, rows: [], more: false, page: 0, error: true, views: [] }
      }
    }
  }
  await Promise.all(Array.from({ length: Math.min(3, boxes.length) }, worker))
  return signal.aborted ? [] : result
}
