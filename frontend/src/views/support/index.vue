<script setup lang="ts">
import './support.css'
import { computed, ref, watch, nextTick, onMounted, onBeforeUnmount } from 'vue'
import { useCommandPaletteStore } from '@/stores/commandPalette'
import { useUIStore } from '@/stores/ui'
import { useInbox } from './useInbox'
import { formatTime, avatarColor, insertText } from './state'
import KnowledgePanel from './KnowledgePanel.vue'
import AmazonOrderCard from './AmazonOrderCard.vue'
import CaseMemory from './CaseMemory.vue'
import type { MemoryItem, Recall, Handoff } from '@/api/support'
import InboxRail from './InboxRail.vue'
import ThreadMessage from './ThreadMessage.vue'
import PanelResizeHandle from '@/components/PanelResizeHandle.vue'
import QuickReplies from './QuickReplies.vue'
import CopilotAssist from './CopilotAssist.vue'
import WorkflowMacros from './WorkflowMacros.vue'
import { deskKey, isWaiting, waitingLabel } from './inboxTools'
import { confirmDeskAction } from './deskDialog'

const desk = useInbox()
const {
  t,
  now,
  binding,
  selected,
  current,
  messages,
  pending,
  canAct,
  opening,
  busy,
  detailError,
  actionError,
  lastOK,
  hasEarlier,
  earlier,
  stale,
  hasUnknown,
  key,
  editable,
  memoryHint,
  canCopy,
  sendable,
  draft,
} = desk
const handoff = ref<InstanceType<typeof CaseMemory>>()
function syncHint(m: Handoff) {
  const pending = m.tasks.filter((x) => x.state !== 'done').length
  memoryHint.value =
    pending || m.topic || m.evidence.length || m.order
      ? { topic: m.topic, pending, sources: m.evidence.length, has_check: !!m.order }
      : undefined
}
async function resumeKnowledge(data: Recall) {
  const origin = key.value
  panel.value = 'source'
  await nextTick()
  if (origin === key.value) tools.value?.resume(data)
}
async function reopenSource(item: MemoryItem) {
  const origin = key.value
  panel.value = 'source'
  await nextTick()
  if (origin === key.value) void tools.value?.reopen(item)
}
async function copyDraft() {
  if (!binding.value?.amazon || !canCopy.value) return
  const origin = key.value
  const revision = current.value?.revision
  try {
    await navigator.clipboard.writeText(draft.value.trim())
    if (origin === key.value && current.value?.revision === revision)
      notice(t('已复制草稿，尚未发给买家。', 'Draft copied. Nothing sent to the buyer.'))
  } catch {
    if (origin === key.value) {
      input.value?.select()
      notice(t('未获剪贴板权限，请手动复制已选文字。', 'Clipboard unavailable. Copy the selection manually.'))
    }
  }
}
const rail = ref<InstanceType<typeof InboxRail> | null>(null)
const shortcuts = ref(false)
const shortcutsList = computed(() => [
  ['/', t('筛选已加载的会话', 'Filter loaded conversations')],
  ['J / K', t('下一条 / 上一条会话', 'Next / previous conversation')],
  ['R', t('聚焦回复框', 'Focus reply editor')],
  ['B', t('打开本店知识', 'Open knowledge panel')],
  ['/', t('在回复框行首打开常用语', 'Quick replies at start of a line')],
  ['Esc', t('关闭当前浮层', 'Close current popup')],
  ['?', t('查看快捷键', 'Keyboard shortcuts')],
])
const ui = useUIStore()
const commandPalette = useCommandPaletteStore()
const tools = ref<InstanceType<typeof KnowledgePanel> | null>(null)
const copilot = ref<InstanceType<typeof CopilotAssist> | null>(null)
const panel = ref<'source' | 'info' | ''>('')
const navOpen = ref(false)
const actionDialog = ref<{
  kind: 'claim' | 'status'
  key: string
  revision: string
  title: string
  detail: string
  label: string
} | null>(null)
function requestAction(kind: 'claim' | 'status') {
  const chat = current.value
  if (!chat || !canAct.value) return
  const claim = kind === 'claim'
  const resolve = chat.status === 'open'
  actionDialog.value = {
    kind,
    key: key.value,
    revision: chat.revision,
    title: claim
      ? t('接手这条会话？', 'Claim this conversation?')
      : resolve
        ? t('将会话标为已解决？', 'Resolve this conversation?')
        : t('重新打开会话？', 'Reopen this conversation?'),
    detail:
      binding.value?.amazon && !claim
        ? t(
            '仅改变内部处理状态，不会向亚马逊或买家发送回复。',
            'This only updates your internal queue. No reply goes to Amazon or the buyer.',
          )
        : claim
          ? t(
              '接手后，会话将移到「我的」，由你负责回复。',
              'Move this conversation to Mine and assign it to you.',
            )
          : resolve
            ? t(
                '会话将移到「已解决」。未发草稿不会发送，重开后可继续处理。',
                'Move to Resolved without sending a draft. You can reopen it later.',
              )
            : t('会话将回到「处理中」，可继续回复。', 'Move back to Open so you can continue replying.'),
    label: claim ? t('接手', 'Claim') : resolve ? t('标为已解决', 'Resolve') : t('重新打开', 'Reopen'),
  }
}
async function acceptAction() {
  const action = actionDialog.value
  if (!action || !canAct.value) return
  actionDialog.value = null
  if (action.key !== key.value || action.revision !== current.value?.revision) {
    notice(t('会话已更新，请重新核对。', 'Conversation changed. Review it again.'))
    return
  }
  await desk.submit(action.kind)
}
let panelTrigger: HTMLElement | null = null
function toggleNavigation() {
  navOpen.value = !navOpen.value
  if (navOpen.value && ui.sidebarCollapsed) ui.expandSidebar()
}
const snippetMenu = ref(false),
  confirmID = ref(''),
  banner = ref(''),
  reviewing = ref(false)
