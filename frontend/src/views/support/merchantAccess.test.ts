import { test } from 'node:test'
import assert from 'node:assert/strict'
import type { MerchantConnection } from '@/api/support'
import { amazonRedirect, centralPortal, selectedSeats, changedSeats, needsRenewal } from './merchantAccess.ts'

const shop: MerchantConnection = {
  binding: 'shop',
  notification_address: 'test@shop.example',
  name: 'Demo',
  site: 'US',
  mode: 'demo',
  version: 'v1',
  state: 'delegated',
  marketplace_id: 'test',
  masked_seller: 'demo',
  events: [],
  seats: [
    { key: 'a', label: 'A', active: true, manage: false, review: true },
    { key: 'b', label: 'B', active: false, manage: true, review: true },
  ],
}
test('the browser only opens official consent and confirmation URLs', () => {
  const live = 'https://sellercentral.amazon.com/apps/authorize/consent?application_id=example&state=test'
  const uk = live.replace('sellercentral.amazon.com', 'sellercentral-europe.amazon.com')
  assert.equal(amazonRedirect(live, false), live)
  assert.equal(amazonRedirect(uk, false), uk)
  const next =
    'https://amazon.com/apps/authorize/confirm/amzn1.sellerapps.app.example-app?state=app&amazon_state=origin'
  assert.equal(amazonRedirect(next, true), next)
  assert.equal(amazonRedirect(next, false), '')
  for (const url of [
    live.replace('https:', 'http:'),
    live.replace('amazon.com', 'amazon.com.example.org'),
    live.replace('amazon.com', 'amazon.com:4040'),
    live.replace('consent', 'other'),
    live.replace('&state=test', ''),
    live + '#other',
    '/signin',
  ]) {
    assert.equal(amazonRedirect(url, false), '')
  }
  assert.equal(centralPortal('https://sellercentral.amazon.com'), 'https://sellercentral.amazon.com')
  assert.equal(centralPortal('https://sellercentral.amazon.com/path'), '')
  assert.equal(centralPortal('https://sellercentral.amazon.com.example.org'), '')
})
test('merchant delegation does not activate unlisted or duplicate agents', () => {
  assert.deepEqual(selectedSeats(shop), ['a'])
  assert.equal(changedSeats(shop, ['a']), false)
  assert.equal(changedSeats(shop, ['b']), true)
  assert.equal(changedSeats(shop, []), true)
  assert.equal(changedSeats(shop, ['new']), false)
  assert.equal(changedSeats(shop, ['b', 'b']), false)
  const now = Date.parse('2026-12-01T00:00:00Z')
  assert.equal(needsRenewal(shop, now), false)
  assert.equal(needsRenewal({ ...shop, renew_at: '2026-12-20T00:00:00Z' }, now), true)
  assert.equal(needsRenewal({ ...shop, state: 'reauthorize' }, now), true)
})
