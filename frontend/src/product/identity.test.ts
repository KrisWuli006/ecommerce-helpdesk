import test from 'node:test'
import assert from 'node:assert/strict'
import { inboxDestination, localizeProduct, product } from './identity.ts'
test('only exact local support links can be restored after authentication', () => {
  for (const path of [
    '/platform/amazon',
    '/platform/amazon/connections',
    '/platform/amazon/connections/return',
    '/platform/support',
    '/platform/support/shop-a',
    '/platform/support/shop_a/12',
  ]) {
    assert.equal(inboxDestination(path), path)
  }
  for (const path of [
    'https://example.org',
    '//example.org',
    '/platform/amazon/other',
    '/platform/amazon/connections/return?next=https://example.org',
    '/platform/amazon/connections/attacker',
    '/platform/amazon?store=unknown',
    '/platform/support/../x',
    '/platform/support/4/0',
    '/platform/support/foo?token=1',
    '/platform/support/%2F',
    '/platform/support/1/2#hash',
    null,
    43,
  ]) {
    assert.equal(inboxDestination(path), '')
  }
})
test('branding applies to application copy without overwriting vendor and protocol details', () => {
  const raw = {
    assistant: {
      title: 'WeKnora 助手',
      provider: 'WeKnora Cloud',
      docs: 'https://github.com/Tencent/WeKnora',
    },
    auth: { intro: '欢迎使用 WeKnora' },
    external: { title: 'WeKnora' },
  }
  const result = localizeProduct(raw, 'zh-CN') as typeof raw
  assert.equal(result.assistant.title, product.name + ' 助手')
  assert.equal(result.assistant.docs, raw.assistant.docs)
  assert.equal(result.assistant.provider, raw.assistant.provider)
  assert.equal(result.external, raw.external)
  assert.equal(raw.assistant.title, 'WeKnora 助手')
  assert.equal((localizeProduct(raw, 'en-US') as typeof raw).auth.intro, '欢迎使用 ' + product.latin)
})