const timeline = ref<HTMLElement>(),
  input = ref<HTMLTextAreaElement>()
const moreBelow = ref(false)
const end = ref(0),
  start = ref(0)
const stage = ref<HTMLElement>(),
  single = ref(false),
  floating = ref(false)
let observer: ResizeObserver | undefined
let noteTimer = 0
const recent = computed(
  () =>
    messages.value
      .slice()
      .reverse()
      .find((m) => m.side === 'in' && m.content)?.content || '',
)
const quickQueries = computed(() => {
  const q = recent.value
  const topics = [
    [/尺码|衣长|码数|胸围|防风|size/i, t('尺码与版型', 'Size guide')],
    [/运费|邮费|寄回|freight|return shipping|postage/i, t('退换运费', 'Return shipping')],
    [/换货|退货|试穿|退换|return|exchange/i, t('换货条件', 'Exchange rules')],
    [/物流|配送|时效|包裹|shipping/i, t('物流配送', 'Shipping')],
    [/发票|开票|invoice/i, t('开票流程', 'Invoices')],
    [/台灯|灯罩|包装|lamp/i, t('灯具包装', 'Packaging')],
    [/防水|防雨|小雨|洗护|wash/i, t('洗护说明', 'Care instructions')],
  ] as const
  return topics
    .filter(([re]) => re.test(q))
    .map(([, name]) => name)
    .slice(0, 3)
})
async function prepareQuery(text: string) {
  const origin = key.value
  panel.value = 'source'
  await nextTick()
  if (origin === key.value) tools.value?.prepare(text)
}
async function quickSearch(text: string) {
  const origin = key.value
  panel.value = 'source'
  await nextTick()
  if (origin === key.value) tools.value?.lookup(text)
}
const chars = computed(() => Array.from(draft.value).length)
const readonly = computed(() => {
  if (!current.value) return ''
  if (current.value.status === 'resolved')
    return t('会话已解决，重新打开后才能回复。', 'Resolved conversation.')
  if (current.value.unassigned) return t('尚未分配，接手后才能回复。', 'Unassigned. Claim to reply.')
  if (!current.value.mine) return t('由其他客服负责，当前仅可查看。', 'Another agent owns this conversation.')
  if (binding.value?.amazon)
    return t('当前坐席仅可查看，请由有权限的负责人核对。', 'An authorized owner must review this email.')
  if (!binding.value?.reply) return t('当前收件箱仅供查看，未启用回复。', 'Read-only inbox.')
  return t('该渠道当前不允许回复。', 'Replies unavailable for this channel.')
})
const label = (s: string) => (s === 'WebWidget' ? t('网站聊天', 'Web chat') : s || t('在线咨询', 'Chat'))
function who(name: string) {
  return name || t('网站访客', 'Visitor')
}
function initials(name: string) {
  return Array.from(who(name))[0]?.toUpperCase()
}
function when(time: number) {
  return formatTime(time)
}
function scrollState() {
  const el = timeline.value
  moreBelow.value = !!el && el.scrollHeight - el.scrollTop - el.clientHeight > 96
}
function bottom() {
  if (timeline.value) timeline.value.scrollTop = timeline.value.scrollHeight
  moreBelow.value = false
}
async function history() {
  const el = timeline.value
  if (!el || earlier.value) return
  const old = el.scrollHeight,
    top = el.scrollTop
  await desk.reload('older')
  await nextTick()
  if (timeline.value === el) el.scrollTop = el.scrollHeight - old + top
}
function notice(text: string) {
  banner.value = text
  clearTimeout(noteTimer)
  noteTimer = window.setTimeout(() => (banner.value = ''), 2400)
}
function remember() {
  start.value = input.value?.selectionStart ?? draft.value.length
  end.value = input.value?.selectionEnd ?? draft.value.length
}
function insert(part: string) {
  if (!editable.value || !canAct.value) return
  const value = insertText(draft.value, start.value, end.value, part)
  if (!value) {
    notice(t('超出 2000 字，请缩短摘录', 'Shorten the excerpt to fit.'))
    return
  }
  draft.value = value.value
  snippetMenu.value = false
  panel.value = ''
  nextTick(() => {
    input.value?.focus()
    input.value?.setSelectionRange(value.cursor, value.cursor)
    remember()
  })
  notice(t('已放入回复框，尚未发送。', 'Inserted. Not sent.'))
}
function applyCopilotDraft(text: string) {
  if (!editable.value || !canAct.value) return
  draft.value = text
  notice(t('已复核并填入回复框，尚未发送。', 'Checked and inserted. Nothing sent.'))
  nextTick(() => {
    input.value?.focus()
    const pos = draft.value.length
    input.value?.setSelectionRange(pos, pos)
    remember()
  })
}
async function openCitedSource(chunkId: string) {
  const origin = key.value
  panel.value = 'source'
  await nextTick()
  if (origin === key.value) void tools.value?.openDirect(chunkId)
}
function draftFromSource(chunkId: string) {
  if (!editable.value || !canAct.value) return
  void copilot.value?.generateFromSource(chunkId)
}
async function draftFromWorkflow() {
  if (!editable.value || !canAct.value) return
  await desk.reload()
  await nextTick()
  if (editable.value && canAct.value) void copilot.value?.run('draft')
}
function openPanel(p: 'source' | 'info') {
  snippetMenu.value = false
  panel.value = panel.value === p ? '' : p
}
async function send() {
  if (!sendable.value) return
  const id = key.value
  await desk.submit('replies')
  if (id === key.value) {
    await nextTick()
    bottom()
  }
}
function closePhrases() {
  snippetMenu.value = false
  input.value?.focus()
}
function recheckConversation() {
  snippetMenu.value = false
  void desk.reload()
}
function openPhrases() {
  if (!editable.value || !canAct.value) return
  snippetMenu.value = !snippetMenu.value
}
function inputKey(e: KeyboardEvent) {
  if (e.key !== '/' || e.ctrlKey || e.altKey || e.metaKey || e.isComposing || e.keyCode === 229 || e.repeat)
    return
  const target = input.value
  if (!target || target.selectionStart !== target.selectionEnd || !canAct.value) return
  if (target.selectionStart > 0 && target.value.charAt(target.selectionStart - 1) !== '\n') return
  e.preventDefault()
  remember()
  openPhrases()
}
function dismiss(e: KeyboardEvent) {
  if (actionDialog.value || shortcuts.value || ui.showSettingsModal || commandPalette.open) return
  const target = e.target instanceof Element ? e.target : null
  if (
    target?.closest('[role="dialog"]:not(.wk-phrases), .t-dialog, .t-popup, .t-select') ||
    document.querySelector('.t-dialog__wrap:not([style*="display: none"]) .t-dialog[aria-modal="true"]')
  )
    return
  const editing = !!target?.closest('input,textarea,select,[contenteditable]')
  const action = deskKey(e, editing)
  if (!action) return
  if (action === 'search' && single.value && selected.value) {
    e.preventDefault()
    desk.navigate()
    return
  }
  if (action === 'escape') {
    if (navOpen.value) navOpen.value = false
    else if (snippetMenu.value) snippetMenu.value = false
    else if (reviewing.value) reviewing.value = false
    else if (panel.value === 'source' && tools.value) tools.value.back()
    else if (panel.value) panel.value = ''
    else if (target === input.value) input.value?.blur()
    return
  }
  if (navOpen.value || snippetMenu.value || busy.value || (panel.value && floating.value)) return
  if (action === 'search') {
    e.preventDefault()
    rail.value?.focus()
  } else if (action === 'next') rail.value?.move(1)
  else if (action === 'previous') rail.value?.move(-1)
  else if (action === 'reply') input.value?.focus()
  else if (action === 'knowledge' && current.value && binding.value?.knowledge) openPanel('source')
  else if (action === 'help') shortcuts.value = true
}
function dismissMenu(e: Event) {
  if (!(e.target as HTMLElement).closest('.wk-snippets')) snippetMenu.value = false
}
async function confirm(yes: boolean) {
  const request = pending.value?.request_id
  if (
    !yes &&
    !(await confirmDeskAction(
      t('确认未提交？', 'Confirm not sent?'),
      t(
        '仅在渠道后台确认没有创建记录后解除锁定。此操作不会重发。',
        'Only unlock after checking the original channel. This will not resend.',
      ),
      t('确认解除', 'Unlock'),
      t('取消', 'Cancel'),
    ))
  )
    return
  if (!request || request !== pending.value?.request_id) return
  await desk.reconcile(yes, yes ? Number(confirmID.value || 0) : 0)
  if (!pending.value) reviewing.value = false
}
const panelWidth = ref(356)
const maxPanelWidth = ref(450)
let initialWidth = 0
function resizePanel(delta: number) {
  panelWidth.value = Math.min(maxPanelWidth.value, Math.max(312, Math.round(initialWidth - delta)))
}
function checkWidth() {
  const width = stage.value?.clientWidth || window.innerWidth
  const railWidth = stage.value?.querySelector('.wk-inboxes')?.clientWidth || 294
  maxPanelWidth.value = Math.max(312, Math.min(560, width - railWidth - 426))
  single.value = width < 742
  floating.value = width < 1020
  if (window.innerWidth >= 1010) navOpen.value = false
}
watch(
  () => current.value?.revision,
  () => {
    snippetMenu.value = false
  },
)
watch(key, () => {
  actionDialog.value = null
  panelTrigger = null
  navOpen.value = false
  panel.value = ''
  snippetMenu.value = false
  reviewing.value = false
  confirmID.value = ''
  banner.value = ''
  end.value = start.value = draft.value.length
  moreBelow.value = false
})
watch(
  () => messages.value.at(-1)?.id,
  async (next, prev) => {
    const keep = !moreBelow.value || !prev
    if (next !== prev && keep) {
      await nextTick()
      bottom()
    }
  },
)
watch(
  () => current.value?.id,
  async () => {
    await nextTick()
    bottom()
  },
)
watch(panel, async (next, prev) => {
  if (next && !prev && document.activeElement instanceof HTMLElement) panelTrigger = document.activeElement
  if (!next && panelTrigger) {
    const trigger = panelTrigger
    panelTrigger = null
    await nextTick()
    if (trigger.isConnected && document.activeElement !== input.value) trigger.focus({ preventScroll: true })
  }
  if (!moreBelow.value) {
    await nextTick()
    bottom()
  }
})
onMounted(() => {
  observer = new ResizeObserver(checkWidth)
  if (stage.value) observer.observe(stage.value)
  checkWidth()
  window.addEventListener('keydown', dismiss)
  document.addEventListener('pointerdown', dismissMenu)
})
onBeforeUnmount(() => {
  observer?.disconnect()
  window.removeEventListener('keydown', dismiss)
  document.removeEventListener('pointerdown', dismissMenu)
  clearTimeout(noteTimer)
})
</script>

