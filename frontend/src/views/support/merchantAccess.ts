import type { MerchantConnection } from '@/api/support'
const sellerHosts = new Set([
  'sellercentral.amazon.com',
  'sellercentral.amazon.ca',
  'sellercentral.amazon.com.mx',
  'sellercentral-europe.amazon.com',
  'sellercentral.amazon.co.jp',
  'sellercentral.amazon.com.au',
])
const domains = [
  'amazon.com',
  'amazon.ca',
  'amazon.com.mx',
  'amazon.co.uk',
  'amazon.de',
  'amazon.fr',
  'amazon.it',
  'amazon.es',
  'amazon.co.jp',
  'amazon.com.au',
]
const confirmHosts = new Set([...sellerHosts, ...domains, ...domains.map((h) => 'www.' + h)])
// Redirects come only from a trusted backend response, never the route query.
export function amazonRedirect(value: string, continuation: boolean) {
  try {
    const u = new URL(value)
    if (
      u.protocol !== 'https:' ||
      u.port ||
      u.username ||
      u.password ||
      u.hash ||
      !u.searchParams.get('state')
    )
      return ''
    if (continuation) {
      if (
        !confirmHosts.has(u.hostname) ||
        !/^\/apps\/authorize\/confirm\/amzn1\.sellerapps\.app\.[a-zA-Z0-9-]{8,96}$/.test(u.pathname) ||
        !u.searchParams.get('amazon_state')
      )
        return ''
    } else if (
      !sellerHosts.has(u.hostname) ||
      u.pathname !== '/apps/authorize/consent' ||
      !u.searchParams.get('application_id')
    )
      return ''
    return u.href
  } catch {
    return ''
  }
}
export function centralPortal(value?: string) {
  if (!value) return ''
  try {
    const u = new URL(value)
    return u.protocol === 'https:' && sellerHosts.has(u.hostname) && u.origin === value ? u.origin : ''
  } catch {
    return ''
  }
}
export function selectedSeats(store: MerchantConnection) {
  return store.seats.filter((s) => s.active).map((s) => s.key)
}
export function changedSeats(store: MerchantConnection, selected: string[]) {
  const picks = new Set(selected)
  if (picks.size !== selected.length || selected.some((id) => !store.seats.some((s) => s.key === id)))
    return false
  return store.seats.some((seat) => seat.active !== picks.has(seat.key))
}
export function needsRenewal(store: MerchantConnection, now: number) {
  const at = Date.parse(store.renew_at || '')
  return store.state === 'reauthorize' || (Number.isFinite(at) && at - now <= 30 * 86400000)
}
