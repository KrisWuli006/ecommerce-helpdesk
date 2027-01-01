import test from 'node:test'
import assert from 'node:assert/strict'
import type { SupportChat } from '@/api/support'
import {
  type AmazonBinding,
  loadStores,
  deadline,
  displayRows,
  dueText,
  mergeStorePage,
  priority,
  queueIntent,
  filterRows,
  initialConditions,
  workload,
  suggestedRecipe,
  viewLabel,
  actionable,
  nextQueueRow,
} from './amazonQueue.ts'
const chat = (id: number, site: string, wait: number): SupportChat => ({
  id,
  customer: site,
  channel: 'Email',
  assignee: '',
  mine: false,
  unassigned: true,
  status: 'open',
  preview: site + ' email',
  last_activity_at: id,
  waiting_since: wait,
  labels: [],
  can_reply: false,
  can_draft: true,
  can_claim: false,
  can_change_status: false,
  revision: String(id),
})
const b = (id: string, site: 'US' | 'UK'): AmazonBinding => ({
  id,
  name: site,
  reply: false,
  manage: false,
  knowledge: false,
  amazon: { site, mode: 'demo', response_hours: 24 },
})
test('queue separates urgent, store and sort order', () => {
  const rows = [
    { key: 'a', box: b('a', 'US'), chat: chat(1, 'US', 100) },
    { key: 'b', box: b('b', 'UK'), chat: chat(2, 'UK', 0) },
  ]
  assert.equal(priority(rows[0]!, 100 * 1000 + 20 * 3600_000), 'due')
  assert.deepEqual(
    displayRows(rows, 'due', 100 * 1000 + 20 * 3600_000, '').map((x) => x.key),
    ['a'],
  )
  assert.equal(dueText(rows[0]!, 0, true), '还剩 24 小时 2 分钟')
})
test('merge keeps per-store conversation IDs separate', () => {
  const x = mergeStorePage(b('a', 'US'), { conversations: [chat(42, 'US', 0)], page: 1, more: false })
  const y = mergeStorePage(b('b', 'UK'), { conversations: [chat(42, 'UK', 0)], page: 1, more: false })
  assert.deepEqual([x.rows[0]!.key, y.rows[0]!.key], ['a:42', 'b:42'])
})

test('store workers limit concurrency and isolate failures without losing order', async () => {
  const boxes = Array.from({ length: 7 }, (_, i) => b(String(i), 'US'))
  let live = 0,
    peak = 0
  const result = await loadStores(
    boxes,
    async (id) => {
      live++
      peak = Math.max(peak, live)
      await new Promise((resolve) => setImmediate(resolve))
      live--
      if (id === '3') throw new Error('unavailable')
      return { conversations: [chat(1, id, 150)], page: 1, more: false }
    },
    new AbortController().signal,
  )
  assert.equal(peak, 3)
  assert.deepEqual(
    result.map((r) => r.box.id),
    boxes.map((r) => r.id),
  )
  assert.deepEqual(
    result.filter((r) => r.error).map((r) => r.box.id),
    ['3'],
  )
  assert.equal(result.flatMap((r) => r.rows).length, 6)
})
test('aborted identity change never returns previous store data', async () => {
  const ctrl = new AbortController()
  assert.deepEqual(
    await loadStores(
      [b('a', 'US'), b('b', 'UK')],
      async (id) => {
        ctrl.abort()
        return { conversations: [chat(11, id, 100)], page: 1, more: false }
      },
      ctrl.signal,
    ),
    [],
  )
})
test('pagination discards foreign channels, invalid rows and duplicates', () => {
  const box = b('a', 'US')
  const first = mergeStorePage(box, { page: 1, more: true, conversations: [chat(8, 'US', 100)] })
  const second = mergeStorePage(
    box,
    {
      page: 2,
      more: false,
      conversations: [chat(8, 'new', 110), chat(0, 'US', 0), { ...chat(9, 'US', 0), channel: 'WebWidget' }],
    },
    first,
  )
  assert.equal(second.rows.length, 1)
  assert.equal(second.rows[0]?.chat.customer, 'new')
  assert.equal(second.more, false)
})

test('smart inbox groups buyer work without trusting the customer name', () => {
  assert.equal(
    queueIntent({ ...chat(3, 'US', 0), customer: 'A', preview: 'exchange return postage' }),
    'returns',
  )
  assert.equal(
    queueIntent({ ...chat(4, 'US', 0), customer: 'B', preview: 'tracking delivery invoice' }),
    'shipping',
  )
  assert.equal(
    queueIntent({ ...chat(5, 'US', 0), customer: 'C', preview: 'size M chest measurement' }),
    'product',
  )
  assert.equal(queueIntent({ ...chat(6, 'US', 0), customer: 'D', preview: 'Order 1234 payment' }), 'order')
  const rows = [
    { key: 'r', box: b('r', 'US'), chat: { ...chat(7, 'US', 0), preview: 'return an item' } },
    { key: 's', box: b('s', 'US'), chat: { ...chat(8, 'US', 0), preview: 'shipping status' } },
  ]
  assert.deepEqual(
    displayRows(rows, 'returns', 0, '').map((row) => row.key),
    ['r'],
  )
})

