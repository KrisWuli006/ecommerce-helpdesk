<script setup lang="ts">
import { ref, onBeforeUnmount, computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { supportAPI as api, type InboundHealth, type MerchantConnection } from '@/api/support'
import { errorCode } from './state'
const props = defineProps<{
  shop?: MerchantConnection
  binding: string
  site: string
  demo: boolean
  disabled: boolean
  allowed: boolean
}>()
const { locale } = useI18n()
const t = (cn: string, en: string) => (locale.value.startsWith('zh') ? cn : en)
const health = ref<InboundHealth>()
const note = ref(''),
  copyNote = ref(''),
  marker = ref(''),
  busy = ref(false)
const active = computed(() => props.allowed && (!props.shop || props.shop.state === 'delegated'))
const status = computed(() => {
  const h = health.value
  if (!h) return ''
  if (h.demo) return t('本地样例 · 未接外部邮箱', 'Fixture · no external mail')
  if (h.needs_renewal) return t('请重新授权邮箱', 'Reconnect the mailbox')
  if (h.probe === 'seen') return t('测试邮件已到达', 'Test email received')
  if (h.probe === 'not_seen') return t('暂未看到测试邮件', 'Test email not observed')
  return h.incoming
    ? t('抽样看到来信', 'Inbound mail observed')
    : t('抽样未见来信', 'No incoming mail in sample')
})
let ctrl: AbortController | undefined
function clear() {
  ctrl?.abort()
  marker.value = ''
  busy.value = false
  note.value = ''
  health.value = undefined
  copyNote.value = ''
}
watch(() => [props.binding, props.site, props.allowed, props.shop?.version].join(':'), clear, {
  flush: 'sync',
})
onBeforeUnmount(clear)
async function copy(value: string) {
  const origin = props.binding
  try {
    await navigator.clipboard.writeText(value)
    if (origin === props.binding) copyNote.value = t('已复制', 'Copied')
  } catch {
    if (origin === props.binding)
      copyNote.value = t('请选中文字手动复制', 'Select the text and copy it manually.')
  }
}
function createMarker() {
  if (props.demo || !active.value) return
  marker.value =
    'ISLE-CHECK-' +
    Array.from(crypto.getRandomValues(new Uint8Array(8)), (v) => v.toString(16).padStart(2, '0'))
      .join('')
      .toUpperCase()
  health.value = undefined
  copyNote.value = ''
}
async function inspect() {
  if (!active.value || props.disabled || busy.value) return
  ctrl?.abort()
  const request = (ctrl = new AbortController())
  busy.value = true
  health.value = undefined
  note.value = ''
  try {
    const info = await api.inbound(props.binding, request.signal, marker.value || undefined)
    if (request.signal.aborted) return
    if (info.site !== props.site || info.demo !== props.demo) throw Error('Wrong marketplace')
    health.value = info
  } catch (e) {
    if (request.signal.aborted) return
    const { status } = errorCode(e)
    note.value =
      status === 404 || status === 403
        ? t(
            '请让该店已获委托的坐席检查渠道访问和邮箱对应关系。',
            'An assigned agent must check the channel and mailbox mapping.',
          )
        : t('检查未完成，请确认渠道在线后重试。', 'Check incomplete. Verify the mail service and try again.')
  } finally {
    if (!request.signal.aborted) busy.value = false
  }
}
</script>
<template>
  <section
    :class="['mail-proof', shop ? 'mc-block' : 'mail-proof-queue']"
    :aria-label="t('买家消息收件检查', 'Buyer email delivery')"
  >
    <header>
      <h2><t-icon name="mail" />{{ t('买家消息收件', 'Buyer email delivery') }} · {{ site }}</h2>
      <button v-if="active" class="proof-button" :disabled="disabled || busy" @click="inspect">
        <t-icon :name="busy ? 'loading' : 'search'" />{{
          busy
            ? t('检查中…', 'Checking…')
            : marker
              ? t('检查测试邮件', 'Find test email')
              : t('检查收件', 'Check inbox')
        }}
      </button>
    </header>
    <template v-if="shop">
      <p v-if="demo">
        {{
          t(
            '地址仅用于本机模拟，请勿配置到真实卖家后台。',
            'This sample address is not a real notification destination.',
          )
        }}
      </p>
      <div class="proof-address">
        <code>{{ shop.notification_address }}</code>
        <button v-if="!demo" class="proof-button" @click="copy(shop.notification_address)">
          {{ t('复制收件地址', 'Copy address') }}
        </button>
      </div>
      <p class="proof-steps-text">
        {{
          t(
            '先确认收件箱已通过 IMAP 或转发接通，再到对应站点卖家平台配置买家消息收件地址：',
            'Connect this inbox via IMAP or forwarding, then configure Buyer Messages on Seller Central:',
          )
        }}
      </p>
      <div class="proof-path" aria-label="Seller Central path">
        <span>{{ t('设置', 'Settings') }}</span>
        <t-icon name="chevron-right" size="12px" />
        <span>{{ t('通知首选项', 'Notification Preferences') }}</span>
        <t-icon name="chevron-right" size="12px" />
        <span>{{ t('消息', 'Messaging') }}</span>
        <t-icon name="chevron-right" size="12px" />
        <b>{{ t('买家消息', 'Buyer Messages') }}</b>
      </div>
      <p>
        {{
          t(
            '订单通知、退款和投递失败应单独分流。仅收到系统通知，不能证明已收到买家咨询。',
            'Route order, refund and delivery failure alerts separately. A notification alone is not proof of a buyer inquiry.',
          )
        }}
      </p>
      <p v-if="!active">
        {{
          t(
            '开通后，由本店坐席在多店队列选择单店并检查收件。',
            'After delegation, ask an assigned agent to select this store in the queue and check delivery.',
          )
        }}
      </p>
    </template>
    <template v-if="active">
      <p v-if="!shop">
        {{
          t(
            '抽查本店最近 3 条处理中会话的最新公开消息，不读取其他店。',
            'Check the latest public page of up to three open threads in this inbox only.',
          )
        }}
      </p>
      <div v-if="health" role="status" class="proof-result">
        <strong>{{ status }}</strong>
        <span
          >{{ health.sampled }} {{ t('条会话', 'threads') }} · {{ health.incoming }}
          {{ t('封公开来信', 'public incoming') }}</span
        >
        <span v-if="health.newest"
          >{{ t('样本最新来信', 'Latest in sample') }}
          {{ new Date(health.newest * 1000).toLocaleString() }}</span
        >
        <span v-if="health.imap !== undefined && !demo"
          >IMAP · {{ health.imap ? t('已启用', 'enabled') : t('未启用', 'disabled') }}</span
        >
        <p>
          {{
            t(
              '只检查当前渠道样本。未命中不代表没有邮件；命中也不能验证发件人身份或全量同步。',
              'Sample only. A match proves neither sender identity nor complete coverage. A miss does not mean no mail arrived.',
            )
          }}
        </p>
      </div>
      <div v-if="note" role="alert" class="proof-warn">{{ note }}</div>
      <details v-if="!demo">
        <summary>{{ t('用一封普通测试邮件验证路由', 'Verify routing with a test email') }}</summary>
        <p>
          {{
            t(
              '从外部测试邮箱向商家确认过的收件地址发一封新邮件。正文只放下方标记，不加签名。15 分钟内点检查。此操作不向 Amazon 买家发信。',
              'From a separate test mailbox, send a new ordinary email to the verified inbox. Use only the marker below as the body, without a signature. Check within 15 minutes. Do not message a buyer.',
            )
          }}
        </p>
        <div class="proof-address">
          <button class="proof-button" :disabled="disabled || busy" @click="createMarker">
            {{ marker ? t('重新生成', 'Generate again') : t('生成测试标记', 'Generate marker') }}
          </button>
          <code v-if="marker">{{ marker }}</code>
          <button v-if="marker" class="proof-button" @click="copy(marker)">
            {{ t('复制标记', 'Copy marker') }}
          </button>
        </div>
      </details>
    </template>
    <small v-if="copyNote" role="status">{{ copyNote }}</small>
  </section>
</template>

<style scoped>
.mail-proof {
  font-size: var(--app-text-md);
  color: var(--td-text-color-secondary);
  line-height: 1.65;
}
.mail-proof-queue {
  padding: 15px 18px;
  margin: 15px 34px 0;
  border: 1px solid var(--isle-border);
  border-radius: var(--isle-radius-card);
  background: var(--td-bg-color-container);
}
.mail-proof header,
.proof-address,
.proof-result,
.mail-proof h2,
.proof-button {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 12px;
}
.mail-proof header {
  justify-content: space-between;
  margin-bottom: 8px;
}
.mail-proof h2 {
  color: var(--td-text-color-primary);
  margin: 0;
  font-size: var(--app-text-lg);
  font-weight: 610;
  gap: 7px;
}
.mail-proof p {
  margin: 5px 0;
  font-size: var(--app-text-sm);
}
.proof-button,
.mail-proof summary {
  font: inherit;
  font-weight: 530;
  color: var(--isle-strong);
  cursor: pointer;
}
.proof-button {
  border: 1px solid var(--isle-border);
  background: var(--td-bg-color-container);
  border-radius: var(--app-radius-md);
  padding: 5px 11px;
  gap: 5px;
}
.proof-button:hover:not(:disabled) {
  background: var(--isle-selected);
}
.proof-button:disabled {
  opacity: 0.55;
  cursor: default;
}
.proof-address,
.proof-result {
  background: var(--isle-surface);
  border-radius: var(--app-radius-md);
  border: 1px solid var(--isle-border);
  padding: 9px 12px;
  margin: 9px 0;
}
.proof-result p {
  flex-basis: 100%;
  margin: 0;
}
.proof-result strong,
.mail-proof small {
  color: var(--isle-strong);
}
.proof-address code {
  user-select: all;
  overflow-wrap: anywhere;
  font-family: var(--app-font-family-mono);
  color: var(--td-text-color-primary);
  font-size: var(--app-text-md);
}
.proof-steps-text {
  margin-top: 10px;
}
.proof-path {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px;
  margin: 6px 0 10px;
  color: var(--td-text-color-secondary);
}
.proof-path span,
.proof-path b {
  font-size: var(--app-text-xs);
  font-weight: 560;
  padding: 2px 8px;
  border-radius: var(--app-radius-sm);
  background: var(--td-bg-color-secondarycontainer);
  border: 1px solid var(--isle-border);
}
.proof-path b {
  color: var(--isle-strong);
  background: var(--isle-selected);
  border-color: color-mix(in srgb, var(--isle-strong) 25%, var(--isle-border));
}
.proof-warn {
  color: var(--td-error-color);
}
.mail-proof summary {
  margin-top: 11px;
}
@media (max-width: 760px) {
  .mail-proof-queue {
    margin: 12px;
  }
  .mail-proof h2 {
    font-size: var(--app-text-base);
  }
  .proof-button {
    font-size: var(--app-text-sm);
  }
}
</style>
