import assert from 'node:assert/strict'
import test from 'node:test'
import type { SupportChat } from '../../api/support'
import { createPreviews } from './previews.ts'

const rows = Array.from(
  { length: 20 },
  (_, n) => ({ id: n + 1, revision: 'r' + (n + 1), preview: '' }) as SupportChat,
)
test('preview hydration has a hard budget, respects a loaded selection and reuses a current version', async () => {
  let reads = 0,
    active = 0,
    peak = 0
  const patches: number[] = []
  const p = createPreviews(
    async (_, id) => {
      reads++
      peak = Math.max(peak, ++active)
      await Promise.resolve()
      active--
      return { revision: 'r' + id, preview: 'hello' }
    },
    (id) => patches.push(id),
    () => assert.fail(),
  )
  await p.update('a', rows, 1)
  await p.update('a', rows, 1)
  assert.equal(peak, 2)
  assert.equal(reads, 7)
  assert.equal(patches.includes(1), false)
  await p.update('b', rows, 1)
  assert.equal(reads, 14)
  p.clear()
})
test('late results, revision changes and denied requests never populate old excerpts', async () => {
  let denied = 0
  const p = createPreviews(
    async (box, id) => {
      await Promise.resolve()
      if (box === 'b' && id === 1) throw new Error('denied')
      return { preview: 'stale', revision: box === 'a' ? 'r' + id : 'changed' }
    },
    () => assert.fail('stale preview'),
    () => denied++,
  )
  const a = p.update('a', rows, 0)
  const b = p.update('b', rows, 0)
  await Promise.all([a, b])
  assert.equal(denied, 1)
  await p.update('c', rows, 0)
})
