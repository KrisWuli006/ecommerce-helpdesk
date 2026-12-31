import { test } from 'node:test'
import assert from 'node:assert/strict'
import type { Binding, Handoff, SupportChat } from '@/api/support'
import { caseGraph, pathTo } from './caseGraph.ts'

const box: Binding = {
  id: 'us',
  name: 'Trail',
  reply: false,
  manage: true,
  knowledge: true,
  amazon: { site: 'US', mode: 'demo', response_hours: 24 },
}
const chat: SupportChat = {
  id: 2,
  status: 'open',
  customer: 'Unused customer name',
  assignee: 'Agent',
  mine: true,
  unassigned: false,
  preview: 'not in graph',
  channel: 'Email',
  can_reply: false,
  can_draft: true,
  labels: [],
  last_activity_at: 12,
  waiting_since: 11,
  can_claim: false,
  can_change_status: true,
  revision: 'rev',
}
const sample: Handoff = {
  topic: 'exchange',
  version: 3,
  revision: 'rev',
  incoming_id: 11,
  writable: true,
  last_side: 'in',
  last_at: 11,
  tasks: [
    { key: 'delivery', state: 'done', mine: true, at: '2026-11-03T02:00:00Z' },
    { key: 'return_fee', state: 'pending', mine: false, at: '2026-11-03T02:03:00Z' },
  ],
  evidence: [
    {
      key: 'source:1',
      state: 'current',
      at: '2026-11-03T02:00:00Z',
      mine: true,
      title: 'Jacket rules',
      chunk_id: 'c1',
      source_version: 'v1',
    },
  ],
  operations: [],
  order: { key: 'order', state: 'checked', at: '2026-11-03T02:01:00Z', mine: true, suffix: '1234' },
}

test('the same evidence, thread and verified order connect two different views', () => {
  const process = caseGraph('process', box, chat, sample, true)
  const assets = caseGraph('assets', box, chat, sample, true)
  for (const g of [process, assets]) {
    assert.equal(g.nodes.length - 1, g.edges.length)
    assert.equal(new Set(g.nodes.map((n) => n.id)).size, g.nodes.length)
    assert.equal(g.nodes.find((n) => n.id === 'order')?.title, '尾号 1234')
    assert.equal(g.nodes.find((n) => n.id === 'source:1')?.title, 'Jacket rules')
    assert.deepEqual([...pathTo(g.nodes, 'source:1')], ['source:1', 'policy', 'case'])
    assert.ok(g.nodes.every((n) => n.y >= 0 && n.y + 54 <= g.height && n.x + 160 <= g.width))
    assert.ok(!JSON.stringify(g).includes('Unused customer name'))
    assert.ok(!JSON.stringify(g).includes('not in graph'))
  }
  assert.ok(process.nodes.some((n) => n.id === 'task:return_fee'))
  assert.ok(!assets.nodes.some((n) => n.id === 'task:return_fee'))
  assert.equal(assets.nodes.find((n) => n.id === 'store')?.title, 'Trail')
  assert.equal(process.nodes[0]?.title, '换货 #2')
  assert.equal(process.nodes[0]?.detail, '下一步核对：寄回运费')
})

test('old tasks and inaccessible policy do not appear as confirmed evidence', () => {
  const old: Handoff = {
    ...sample,
    evidence: [{ state: 'changed', key: 'source:2', mine: false, at: '2026-11-03T02:02:00Z' }],
    tasks: [{ state: 'review', key: 'delivery', mine: false, at: '2026-11-03T02:02:00Z' }],
    order: undefined,
  }
  const g = caseGraph('process', box, chat, old, false)
  assert.equal(g.nodes.find((n) => n.id === 'source:2')?.tone, 'warning')
  assert.equal(g.nodes.find((n) => n.id === 'task:delivery')?.tone, 'warning')
  assert.equal(
    g.nodes.find((n) => n.id === 'order'),
    undefined,
  )
  assert.ok(!JSON.stringify(g).includes('Jacket rules'))
  assert.deepEqual([...pathTo(g.nodes, 'removed')], [])
})

test('a fresh website case does not fabricate order checks or receipts', () => {
  const g = caseGraph(
    'assets',
    { ...box, amazon: undefined },
    chat,
    {
      ...sample,
      order: undefined,
      evidence: [],
      tasks: [],
      topic: undefined,
      last_side: undefined,
      last_at: undefined,
    },
    false,
  )
  assert.ok(g.nodes.every((x) => x.tone !== 'verified' && !x.id.startsWith('op:')))
  assert.equal(g.nodes[0]?.title, 'Case #2')
})
