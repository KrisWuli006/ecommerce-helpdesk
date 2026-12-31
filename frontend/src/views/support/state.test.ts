import test from 'node:test'
import assert from 'node:assert/strict'
import { insertText, mask, mergePublic, nextDelay, requestID, resetHistoryWindow } from './state.ts'
import type { Message } from '../../api/support/index'
const message = (id: number, content = 'visit'): Message => ({
  id,
  created_at: 1000,
  side: 'in',
  sender: 'A',
  content,
  attachment: false,
})
test('older pages and repeated polling never duplicate messages', () => {
  let rows: Message[] = []
  for (let p = 121; p > 0; p -= 20) {
    const batch = Array.from({ length: Math.min(20, p) }, (_, n) => message(p - n))
    rows = mergePublic(rows, batch)
  }
  assert.equal(rows.length, 121)
  assert.equal(rows[0]?.id, 1)
  const updated = mergePublic(rows, [message(121, 'changed'), message(122)])
  assert.equal(updated.length, 122)
  assert.equal(updated.at(-2)?.content, 'changed')
})
test('refresh replaces deleted messages in the authoritative tail', () => {
  const rows = mergePublic([message(1), message(2), message(3)], [message(2), message(4)], 2)
  assert.deepEqual(
    rows.map((x) => x.id),
    [1, 2, 4],
  )
})
test('resuming after more than one page of new messages never hides a gap in history', () => {
  // Prev page was 1…20, latest page is 102…121. Older messages must start
  // at the new cursor (102) rather than at 1, where paging would stop.
  assert.equal(resetHistoryWindow(1, 20, { before: 102, more: true }), true)
  assert.equal(resetHistoryWindow(1, 120, { before: 102, more: true }), false)
  assert.equal(resetHistoryWindow(102, 121, { before: 102, more: true }), true)
  assert.equal(resetHistoryWindow(1, 120, { before: 110, more: false }), true)
  assert.equal(resetHistoryWindow(0, 0, { before: 0, more: false }), true)
})
test('redact common identifiers from customer queries', () => {
  const q = mask('电话 13800000000，订单号 A123456789，邮箱 kg@example.com，地址：示例路1号，换货运费？')
  assert.match(q, /换货运费/)
  assert.doesNotMatch(q, /138000|12345|example|示例路/)
})
test('manual insert uses saved caret and never replaces unrelated text', () => {
  assert.deepEqual(insertText('前后', 1, 1, '新'), { value: '前新后', cursor: 2 })
  assert.deepEqual(insertText('前后', 1, 2, '好'), { value: '前好', cursor: 2 })
  assert.equal(insertText('x'.repeat(2000), 0, 0, 'y'), null)
})
test('idempotency keys are unique UUIDs and Retry-After overrides client backoff', () => {
  assert.notEqual(requestID(), requestID())
  assert.match(requestID(), /^[0-9a-f]{8}-[a-f0-9]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/)
  assert.equal(nextDelay(2, 83), 83000)
  assert.equal(nextDelay(0, 0), 5000)
  assert.ok(nextDelay(5, 0) >= 60000)
})
