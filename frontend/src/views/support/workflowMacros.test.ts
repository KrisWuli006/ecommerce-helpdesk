import test from 'node:test'
import assert from 'node:assert/strict'
import { workflowMacro, workflowMacros } from './workflowMacros.ts'

test('workflow macros cover the five bounded handoff recipes', () => {
  assert.deepEqual(
    workflowMacros.map((item) => item.key),
    ['exchange', 'return', 'shipping', 'product', 'invoice'],
  )
  assert.equal(workflowMacro('exchange')?.label[0], '换货处理')
  assert.equal(workflowMacro('invoice')?.label[1], 'Invoice')
})

test('workflow macro copy describes a preview, not an external action', () => {
  for (const item of workflowMacros) {
    assert.ok(item.summary[0].length > 3)
    assert.ok(item.summary[1].startsWith('Check') || item.summary[1].startsWith('Record'))
  }
})
