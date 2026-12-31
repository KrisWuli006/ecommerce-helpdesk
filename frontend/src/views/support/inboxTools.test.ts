import assert from 'node:assert/strict'
import test from 'node:test'
import type { SupportChat } from '../../api/support'
import {
  deskKey,
  isWaiting,
  matchesSnippet,
  queueRows,
  stepConversation,
  waitingLabel,
} from './inboxTools.ts'
const rows = [
  { id: 1, status: 'resolved', waiting_since: 1, last_activity_at: 50 },
  { id: 2, status: 'open', waiting_since: 45, last_activity_at: 40 },
  { id: 3, status: 'open', waiting_since: 20, last_activity_at: 35 },
  { id: 4, status: 'open', waiting_since: 0, last_activity_at: 44 },
] as SupportChat[]
test('queue respects scoped waiting state, stable order and retains source rows', () => {
  assert.equal(isWaiting(rows[0]!), false)
  assert.deepEqual(
    queueRows(rows, 'waiting', true).map((c) => c.id),
    [3, 2],
  )
  assert.deepEqual(
    queueRows(rows, 'waiting', false).map((c) => c.id),
    [3, 2, 1, 4],
  )
  assert.deepEqual(
    queueRows(rows, 'recent', false).map((c) => c.id),
    [1, 4, 2, 3],
  )
  assert.deepEqual(
    queueRows(rows, 'oldest', false).map((c) => c.id),
    [3, 2, 4, 1],
  )
  assert.deepEqual(
    rows.map((c) => c.id),
    [1, 2, 3, 4],
  )
})
test('keyboard navigation never wraps at boundaries or silently selects a missing id', () => {
  assert.equal(stepConversation(rows, 1, -1), 0)
  assert.equal(stepConversation(rows, 4, 1), 0)
  assert.equal(stepConversation(rows, 2, 1), 3)
  assert.equal(stepConversation([], 15, 1), 0)
})
test('operator shortcuts respect IME, modifiers, focused text entry and defaultPrevented', () => {
  const base = {
    key: 'j',
    metaKey: false,
    altKey: false,
    ctrlKey: false,
    shiftKey: false,
    isComposing: false,
    defaultPrevented: false,
    repeat: false,
    keyCode: 0,
  }
  assert.equal(deskKey(base, false), 'next')
  assert.equal(deskKey(base, true), '')
  for (const flag of [
    'ctrlKey',
    'altKey',
    'metaKey',
    'isComposing',
    'defaultPrevented',
    'repeat',
    'shiftKey',
  ]) {
    assert.equal(deskKey({ ...base, [flag]: true }, false), '')
  }
  assert.equal(deskKey({ ...base, keyCode: 229 }, false), '')
  assert.equal(deskKey({ ...base, key: 'Enter' }, false), '')
  assert.equal(deskKey({ ...base, key: '?', shiftKey: true }, false), 'help')
})
test('quick replies match code or text, never interpret operator query as regex', () => {
  const choices = [
    { code: 'store-size', text: '核对尺码' },
    { code: 'service', text: '发货时间' },
  ]
  assert.deepEqual(matchesSnippet(choices, ' /SIZE 尺码'), [choices[0]])
  assert.deepEqual(matchesSnippet(choices, '发货'), [choices[1]])
  assert.deepEqual(matchesSnippet(choices, '(.*)'), [])
})
test('waiting label tolerates clock skew and long time ranges', () => {
  assert.equal(waitingLabel(120, 1000, true), '刚刚')
  assert.equal(waitingLabel(0, 3600000, true), '1 小时')
  assert.equal(waitingLabel(0, 86400000, false), '1d')
})
