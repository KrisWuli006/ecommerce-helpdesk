<script setup lang="ts">
import { computed, ref, onBeforeUnmount, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { supportAPI, type AmazonOrder, type AmazonStore } from '@/api/support'
import { errorCode } from './state'
const props = defineProps<{
  store: AmazonStore
  binding: string
  conversation: number
  revision: string
  enabled: boolean
  canReview: boolean
}>()
const emit = defineEmits<{ refresh: [] }>()
const { locale } = useI18n()
const t = (cn: string, en: string) => (locale.value.startsWith('zh') ? cn : en)
const record = ref<AmazonOrder>()
const loading = ref(false)
const warning = ref('')
let active: AbortController | undefined
const states: Record<string, string> = {
  PENDING_AVAILABILITY: '等待供货',
  PENDING: '待确认',
  UNSHIPPED: '尚未发货',
  PARTIALLY_SHIPPED: '部分发货',
  SHIPPED: '已发货',
  CANCELLED: '已取消',
  UNFULFILLABLE: '无法履约',
  UNKNOWN: '待核对',
}
const actions: Record<string, string> = {
  confirmCustomizationDetails: '确认定制',
  confirmDeliveryDetails: '确认配送',
  legalDisclosure: '法定说明',
  confirmOrderDetails: '确认订单',
  confirmServiceDetails: '确认服务',
  warranty: '保修',
  digitalAccessKey: '数字访问码',
  unexpectedProblem: '异常情况',
  invoice: '发票',
}
const mode = computed(() =>
  props.store.mode === 'demo'
    ? t('模拟订单', 'Fixture')
    : props.store.mode === 'sp-api' || props.store.mode === 'oauth'
      ? t('只读查询', 'Read only')
      : t('仅邮件', 'Email only'),
)
function clear() {
  active?.abort()
  loading.value = false
  record.value = undefined
  warning.value = ''
}
watch(
  () => [props.binding, props.conversation, props.revision, props.canReview, props.store.mode].join(':'),
  clear,
)
onBeforeUnmount(clear)
async function lookup() {
  if (loading.value || !props.canReview || !props.enabled || props.store.mode === 'inbox') return
  clear()
  const c = (active = new AbortController())
  loading.value = true
  try {
    const r = await supportAPI.order(props.binding, props.conversation, props.revision, c.signal)
    if (c.signal.aborted) return
    if (r.site !== props.store.site || r.mode !== props.store.mode) throw Error('scope mismatch')
    record.value = r
    emit('refresh')
  } catch (e) {
    if (c.signal.aborted) return
    const { code, status } = errorCode(e)
    const errors: Record<string, string> = {
      AMAZON_NO_ORDER: t(
        '最近来信中未找到订单号，请在卖家平台核实。',
        'Order number not found in the latest messages.',
      ),
      AMAZON_MULTIPLE_ORDERS: t(
        '来信包含多个订单号，请在卖家平台核实。',
        'Multiple orders; check Seller Central.',
      ),
      AMAZON_ORDER_NOT_VERIFIED: t('订单和当前店铺未匹配。', 'No matching order in this store.'),
      AMAZON_GRANT_REQUIRED: t('当前卖家授权不可用，请联系管理员。', 'Authorization unavailable.'),
      AMAZON_LIMITED: t('查询过于频繁，请稍后重试。', 'Too many requests. Retry later.'),
      CONVERSATION_CHANGED: t('会话已更新，请重新核对。', 'Conversation changed. Review again.'),
    }
    warning.value = errors[code] || t('暂时无法核对，请稍后重试。', 'Unable to verify the order.')
    if ([401, 403, 404].includes(status) || code === 'CONVERSATION_CHANGED') emit('refresh')
  } finally {
    if (!c.signal.aborted) loading.value = false
  }
}
</script>
<template>
  <section class="az-order" :aria-label="t('亚马逊订单核对', 'Amazon order check')">
    <div class="az-order-title">
      <router-link class="az-back" to="/platform/amazon"
        ><t-icon name="arrow-left" />{{ t('多店队列', 'All stores') }}</router-link
      >
      <span class="az-site-pill">{{ store.site }}</span>
      <strong>Amazon · {{ store.site }}</strong>
      <span class="az-mode-pill">{{ mode }}</span>
      <button
        v-if="canReview && store.mode !== 'inbox'"
        class="wk-link"
        :disabled="loading || !enabled"
        @click="lookup"
      >
        <t-icon :name="loading ? 'loading' : 'search'" size="15px" />{{
          loading
            ? t('正在核对…', 'Checking…')
            : record
              ? t('重新核对', 'Recheck')
              : t('核对订单', 'Check order')
        }}
      </button>
      <a v-if="store.portal" :href="store.portal" target="_blank" rel="noopener noreferrer">{{
        t('卖家平台 ↗', 'Seller Central ↗')
      }}</a>
    </div>
    <div v-if="record" class="az-facts" role="status">
      <b class="az-order-suffix">{{ t('尾号', 'Ends in') }} {{ record.number_suffix }}</b>
      <span class="az-fulfill-pill">{{
        record.fulfilled_by === 'AMAZON' ? 'FBA' : record.fulfilled_by === 'MERCHANT' ? 'FBM' : '—'
      }}</span>
      <span class="az-state-pill" :data-status="record.status">{{ t(states[record.status] || '待核对', record.status) }}</span>
      <span class="az-unit-pill">{{ record.quantity }} {{ t('件', 'units') }}</span>
      <span v-if="record.asins.length" class="az-asin-pill">ASIN · {{ record.asins.join(' / ') }}</span>
    </div>
    <p v-if="record?.action_state === 'checked'">
      {{ t('平台返回的支持动作', 'Supported actions') }}：{{
        record.actions.map((a) => t(actions[a] || a, a)).join(' / ') || t('无已识别动作', 'None recognized')
      }}
    </p>
    <p v-if="record?.action_state === 'unavailable'">
      {{ t('订单已核对，消息动作列表暂不可用。', 'Order checked. Messaging actions unavailable.') }}
    </p>
    <p v-if="warning" role="alert">{{ warning }}</p>
    <p v-else>
      {{
        store.mode === 'demo'
          ? t(
              '虚构邮件和订单，仅演示核对与草稿，不会对外发送。',
              'Sample messages and orders only. No external delivery.',
            )
          : t(
              '请在对应站点核实买家与订单后手动回复。内部解决不等于平台已回复。',
              'Verify the buyer and order in Seller Central. Resolving here does not reply to Amazon.',
            )
      }}
    </p>
  </section>
</template>
