<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { avatarColor, formatTime } from './state'
import {
  isWaiting,
  queueRows,
  previewLine,
  stepConversation,
  waitingLabel,
  type SortMode,
} from './inboxTools'
import type { useInbox } from './useInbox'
import type { Filter, Status } from '@/api/support'

const props = defineProps<{ desk: ReturnType<typeof useInbox> }>()
const emit = defineEmits<{ navigation: []; help: [] }>()
const desk = props.desk
const {
  scope,
  status,
  boxes,
  box,
  binding,
  loading,
  busy,
  more,
  search,
  filtered,
  selected,
  listError,
  now,
  lastListOK,
  t,
} = desk
const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const order = ref<SortMode>('recent')
const waitingOnly = ref(false)
const refreshing = ref(false)
const filterInput = ref<HTMLInputElement>()
const resultList = ref<HTMLDivElement>()
const tabs = computed<{ v: Filter; label: string }[]>(() => [
  { v: 'me', label: t('我的', 'Mine') },
  { v: 'unassigned', label: t('未分配', 'Unassigned') },
  { v: 'all', label: t('全部', 'All') },
])
const waiting = computed(() => filtered.value.filter(isWaiting).length)
const sorted = computed(() => queueRows(filtered.value, order.value, waitingOnly.value))
const sortLabels = computed(() => ({
  recent: t('最近活跃', 'Recent first'),
  waiting: t('等待最久', 'Longest wait'),
  oldest: t('最早活跃', 'Oldest first'),
}))
function changeBox(e: Event) {
  const select = e.target as HTMLSelectElement
  const next = select.value
  select.value = box.value
  desk.changeBox(next)
}
function setStatus(e: Event) {
  void desk.filter(scope.value, (e.target as HTMLSelectElement).value as Status)
}
function move(delta: 1 | -1) {
  if (busy.value) return
  const id = stepConversation(sorted.value, selected.value, delta)
  if (id) desk.navigate(id)
}
function chooseFirst(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229 || busy.value) return
  const first = sorted.value[0]
  if (!first) return
  event.preventDefault()
  desk.navigate(first.id)
  filterInput.value?.blur()
}
function clearSearch() {
  search.value = ''
  filterInput.value?.blur()
}
function resetFilters() {
  waitingOnly.value = false
  search.value = ''
  if (scope.value !== 'all') void desk.filter('all', status.value)
}
async function refresh() {
  if (refreshing.value || busy.value) return
  refreshing.value = true
  try {
    await desk.refresh()
  } finally {
    refreshing.value = false
  }
}
watch([scope, box, status], () => {
  waitingOnly.value = false
  if (status.value === 'resolved' && order.value === 'waiting') order.value = 'recent'
  if (resultList.value) resultList.value.scrollTop = 0
})
watch(selected, async (id) => {
  if (!id) return
  await nextTick()
  resultList.value?.querySelector('[aria-current="true"]')?.scrollIntoView({ block: 'nearest' })
})
defineExpose({ move, focus: () => filterInput.value?.focus() })
</script>
<template>
  <aside class="wk-inboxes" :aria-label="t('会话列表', 'Conversations')">
    <header class="wk-list-title">
      <div class="wk-row">
        <button
          class="wk-icon wk-menu"
          :aria-label="t('工作台导航', 'Workspace navigation')"
          @click="emit('navigation')"
        >
          <t-icon name="menu" />
        </button>
        <strong>{{ t('收件箱', 'Inbox') }}</strong>
        <span
          v-if="binding && !loading"
          class="wk-count"
          :title="t('当前已加载的会话数', 'Loaded conversations')"
          >{{ sorted.length }}{{ more ? '+' : '' }}</span
        >
        <button
          class="wk-icon push"
          :aria-label="t('快捷键', 'Shortcuts')"
          :title="t('快捷键  ?', 'Shortcuts  ?')"
          @click="emit('help')"
        >
          <t-icon name="keyboard" />
        </button>
        <button
          class="wk-icon"
          :aria-label="t('刷新会话', 'Refresh')"
          :title="t('刷新会话', 'Refresh')"
          :disabled="busy || loading || refreshing"
          @click="refresh"
        >
          <t-icon name="refresh" :class="{ spin: loading || refreshing }" />
        </button>
      </div>
      <div class="wk-row wk-pickers" v-if="boxes.length">
        <label class="wk-shop">
          <t-icon name="shop" />
          <select :aria-label="t('切换店铺', 'Inbox')" :value="box" :disabled="busy" @change="changeBox">
            <option v-for="b in boxes" :value="b.id" :key="b.id">{{ b.name }}</option>
          </select>
          <t-icon name="chevron-down" />
        </label>
        <label class="wk-status-select">
          <select :aria-label="t('会话状态', 'Status')" :value="status" :disabled="busy" @change="setStatus">
            <option value="open">{{ t('处理中', 'Open') }}</option>
            <option value="resolved">{{ t('已解决', 'Resolved') }}</option>
          </select>
          <t-icon name="chevron-down" />
        </label>
      </div>
      <div class="wk-filter" v-if="boxes.length">
        <t-icon name="search" />
        <input
          ref="filterInput"
          v-model="search"
          type="search"
          :placeholder="t('搜索姓名、会话号或消息', 'Filter name, ID, or message')"
          :aria-label="t('筛选会话', 'Filter')"
          :title="t('仅搜索当前已加载的会话', 'Search loaded conversations only')"
          @keydown.esc.prevent.stop="clearSearch"
          @keydown.enter="chooseFirst"
        />
        <kbd v-if="!search">/</kbd>
      </div>
      <div v-if="binding" class="wk-tabs">
        <button
          v-for="tab in tabs"
          :key="tab.v"
          :disabled="busy"
          :class="{ active: scope === tab.v }"
          :aria-pressed="scope === tab.v"
          @click="scope !== tab.v && desk.filter(tab.v, status)"
        >
          {{ tab.label }}
        </button>
      </div>
      <div class="wk-queue wk-row" v-if="binding">
        <button
          v-if="status === 'open'"
          class="wk-row wk-wait"
          :class="{ on: waitingOnly }"
          :aria-pressed="waitingOnly"
          :disabled="busy"
          @click="waitingOnly = !waitingOnly"
          :title="t('筛选当前已加载且在等待回复的会话', 'Show loaded conversations awaiting a reply')"
        >
          <i></i>{{ t('待回复', 'Waiting') }} <b>{{ waiting }}</b>
        </button>
        <span v-else>{{ t('已解决', 'Resolved') }}</span>
        <label class="wk-row push">
          <t-icon name="order-descending" size="15px" />
          <span>{{ sortLabels[order] }}</span>
          <select :aria-label="t('会话排序', 'Sort conversations')" v-model="order">
            <option value="recent">{{ sortLabels.recent }}</option>
            <option v-if="status === 'open'" value="waiting">{{ sortLabels.waiting }}</option>
            <option value="oldest">{{ sortLabels.oldest }}</option>
          </select>
        </label>
      </div>
    </header>
    <div v-if="listError" class="wk-alert" role="alert">
      {{ listError }} <button class="wk-link" @click="refresh">{{ t('重试', 'Retry') }}</button>
    </div>
    <div class="wk-list" ref="resultList" :aria-busy="loading">
      <div
        v-if="loading && !sorted.length"
        class="wk-loading"
        role="status"
        :aria-label="t('同步会话', 'Syncing')"
      >
        <div v-for="n in 4" :key="n"><i></i><span></span></div>
      </div>
      <div v-else-if="!boxes.length && !listError" class="wk-nothing">
        <t-icon name="lock-on" size="23px" />{{
          t('当前空间还没有为你分配收件箱。', 'No inbox assigned in this workspace.')
        }}
      </div>
      <button
        v-for="c in sorted"
        class="wk-ticket"
        :key="c.id"
        :disabled="busy"
        :class="{ active: selected === c.id }"
        :aria-current="selected === c.id"
        @click="desk.navigate(c.id)"
      >
        <span :class="['wk-avatar', avatarColor(c.customer)]">{{
          Array.from(c.customer || t('访', 'V'))[0]?.toUpperCase()
        }}</span>
        <span class="wk-ticket-text">
          <span class="wk-row"
            ><b class="wk-cut">{{ c.customer || t('网站访客', 'Visitor') }}</b
            ><time class="push">{{ formatTime(c.last_activity_at) }}</time></span
          >
          <span class="wk-cut wk-teaser">{{ previewLine(c, t('查看公开会话', 'View conversation')) }}</span>
          <span class="wk-row wk-ticket-meta">
            <small v-if="desk.hasDraft(c.id)" class="wk-draft">{{ t('草稿', 'Draft') }}</small>
            <small v-else-if="isWaiting(c)" class="wk-waiting"
              ><i></i>{{ t('等待 ', 'Wait ') }}{{ waitingLabel(c.waiting_since, now, zh) }}</small
            >
            <small v-else class="wk-row wk-channel-chip"
              ><t-icon :name="c.status === 'resolved' ? 'check-circle' : 'chat-message'" size="12px" />{{
                c.status === 'resolved'
                  ? t('已解决', 'Resolved')
                  : binding?.amazon
                    ? `Amazon ${binding.amazon.site}`
                    : c.channel === 'WebWidget'
                      ? t('网站会话', 'Website')
                      : c.channel || t('在线咨询', 'Chat')
              }}</small
            >
            <span class="wk-cut wk-tag" v-if="c.labels?.length">{{ c.labels[0] }}</span>
            <span class="wk-id push">#{{ c.id }}</span>
          </span>
        </span>
      </button>
      <div class="wk-nothing" v-if="!sorted.length && !loading && !listError && boxes.length">
        <t-icon name="chat-message" size="25px" />
        {{
          search
            ? t('已加载的会话中没有匹配项', 'No matches in loaded conversations')
            : waitingOnly
              ? t('这组会话都已处理', 'No replies waiting')
              : t('此分组暂时没有会话', 'No conversations in this view')
        }}
        <button v-if="scope !== 'all' || search || waitingOnly" class="wk-link" @click="resetFilters">
          {{ t('查看全部', 'View all') }}
        </button>
      </div>
      <button class="wk-load" v-if="more" @click="desk.fetchRows(true)" :disabled="loading">
        {{ t('加载更多会话', 'More conversations') }}
      </button>
    </div>
    <div class="wk-footnote" :title="t('最近同步时间', 'Last sync')">
      <span :class="['wk-dot', { warn: !!listError || !lastListOK }]"></span>
      {{
        listError
          ? t('同步异常', 'Sync error')
          : !lastListOK
            ? t('等待同步', 'Sync pending')
            : t('已同步', 'Synced') + ' ' + formatTime(lastListOK / 1000)
      }}
      <span class="push">{{
        binding?.amazon_review
          ? t('人工草稿', 'Draft only')
          : binding?.reply
            ? t('人工接待', 'Agent replies')
            : t('仅查看', 'Read only')
      }}</span>
    </div>
  </aside>
</template>