test('compound views intersect urgency, owner, topic, open checks and search', () => {
  const a = chat(9, 'Alpha', 100),
    c = chat(10, 'Beta', 20 * 3600)
  a.triage = { topic: 'exchange', inbound: true, pins: 1, version: 2, pending: ['delivery'], review: true }
  c.triage = { topic: 'shipping', inbound: true, pins: 0, version: 1, pending: [], review: false }
  a.mine = true
  a.unassigned = false
  const rows = [
    { box: b('usa', 'US'), chat: a, key: 'u:9' },
    { box: b('uk', 'UK'), chat: c, key: 'k:10' },
  ]
  const filters = {
    ...initialConditions(),
    intent: 'returns',
    ownership: 'mine',
    urgency: 'late',
    handoff: 'review',
  } as const
  const now = 26 * 3600000
  assert.deepEqual(
    filterRows(rows, filters, now, 'Alp').map((x) => x.key),
    ['u:9'],
  )
  assert.equal(filterRows(rows, filters, now, 'Beta').length, 0)
  assert.deepEqual(filterRows(rows, { ...filters, ownership: 'unassigned' }, now), [])
  assert.equal(viewLabel(filters, true), '我的 · 已逾期 · 退换售后 · 复查')
  assert.deepEqual(workload(rows, now), {
    total: 2,
    late: 1,
    soon: 0,
    waiting: 2,
    unassigned: 1,
    mine: 1,
    pending: 1,
    review: 1,
  })
  assert.equal(actionable(rows[0]!), true)
  assert.equal(actionable(rows[1]!), false)
  assert.equal(suggestedRecipe(a), 'exchange')
})
test('an authoritative handoff beats keywords and outgoing previews never identify buyer intent', () => {
  const v = chat(9, 'US', 200)
  v.preview = 'exchange size and order'
  v.triage = { topic: 'invoice', inbound: true, pins: 0, pending: [], version: 1, review: false }
  assert.equal(queueIntent(v), 'invoice')
  v.triage = { inbound: false, pins: 0, pending: [], version: 0, review: false }
  assert.equal(queueIntent(v), 'other')
  assert.equal(suggestedRecipe(v), undefined)
  v.labels = ['tracking']
  assert.equal(queueIntent(v), 'shipping')
  assert.equal(
    queueIntent({ ...v, labels: [], triage: undefined, preview: 'reordered a newsletter, resized it' }),
    'other',
  )
})
test('deadlines handle the exact four hour boundary and unclocked tickets without counting them as late', () => {
  const v = chat(9, 'US', 100)
  const row = { box: b('us', 'US'), chat: v, key: 'us:9' }
  const end = deadline(row)
  assert.equal(priority(row, end - 4 * 3600000), 'due')
  assert.equal(priority(row, end - 4 * 3600000 - 1), 'open')
  assert.equal(priority(row, end), 'late')
  assert.equal(filterRows([row], { ...initialConditions(), urgency: 'soon' }, end).length, 0)
  v.waiting_since = 0
  assert.equal(workload([row], end).waiting, 0)
  assert.equal(filterRows([row], { ...initialConditions(), handoff: 'missing' }, end).length, 0)
})


test('next case picks the earliest breach, then the oldest pending handoff', () => {
  const late = { key: 'late', box: b('late', 'US'), chat: { ...chat(20, 'US', 100), can_claim: true } }
  const due = { key: 'due', box: b('due', 'UK'), chat: { ...chat(21, 'UK', 200), can_claim: true } }
  due.chat.triage = { pending: ['delivery'], review: false, pins: 0, version: 1, inbound: true }
  assert.equal(nextQueueRow([due, late], 100 * 1000 + 20 * 3600_000)?.key, 'late')
  const open = { key: 'open', box: b('open', 'US'), chat: { ...chat(22, 'US', 0), can_claim: true } }
  const pending = { key: 'pending', box: b('pending', 'US'), chat: { ...chat(23, 'US', 0), can_claim: true } }
  pending.chat.triage = { pending: ['packaging'], review: false, pins: 0, version: 1, inbound: true }
  assert.equal(nextQueueRow([open, pending], 0)?.key, 'pending')
})
