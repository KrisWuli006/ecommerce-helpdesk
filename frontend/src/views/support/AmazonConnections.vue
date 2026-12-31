<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { useMenuStore } from '@/stores/menu'
import {
  supportAPI as api,
  type MerchantConnection,
  type MerchantAction,
  type MerchantResult,
} from '@/api/support'
import { amazonRedirect, centralPortal, selectedSeats, changedSeats, needsRenewal } from './merchantAccess'
import { errorCode } from './state'
import { confirmDeskAction } from './deskDialog'
import InboundCheck from './InboundCheck.vue'
import './connections.css'
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const menu = useMenuStore()
const { locale } = useI18n()
const t = (cn: string, en: string) => (locale.value.startsWith('zh') ? cn : en)
const stores = ref<MerchantConnection[]>([])
const selected = ref('')
const shop = computed(() => stores.value.find((s) => s.binding === selected.value))
const review = ref<string[]>([])
const running = ref(false),
  alert = ref(''),
  notice = ref('')
const ready = computed(() => !!shop.value?.profile)
const demo = computed(() => shop.value?.mode === 'demo')
const portal = computed(() => centralPortal(shop.value?.seller_central))
const liveCount = computed(() => stores.value.filter((s) => s.seats.some((x) => x.active)).length)
const changed = computed(() => !!shop.value && changedSeats(shop.value, review.value))
const identity = computed(() => [auth.user?.id, auth.effectiveTenantId].join(':'))
const stateLabel = (s: MerchantConnection['state']) =>
  ({
    delegated: t('客服已开通', 'Staffed'),
    connected: t('待分配坐席', 'Choose agents'),
    paused: t('接待已暂停', 'Paused'),
    disconnected: t('未连接', 'Disconnected'),
    reauthorize: t('需重新授权', 'Renew access'),
    setup: t('待配置', 'Setup needed'),
  })[s]
const eventTitle = (s: string) =>
  (
    ({
      demo_connected: t('模拟店铺已连接', 'Sample connected'),
      connected: t('商家已授权', 'Merchant authorized'),
      disconnect: t('已解除本地连接', 'Local access removed'),
      seats: t('更新客服委托', 'Agent access changed'),
      check: t('核验店铺', 'Store verified'),
      reauthorize: t('授权失效', 'Authorization expired'),
    }) as Record<string, string>
  )[s] || t('状态变更', 'Status update')
const when = (v?: string) =>
  v
    ? new Date(v).toLocaleString(locale.value.startsWith('zh') ? 'zh-CN' : 'en-GB', {
        year: 'numeric',
        month: 'short',
        day: 'numeric',
        hour: '2-digit',
        minute: '2-digit',
      })
    : '—'
