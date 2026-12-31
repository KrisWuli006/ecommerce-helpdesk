import { get, post } from '@/utils/request'

export type Filter = 'me' | 'unassigned' | 'all'
export type Status = 'open' | 'resolved'
export interface AmazonStore {
  site: string
  mode: 'demo' | 'inbox' | 'sp-api'
  response_hours: number
  portal?: string
}
export interface AmazonOrder {
  site: string
  mode: 'demo' | 'sp-api'
  number_suffix: string
  fulfilled_by: string
  status: string
  quantity: number
  asins: string[]
  action_state: 'checked' | 'unavailable' | 'off'
  actions: string[]
}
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
export interface SupportChat {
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
export type MemoryTask = 'delivery' | 'packaging' | 'return_fee' | 'replacement' | 'follow_up'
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
}
export interface ConversationPage {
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
export const supportAPI = {
  bindings: (signal?: AbortSignal) => read<Binding[]>(base, signal),
  list: (b: string, scope: Filter, status: Status, page: number, signal?: AbortSignal) =>
    read<ConversationPage>(inbox(b), signal, { scope, status, page }),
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
  source: (b: string, id: number, chunk: string, signal: AbortSignal) =>
    read<Article>(thread(b, id) + '/sources/' + encodeURIComponent(chunk), signal),
}
