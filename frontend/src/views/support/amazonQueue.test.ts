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
