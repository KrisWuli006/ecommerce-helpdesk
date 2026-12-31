import { createPreviews } from './previews'
import { computed, ref, onMounted, watch, onBeforeUnmount } from 'vue'
import { useRouter, useRoute, onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import {
  supportAPI as api,
  type Binding,
  type Message,
  type HistoryPage,
  type Filter,
  type Status,
  type SupportChat,
  type Receipt,
} from '@/api/support'
import { confirmDeskAction } from './deskDialog'
import { errorCode, mergePublic, requestID, nextDelay, resetHistoryWindow } from './state'

type Draft = { text: string; revision: string }
export function useInbox() {
  const auth = useAuthStore(),
    route = useRoute(),
    router = useRouter()
  const { locale } = useI18n()
  const t = (zh: string, en: string) => (locale.value.startsWith('zh') ? zh : en)
  const scope = ref<Filter>('me'),
    status = ref<Status>('open')
  const boxes = ref<Binding[]>([]),
    box = ref(''),
    rows = ref<SupportChat[]>([]),
    page = ref(1),
    more = ref(false)
  const current = ref<SupportChat | null>(null),
    messages = ref<Message[]>([]),
    hasEarlier = ref(false)
  const memoryHint = ref<HistoryPage['memory']>()
  const selected = ref(0),
    pending = ref<Receipt | null>(null),
    loading = ref(true),
    opening = ref(false),
    busy = ref(false)
  const listError = ref(''),
    detailError = ref(''),
    actionError = ref(''),
    lastOK = ref(0),
    now = ref(Date.now())
  const lastListOK = ref(0)
  const search = ref(''),
    earlier = ref(false),
    paused = ref(false)
  const uncertain = ref<Record<string, string>>({})
  const drafts = ref<Record<string, Draft>>({})
  const previews = createPreviews(
    api.preview,
    (id, revision, text) => {
      const row = rows.value.find((x) => x.id === id && x.revision === revision)
      if (row && !row.preview && current.value?.id !== id) row.preview = text
    },
    (err) => {
      // Preview enrichment is optional; an access failure is not.
      const { status, code } = errorCode(err)
      if (
        [401, 403, 429].includes(status) ||
        ['BINDING_CONFIG_ERROR', 'AGENT_CREDENTIAL_INVALID', 'NOT_VISIBLE'].includes(code)
      )
        suspend(err)
    },
  )
  const identity = computed(() => auth.user?.id + ':' + auth.effectiveTenantId)
  const binding = computed(() => boxes.value.find((x) => x.id === box.value))
  const key = computed(() => [identity.value, box.value, selected.value].join(':'))
  const draft = computed({
    get: () => drafts.value[key.value]?.text || '',
    set: (value: string) => {
      if (!value) {
        delete drafts.value[key.value]
        return
      }
      if (!current.value?.can_reply && !current.value?.can_draft) return
      drafts.value[key.value] = {
        text: value,
        revision: drafts.value[key.value]?.revision ?? current.value.revision,
      }
    },
  })
  function hasDraft(id: number) {
    return !!drafts.value[[identity.value, box.value, id].join(':')]?.text
  }
  const dirty = computed(() => Object.values(drafts.value).some((x) => !!x.text))
  const stale = computed(() => !!draft.value && drafts.value[key.value]?.revision !== current.value?.revision)
  const hasUnknown = computed(() => !!uncertain.value[key.value])
  const canAct = computed(
    () =>
      !!current.value &&
      !busy.value &&
      !earlier.value &&
      !pending.value &&
      !paused.value &&
      !hasUnknown.value &&
      now.value - lastOK.value < 30000,
  )
  const editable = computed(() => !!current.value?.can_reply || !!current.value?.can_draft)
  const canCopy = computed(
    () =>
      canAct.value &&
      current.value?.can_draft &&
      !stale.value &&
      !!draft.value.trim() &&
      Array.from(draft.value.trim()).length <= 2000,
  )
  const sendable = computed(
    () =>
      canAct.value &&
      !binding.value?.amazon &&
      current.value?.can_reply &&
      !stale.value &&
      draft.value.trim().length > 0 &&
      Array.from(draft.value.trim()).length <= 2000,
  )
  const filtered = computed(() =>
    rows.value.filter((v) =>
      [v.customer, v.assignee, '#' + v.id, v.preview, ...(v.labels || [])]
        .join(' ')
        .toLowerCase()
        .includes(search.value.toLowerCase().trim()),
    ),
  )
  let listAbort: AbortController | undefined,
    detailAbort: AbortController | undefined,
    initAbort: AbortController | undefined
  let timer = 0,
    tick = 0,
    before = 0,
    after = 0,
    lastList = 0,
    lastFull = 0,
    errors = 0
  let alive = true,
    sequence = 0,
    expires = 0
  const message = (e: unknown) => {
    const { code, status } = errorCode(e)
    switch (code) {
      case 'BINDING_CONFIG_ERROR':
        return t('店铺绑定配置不完整，请联系管理员。', 'The inbox binding needs administrator attention.')
      case 'AGENT_CREDENTIAL_INVALID':
        return t('坐席授权已失效，请联系管理员重新授权。', 'The agent credential has expired.')
      case 'NOT_VISIBLE':
        return t('该会话不存在，或你已无权访问。', 'Conversation unavailable or not accessible.')
      case 'CHATWOOT_REJECTED':
        return t('渠道未接受此次操作，草稿已保留。', 'The channel rejected this operation. Draft kept.')
      case 'CONVERSATION_CHANGED':
        return t('会话已更新，请核对后重试。', 'The conversation changed. Review before retrying.')
      case 'MESSAGE_NOT_VERIFIED':
        return t('此消息与原回复不匹配，请核对消息号和发送者。', 'The message does not match this request.')
      case 'ACTION_PENDING':
      case 'IDEMPOTENCY_CONFLICT':
        return t('另有操作正在处理，请先核对。', 'Another action needs verification.')
      case 'ACTION_FORBIDDEN':
        return t('你目前无权执行该操作。', 'This action is not allowed.')
      case 'LEDGER_UNAVAILABLE':
        return t('发送台账不可用，暂时无法确认结果。', 'The operation ledger is unavailable.')
      case 'INVALID_INPUT':
        return t('请检查输入内容。', 'Check the input values.')
    }
    if (status === 429) return t('请求频率过高，正在等待重试。', 'Rate limited. Waiting to retry.')
    return t('暂时无法同步，请检查网络及渠道连接。', 'Unable to sync. Check the channel connection.')
  }
  function resetChat() {
    detailAbort?.abort()
    detailAbort = undefined
    current.value = null
    memoryHint.value = undefined
    pending.value = null
    selected.value = 0
    messages.value = []
    before = after = lastFull = 0
    hasEarlier.value = false
    earlier.value = false
    opening.value = false
    actionError.value = ''
    detailError.value = ''
    lastOK.value = 0
  }
  function resetInbox() {
    previews.clear()
    listAbort?.abort()
    listAbort = undefined
    resetChat()
    rows.value = []
    more.value = false
    page.value = 1
    listError.value = ''
    search.value = ''
    lastList = 0
    lastListOK.value = 0
  }
  function suspend(e: unknown) {
    const { status, code, retry } = errorCode(e)
    if (
      status === 401 ||
      status === 403 ||
      status === 404 ||
      ['BINDING_CONFIG_ERROR', 'AGENT_CREDENTIAL_INVALID'].includes(code)
    ) {
      resetInbox()
      drafts.value = {}
      uncertain.value = {}
      listError.value = message(e)
      loading.value = false
      paused.value = true
      if (code === 'AGENT_CREDENTIAL_INVALID' || code === 'BINDING_CONFIG_ERROR') {
        boxes.value = []
        box.value = ''
      }
      return true
    }
    errors++
    expires = Date.now() + nextDelay(errors, retry)
    return false
  }
  function navigate(id = 0, replace = false) {
    if (!binding.value) return
    const path = '/platform/support/' + box.value + (id ? '/' + id : '')
    if (route.path !== path) void router[replace ? 'replace' : 'push'](path)
  }
  function reviewDraft() {
    if (drafts.value[key.value] && current.value) drafts.value[key.value]!.revision = current.value.revision
  }
  function preview(c: SupportChat) {
    const row = rows.value.find((x) => x.id === c.id)
    if (row) Object.assign(row, c, { preview: messages.value.at(-1)?.content || c.preview })
  }
  async function fetchRows(append = false, quiet = false) {
    if (!binding.value || !alive || paused.value) return
    if (quiet && listAbort) return
    listAbort?.abort()
    const ctrl = new AbortController()
    listAbort = ctrl
    if (!quiet) loading.value = true
    const p = append ? page.value + 1 : 1
    try {
      const r = await api.list(box.value, scope.value, status.value, p, ctrl.signal)
      if (!alive || ctrl.signal.aborted) return
      const next = r.conversations
      if (append || (quiet && page.value > 1)) {
        const merged = new Map(
          (append ? [...rows.value, ...next] : [...next, ...rows.value]).map((x) => [x.id, x]),
        )
        if (!append) for (const x of next) merged.set(x.id, x)
        rows.value = [...merged.values()]
      } else rows.value = next
      if (!quiet || page.value === 1) {
        page.value = p
        more.value = r.more
      }
      lastList = Date.now()
      lastListOK.value = lastList
      listError.value = ''
      if (!selected.value) errors = 0
      if (current.value) preview(current.value)
      if (!document.hidden) previews.update(box.value, rows.value, selected.value)
    } catch (e) {
      if (!ctrl.signal.aborted && !suspend(e)) listError.value = message(e)
    } finally {
      if (listAbort === ctrl) {
        loading.value = false
        listAbort = undefined
      }
    }
  }
  async function reload(kind: 'open' | 'tick' | 'older' | 'refresh' = 'refresh'): Promise<void> {
    if (!selected.value || !binding.value || !alive || paused.value) return
    if (kind === 'tick' && (detailAbort || busy.value)) return
    const id = selected.value,
      k = key.value
    detailAbort?.abort()
    const ctrl = new AbortController()
    detailAbort = ctrl
    const older = kind === 'older'
    earlier.value = older
    if (kind === 'open') opening.value = true
    const fresh = !older && (!after || kind !== 'tick' || Date.now() - lastFull > 60000)
    try {
      let cursor = after,
        pass = 0,
        backlog = false
      do {
        const h = await api.history(
          box.value,
          id,
          older ? { before } : fresh ? {} : { after: cursor },
          ctrl.signal,
        )
        if (!alive || ctrl.signal.aborted || key.value !== k) return
        if (h.conversation.id !== id) throw Error('scope mismatch')
        const tailChanged = older && h.conversation.revision !== current.value?.revision
        if (fresh || current.value?.revision !== h.conversation.revision) memoryHint.value = h.memory
        current.value = h.conversation
        pending.value = h.pending ?? null
        if (pending.value) delete uncertain.value[k]
        const refreshAll = fresh && resetHistoryWindow(before, after, h)
        messages.value = mergePublic(refreshAll ? [] : messages.value, h.messages, fresh ? h.before : 0)
        if (older || refreshAll || !before) {
          hasEarlier.value = h.more
          before = h.before
        }
        // A new owner, message or status can arrive while the agent is
        // paging backwards. Never enable a draft on a not-yet-visible tail.
        if (tailChanged) {
          lastOK.value = 0
          return await reload('refresh')
        }
        if (!older) {
          after = fresh ? h.after : Math.max(after, h.after)
          if (fresh) lastFull = Date.now()
        }
        backlog = !older && !fresh && h.more && h.after > cursor
        cursor = h.after
      } while (backlog && ++pass < 3)
      if (!older) {
        detailError.value = backlog ? t('正在补齐消息…', 'Catching up…') : ''
        lastOK.value = backlog ? 0 : Date.now()
        now.value = Date.now()
        errors = 0
      }
      if (current.value) preview(current.value)
    } catch (e) {
      if (ctrl.signal.aborted || key.value !== k) return
      if (!suspend(e)) {
        detailError.value = message(e)
        lastOK.value = 0
      }
    } finally {
      if (detailAbort === ctrl) {
        opening.value = false
        earlier.value = false
        detailAbort = undefined
      }
    }
  }
  async function selectRoute() {
    const b = String(route.params.binding || '')
    const destination = b || boxes.value[0]?.id || ''
    const id = Number(route.params.conversation || 0)
    const same = b === box.value
    if (!same || !b) {
      if (box.value && destination !== box.value) drafts.value = {}
      resetInbox()
      box.value = destination
      scope.value = 'me'
      status.value = 'open'
    } else resetChat()
    if (!binding.value || !Number.isSafeInteger(id) || id < 0) {
      listError.value = t('当前空间无此收件箱或会话。', 'Inbox or conversation not found.')
      loading.value = false
      return
    }
    const n = ++sequence
    paused.value = false
    if (id) {
      selected.value = id
      await reload('open')
      if (n !== sequence || paused.value || !alive) return
      if (current.value) {
        const c = current.value
        if (c.status === 'open' || c.status === 'resolved') status.value = c.status
        if (scope.value !== 'all' && !(scope.value === 'me' ? c.mine : c.unassigned))
          scope.value = c.unassigned ? 'unassigned' : 'all'
      }
    }
    if (!same || !rows.value.length || (id && !rows.value.some((x) => x.id === id))) {
      await fetchRows()
      if (n !== sequence || paused.value || !alive) return
    }
    if (!id && alive && !listError.value && (!same || !b))
      navigate(window.innerWidth > 970 ? rows.value[0]?.id || 0 : 0, true)
  }
  async function boot() {
    sequence++
    initAbort?.abort()
    resetInbox()
    boxes.value = []
    box.value = ''
    loading.value = true
    paused.value = false
    expires = 0
    errors = 0
    const ctrl = new AbortController()
    initAbort = ctrl
    try {
      const data = await api.bindings(ctrl.signal)
      if (!alive || ctrl.signal.aborted) return
      boxes.value = data
      if (data.length) await selectRoute()
    } catch (e) {
      if (!ctrl.signal.aborted) {
        listError.value = message(e)
        paused.value = true
      }
    } finally {
      if (initAbort === ctrl) {
        initAbort = undefined
        loading.value = false
      }
    }
  }
  function changeBox(b: string) {
    if (b === box.value || busy.value) return
    void router.push('/platform/support/' + b)
  }
  // History navigation can also switch stores. Guard it just like the
  // store picker, and never discard the result of an in-flight submission.
  onBeforeRouteUpdate((to) => {
    if (busy.value) return false
    const next = String(to.params.binding || boxes.value[0]?.id || '')
    if (next === box.value || !dirty.value) return true
    return confirmDeskAction(
      t('切换店铺？', 'Switch inbox?'),
      t('切换后会清除当前店铺尚未发送的草稿。', 'Unsent drafts in the current inbox will be discarded.'),
      t('清空并切换', 'Discard and switch'),
      t('取消', 'Cancel'),
    )
  })
  async function filter(next: Filter, s: Status) {
    if (busy.value) return
    ++sequence
    resetInbox()
    scope.value = next
    status.value = s
    paused.value = false
    const id = route.params.conversation
    if (id) navigate(0, true)
    else {
      await fetchRows()
      schedule()
    }
  }
  function schedule() {
    clearTimeout(timer)
    if (!alive || document.hidden || paused.value) return
    timer = window.setTimeout(
      async () => {
        if (!alive || document.hidden || paused.value) return
        if (!busy.value && Date.now() >= expires) {
          if (Date.now() - lastList >= 15000) await fetchRows(false, true)
          if (Date.now() >= expires) await reload('tick')
        }
        schedule()
      },
      Math.max(5000, expires - Date.now()),
    )
  }
  async function refresh() {
    if (paused.value || !boxes.value.length) {
      await boot()
      schedule()
      return
    }
    if (expires > Date.now()) {
      schedule()
      return
    }
    await fetchRows(false, true)
    if (!paused.value && expires <= Date.now()) await reload()
    schedule()
  }
  function visibility() {
    if (document.hidden) {
      previews.clear()
      clearTimeout(timer)
      detailAbort?.abort()
      listAbort?.abort()
      lastOK.value = 0
    } else void refresh()
  }
  async function submit(kind: 'claim' | 'status' | 'replies') {
    const chat = current.value
    if (!chat || !canAct.value || (kind === 'replies' && !sendable.value)) return
    const op = requestID(),
      k = key.value,
      b = box.value,
      id = chat.id
    const changing = kind === 'status'
    if (kind === 'claim' && !chat.can_claim) return
    if (changing && !chat.can_change_status) return
    const args = {
      revision: chat.revision,
      ...(kind === 'replies'
        ? { text: draft.value.trim() }
        : changing
          ? { status: chat.status === 'open' ? ('resolved' as const) : ('open' as const) }
          : {}),
    }
    busy.value = true
    actionError.value = ''
    detailAbort?.abort()
    try {
      const r = await api.action(b, id, kind, op, args)
      if (k !== key.value || !alive) return
      if (r.state === 'accepted') {
        if (kind === 'replies') delete drafts.value[k]
        if (kind === 'claim') {
          scope.value = 'me'
          rows.value = []
          page.value = 1
          search.value = ''
        }
        if (changing) {
          status.value = chat.status === 'open' ? 'resolved' : 'open'
          rows.value = []
          page.value = 1
          search.value = ''
        }
      } else pending.value = r
    } catch (e) {
      if (!alive || k !== key.value) return
      const err = errorCode(e)
      if (
        [404, 401].includes(err.status) ||
        (err.status === 403 && err.code !== 'ACTION_FORBIDDEN') ||
        ['BINDING_CONFIG_ERROR', 'AGENT_CREDENTIAL_INVALID'].includes(err.code)
      ) {
        suspend(e)
        return
      }
      if (err.status === 429) {
        expires = Date.now() + nextDelay(1, err.retry)
        lastOK.value = 0
      }
      if (!err.status || err.status >= 500) uncertain.value[k] = op
      actionError.value = message(e)
    } finally {
      busy.value = false
      if (k === key.value && alive && !paused.value && Date.now() >= expires) {
        await reload()
        await fetchRows(false, true)
      }
    }
  }
  async function checkOutcome() {
    const k = key.value,
      op = uncertain.value[k]
    if (!op || !current.value || busy.value) return
    busy.value = true
    try {
      const r = await api.receipt(box.value, current.value.id, op)
      if (key.value !== k || !alive) return
      if (r.state === 'accepted' && r.kind === 'reply') delete drafts.value[k]
      delete uncertain.value[k]
      actionError.value = ''
    } catch (e) {
      if (key.value !== k || !alive) return
      if (errorCode(e).status === 404) {
        // A valid read following a missing receipt allows a human to recheck the
        // conversation. A second operation still has to pass the revision lock.
        await reload()
        if (key.value === k && lastOK.value && !pending.value) {
          delete uncertain.value[k]
          if (draft.value) drafts.value[k]!.revision = ''
        }
      } else actionError.value = message(e)
    } finally {
      busy.value = false
      if (alive && k === key.value) await reload()
    }
  }
  async function reconcile(confirmed: boolean, messageID: number) {
    if (!pending.value || pending.value.state !== 'unknown' || busy.value) return
    const k = key.value,
      kind = pending.value.kind
    busy.value = true
    actionError.value = ''
    try {
      const r = await api.review(box.value, selected.value, pending.value.request_id, confirmed, messageID)
      if (alive && key.value === k) {
        pending.value = null
        if (r.state === 'accepted' && kind === 'reply') delete drafts.value[k]
      }
    } catch (e) {
      if (key.value === k) actionError.value = message(e)
    } finally {
      busy.value = false
      if (alive && key.value === k) await reload()
    }
  }
  function leave() {
    if (busy.value) return false
    if (!dirty.value) return true
    return confirmDeskAction(
      t('离开客服会话？', 'Leave the inbox?'),
      t('还有未发送的草稿。离开后这些内容将不再保留。', 'Unsent drafts will be discarded.'),
      t('离开并清空', 'Discard and leave'),
      t('继续编辑', 'Keep editing'),
    )
  }
  onBeforeRouteLeave(leave)
  function warn(e: BeforeUnloadEvent) {
    if (dirty.value || busy.value) {
      e.preventDefault()
      e.returnValue = true
    }
  }
  watch(
    identity,
    () => {
      drafts.value = {}
      uncertain.value = {}
      void boot().then(schedule)
    },
    { flush: 'sync' },
  )
  watch(
    () => route.path,
    () => {
      if (route.name === 'supportInbox' && boxes.value.length) void selectRoute().then(schedule)
    },
  )
  onMounted(() => {
    void boot().then(schedule)
    tick = window.setInterval(() => (now.value = Date.now()), 5000)
    document.addEventListener('visibilitychange', visibility)
    window.addEventListener('beforeunload', warn)
  })
  onBeforeUnmount(() => {
    alive = false
    previews.clear()
    sequence++
    initAbort?.abort()
    detailAbort?.abort()
    listAbort?.abort()
    clearTimeout(timer)
    clearInterval(tick)
    drafts.value = {}
    document.removeEventListener('visibilitychange', visibility)
    window.removeEventListener('beforeunload', warn)
  })
  return {
    t,
    scope,
    status,
    boxes,
    box,
    binding,
    rows,
    filtered,
    search,
    more,
    selected,
    current,
    messages,
    pending,
    canAct,
    loading,
    opening,
    busy,
    listError,
    detailError,
    actionError,
    lastOK,
    lastListOK,
    now,
    hasDraft,
    hasEarlier,
    earlier,
    stale,
    hasUnknown,
    key,
    sendable,
    memoryHint,
    editable,
    canCopy,
    draft,
    navigate,
    fetchRows,
    reload,
    filter,
    refresh,
    submit,
    changeBox,
    reviewDraft,
    checkOutcome,
    reconcile,
  }
}
