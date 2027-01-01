import { get, post } from '@/utils/request'

export type Filter = 'me' | 'unassigned' | 'all'
export type Status = 'open' | 'resolved'
export interface AmazonStore {
  site: string
  mode: 'demo' | 'inbox' | 'sp-api' | 'oauth'
  response_hours: number
  portal?: string
}
export interface AmazonOrder {
  site: string
  mode: 'demo' | 'sp-api' | 'oauth'
  number_suffix: string
  fulfilled_by: string
  status: string
  quantity: number
  asins: string[]
  action_state: 'checked' | 'unavailable' | 'off'
  actions: string[]
}
export interface InboundHealth {
  site: string
  demo: boolean
  imap?: boolean
  needs_renewal: boolean
  forwarding_available: boolean
  sampled: number
  incoming: number
  newest?: number
  probe?: 'seen' | 'not_seen'
}
export interface MerchantConnection {
  can_check_mail?: boolean
  notification_address: string
  binding: string
  name: string
  site: string
  mode: 'demo' | 'oauth'
  version: string
  state: 'setup' | 'connected' | 'delegated' | 'paused' | 'disconnected' | 'reauthorize'
  masked_seller: string
  marketplace_id: string
  seller_central?: string
  draft_app?: boolean
  authorized_at?: string
  checked_at?: string
  renew_at?: string
  profile?: {
    store_name: string
    site: string
    currency: string
    language: string
    participating: boolean
    has_suspended_listings: boolean
  }
  seats: { key: string; label: string; review: boolean; manage: boolean; active: boolean }[]
  events: { at: string; action: string; seat_count: number }[]
}
export type MerchantAction = 'start' | 'seats' | 'check' | 'disconnect'
export type MerchantResult =
  | { connection: MerchantConnection; next_url?: never }
  | { next_url: string; connection?: never }
export interface Binding {
  amazon?: AmazonStore
  amazon_review?: boolean
  id: string
  name: string
  reply: boolean
  manage: boolean
  knowledge: boolean
}
export interface Snippet {
  code: string
  text: string
}
export type QueueIntent = 'returns' | 'product' | 'shipping' | 'invoice' | 'order' | 'other'
export type QueueConditions = {
  intent: 'any' | QueueIntent
  ownership: 'any' | 'mine' | 'unassigned'
  urgency: 'any' | 'due' | 'late' | 'soon' | 'waiting'
  handoff: 'any' | 'pending' | 'review' | 'missing'
  ordering: 'deadline' | 'recent' | 'waiting'
}
export type QueueView = {
  id: string
  binding: string
  filter: QueueConditions
  visibility: 'team' | 'personal'
  removable: boolean
}
export type QueueHint = {
  topic?: CaseTopic
  pending: MemoryTask[]
  review: boolean
  pins: number
  version: number
  inbound: boolean
}
export type PlaybookResult = {
  recipe: CaseTopic
  add: MemoryTask[]
  keep: MemoryTask[]
  skipped: MemoryTask[]
  adds_topic: boolean
  conflict: boolean
  applied: boolean
  hint: QueueHint
}
export interface SupportChat {
  triage?: QueueHint
  id: number
  customer: string
  channel: string
  assignee: string
  mine: boolean
  unassigned: boolean
  status: string
  preview: string
  last_activity_at: number
  waiting_since: number
  labels: string[] | null
  can_reply: boolean
  can_draft?: boolean
  can_claim: boolean
  can_change_status: boolean
  revision: string
}
export interface Message {
  id: number
  side: 'in' | 'out'
  content: string
  sender: string
  created_at: number
  attachment: boolean
  status?: string
}
export interface Receipt {
  request_id: string
  kind: string
  state: 'submitting' | 'unknown' | 'rejected' | 'accepted' | 'blocked'
  message_id?: number
  created_at: string
}
export type CaseTopic = 'exchange' | 'return' | 'shipping' | 'product' | 'invoice'
export type MemoryTask =
  | 'delivery'
  | 'packaging'
  | 'return_fee'
  | 'replacement'
  | 'follow_up'
  | 'product_specs'
  | 'invoice_details'
