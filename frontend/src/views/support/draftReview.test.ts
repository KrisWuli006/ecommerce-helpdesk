import test from 'node:test'
import assert from 'node:assert/strict'
import { reviewedInsert } from './draftReview.ts'

const stamp = {
  revision: 'a'.repeat(64),
  incoming: 7,
  incoming_version: 'c'.repeat(64),
  version: 4,
  order_checked: false,
  sources: [{ chunk: 'abc', version: 'b'.repeat(64) }],
}

function setup() {
  const actions: string[] = []
  const request: Parameters<typeof reviewedInsert>[0] = {
    previous: 'original',
    text: '  new reply  ',
    review: stamp,
    confirm: async () => {
      actions.push('confirm')
      return true
    },
    current: () => true,
    verify: async (proof) => {
      assert.deepEqual(proof, stamp)
      actions.push('verify')
      return { current: true }
    },
    insert: (text) => actions.push(text),
  }
  return { actions, request }
}

test('draft and translation are checked after confirmation, before insertion', async () => {
  const { actions, request } = setup()
  assert.equal(await reviewedInsert(request), 'inserted')
  assert.deepEqual(actions, ['confirm', 'verify', 'new reply'])
  actions.length = 0
  assert.equal(await reviewedInsert({ ...request, previous: '', text: '译文' }), 'inserted')
  assert.deepEqual(actions, ['verify', '译文'])
})

test('cancelled replacement and stale editor never call the review endpoint', async () => {
  const { actions, request } = setup()
  assert.equal(await reviewedInsert({ ...request, confirm: async () => false }), 'cancelled')
  assert.equal(await reviewedInsert({ ...request, current: () => false }), 'cancelled')
  let live = true
  request.current = () => live
  request.confirm = async () => {
    live = false
    return true
  }
  assert.equal(await reviewedInsert(request), 'changed')
  assert.deepEqual(actions, [])
})

test('edits, switching cases or closing the card during a review prevent insertion', async () => {
  const { actions, request } = setup()
  let live = true
  request.current = () => live
  request.verify = async () => {
    live = false
    return { current: true }
  }
  assert.equal(await reviewedInsert(request), 'changed')
  assert.deepEqual(actions, ['confirm'])
})

test('refused or unavailable review does not replace an existing draft', async () => {
  const { actions, request } = setup()
  request.verify = async () => ({ current: false })
  assert.equal(await reviewedInsert(request), 'unverified')
  request.verify = async () => {
    throw Error('SOURCE_CHANGED')
  }
  await assert.rejects(reviewedInsert(request), /SOURCE_CHANGED/)
  assert.deepEqual(actions, ['confirm', 'confirm'])
})

test('long drafts cannot be silently truncated at insertion', async () => {
  const { actions, request } = setup()
  assert.equal(await reviewedInsert({ ...request, text: '文'.repeat(2001) }), 'too-long')
  assert.deepEqual(actions, [])
})