let control: AbortController | undefined
let alive = true
function choose(s: MerchantConnection) {
  selected.value = s.binding
  review.value = selectedSeats(s)
  notice.value = ''
  alert.value = ''
}
function describe(e: unknown) {
  const { code, status } = errorCode(e)
  const known: Record<string, string> = {
    AMAZON_OAUTH_CONFIG_REQUIRED: t(
      '尚未配置 Amazon 应用、HTTPS 回调或加密密钥，请联系部署管理员。',
      'Configure the Amazon application, HTTPS callback and grant encryption key.',
    ),
    AMAZON_AUTH_EXPIRED: t(
      '授权已过期或已处理，请用原工作空间和浏览器重新发起。',
      'Authorization expired or already used. Restart in the same browser and workspace.',
    ),
    AMAZON_SELLER_MISMATCH: t(
      '登录的卖家与此店铺不符，未连接。请在 Amazon 选择正确账号。',
      'Seller mismatch. Nothing linked. Choose the correct seller in Amazon.',
    ),
    AMAZON_MARKET_NOT_ACTIVE: t(
      '卖家未开通目标站点，或授权不属于该站点。',
      'The seller does not participate in the selected marketplace.',
    ),
    AMAZON_CONNECTION_CHANGED: t(
      '授权状态已变化。已重新读取，请核对后操作。',
      'Connection changed. Review the updated permissions.',
    ),
    AMAZON_REAUTHORIZE: t(
      '授权失效，客服权限已暂停。请商家重新授权。',
      'Authorization no longer valid. Access suspended. Reauthorize.',
    ),
    AMAZON_ORIGIN_MISMATCH: t(
      '请从登记的 HTTPS 工作台地址发起授权。',
      'Open the registered HTTPS site to connect.',
    ),
    AMAZON_AUTH_DENIED: t(
      '未获得所需授权，请核对应用角色和卖家授权。',
      'Check the application roles and seller consent.',
    ),
  }
  return (
    known[code] ||
    (status === 429
      ? t('核验过于频繁，请稍后再试。', 'Too many checks. Try again later.')
      : status === 403 || status === 404
        ? t('仅指定的商家授权人可操作。', 'Only the designated merchant may make this change.')
        : t('未能确认店铺状态，请刷新后查看。', 'Unable to confirm the store state. Refresh and check.'))
  )
}
async function load(returned = false) {
  control?.abort()
  const ctrl = (control = new AbortController())
  running.value = true
  alert.value = ''
  notice.value = ''
  try {
    let message = ''
    if (returned) {
      try {
        const result = await api.completeMerchant(ctrl.signal)
        if (ctrl.signal.aborted) return
        if (result.next_url) {
          goToAmazon(result.next_url, true)
          return
        }
        if (!result.connection) throw Error()
        selected.value = result.connection.binding
        message = t(
          '已核验店铺。选择坐席并确认后，客服才能读取来信。',
          'Store verified. Select agents and confirm to enable access.',
        )
      } catch (e) {
        if (ctrl.signal.aborted) return
        alert.value = describe(e)
      }
      if (!ctrl.signal.aborted) await router.replace('/platform/amazon/connections')
    } else if (route.query.result === 'restart') {
      alert.value = t(
        '商家未完成授权或浏览器会话失效，未更改原权限。',
        'Authorization did not complete. Existing access was not changed.',
      )
      await router.replace('/platform/amazon/connections')
    }
    const data = await api.connections(ctrl.signal)
    if (ctrl.signal.aborted) return
    stores.value = data
    const current = data.find((s) => s.binding === selected.value) || data[0]
    selected.value = current?.binding || ''
    review.value = current ? selectedSeats(current) : []
    notice.value = message
    menu.refreshSupportAccess()
  } catch (e) {
    if (!ctrl.signal.aborted) {
      stores.value = []
      review.value = []
      alert.value = describe(e)
    }
  } finally {
    if (!ctrl.signal.aborted) running.value = false
  }
}
function goToAmazon(url: string, continuation: boolean) {
  const target = amazonRedirect(url, continuation)
  if (!target) throw Error('Unknown authorization destination')
  const anchor = document.createElement('a')
  anchor.href = target
  anchor.referrerPolicy = 'no-referrer'
  anchor.rel = 'noreferrer'
  anchor.click()
}
async function request(action: MerchantAction, selectedKeys?: string[]) {
  const current = shop.value
  if (!current || running.value || !alive) return
  const basis = identity.value
  const targets = selectedKeys || []
  const isPause = action === 'seats' && !targets.length
  const names = current.seats
    .filter((s) => targets.includes(s.key))
    .map((s) => s.label)
    .join('、')
  if (action !== 'check') {
    const label =
      action === 'start'
        ? demo.value
          ? t('连接模拟店铺', 'Connect sample')
          : t('前往 Amazon 授权', 'Continue to Amazon')
        : action === 'disconnect'
          ? t('解除连接', 'Disconnect')
          : isPause
            ? t('暂停接待', 'Pause service')
            : t('确认开通', 'Confirm delegation')
    const message =
      action === 'start'
        ? demo.value
          ? t(
              '只连接本地虚构店铺，不会打开 Amazon。连接后需重新选择坐席。',
              'Connect the local fixture only. Select agents again after connecting.',
            )
          : t(
              '商家本人将在 Amazon 登录并确认应用角色。授权成功后原坐席不自动继承，请重新选择。',
              'Sign in on Amazon and review the app roles. After authorization, select your agents again.',
            )
        : action === 'disconnect'
          ? t(
              '将清除本地卖家授权，并停止该店所有坐席访问。Amazon 侧请另到「管理您的应用」禁用授权，邮箱转发也需单独关闭。',
              'Delete the local grant and stop all delegated access. Disable the app on Amazon and stop mailbox forwarding separately.',
            )
          : isPause
            ? t(
                '所有坐席将失去该店的工作台访问权限。保留卖家授权，可再次分配。',
                'Remove all agents from this store. Seller authorization stays connected.',
              )
            : t(
                '仅以下坐席可按配置处理本店来信：',
                'Grant the configured permissions to these agents only: ',
              ) +
              names +
              t('。未选中的坐席将停止接待。', '; unselected agents will lose access.')
    if (
      !(await confirmDeskAction(
        label + ' · ' + current.name,
        message,
        label,
        t('取消', 'Cancel'),
        action === 'disconnect' || isPause,
      ))
    )
      return
    if (
      !alive ||
      identity.value !== basis ||
      shop.value?.version !== current.version ||
      shop.value?.binding !== current.binding
    )
      return
  }
  if (running.value) return
  control?.abort()
  const ctrl = (control = new AbortController())
  alert.value = ''
  notice.value = ''
  running.value = true
  try {
    const result: MerchantResult = await api.manage(
      current.binding,
      action,
      current.version,
      ctrl.signal,
      targets,
    )
    if (ctrl.signal.aborted) return
    if (result.next_url) {
      goToAmazon(result.next_url, false)
      return
    }
    const updated = result.connection
    if (!updated || updated.binding !== current.binding || updated.site !== current.site) throw Error()
    stores.value = stores.value.map((s) => (s.binding === updated.binding ? updated : s))
    choose(updated)
    menu.refreshSupportAccess()
    notice.value =
      action === 'check'
        ? t('已重新核验此站点。', 'Store rechecked.')
        : action === 'disconnect'
          ? t('本地连接已解除，坐席访问已关闭。', 'Local connection removed. Agent access stopped.')
          : action === 'start'
            ? t('模拟店铺已连接，请选择坐席。', 'Sample connected. Choose agents.')
            : isPause
              ? t('已暂停本店客服。', 'Service paused.')
              : t('已保存本店接待权限。', 'Agent access saved.')
  } catch (e) {
    if (ctrl.signal.aborted) return
    const reason = describe(e)
    await load()
    if (alive && identity.value === basis) alert.value = reason
  } finally {
    if (!ctrl.signal.aborted) running.value = false
  }
}
function visibility() {
  if (document.hidden) {
    control?.abort()
    stores.value = []
    review.value = []
    running.value = false
  } else if (alive) void load()
}
watch(
  identity,
  () => {
    selected.value = ''
    stores.value = []
    review.value = []
    control?.abort()
    if (!document.hidden) void load()
  },
  { flush: 'sync' },
)
onMounted(() => {
  document.addEventListener('visibilitychange', visibility)
  void load(route.path.endsWith('/return'))
})
onBeforeUnmount(() => {
  alive = false
  control?.abort()
  document.removeEventListener('visibilitychange', visibility)
})
</script>