export type MemoryItem = {
  key: string
  state: 'pending' | 'done' | 'review' | 'current' | 'unavailable' | 'changed' | 'checked'
  mine: boolean
  at: string
  chunk_id?: string
  title?: string
  source_version?: string
  suffix?: string
}
export interface Handoff {
  topic?: CaseTopic
  revision: string
  version: number
  writable: boolean
  incoming_id: number
  last_side?: 'in' | 'out'
  last_status?: string
  last_at?: number
  tasks: MemoryItem[]
  evidence: MemoryItem[]
  order?: MemoryItem
  operations: { kind: string; state: string; at: string }[]
}
export type MemoryChange =
  | { action: 'topic'; key: CaseTopic }
  | { action: 'pending' | 'done' | 'clear'; key: MemoryTask }
  | { action: 'pin'; key: string; source_version: string }
  | { action: 'unpin'; key: string }
export interface PolicyCase {
  conversation_id: number
  state: 'current' | 'changed'
  status: 'open' | 'resolved'
  at: string
}
export type Recall = {
  query: string
  pinned: Article[]
  matches: Article[]
  skipped: number
  partial: boolean
}
export interface HistoryPage {
  memory?: { topic?: CaseTopic; pending: number; sources: number; has_check: boolean }
  conversation: SupportChat
  messages: Message[]
  before: number
  after: number
  more: boolean
  pending?: Receipt
}
export interface SpecItem {
  label: string
  value: string
}
export interface Article {
  version?: string
  chunk_id: string
  document_id: string
  knowledge_base_id: string
  knowledge_base: string
  content: string
  title: string
  chunk_index: number
  page?: number
  category?: string
  specs?: SpecItem[]
}
export type CopilotMode = 'draft' | 'rewrite' | 'translate'
export type CopilotTone = 'professional' | 'warm' | 'concise'
export type CopilotLang = 'auto' | 'zh' | 'en'
export interface DraftReview {
  revision: string
  version: number
  incoming: number
  incoming_version: string
  order_checked: boolean
  sources: { chunk: string; version: string }[]
}
export interface CopilotResult {
  review: DraftReview
  pending_checks: MemoryTask[]
  mode: CopilotMode
  tone: CopilotTone
  source_lang: 'zh' | 'en'
  target_lang: 'zh' | 'en'
  draft: string
  translation?: string
  grounded: boolean
  engine: string
  evidence: Article[]
  specs?: SpecItem[]
  note: string
}
export interface ConversationPage {
  views?: QueueView[]
  conversations: SupportChat[]
  page: number
  more: boolean
}
type Envelope<T> = { success: true; data: T }
const base = '/api/v1/support/bindings'
const inbox = (b: string) => base + '/' + encodeURIComponent(b) + '/conversations'
const thread = (b: string, id: number) => inbox(b) + '/' + id
const read = async <T>(path: string, signal?: AbortSignal, params?: object) =>
  (await get<Envelope<T>>(path, { signal, params })).data