<template>
  <section
    class="wk-support"
    ref="stage"
    :class="{ single, 'nav-open': navOpen, detail: !!selected, 'has-side': !!panel, 'float-side': floating }"
    :aria-label="t('客服会话', 'Support inbox')"
  >
    <button
      v-if="navOpen"
      class="wk-nav-shade"
      :aria-label="t('关闭导航', 'Close navigation')"
      @click="toggleNavigation"
    ></button>
    <InboxRail ref="rail" :desk="desk" @navigation="toggleNavigation" @help="shortcuts = true" />
    <section class="wk-thread" :aria-label="t('公开消息', 'Public messages')">
      <div class="wk-row wk-head" v-if="current || selected">
        <button class="wk-icon wk-back" :aria-label="t('返回列表', 'Back to list')" @click="desk.navigate()">
          <t-icon name="arrow-left" />
        </button>
        <span v-if="opening && !current" class="wk-fine">{{ t('同步会话…', 'Loading conversation…') }}</span>
        <template v-if="current">
          <button class="wk-person" @click="openPanel('info')">
            <span :class="['wk-avatar', avatarColor(current.customer)]">{{
              initials(current.customer)
            }}</span>
            <span class="wk-person-text"
              ><span class="wk-row"
                ><strong class="wk-cut">{{ who(current.customer) }}</strong
                ><small class="wk-head-id">#{{ current.id }}</small></span
              >
              <span class="wk-row wk-head-sub"
                ><span class="wk-channel-badge" :class="{ amazon: !!binding?.amazon }">{{
                  binding?.amazon ? `Amazon · ${binding.amazon.site}` : label(current.channel)
                }}</span
                ><small class="wk-cut">{{ binding?.name }}</small></span
              ></span
            >
          </button>
          <div class="wk-row push wk-head-actions">
            <span v-if="isWaiting(current)" class="wk-thread-wait"
              ><t-icon name="time" size="14px" />{{ t('等待 ', 'Waiting ')
              }}{{ waitingLabel(current.waiting_since, now, t('zh', 'en') === 'zh') }}</span
            >
            <button
              class="wk-btn wk-memory-button"
              :aria-label="t('交接记忆', 'Case memory')"
              :title="t('交接记忆', 'Case memory')"
              @click="handoff?.show()"
            >
              <t-icon name="tree-square-dot" /><span>{{ t('交接记忆', 'Memory') }}</span>
            </button>
            <button
              v-if="binding?.knowledge"
              class="wk-btn accent"
              :aria-label="t('查知识库', 'Knowledge')"
              :aria-pressed="panel === 'source'"
              @click="openPanel('source')"
            >
              <t-icon name="book-open" /><span>{{ t('查知识库', 'Knowledge') }}</span>
            </button>
            <button
              v-if="current.can_claim"
              class="wk-btn"
              :disabled="!canAct"
              @click="requestAction('claim')"
            >
              {{ t('接手', 'Claim') }}
            </button>
            <button
              v-if="current.can_change_status"
              class="wk-btn wk-resolve"
              :disabled="!canAct"
              @click="requestAction('status')"
            >
              <t-icon :name="current.status === 'open' ? 'check-circle' : 'rollback'" />{{
                current.status === 'open' ? t('解决', 'Resolve') : t('重开', 'Reopen')
              }}
            </button>
            <button class="wk-icon" @click="openPanel('info')" :aria-label="t('会话资料', 'Details')">
              <t-icon name="user" />
            </button>
          </div>
        </template>
      </div>
      <div v-if="detailError" class="wk-alert" role="alert">
        {{ detailError }} <button @click="desk.refresh" class="wk-link">{{ t('重试', 'Retry') }}</button>
      </div>
      <div v-if="!current" class="wk-nothing wk-fill">
        <t-loading v-if="opening" size="medium" />
        <template v-else
          ><div class="wk-badge"><t-icon name="chat-bubble" size="28px" /></div>
          <strong>{{ t('客服工作区', 'Support workspace') }}</strong>
          <span>{{
            binding
              ? t('选择会话，查看客户消息与知识依据。', 'Select a conversation to get started.')
              : t(
                  '管理员可在服务端配置收件箱及坐席。',
                  'An administrator can configure inboxes and agents on the server.',
                )
          }}</span>
          <button class="wk-btn" v-if="selected" @click="desk.navigate()">
            {{ t('返回列表', 'Back to list') }}
          </button>
        </template>
      </div>
      <template v-else>
        <CaseMemory
          v-if="binding"
          ref="handoff"
          :key="key"
          :box="binding"
          :chat="current"
          :can-act="canAct"
          @navigate="desk.navigate($event)"
          @sync="syncHint"
          @refresh="desk.reload()"
          @resume="resumeKnowledge"
          @source="reopenSource"
          @lookup="prepareQuery('')"
          @notice="notice"
        />
        <AmazonOrderCard
          v-if="binding?.amazon"
          :key="'order:' + key"
          :store="binding.amazon"
          :binding="binding.id"
          :conversation="current.id"
          :revision="current.revision"
          :enabled="canAct"
          :can-review="!!current.can_draft"
          @refresh="desk.reload()"
        />
        <div class="wk-timeline" ref="timeline" role="log" @scroll.passive="scrollState" :key="key">
          <button class="wk-load" v-if="hasEarlier" :disabled="earlier" @click="history">
            {{ earlier ? t('加载中', 'Loading') : t('查看更早消息', 'Load earlier messages') }}
          </button>
          <div class="wk-privacy">
            <span>{{ t('会话', 'Conversation') }} #{{ current.id }}</span
            ><i></i><t-icon name="lock-on" size="14px" />{{ t('仅公开消息', 'Public messages only') }}
            <button v-if="memoryHint" class="wk-memory-hint" @click="handoff?.show()">
              <t-icon name="tree-round-dot" />{{ t('继续上次处理', 'Resume handoff') }}
              <template v-if="memoryHint.pending">
                · {{ memoryHint.pending }} {{ t('项待办', 'pending') }}</template
              >
              <template v-else-if="memoryHint.sources">
                · {{ memoryHint.sources }} {{ t('条依据', 'sources') }}</template
              >
            </button>
          </div>
          <ThreadMessage
            v-for="m in messages"
            :key="m.id"
            :message="m"
            :customer="who(current.customer)"
            :knowledge="!!binding?.knowledge"
            :show-id="pending?.state === 'unknown'"
            @prepare="prepareQuery"
            @draft="copilot?.run('draft')"
            @notice="notice"
          />
          <div v-if="messages.length === 0" class="wk-nothing">
            {{ t('暂无公开文字消息', 'No public text messages') }}
          </div>
        </div>
        <button class="wk-skip" v-if="moreBelow" @click="bottom">
          <t-icon name="arrow-down" />{{ t('最新消息', 'Newest') }}
        </button>
        <div class="wk-composer">
          <div class="wk-evidence" v-if="binding?.knowledge && quickQueries.length && !panel && editable">
            <t-icon name="book-open" size="15px" /><span>{{ t('本店知识', 'Knowledge') }}</span>
            <button v-for="q in quickQueries" :key="q" @click="quickSearch(q)">{{ q }}</button>
          </div>
          <div v-if="banner" role="status" class="wk-alert success">{{ banner }}</div>
          <div v-if="actionError" role="alert" class="wk-alert">
            {{ actionError }}
            <button class="wk-link" @click="actionError = ''">{{ t('关闭', 'Close') }}</button>
          </div>
          <div v-if="hasUnknown && !pending" class="wk-alert">
            {{ t('请求结果不明，禁止重复提交。', 'Unknown outcome. Sending paused.') }}
            <button class="wk-link" @click="desk.checkOutcome">{{ t('核对请求', 'Verify') }}</button>
          </div>
          <div v-if="pending" class="wk-alert">
            {{
              pending.state === 'unknown'
                ? t('结果待核对，请勿重复提交。', 'Verify the previous operation before retrying.')
                : t('此会话有待处理操作，暂时锁定。', 'Waiting for the current operation.')
            }}
            <button v-if="pending.state === 'unknown'" class="wk-link" @click="reviewing = !reviewing">
              {{ t('人工核对', 'Review') }}
            </button>
            <div v-if="reviewing && pending.state === 'unknown'" class="wk-review">
              <input
                v-if="pending.kind === 'reply'"
                v-model="confirmID"
                inputmode="numeric"
                :placeholder="t('渠道中已发出的消息号', 'Channel message ID')"
              />
              <button
                class="wk-btn"
                :disabled="busy || (pending.kind === 'reply' && !Number(confirmID))"
                @click="confirm(true)"
              >
                {{ t('验证已提交', 'Verify submitted') }}
              </button>
              <button v-if="binding?.manage" class="wk-btn" :disabled="busy" @click="confirm(false)">
                {{ t('确认未提交', 'Confirm not sent') }}
              </button>
            </div>
          </div>
          <div v-if="stale && editable" class="wk-alert">
            {{ t('会话已更新，请核对草稿。', 'New activity. Review the draft.') }}
            <button class="wk-link" @click="desk.reviewDraft">{{ t('已核对', 'Reviewed') }}</button>
          </div>
          <WorkflowMacros
            v-if="editable && binding"
            :binding="binding.id"
            :conversation="current.id"
            :revision="current.revision"
            :editable="editable"
            :can-act="canAct"
            :amazon="!!binding.amazon"
            @draft="draftFromWorkflow"
            @handoff="handoff?.show()"
            @notice="notice"
          />
          <CopilotAssist
            v-if="editable && binding"
            ref="copilot"
            :key="key"
            :binding="binding.id"
            :conversation="current.id"
            :revision="current.revision"
            :editable="editable"
            :can-act="canAct"
            :has-knowledge="!!binding.knowledge"
            :draft="draft"
            :amazon="!!binding.amazon"
            @apply="applyCopilotDraft"
            @handoff="handoff?.show()"
            @refresh="desk.reload()"
            @notice="notice"
            @open-source="openCitedSource"
          />
          <section v-if="editable" class="wk-editor">
            <div class="wk-row">
              <div class="wk-snippets">
                <button class="wk-tool" :disabled="!canAct" :aria-expanded="snippetMenu" @click="openPhrases">
                  <t-icon name="chat-message" />{{ t('快捷回复', 'Quick replies') }}<kbd>/</kbd>
                </button>
                <QuickReplies
                  v-if="snippetMenu && binding"
                  :key="key"
                  :binding="binding.id"
                  :conversation="current.id"
                  :disabled="!canAct"
                  @insert="insert"
                  @close="closePhrases"
                  @revoked="recheckConversation"
                />
              </div>
              <button v-if="binding?.knowledge" class="wk-tool" @click="openPanel('source')">
                <t-icon name="book-open" />{{ t('引用知识', 'Cite knowledge') }}
              </button>
              <button
                v-if="draft"
                class="wk-icon push"
                :disabled="busy || !!pending"
                :aria-label="t('清空草稿', 'Clear draft')"
                @click="draft = ''"
              >
                <t-icon name="close-circle" />
              </button>
            </div>
            <textarea
              ref="input"
              rows="3"
              v-model="draft"
              :disabled="busy || !!pending || hasUnknown"
              :aria-label="t('回复内容', 'Reply')"
              :placeholder="
                t('回复 ', 'Reply to ') +
                who(current.customer) +
                t('，输入 / 选择常用语', ' · Type / for quick replies')
              "
              @keydown="inputKey"
              @keyup="remember"
              @select="remember"
              @click="remember"
              @blur="remember"
              @input="remember"
            ></textarea>
            <div class="wk-row wk-editor-end">
              <small class="wk-cut"
                >{{ binding?.amazon ? t('仅草稿 · ', 'Draft only · ') : t('发送至 ', 'To ')
                }}{{ binding?.name }} · {{ who(current.customer) }}</small
              >
              <small class="push" :class="{ failed: chars > 2000 }">{{ chars }} / 2000</small>
              <button v-if="binding?.amazon" class="wk-btn solid" :disabled="!canCopy" @click="copyDraft">
                <t-icon name="copy" />{{ t('复制草稿', 'Copy draft') }}
              </button>
              <button v-else class="wk-btn solid" :disabled="!sendable" @click="send">
                <t-icon name="send" />{{ busy ? t('处理中', 'Working') : t('发送给客户', 'Send reply') }}
              </button>
            </div>
          </section>
          <div v-else class="wk-read"><t-icon name="browse" />{{ readonly }}</div>
        </div>
      </template>
    </section>
    <button v-if="panel && floating" class="wk-shade" aria-label="Close" @click="panel = ''"></button>
    <aside
      v-if="panel && current && binding"
      class="wk-side"
      :style="floating ? {} : { width: Math.min(panelWidth, maxPanelWidth) + 'px' }"
    >
      <PanelResizeHandle
        v-if="!floating"
        edge="left"
        :label="t('调整资料栏宽度', 'Resize details panel')"
        :value="Math.min(panelWidth, maxPanelWidth)"
        :min="312"
        :max="maxPanelWidth"
        @start="initialWidth = Math.min(panelWidth, maxPanelWidth)"
        @resize="resizePanel"
      />
      <KnowledgePanel
        v-if="panel === 'source'"
        :key="key"
        ref="tools"
        :binding="binding.id"
        :conversation="current.id"
        :revision="current.revision"
        :incoming="recent"
        :insertable="editable && canAct"
        @close="panel = ''"
        @insert="insert"
        @pin="handoff?.show($event)"
        @draft-from="draftFromSource"
        @revoked="desk.reload()"
      />
      <section class="wk-info" v-else>
        <header class="wk-head">
          <strong>{{ t('会话资料', 'Details') }}</strong
          ><button class="wk-icon push" aria-label="Close" @click="panel = ''">
            <t-icon name="close" />
          </button>
        </header>
        <div class="wk-content">
          <div class="wk-profile">
            <span :class="['wk-avatar', avatarColor(current.customer)]">{{
              initials(current.customer)
            }}</span>
            <h3>{{ who(current.customer) }}</h3>
            <small>#{{ current.id }}</small>
          </div>
          <dl>
            <dt>{{ t('收件箱', 'Inbox') }}</dt>
            <dd>{{ binding.name }}</dd>
            <dt>{{ t('渠道', 'Channel') }}</dt>
            <dd>{{ label(current.channel) }}</dd>
            <dt>{{ t('负责人', 'Agent') }}</dt>
            <dd>{{ current.assignee || t('未分配', 'Unassigned') }}</dd>
            <dt>{{ t('状态', 'Status') }}</dt>
            <dd>
              {{
                current.status === 'open'
                  ? t('处理中', 'Open')
                  : current.status === 'resolved'
                    ? t('已解决', 'Resolved')
                    : current.status
              }}
            </dd>
            <dt>{{ t('标签', 'Labels') }}</dt>
            <dd>{{ current.labels?.join(' · ') || '—' }}</dd>
            <dt>{{ t('最近同步', 'Synced') }}</dt>
            <dd>{{ lastOK ? when(lastOK / 1000) : '—' }}</dd>
          </dl>
          <div class="wk-row">
            <button
              v-if="current.can_change_status"
              class="wk-btn"
              :disabled="!canAct"
              @click="requestAction('status')"
            >
              {{ current.status === 'open' ? t('标记已解决', 'Resolve') : t('重新打开', 'Reopen') }}
            </button>
            <button class="wk-btn wk-desktop-only" @click="ui.toggleSidebar()">
              {{ t('切换侧栏', 'Toggle navigation') }}
            </button>
          </div>
        </div>
      </section>
    </aside>
    <t-dialog
      v-model:visible="shortcuts"
      :header="t('工作台快捷键', 'Keyboard shortcuts')"
      :footer="false"
      width="min(430px, calc(100vw - 30px))"
    >
      <div class="isle-keymap">
        <div v-for="entry in shortcutsList" :key="entry[1]">
          <span>{{ entry[1] }}</span
          ><kbd>{{ entry[0] }}</kbd>
        </div>
        <p>
          {{
            t(
              'Enter 只换行。普通会话需点击发送，亚马逊会话仅支持复制草稿。',
              'Enter inserts a line break. Amazon threads only allow copying a draft.',
            )
          }}
        </p>
      </div>
    </t-dialog>
    <t-dialog
      :visible="!!actionDialog"
      width="min(420px, calc(100vw - 32px))"
      :header="actionDialog?.title"
      :confirm-btn="{ content: actionDialog?.label, disabled: !canAct }"
      :cancel-btn="t('取消', 'Cancel')"
      @close="actionDialog = null"
      @cancel="actionDialog = null"
      @confirm="acceptAction"
    >
      <template v-if="actionDialog && current">
        <div class="wk-confirm-target">
          <t-icon :name="actionDialog.kind === 'claim' ? 'user' : 'chat-message'" />
          <div>
            <strong>{{ who(current.customer) }} · #{{ current.id }}</strong>
            <small>{{ binding?.name }} · {{ label(current.channel) }}</small>
          </div>
        </div>
        {{ actionDialog.detail }}
      </template>
    </t-dialog>
  </section>
</template>
