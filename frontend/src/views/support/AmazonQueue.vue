<script setup lang="ts">
import { computed, ref, watch, onMounted, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import InboundCheck from './InboundCheck.vue'
import { useMenuStore } from '@/stores/menu'
import { useAuthStore } from '@/stores/auth'
import { supportAPI as api } from '@/api/support'
import {
  displayRows,
  loadStores,
  mergeStorePage,
  priority,
  queueIntent,
  dueText,
  type AmazonBinding,
  type MailRow,
  type StorePage,
  type QueueFilter,
} from './amazonQueue'

const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const t = (cn: string, en: string) => (zh.value ? cn : en)
const router = useRouter()
const auth = useAuthStore()
const menu = useMenuStore()
const stores = ref<StorePage[]>([])
const selected = ref('')
const scope = ref<QueueFilter>('all')
const query = ref('')
const loading = ref(false)
const failed = ref(false)
const now = ref(Date.now())
const synced = ref(0)
const loaded = computed(() => stores.value.filter((s) => !s.error))
const visible = computed(() => loaded.value.filter((s) => !selected.value || selected.value === s.box.id))
const singleStore = computed(() => (selected.value ? visible.value[0]?.box : undefined))
const rows = computed(() => visible.value.flatMap((s) => s.rows))
const shown = computed(() => displayRows(rows.value, scope.value, now.value, query.value))
const intentGroups = computed(() => [
  {
    key: 'returns' as const,
    label: t('退换售后', 'Returns'),
    icon: 'rollback',
    count: rows.value.filter((r) => queueIntent(r.chat) === 'returns').length,
  },
  {
    key: 'shipping' as const,
    label: t('物流发票', 'Shipping'),
    icon: 'location',
    count: rows.value.filter((r) => queueIntent(r.chat) === 'shipping').length,
  },
  {
    key: 'product' as const,
    label: t('商品规格', 'Product'),
    icon: 'layers',
    count: rows.value.filter((r) => queueIntent(r.chat) === 'product').length,
  },
  {
    key: 'order' as const,
    label: t('订单支付', 'Orders'),
    icon: 'file-paste',
    count: rows.value.filter((r) => queueIntent(r.chat) === 'order').length,
  },
])
const counters = computed(
  () =>
    [
      { key: 'all', label: t('全部待办', 'Open'), count: rows.value.length, icon: 'chat-message' },
      {
        key: 'due',
        label: t('需优先处理', 'Urgent'),
        count: displayRows(rows.value, 'due', now.value, '').length,
        icon: 'time',
      },
      {
        key: 'unassigned',
        label: t('待接手', 'Unassigned'),
        count: rows.value.filter((r) => r.chat.unassigned).length,
        icon: 'user-add',
      },
      {
        key: 'mine',
        label: t('我负责的', 'Mine'),
        count: rows.value.filter((r) => r.chat.mine).length,
        icon: 'user',
      },
    ] as const,
)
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
  if (alive && !document.hidden) timer = window.setTimeout(() => refresh(), 60_000)
}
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
    if (!data.some((p) => p.box.id === selected.value)) selected.value = ''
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
    scope.value = 'all'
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
        <label class="az-find"
          ><t-icon name="search" /><input
            type="search"
            v-model="query"
            :placeholder="t('搜索已加载的会话、店铺或站点', 'Search loaded conversations or stores')"
            :aria-label="t('搜索跨店待办', 'Search queue')"
        /></label>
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
          @click="scope = item.key"
          :aria-pressed="scope === item.key"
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
        <button type="button" class="az-store-pill" :aria-pressed="selected === ''" @click="selected = ''">
          <span>{{ t('全部站点', 'All marketplaces') }}</span>
          <b>{{ loaded.reduce((acc, s) => acc + s.rows.length, 0) }}</b>
        </button>
        <button
          v-for="s in loaded"
          :key="s.box.id"
          type="button"
          class="az-store-pill"
          :aria-pressed="selected === s.box.id"
          @click="selected = selected === s.box.id ? '' : s.box.id"
        >
          <i class="az-site-dot" :data-site="s.box.amazon.site">{{ s.box.amazon.site }}</i>
          <span>{{ s.box.name }}</span>
          <b>{{ s.rows.length }}{{ s.more ? '+' : '' }}</b>
        </button>
      </div>
      <div class="az-table" v-if="visible.length" :aria-busy="loading">
        <div class="az-caption">
          <strong>{{ t('待办队列', 'Work queue') }} · {{ shown.length }}</strong
          ><span>{{ t('按内部回复期限排序', 'By internal deadline') }}</span>
        </div>
        <div class="az-grid az-table-labels">
          <span>{{ t('买家咨询', 'Conversation') }}</span
          ><span>{{ t('店铺 / 站点', 'Store / site') }}</span
          ><span>{{ t('负责人', 'Owner') }}</span
          ><span>{{ t('回复提醒', 'Internal target') }}</span
          ><span></span>
        </div>
        <button
          class="az-grid az-row"
          :data-priority="priority(row, now)"
          v-for="row in shown"
          :key="row.key"
          @click="open(row)"
        >
          <div class="az-preview">
            <span class="az-intent-tag" :data-intent="queueIntent(row.chat)">{{
              queueIntent(row.chat) === 'returns'
                ? t('售后', 'Returns')
                : queueIntent(row.chat) === 'shipping'
                  ? t('物流', 'Ship')
                  : queueIntent(row.chat) === 'product'
                    ? t('商品', 'Product')
                    : queueIntent(row.chat) === 'order'
                      ? t('订单', 'Order')
                      : ''
            }}</span>
            <span class="az-avatar" :data-site="row.box.amazon.site" aria-hidden="true">{{
              Array.from(row.chat.customer)[0]?.toUpperCase() || '?'
            }}</span>
            <div>
              <strong>{{ row.chat.customer || t('访客', 'Visitor') }}</strong>
              <small>#{{ row.chat.id }}</small>
              <p>{{ row.chat.preview || t('查看公开邮件', 'Open mail') }}</p>
            </div>
          </div>
          <div class="az-store">
            <b>{{ row.box.amazon.site }}</b
            ><span>{{ row.box.name }}</span>
          </div>
          <div class="az-owner">{{ row.chat.assignee || t('未分配', 'Unassigned') }}</div>
          <div class="az-deadline" :class="priority(row, now)"><i></i>{{ dueText(row, now, zh) }}</div>
          <t-icon name="chevron-right" />
        </button>
        <div v-if="!shown.length" class="az-empty">
          {{ t('没有符合条件的待办', 'No matching open conversations') }}
        </div>
        <button class="az-more" v-if="hasMore" @click="loadMore" :disabled="loading">
          {{ t('加载更多会话', 'Load more') }}
        </button>
      </div>
      <p class="az-tip">
        <t-icon name="info-circle" />{{
          t(
            '仅统计已加载的处理中会话。剩余 4 小时内或逾期的排在前面。提醒不是平台绩效；实际回复和免回复状态请在卖家平台确认。',
            'Counts cover loaded open threads. Urgent includes due within four hours and overdue. Verify actual reply status in Seller Central.',
          )
        }}
      </p>
    </template>
  </section>
</template>
