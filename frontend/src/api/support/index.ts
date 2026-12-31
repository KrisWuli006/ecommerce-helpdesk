import { get, post } from '@/utils/request'

export type Filter = 'me' | 'unassigned' | 'all'
export type Status = 'open' | 'resolved'
export interface Binding {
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
export interface HistoryPage {
  conversation: SupportChat
  messages: Message[]
  before: number
  after: number
  more: boolean
  pending?: Receipt
}
export interface Article {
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