const merchantBase = '/api/v1/support/amazon/connections'
export const supportAPI = {
  connections: (signal: AbortSignal) => read<MerchantConnection[]>(merchantBase, signal),
  manage: async (
    id: string,
    action: MerchantAction,
    version: string,
    signal: AbortSignal,
    seats?: string[],
  ) =>
    (
      await post<Envelope<MerchantResult>>(
        merchantBase + '/' + encodeURIComponent(id) + '/' + action,
        { version, ...(action === 'seats' ? { seats } : {}) },
        { signal, timeout: 32000 },
      )
    ).data,
  completeMerchant: async (signal: AbortSignal) =>
    (
      await post<Envelope<MerchantResult>>(
        '/api/v1/support/amazon/oauth/complete',
        {},
        { signal, timeout: 32000 },
      )
    ).data,
  bindings: (signal?: AbortSignal) => read<Binding[]>(base, signal),
  list: (b: string, scope: Filter, status: Status, page: number, signal?: AbortSignal) =>
    read<ConversationPage>(inbox(b), signal, { scope, status, page }),
  saveView: async (
    b: string,
    filter: QueueConditions,
    visibility: QueueView['visibility'],
    signal: AbortSignal,
  ) =>
    (
      await post<Envelope<QueueView>>(
        base + '/' + encodeURIComponent(b) + '/amazon/views',
        { filter, visibility },
        { signal },
      )
    ).data,
  removeView: async (b: string, id: string, signal: AbortSignal) =>
    (
      await post<Envelope<{ id: string }>>(
        base + '/' + encodeURIComponent(b) + '/amazon/views/' + encodeURIComponent(id) + '/delete',
        {},
        { signal },
      )
    ).data,
  playbook: async (
    b: string,
    id: number,
    revision: string,
    version: number,
    recipe: CaseTopic,
    apply: boolean,
    signal: AbortSignal,
  ) =>
    (
      await post<Envelope<PlaybookResult>>(
        thread(b, id) + '/playbook',
        { revision, version, recipe, apply },
        { signal, timeout: 32000 },
      )
    ).data,
  inbound: async (b: string, signal: AbortSignal, marker?: string) =>
    (
      await post<Envelope<InboundHealth>>(
        base + '/' + encodeURIComponent(b) + '/amazon/inbound',
        marker ? { marker } : {},
        { signal, timeout: 32000 },
      )
    ).data,
  memory: (b: string, id: number, signal: AbortSignal) => read<Handoff>(thread(b, id) + '/memory', signal),
  editMemory: async (
    b: string,
    id: number,
    revision: string,
    version: number,
    action: MemoryChange,
    signal: AbortSignal,
  ) =>
    (
      await post<Envelope<Handoff>>(
        thread(b, id) + '/memory',
        { revision, version, ...action },
        { signal, timeout: 32000 },
      )
    ).data,
  policyCases: async (
    b: string,
    id: number,
    revision: string,
    version: number,
    slot: string,
    signal: AbortSignal,
  ) =>
    (
      await post<Envelope<PolicyCase[]>>(
        thread(b, id) + '/memory/policy-cases',
        { revision, version, slot },
        { signal, timeout: 32000 },
      )
    ).data,
  recall: async (
    b: string,
    id: number,
    revision: string,
    version: number,
    language: 'zh' | 'en',
    signal: AbortSignal,
  ) =>
    (
      await post<Envelope<Recall>>(
        thread(b, id) + '/memory/recall',
        { revision, version, language },
        { signal, timeout: 32000 },
      )
    ).data,
  order: async (b: string, id: number, revision: string, signal: AbortSignal) =>
    (
      await post<Envelope<AmazonOrder>>(
        thread(b, id) + '/amazon/order',
        { revision },
        { signal, timeout: 32000 },
      )
    ).data,
  preview: (b: string, id: number, signal: AbortSignal) =>
    read<Pick<SupportChat, 'preview' | 'revision'>>(thread(b, id) + '/preview', signal),
  snippets: (b: string, id: number, signal: AbortSignal) =>
    read<Snippet[]>(thread(b, id) + '/snippets', signal),
  history: (b: string, id: number, params: { before?: number; after?: number }, signal?: AbortSignal) =>
    read<HistoryPage>(thread(b, id) + '/messages', signal, params),
  action: async (
    b: string,
    id: number,
    endpoint: 'claim' | 'status' | 'replies',
    key: string,
    request: { revision: string; text?: string; status?: Status },
  ) =>
    (
      await post<Envelope<Receipt>>(thread(b, id) + '/' + endpoint, request, {
        headers: { 'Idempotency-Key': key },
        timeout: 35000,
      })
    ).data,
  receipt: (b: string, id: number, key: string) =>
    read<Receipt>(thread(b, id) + '/replies/' + encodeURIComponent(key)),
  review: async (b: string, id: number, key: string, confirmed: boolean, messageID: number) =>
    (
      await post<Envelope<Receipt>>(thread(b, id) + '/replies/' + encodeURIComponent(key) + '/reconcile', {
        outcome: confirmed ? 'confirmed' : 'not_created',
        message_id: messageID,
      })
    ).data,
  search: async (b: string, id: number, query: string, signal: AbortSignal) =>
    (await post<Envelope<Article[]>>(thread(b, id) + '/search', { query }, { signal })).data,
  copilot: async (
    b: string,
    id: number,
    payload: {
      revision: string
      mode: CopilotMode
      tone?: CopilotTone
      target_lang?: CopilotLang
      draft?: string
      chunk_id?: string
    },
    signal: AbortSignal,
  ) =>
    (
      await post<Envelope<CopilotResult>>(thread(b, id) + '/copilot', payload, {
        signal,
        timeout: 32000,
      })
    ).data,
  reviewCopilot: async (b: string, id: number, review: DraftReview, signal: AbortSignal) =>
    (
      await post<Envelope<{ current: boolean }>>(thread(b, id) + '/copilot/review', review, {
        signal,
        timeout: 32000,
      })
    ).data,
  source: (b: string, id: number, chunk: string, signal: AbortSignal) =>
    read<Article>(thread(b, id) + '/sources/' + encodeURIComponent(chunk), signal),
}
