<script setup lang="ts">
import { computed, ref, watch, onMounted, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import InboundCheck from './InboundCheck.vue'
import { useMenuStore } from '@/stores/menu'
import { useAuthStore } from '@/stores/auth'
import { supportAPI as api, type QueueConditions, type QueueView, type QueueHint } from '@/api/support'
import { confirmDeskAction } from './deskDialog'
import { tasks } from './caseGraph'
import QueuePlaybook from './QueuePlaybook.vue'
import QueueFilters from './QueueFilters.vue'
import QueueInsights from './QueueInsights.vue'
import './queueWorkspace.css'
import {
  initialConditions,
  filterRows,
  workload,
  intents,
  intentLabels,
  viewLabel,
  actionable,
  nextQueueRow,
  loadStores,
  mergeStorePage,
  priority,
  queueIntent,
  dueText,
  type AmazonBinding,
  type MailRow,
  type StorePage,
} from './amazonQueue'

const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const t = (cn: string, en: string) => (zh.value ? cn : en)
const router = useRouter()
const auth = useAuthStore()
const menu = useMenuStore()
const stores = ref<StorePage[]>([])
const selected = ref('')
const filter = ref<QueueConditions>(initialConditions())
const dialog = ref<'filters' | 'insights' | ''>('')
const picking = ref<MailRow>()
const removing = ref(false)
const userNotice = ref('')
let viewRequest: AbortController | undefined
const activeView = ref('')
const activeMode = computed(() => viewLabel(filter.value, false) !== viewLabel(initialConditions(), false))
const saved = computed(() =>
  loaded.value.flatMap((s) => s.views.map((view) => ({ view, site: s.box.amazon.site, store: s.box.name }))),
)
const inDialog = computed(() => !!dialog.value || !!picking.value || removing.value)

const query = ref('')
const loading = ref(false)
const failed = ref(false)
const now = ref(Date.now())
const synced = ref(0)
const loaded = computed(() => stores.value.filter((s) => !s.error))
const visible = computed(() => loaded.value.filter((s) => !selected.value || selected.value === s.box.id))
const singleStore = computed(() => (selected.value ? visible.value[0]?.box : undefined))
const rows = computed(() => visible.value.flatMap((s) => s.rows))
const shown = computed(() => filterRows(rows.value, filter.value, now.value, query.value))
const intentGroups = computed(() => {
  const others = filterRows(rows.value, { ...filter.value, intent: 'any' }, now.value, query.value)
  const active = filter.value.intent
  return intents
    .map((key) => ({
      key,
      label: intentLabels[key][zh.value ? 0 : 1],
      count: others.filter((r) => queueIntent(r.chat) === key).length,
    }))
    .filter((i) => i.count || i.key === active)
})
const counts = computed(() => workload(rows.value, now.value))
const nextRow = computed(() => nextQueueRow(rows.value, now.value))
const counters = computed(
  () =>
    [
      {
        key: 'all',
        label: t('全部待办', 'Open'),
        count: counts.value.total,
        icon: 'chat-message',
        pressed: !activeMode.value,
      },
      {
        key: 'due',
        label: t('需优先处理', 'Urgent'),
        count: counts.value.late + counts.value.soon,
        icon: 'time',
        pressed: filter.value.urgency === 'due',
      },
      {
        key: 'unassigned',
        label: t('待接手', 'Unassigned'),
        count: counts.value.unassigned,
        icon: 'user-add',
        pressed: filter.value.ownership === 'unassigned',
      },
      {
        key: 'mine',
        label: t('我负责的', 'Mine'),
        count: counts.value.mine,
        icon: 'user',
        pressed: filter.value.ownership === 'mine',
      },
    ] as const,
)
function pickTopic(intent: QueueConditions['intent']) {
  filter.value.intent = filter.value.intent === intent ? 'any' : intent
  activeView.value = ''
}
function pickPending() {
  filter.value.handoff = filter.value.handoff === 'pending' ? 'any' : 'pending'
  activeView.value = ''
}
function chooseScope(key: 'all' | 'due' | 'mine' | 'unassigned') {
  activeView.value = ''
  if (key === 'all') {
    filter.value = initialConditions()
    query.value = ''
  } else if (key === 'due') filter.value.urgency = filter.value.urgency === 'due' ? 'any' : 'due'
  else filter.value.ownership = filter.value.ownership === key ? 'any' : key
}
function applyFilters(binding: string, next: Partial<QueueConditions>, id = '') {
  selected.value = binding
  filter.value = { ...initialConditions(), ...next }
  query.value = ''
  activeView.value = id
  dialog.value = ''
}
function savedView(view: QueueView) {
  const target = stores.value.find((s) => s.box.id === view.binding)
  if (!target) return
  target.views.push(view)
  applyFilters(view.binding, view.filter, view.id)
  userNotice.value = t('视图已保存，只记录筛选条件。', 'View saved without buyer data.')
}
async function removeView(view: QueueView) {
  if (removing.value || !view.removable) return
  const ctrl = (viewRequest = new AbortController())
  removing.value = true
  try {
    const confirmed = await confirmDeskAction(
      t('删除此视图？', 'Remove this view?'),
      view.visibility === 'team'
        ? t(
            '同店成员将无法再使用此共享视图，不影响任何会话。',
            'Removes this view for all store agents. No tickets will change.',
          )
        : t('只删除筛选条件，不影响会话。', 'Only the filter will be removed.'),
      t('删除视图', 'Remove'),
      t('取消', 'Cancel'),
    )
    if (!confirmed || ctrl.signal.aborted) return
    await api.removeView(view.binding, view.id, ctrl.signal)
    if (ctrl.signal.aborted) return
    for (const group of stores.value) group.views = group.views.filter((v) => v.id !== view.id)
    if (activeView.value === view.id) activeView.value = ''
    userNotice.value = t('视图已删除。', 'View removed.')
  } catch {
    if (!ctrl.signal.aborted) {
      userNotice.value = t('状态已变化，请刷新。', 'State changed. Refresh to check.')
      void refresh()
    }
  } finally {
    if (viewRequest === ctrl) removing.value = false
  }
}
function markUpdated(key: string, hint: QueueHint) {
  const item = rows.value.find((row) => row.key === key)
  if (item) item.chat.triage = hint
}
function dismissAll() {
  dialog.value = ''
  picking.value = undefined
  viewRequest?.abort()
  removing.value = false
  userNotice.value = ''
}
function refreshAndClose() {
  dismissAll()
  void refresh()
}
function summary(row: MailRow) {
  const hint = row.chat.triage
  if (!hint) return t('进度待同步', 'Progress unavailable')
  if (!hint.pending.length)
    return hint.version ? t('暂无待办', 'No checks pending') : t('未建清单', 'No checklist')
  return hint.pending
    .map((k) => tasks[k]?.[zh.value ? 0 : 1])
    .filter(Boolean)
    .join(zh.value ? '、' : ', ')
}
function chooseStore(id: string) {
  selected.value = id
  activeView.value = ''
}
const broken = computed(() => stores.value.filter((s) => s.error))
const hasMore = computed(() => visible.value.some((s) => s.more))
const demo = computed(
  () => stores.value.length > 0 && stores.value.every((s) => s.box.amazon.mode === 'demo'),
)
let work: AbortController | undefined
let clock = 0
let timer = 0
let alive = true
function schedule() {
  window.clearTimeout(timer)
  if (alive && !document.hidden && !inDialog.value) timer = window.setTimeout(() => refresh(), 60_000)
}
watch(inDialog, (open) => {
  window.clearTimeout(timer)
  if (!open) schedule()
})
async function refresh() {
  work?.abort()
  const ctrl = (work = new AbortController())
  loading.value = true
  failed.value = false
  try {
    const bindings = (await api.bindings(ctrl.signal)).filter((b): b is AmazonBinding => !!b.amazon)
    if (ctrl.signal.aborted) return
    const data = await loadStores(bindings, api.list, ctrl.signal)
    if (ctrl.signal.aborted) return
    stores.value = data
    if (selected.value && !data.some((p) => p.box.id === selected.value)) {
      selected.value = ''
      filter.value = initialConditions()
      activeView.value = ''
      query.value = ''
    }
    if (activeView.value && !saved.value.some((x) => x.view.id === activeView.value)) activeView.value = ''
    synced.value = Date.now()
  } catch {
    if (!ctrl.signal.aborted) {
      failed.value = true
      stores.value = []
      synced.value = 0
    }
  } finally {
    if (work === ctrl) {
      loading.value = false
      schedule()
    }
  }
}
async function loadMore() {
  if (loading.value || !hasMore.value) return
  window.clearTimeout(timer)
  const ctrl = (work = new AbortController())
  loading.value = true
  try {
    for (const group of visible.value.filter((s) => s.more)) {
      if (ctrl.signal.aborted) return
      const idx = stores.value.findIndex((s) => s.box.id === group.box.id)
      if (idx < 0) continue
      try {
        const result = await api.list(group.box.id, 'all', 'open', group.page + 1, ctrl.signal)
        if (!ctrl.signal.aborted) stores.value[idx] = mergeStorePage(group.box, result, group)
      } catch {
        if (!ctrl.signal.aborted) stores.value[idx] = { ...group, rows: [], more: false, error: true }
      }
    }
  } finally {
    if (work === ctrl) {
      loading.value = false
      schedule()
    }
  }
}
function openNext() {
  if (nextRow.value) open(nextRow.value)
}
function open(row: MailRow) {
  void router.push({
    name: 'supportInbox',
    params: { binding: row.box.id, conversation: String(row.chat.id) },
  })
}
function visibility() {
  if (document.hidden) {
    window.clearTimeout(timer)
    work?.abort()
    dismissAll()
    stores.value = []
    synced.value = 0
  } else void refresh()
}
watch(
  () => [auth.user?.id, auth.effectiveTenantId],
  () => {
    stores.value = []
    selected.value = ''
    query.value = ''
    filter.value = initialConditions()
    activeView.value = ''
    dismissAll()
    synced.value = 0
    if (!document.hidden) void refresh()
    else work?.abort()
  },
  { flush: 'sync' },
)
onMounted(() => {
  document.addEventListener('visibilitychange', visibility)
  clock = window.setInterval(() => {
    now.value = Date.now()
  }, 15000)
  void refresh()
})
onBeforeUnmount(() => {
  alive = false
  dismissAll()
  work?.abort()
  clearInterval(clock)
  clearTimeout(timer)
  document.removeEventListener('visibilitychange', visibility)
})
</script>

<template>
  <section class="amz-page" :aria-label="t('亚马逊多店客服', 'Amazon multi-store helpdesk')">
    <header class="az-head">
      <div>
        <div class="az-eyebrow">AMAZON · {{ t('售后工作台', 'SERVICE DESK') }}</div>
        <h1>
          {{ t('亚马逊多店客服', 'Amazon stores') }}
          <small v-if="demo">{{ t('模拟邮件', 'Sample mail') }}</small>
        </h1>
        <p>
          {{
            t(
              '跨店查看待办，进入对应店铺核对订单与知识。',
              'Review open conversations across your stores. Check orders inside the selected inbox.',
            )
          }}
        </p>
      </div>
      <div class="az-buttons">
        <button
          v-if="loaded.length"
          class="az-outline qx-insight-control"
          :aria-label="t('多店负载', 'Store workload')"
          :disabled="loading"
          @click="dialog = 'insights'"
        >
          <t-icon name="chart-bar" /><span>{{ t('多店负载', 'Workload') }}</span>
        </button>
        <button
          v-if="nextRow"
          class="az-outline az-next"
          :disabled="loading"
          :aria-label="t('处理下一条', 'Next case')"
          @click="openNext"
        >
          <t-icon name="play-circle" /><span>{{ t('处理下一条', 'Next case') }}</span>
        </button>
        <button
          class="az-icon"
          :disabled="loading"
          @click="refresh"
          :aria-label="t('刷新各店', 'Refresh stores')"
        >
          <t-icon name="refresh" />
        </button>
        <button
          v-if="menu.merchantVisible"
          @click="router.push('/platform/amazon/connections')"
          class="az-outline az-access"
        >
          <t-icon name="secured" />{{ t('店铺授权', 'Seller access') }}
        </button>
        <button
          v-if="menu.supportVisible"
          @click="router.push('/platform/support')"
          class="az-outline az-to-queue"
        >
          <t-icon name="service" />{{ t('客服会话', 'Inbox') }}
        </button>
      </div>
    </header>
    <div v-if="failed" class="az-issue" role="alert">
      {{ t('收件箱列表加载失败，请重试。', 'Could not load your inboxes.') }}
      <button @click="refresh">{{ t('重试', 'Retry') }}</button>
    </div>
    <div v-else-if="!stores.length" class="az-empty">
      <t-loading v-if="loading" />
      <template v-else>
        <t-icon name="shop" size="32px" />
        <h3>{{ t('当前工作空间没有可见的亚马逊店铺', 'No Amazon stores available in this workspace') }}</h3>
        <button
          v-if="menu.merchantVisible"
          class="az-outline"
          @click="router.push('/platform/amazon/connections')"
        >
          {{ t('连接店铺并选择坐席', 'Connect a store and select agents') }}
        </button>
        <p>
          {{
            t(
              '请管理员核对店铺、邮件收件箱和坐席授权。',
              'Ask your administrator to verify store, email inbox and agent access.',
            )
          }}
        </p>
      </template>
    </div>
    <template v-else>
      <div class="az-filters">
        <label class="az-select"
          ><t-icon name="shop" /><select
            v-model="selected"
            @change="activeView = ''"
            :disabled="loading"
            :aria-label="t('按店铺筛选', 'Filter by store')"
          >
            <option value="">{{ t('全部店铺', 'All stores') }} · {{ stores.length }}</option>
            <option v-for="s in stores" :key="s.box.id" :value="s.box.id">{{ s.box.name }}</option></select
          ><t-icon name="chevron-down"
        /></label>
        <span class="az-updated" v-if="synced"
          >{{ t('已更新', 'Updated') }}
          {{ new Date(synced).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) }}</span
        >
        <button
          class="az-outline qx-more-filter"
          :class="{ applied: activeMode }"
          :disabled="loading || !loaded.length"
          @click="dialog = 'filters'"
        >
          <t-icon name="filter" />{{ t('组合筛选', 'Filters') }}
        </button>
        <label class="az-find"
          ><t-icon name="search" /><input
            type="search"
            v-model="query"
            :placeholder="t('搜索已加载的会话、店铺或站点', 'Search loaded conversations or stores')"
            :aria-label="t('搜索跨店待办', 'Search queue')"
        /></label>
      </div>
      <div v-if="saved.length" class="qx-favorites">
        <span><t-icon name="bookmark" />{{ t('常用视图', 'Saved') }}</span>
        <div
          v-for="entry in saved"
          :key="entry.view.id"
          class="qx-favorite"
          :class="{ active: activeView === entry.view.id }"
        >
          <button
            :title="entry.store"
            :aria-pressed="activeView === entry.view.id"
            @click="applyFilters(entry.view.binding, entry.view.filter, entry.view.id)"
          >
            <t-icon :name="entry.view.visibility === 'team' ? 'usergroup' : 'user'" />
            {{ entry.site }} · {{ viewLabel(entry.view.filter, zh) }}
          </button>
          <button
            v-if="entry.view.removable"
            :disabled="removing || loading"
            :aria-label="
              t('删除视图', 'Remove view') + ' ' + entry.store + ' ' + viewLabel(entry.view.filter, zh)
            "
            @click="removeView(entry.view)"
          >
            <t-icon name="close" size="13px" />
          </button>
        </div>
      </div>
      <div v-if="userNotice" class="qx-message" role="status">
        {{ userNotice }}
        <button :aria-label="t('关闭提示', 'Dismiss')" @click="userNotice = ''">
          <t-icon name="close" />
        </button>
      </div>
      <InboundCheck
        v-if="singleStore && (singleStore.amazon_review || singleStore.manage)"
        :key="singleStore.id"
        :binding="singleStore.id"
        :site="singleStore.amazon.site"
        :demo="singleStore.amazon.mode === 'demo'"
        :disabled="loading"
        :allowed="true"
      />
      <div v-if="broken.length" class="az-issue" role="alert">
        {{ t('以下收件箱未同步，不计入统计：', 'Not counted because sync failed: ')
        }}{{ broken.map((b) => b.box.name).join('、') }}
        <button @click="refresh">{{ t('重试', 'Retry') }}</button>
      </div>
      <div v-if="visible.length" class="az-counts">
        <button
          v-for="item in counters"
          :key="item.key"
          :data-tone="item.key"
          @click="chooseScope(item.key)"
          :aria-pressed="item.pressed"
        >
          <div class="az-count-label">
            <span class="az-count-icon"><t-icon :name="item.icon" /></span>
            <span>{{ item.label }}</span>
          </div>
          <b>{{ item.count }}</b>
        </button>
      </div>
      <div
        v-if="loaded.length > 1"
        class="az-store-bar"
        role="group"
        :aria-label="t('快速按店铺切换', 'Quick store filter')"
      >
        <button type="button" class="az-store-pill" :aria-pressed="selected === ''" @click="chooseStore('')">
          <span>{{ t('全部站点', 'All marketplaces') }}</span>
          <b>{{ loaded.reduce((acc, s) => acc + s.rows.length, 0) }}</b>
        </button>
        <button
          v-for="s in loaded"
          :key="s.box.id"
          type="button"
          class="az-store-pill"
          :aria-pressed="selected === s.box.id"
          @click="chooseStore(selected === s.box.id ? '' : s.box.id)"
        >
          <i class="az-site-dot" :data-site="s.box.amazon.site">{{ s.box.amazon.site }}</i>
          <span>{{ s.box.name }}</span>
          <b>{{ s.rows.length }}{{ s.more ? '+' : '' }}</b>
        </button>
      </div>
      <div class="az-table qx-table" v-if="visible.length" :aria-busy="loading">
        <div class="qx-topic-tabs" role="group" :aria-label="t('智能分组', 'Smart groups')">
          <button :aria-pressed="filter.intent === 'any'" @click="pickTopic('any')">
            {{ t('全部类型', 'All topics') }} <b>{{ intentGroups.reduce((n, v) => n + v.count, 0) }}</b>
          </button>
          <button
            v-for="group in intentGroups"
            :key="group.key"
            :aria-pressed="filter.intent === group.key"
            @click="pickTopic(group.key)"
          >
            {{ group.label }} <b>{{ group.count }}</b>
          </button>
          <button class="qx-pending" :aria-pressed="filter.handoff === 'pending'" @click="pickPending">
            <t-icon name="task" /> {{ t('有交接待办', 'Pending checks') }} {{ counts.pending }}
          </button>
        </div>
        <div class="az-caption">
          <strong>{{ t('待办队列', 'Work queue') }} · {{ shown.length }}</strong>
          <button v-if="activeMode || query" @click="chooseScope('all')" class="qx-clear">
            {{ viewLabel(filter, zh) }} <t-icon name="close" size="13px" /> {{ t('清除', 'Clear') }}
          </button>
          <span>{{
            filter.ordering === 'deadline'
              ? t('按内部回复期限排序', 'Earliest deadline')
              : filter.ordering === 'recent'
                ? t('最新活动', 'Recent first')
                : t('最久等待', 'Longest wait')
          }}</span>
        </div>
        <div class="qx-grid qx-labels">
          <span>{{ t('买家咨询', 'Conversation') }}</span>
          <span>{{ t('店铺 / 负责人', 'Store / owner') }}</span>
          <span>{{ t('交接进度', 'Handoff') }}</span>
          <span>{{ t('回复提醒', 'Internal target') }}</span>
          <span>{{ t('操作', 'Action') }}</span>
        </div>
        <div v-for="row in shown" :key="row.key" class="qx-item" :data-priority="priority(row, now)">
          <button class="qx-grid qx-open" @click="open(row)">
            <div class="az-preview">
              <span class="az-avatar" :data-site="row.box.amazon.site" aria-hidden="true">{{
                Array.from(row.chat.customer)[0]?.toUpperCase() || '?'
              }}</span>
              <div>
                <strong>{{ row.chat.customer || t('访客', 'Visitor') }}</strong
                ><small>#{{ row.chat.id }}</small>
                <span
                  class="az-intent-tag"
                  :data-intent="queueIntent(row.chat)"
                  :title="
                    row.chat.triage?.topic
                      ? t('交接已记录', 'Recorded topic')
                      : t('规则建议', 'Rule suggestion')
                  "
                >
                  {{ intentLabels[queueIntent(row.chat)][zh ? 0 : 1] }}
                </span>
                <p>{{ row.chat.preview || t('查看公开邮件', 'Open mail') }}</p>
              </div>
            </div>
            <div class="qx-store">
              <span
                ><b>{{ row.box.amazon.site }}</b> {{ row.box.name }}</span
              ><small>{{ row.chat.assignee || t('未分配', 'Unassigned') }}</small>
            </div>
            <div class="qx-progress" :title="summary(row)">
              <span v-if="row.chat.triage?.pending.length" :class="{ review: row.chat.triage.review }">
                <t-icon name="task" size="14px" />{{ row.chat.triage.pending.length }}
                {{ row.chat.triage.review ? t('项含复查', 'incl. review') : t('项待核对', 'pending') }}
              </span>
              <small>{{ summary(row) }}</small>
            </div>
            <div class="az-deadline" :class="priority(row, now)"><i></i>{{ dueText(row, now, zh) }}</div>
          </button>
          <button
            v-if="actionable(row)"
            class="qx-action"
            :disabled="loading"
            :aria-label="t('处理方案', 'Playbook') + ' #' + row.chat.id + ' ' + row.box.name"
            @click="picking = row"
          >
            <t-icon name="task-add" />{{ t('处理方案', 'Playbook') }}
          </button>
          <button v-else class="qx-action neutral" @click="open(row)">
            {{ row.chat.can_claim ? t('进入接手', 'Open to claim') : t('查看', 'View') }}
            <t-icon name="chevron-right" />
          </button>
        </div>
        <div v-if="!shown.length" class="az-empty">
          {{ t('没有符合条件的待办', 'No matching open conversations') }}
          <button v-if="activeMode || query" class="az-outline" @click="chooseScope('all')">
            {{ t('清除筛选', 'Clear filters') }}
          </button>
        </div>
        <button class="az-more" v-if="hasMore" @click="loadMore" :disabled="loading">
          {{ t('加载更多会话', 'Load more') }}
        </button>
      </div>
      <QueueInsights
        v-if="dialog === 'insights'"
        :stores="loaded"
        :now="now"
        @close="dialog = ''"
        @select="applyFilters"
      />
      <QueueFilters
        v-if="dialog === 'filters'"
        :stores="loaded"
        :now="now"
        :binding="selected"
        :filter="filter"
        @close="dialog = ''"
        @select="applyFilters"
        @saved="savedView"
        @refresh="refreshAndClose"
      />
      <QueuePlaybook
        v-if="picking"
        :row="picking"
        @close="picking = undefined"
        @open="open"
        @updated="markUpdated"
        @resync="refreshAndClose"
      />
      <p class="az-tip">
        <t-icon name="info-circle" />{{
          t(
            '只统计已加载会话。分组优先采用交接记录，其余按公开来信和标签建议。优先处理指 4 小时内到期或已逾期，非平台绩效。',
            'Loaded cases only. Topics come from handoffs or preview rules. Urgent includes overdue and due in 4h. Not a marketplace metric.',
          )
        }}
      </p>
    </template>
  </section>
</template>