<template>
  <section
    class="amz-page mc-page"
    :aria-label="t('店铺授权与客服委托', 'Seller and agent access')"
    :aria-busy="running"
  >
    <header class="az-head">
      <div>
        <div class="az-eyebrow">AMAZON · {{ t('商家中心', 'MERCHANT CENTER') }}</div>
        <h1>{{ t('店铺授权与客服委托', 'Seller and agent access') }}</h1>
        <p>
          {{
            t(
              '商家在 Amazon 登录，回到这里核对店铺，再决定谁能接待。',
              'Sign in on Amazon, verify your store here, then decide who can serve it.',
            )
          }}
        </p>
      </div>
      <div class="az-buttons">
        <button
          class="az-icon"
          :aria-label="t('刷新授权', 'Refresh access')"
          :disabled="running"
          @click="load()"
        >
          <t-icon :name="running ? 'loading' : 'refresh'" />
        </button>
        <button class="az-outline" @click="router.push('/platform/amazon')">
          <t-icon name="arrow-left" />{{ t('多店队列', 'Queue') }}
        </button>
      </div>
    </header>
    <div v-if="alert" class="az-issue" role="alert">
      {{ alert }} <button :disabled="running" @click="load()">{{ t('刷新', 'Refresh') }}</button>
    </div>
    <div v-if="notice" class="mc-notice" role="status"><t-icon name="check-circle" />{{ notice }}</div>
    <div v-if="!shop" class="az-empty">
      <t-loading v-if="running" />
      <template v-else>
        <t-icon name="shop" size="36px" />
        <h3>{{ t('当前空间没有分配给你的授权邀请', 'No merchant invitation in this workspace') }}</h3>
        <p>
          {{
            t(
              '请管理员先绑定卖家、站点、收件箱和指定商家授权人。不要向客服提供 Amazon 登录信息。',
              'Ask the administrator to assign your seller, marketplace, inbox and authorizer. Never send an Amazon login to an agent.',
            )
          }}
        </p>
      </template>
    </div>
    <div v-else class="mc-body">
      <aside class="mc-stores">
        <div class="mc-heading">
          <h2>{{ t('我的店铺', 'My stores') }}</h2>
          <span>{{ liveCount }} / {{ stores.length }} {{ t('接待中', 'staffed') }}</span>
        </div>
        <button
          v-for="s in stores"
          :key="s.binding"
          :aria-pressed="shop.binding === s.binding"
          :disabled="running"
          @click="choose(s)"
        >
          <i>{{ s.site }}</i
          ><span
            ><strong>{{ s.name }}</strong
            ><small
              >{{ stateLabel(s.state) }} · {{ selectedSeats(s).length }} {{ t('位坐席', 'agents') }}</small
            ></span
          ><t-icon name="chevron-right" />
        </button>
        <p>
          {{
            t(
              '每个站点分开授权和分配。撤销一店，不改变其他店的接待权限。',
              'Each marketplace is managed separately. Local changes here apply only to the selected store.',
            )
          }}
        </p>
      </aside>
      <main class="mc-panel">
        <div class="mc-status">
          <div>
            <span class="mc-mark">{{
              demo ? t('本地模拟', 'Local fixture') : shop.draft_app ? t('测试应用', 'Draft app') : 'SP-API'
            }}</span>
            <strong>{{ shop.name }}</strong>
          </div>
          <span class="mc-chip" :class="{ on: shop.state === 'delegated' }">{{
            stateLabel(shop.state)
          }}</span>
        </div>
        <div class="mc-steps">
          <span :class="{ on: ready }"><i>1</i>{{ t('商家授权', 'Consent') }}</span>
          <span :class="{ on: shop.profile?.participating }"
            ><i>2</i>{{ t('核验店铺', 'Verification') }}</span
          >
          <span :class="{ on: shop.seats.some((s) => s.active) }"><i>3</i>{{ t('分配坐席', 'Agents') }}</span>
        </div>
        <section class="mc-block">
          <div class="mc-heading">
            <h2>{{ t('卖家信息', 'Seller details') }}</h2>
            <button v-if="ready" class="mc-link" :disabled="running" @click="request('check')">
              <t-icon name="refresh" />{{ t('重新核验', 'Verify again') }}
            </button>
          </div>
          <dl class="mc-details">
            <div>
              <dt>{{ t('卖家 ID', 'Seller ID') }}</dt>
              <dd>{{ shop.masked_seller }}</dd>
            </div>
            <div>
              <dt>{{ t('目标站点', 'Marketplace') }}</dt>
              <dd>{{ shop.site }} · {{ shop.marketplace_id }}</dd>
            </div>
            <template v-if="shop.profile">
              <div>
                <dt>{{ t('店铺名称', 'Store name') }}</dt>
                <dd>{{ shop.profile.store_name || '—' }}</dd>
              </div>
              <div>
                <dt>{{ t('币种 / 语言', 'Currency / language') }}</dt>
                <dd>{{ shop.profile.currency || '—' }} · {{ shop.profile.language || '—' }}</dd>
              </div>
              <div>
                <dt>{{ t('上次核验', 'Last verified') }}</dt>
                <dd>{{ when(shop.checked_at) }}</dd>
              </div>
              <div>
                <dt>{{ t('授权时间', 'Authorized') }}</dt>
                <dd>{{ when(shop.authorized_at) }}</dd>
              </div>
            </template>
          </dl>
          <p v-if="shop.profile?.has_suspended_listings" class="mc-caution">
            {{
              t(
                '该站点存在暂停销售的商品，请在卖家平台核对。',
                'Some listings are suspended. Review them in Seller Central.',
              )
            }}
          </p>
          <p v-if="shop.state === 'setup'" class="mc-caution">
            {{
              t(
                '需要管理员完成 SP-API 应用、HTTPS 回调和服务端凭据配置。',
                'Administrator setup is required for the SP-API app, HTTPS callback and server credentials.',
              )
            }}
          </p>
          <p v-else-if="needsRenewal(shop, Date.now())" class="mc-caution">
            {{ t('请商家重新授权，完成后重新选择坐席。', 'Renew this application and select agents again.') }}
            {{ shop.renew_at ? when(shop.renew_at) : '' }}
          </p>
          <p v-if="demo" class="mc-helper">
            {{
              t(
                '虚构店铺。此处只演示委托与撤销，不访问 Amazon。',
                'Fictional store. No connection to Amazon.',
              )
            }}
          </p>
          <p v-else class="mc-helper">
            {{
              t(
                '由商家本人在 Amazon 完成登录和二次验证。工作台不接收密码、验证码或登录 Cookie。',
                'The merchant signs in and completes verification on Amazon. No passwords, one-time codes or Amazon login cookies are requested here.',
              )
            }}
          </p>
          <div class="mc-controls">
            <button
              v-if="!ready || (!demo && needsRenewal(shop, Date.now()))"
              class="mc-primary"
              :disabled="running || shop.state === 'setup'"
              @click="request('start')"
            >
              <t-icon name="secured" />{{
                demo ? t('连接模拟店铺', 'Connect sample') : t('前往 Amazon 授权', 'Authorize on Amazon')
              }}
            </button>
            <a v-if="portal" :href="portal" rel="noopener noreferrer" target="_blank">{{
              t('卖家平台 ↗', 'Seller Central ↗')
            }}</a>
            <button
              v-if="shop.state !== 'disconnected' && shop.version !== 'none'"
              class="mc-remove"
              :disabled="running"
              @click="request('disconnect')"
            >
              {{ t('解除连接', 'Disconnect') }}
            </button>
          </div>
        </section>
        <section class="mc-block">
          <div class="mc-heading">
            <h2>{{ t('客服委托', 'Agent access') }}</h2>
            <span>{{ t('已选', 'Selected') }} {{ review.length }} / {{ shop.seats.length }}</span>
          </div>
          <p class="mc-helper">
            {{
              t(
                '只选择需要处理这家店来信的人。坐席可查本店知识，不会得到卖家登录权限。',
                'Select only the people who need this inbox and store knowledge. This does not grant a Seller Central login.',
              )
            }}
          </p>
          <label v-for="seat in shop.seats" :key="seat.key" class="mc-seat">
            <input type="checkbox" class="mc-seat-native" :value="seat.key" v-model="review" :disabled="running || !ready" />
            <span class="mc-seat-check" :class="{ on: review.includes(seat.key) }" aria-hidden="true">
              <t-icon v-if="review.includes(seat.key)" name="check" size="13px" />
            </span>
            <span class="mc-seat-info"
              ><strong>{{ seat.label }}</strong
              ><small class="mc-seat-perms">
                <span class="mc-perm-tag">{{ t('查看来信', 'View mail') }}</span>
                <span v-if="seat.review" class="mc-perm-tag">{{ t('核对订单与草稿', 'Order checks & drafts') }}</span>
                <span v-if="seat.manage" class="mc-perm-tag">{{ t('接手与解决', 'Claim & resolve') }}</span>
              </small></span
            >
            <em v-if="seat.active">{{ t('接待中', 'Active') }}</em>
          </label>
          <p v-if="!shop.seats.length" class="mc-helper">
            {{ t('尚未配置可委托的坐席。', 'No agents have been provisioned.') }}
          </p>
          <div class="mc-controls">
            <button
              class="mc-primary"
              :disabled="running || !ready || !changed"
              @click="request('seats', [...review])"
            >
              {{ review.length ? t('保存接待权限', 'Save access') : t('暂停接待', 'Pause service') }}
            </button>
            <button
              v-if="shop.seats.some((s) => s.active) && review.length"
              class="mc-ghost"
              :disabled="running"
              @click="request('seats', [])"
            >
              {{ t('暂停接待', 'Pause service') }}
            </button>
          </div>
        </section>
        <InboundCheck
          :key="shop.binding + ':' + shop.version"
          :shop="shop"
          :binding="shop.binding"
          :site="shop.site"
          :demo="demo"
          :allowed="!!shop.can_check_mail"
          :disabled="running"
        />
        <section class="mc-block mc-scopes">
          <h2>{{ t('接待范围', 'Scope of access') }}</h2>
          <p>
            <t-icon name="mail" />{{
              t(
                '收件：需单独接通本店已核实的邮件收件箱。',
                'Incoming: connect the approved mailbox separately.',
              )
            }}
          </p>
          <p>
            <t-icon name="file-search" />{{
              t(
                '订单：人工点击后只读核对，不修改订单、不退款。',
                'Orders: explicit read-only checks. No changes or refunds.',
              )
            }}
          </p>
          <p>
            <t-icon name="edit" />{{
              t(
                '回复：复制草稿，在已授权的卖家平台或邮箱人工发出。',
                'Reply: copy a draft, then send manually through an approved channel.',
              )
            }}
          </p>
        </section>
        <details class="mc-block mc-events">
          <summary>{{ t('授权记录', 'Access history') }} · {{ shop.events.length }}</summary>
          <div v-for="e in shop.events" :key="e.at + e.action">
            <span>{{ eventTitle(e.action) }} · {{ e.seat_count }} {{ t('位坐席', 'agents') }}</span
            ><time>{{ when(e.at) }}</time>
          </div>
        </details>
      </main>
    </div>
  </section>
</template>
