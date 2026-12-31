import identity from '../../product/identity.json'

/** This is product copy, not a rewrite of user data, API identifiers or vendor names. */
export const product = Object.freeze({ ...identity })
export const productName = (locale: string) => (locale.startsWith('zh') ? product.name : product.latin)

const productCopy = new Set([
  'auth',
  'assistant',
  'assistantEntryGuide',
  'newUserGuide',
  'contextualGuide',
  'menu',
  'platform',
  'quickStart',
  'creatChat',
  'createChat',
  'chat',
  'session',
  'agent',
  'agentStream',
  'automation',
  'knowledge',
  'knowledgeBase',
  'knowledgeEditor',
  'upload',
  'knowledgeList',
  'common',
  'organization',
  'embed',
  'embedChannel',
  'settings',
  'workspace',
  'onboarding',
])

export function localizeProduct(messages: Record<string, unknown>, locale: string) {
  const brand = productName(locale)
  // Clone only the paths whose stock translations change. Never mutate a cached
  // locale bundle, an integration endpoint, cloud provider or CLI instructions.
  function apply(record: Record<string, unknown>, depth = 0): Record<string, unknown> {
    let output = record
    for (const [k, value] of Object.entries(record)) {
      if (depth === 0 && !productCopy.has(k)) continue
      if (/cloud|developer|command|template|cliIntegration|apiKey|sandbox|providers?|docker|docsUrl/i.test(k))
        continue
      let next = value
      if (
        typeof value === 'string' &&
        value.includes('WeKnora') &&
        !/https?:|WeKnora\s*(?:Cloud|CLI)|X-WeKnora-|`|<[^>]+>/.test(value)
      ) {
        next = value.replace(/\bWeKnora\b/g, () => brand)
      } else if (value && typeof value === 'object' && !Array.isArray(value)) {
        next = apply(value as Record<string, unknown>, depth + 1)
      }
      if (value !== next) {
        if (record === output) output = { ...record }
        output[k] = next
      }
    }
    return output
  }
  return apply(messages)
}

// Never accept an arbitrary redirect URI from the query string. Only an exact
// local inbox route can be carried across login, including the OIDC flow.
const destinationKey = 'isle.inbox.return'
export function inboxDestination(input: unknown): string {
  if (input === '/platform/amazon' || input === '/platform/amazon/connections' ||
      input === '/platform/amazon/connections/return') return input
  return typeof input === 'string' &&
    /^\/platform\/support(?:\/[A-Za-z0-9][A-Za-z0-9_-]{0,63}(?:\/[1-9]\d{0,9})?)?$/.test(input)
    ? input
    : ''
}
export function keepInboxRoute(path: string) {
  try {
    const safe = inboxDestination(path)
    if (safe) sessionStorage.setItem(destinationKey, safe)
    else sessionStorage.removeItem(destinationKey)
  } catch {
    /* Sign-in works even if the browser blocks storage. */
  }
}
export function afterLoginPath(hasWorkspace: boolean) {
  let target = ''
  try {
    target = inboxDestination(sessionStorage.getItem(destinationKey))
    sessionStorage.removeItem(destinationKey)
  } catch {
    /* Nothing to restore. */
  }
  if (!hasWorkspace) return '/onboarding/workspace'
  return target || '/platform/knowledge-bases'
}
