<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  supportAPI as api,
  type CopilotLang,
  type CopilotMode,
  type CopilotResult,
  type CopilotTone,
} from '@/api/support'
import { errorCode } from './state'
import { tasks } from './caseGraph'
import { confirmDeskAction } from './deskDialog'
import { reviewedInsert } from './draftReview'

const props = defineProps<{
  binding: string
  conversation: number
  revision: string
  editable: boolean
  canAct: boolean
  hasKnowledge: boolean
  draft: string
  amazon?: boolean
}>()

const emit = defineEmits<{
  apply: [text: string]
  handoff: []
  refresh: []
  notice: [text: string]
  openSource: [chunkId: string]
}>()

const { locale } = useI18n()
const t = (cn: string, en: string) => (locale.value.startsWith('zh') ? cn : en)

const tone = ref<CopilotTone>('professional')
const targetLang = ref<CopilotLang>('auto')
const loading = ref(false)
const reviewing = ref(false)
const busy = computed(() => loading.value || reviewing.value)
const activeMode = ref<CopilotMode>('draft')
const result = ref<CopilotResult | null>(null)
const errorText = ref('')
let controller: AbortController | undefined

const toneOptions = computed<{ key: CopilotTone; label: string }[]>(() => [
  { key: 'professional', label: t('标准', 'Standard') },
  { key: 'warm', label: t('亲和', 'Warm') },
  { key: 'concise', label: t('简短', 'Concise') },
])

const langOptions = computed<{ key: CopilotLang; label: string }[]>(() => [
  { key: 'auto', label: t('自动', 'Auto') },
  { key: 'en', label: 'EN' },
  { key: 'zh', label: t('中文', 'ZH') },
])

function clear() {
  controller?.abort()
  controller = undefined
  reviewing.value = false
  loading.value = false
  result.value = null
  errorText.value = ''
}

watch(() => [props.binding, props.conversation, props.revision, props.editable] as const, clear)

// A rewrite or translation is tied to the exact input, not only the ticket.
watch(
  () => props.draft,
  () => {
    if (activeMode.value !== 'draft' && (loading.value || result.value)) clear()
  },
)

onBeforeUnmount(clear)

async function run(mode: CopilotMode, chunkId?: string) {
  if (!props.editable || !props.canAct || busy.value) return
  if ((mode === 'rewrite' || mode === 'translate') && !props.draft.trim()) {
    errorText.value = t(
      '请先在下方输入或生成草稿，再执行润色或翻译。',
      'Enter a draft first to rewrite or translate.',
    )
    return
  }
  controller?.abort()
  const ctrl = (controller = new AbortController())
  loading.value = true
  result.value = null
  activeMode.value = mode
  errorText.value = ''
  try {
    const data = await api.copilot(
      props.binding,
      props.conversation,
      {
        revision: props.revision,
        mode,
        tone: tone.value,
        target_lang: mode === 'translate' && targetLang.value === 'auto' ? 'auto' : targetLang.value,
        draft: mode === 'draft' ? undefined : props.draft.trim(),
        chunk_id: chunkId,
      },
      ctrl.signal,
    )
    if (ctrl.signal.aborted) return
    if (!data.review || data.review.revision !== props.revision) {
      errorText.value = t(
        '未取得当前会话的复核信息，请刷新后重试。',
        'No review data for this case. Refresh and try again.',
      )
      return
    }
    result.value = data
  } catch (e) {
    if (ctrl.signal.aborted) return
    const { code, status } = errorCode(e)
    if (code === 'TRANSLATION_UNAVAILABLE') {
      errorText.value = t(
        '暂时没有完整译文。可用本店条款拟稿，或请管理员为本店配置翻译模型。',
        'No complete translation available. Draft from the store policy or configure a model for this store.',
      )
      return
    }
    errorText.value =
      code === 'SOURCE_CHANGED' || code === 'MEMORY_CHANGED'
        ? t('交接或原文已更新，请重新查证后生成。', 'Handoff or source changed. Review and try again.')
        : code === 'CONVERSATION_CHANGED'
          ? t('会话已更新，请核对最新消息后再生成。', 'Conversation updated. Refresh before generating.')
          : status === 401 || status === 403 || status === 404
            ? t('权限不足或会话不可用。', 'Permission unavailable.')
            : t('暂时无法生成建议草稿，请稍后重试。', 'Unable to prepare a draft right now.')
    if ([401, 403, 404].includes(status) || code === 'CONVERSATION_CHANGED') emit('refresh')
  } finally {
    if (controller === ctrl) loading.value = false
  }
}

async function applyText(text: string) {
  const preview = result.value
  if (!preview || !props.editable || !props.canAct || busy.value) return
  const { binding, conversation, revision, draft: previous } = props
  const ctrl = (controller = new AbortController())
  reviewing.value = true
  errorText.value = ''
  try {
    const outcome = await reviewedInsert({
      text,
      previous,
      review: preview.review,
      current: () =>
        !ctrl.signal.aborted &&
        result.value === preview &&
        props.binding === binding &&
        props.conversation === conversation &&
        props.revision === revision &&
        props.draft === previous &&
        props.editable &&
        props.canAct,
      confirm: () =>
        confirmDeskAction(
          t('替换当前草稿？', 'Replace this draft?'),
          t(
            '复核会话和依据后，替换编辑区内容。不会发送消息。',
            'Check this case and its sources, then replace the current text. Nothing will be sent.',
          ),
          t('复核并替换', 'Check & replace'),
          t('取消', 'Cancel'),
          false,
        ),
      verify: (stamp) => api.reviewCopilot(binding, conversation, stamp, ctrl.signal),
      insert: (value) => emit('apply', value),
    })
    if (ctrl.signal.aborted) return
    if (outcome === 'inserted') result.value = null
    if (outcome === 'too-long')
      errorText.value = t(
        '建议超过 2000 字，请改用简短语气。',
        'Over 2,000 characters. Try the concise tone.',
      )
    if (outcome === 'changed' || outcome === 'unverified')
      errorText.value = t(
        '复核未通过或编辑区已有变化，未替换草稿。',
        'Review incomplete or editor changed. Draft preserved.',
      )
  } catch (e) {
    if (ctrl.signal.aborted) return
    const { code, status } = errorCode(e)
    const lostAccess = [401, 403, 404].includes(status)
    if (lostAccess || status === 409) result.value = null
    errorText.value =
      code === 'ORDER_RECHECK_REQUIRED'
        ? t(
            '订单核对已过期，请重新核对订单并拟稿。',
            'Order check expired. Verify the order and draft again.',
          )
        : code === 'SOURCE_CHANGED'
          ? t(
              '引用的原文已变更或失效，请查看最新政策后重新拟稿。',
              'A source changed. Check the latest policy and draft again.',
            )
          : code === 'MEMORY_CHANGED'
            ? t(
                '交接已更新，请查看最新待办后重新拟稿。',
                'Handoff updated. Read the new checks and draft again.',
              )
            : code === 'CONVERSATION_CHANGED' || lostAccess
              ? t(
                  '来信、负责人或权限已变化，未替换草稿。',
                  'Message, owner or access changed. No draft replaced.',
                )
              : t(
                  '暂未完成复核，原草稿不变。请稍后重试。',
                  'Review unavailable. Draft preserved. Please retry.',
                )
    if (lostAccess || code === 'CONVERSATION_CHANGED') {
      emit('notice', errorText.value)
      emit('refresh')
    }
  } finally {
    if (controller === ctrl) reviewing.value = false
  }
}

function generateFromSource(chunkId: string) {
  void run('draft', chunkId)
}

defineExpose({ generateFromSource, run })
</script>

<template>
  <section v-if="editable" class="wk-copilot" :aria-label="t('智能回复副驾驶', 'Reply Copilot')">
    <div class="wk-copilot-bar">
      <div class="wk-copilot-title">
        <span class="wk-copilot-spark"><t-icon name="ai-1" size="15px" /></span>
        <strong>{{ t('Copilot', 'Copilot') }}</strong>
        <span class="wk-copilot-badge">
          {{ amazon ? t('仅草稿', 'Draft only') : t('人工核发', 'Human review') }}
        </span>
      </div>

      <div class="wk-copilot-actions">
        <div class="wk-segmented" role="group" :aria-label="t('语气选择', 'Tone')">
          <button
            v-for="item in toneOptions"
            :key="item.key"
            type="button"
            :aria-pressed="tone === item.key"
            :disabled="busy"
            @click="tone = item.key"
          >
            {{ item.label }}
          </button>
        </div>

        <div class="wk-segmented" role="group" :aria-label="t('回复语言', 'Language')">
          <button
            v-for="lang in langOptions"
            :key="lang.key"
            type="button"
            :aria-pressed="targetLang === lang.key"
            :disabled="busy"
            @click="targetLang = lang.key"
          >
            {{ lang.label }}
          </button>
        </div>

        <button
          type="button"
          class="wk-copilot-btn primary"
          :disabled="!canAct || busy"
          @click="run('draft')"
        >
          <t-icon
            :name="loading && activeMode === 'draft' ? 'loading' : 'edit'"
            :class="{ spin: loading && activeMode === 'draft' }"
            size="14px"
          />
          <span>{{
            loading && activeMode === 'draft'
              ? t('检索拟稿中…', 'Drafting…')
              : hasKnowledge
                ? t('依据知识拟稿', 'Draft from KB')
                : t('生成建议草稿', 'Suggest draft')
          }}</span>
        </button>

        <button
          v-if="draft.trim()"
          type="button"
          class="wk-copilot-btn"
          :disabled="!canAct || busy"
          @click="run('rewrite')"
        >
          <t-icon name="brush" size="14px" />
          <span>{{ t('润色', 'Polish') }}</span>
        </button>

        <button
          v-if="draft.trim()"
          type="button"
          class="wk-copilot-btn"
          :disabled="!canAct || busy"
          @click="run('translate')"
        >
          <t-icon name="translate" size="14px" />
          <span>{{ t('中英对照', 'Translate') }}</span>
        </button>
      </div>
    </div>

    <div v-if="errorText" class="wk-copilot-error" role="alert">
      <t-icon name="error-circle" size="15px" />
      <span>{{ errorText }}</span>
      <button type="button" class="wk-link push" @click="errorText = ''">{{ t('关闭', 'Close') }}</button>
    </div>

    <div
      v-if="result"
      class="wk-copilot-card"
      :aria-busy="reviewing"
      role="region"
      :aria-label="t('建议草稿预览', 'Suggested draft preview')"
    >
      <header class="wk-copilot-card-head">
        <span
          class="wk-copilot-engine"
          :class="{ tentative: !result.grounded || result.engine === 'llm+kb' }"
        >
          <t-icon :name="result.grounded ? 'verified' : 'info-circle'" size="14px" />
          {{
            result.grounded
              ? result.engine === 'llm+kb'
                ? t('模型草稿 · 请核对来源', 'Model draft · review sources')
                : t('本店条款 · 请核对', 'Store policy · review')
              : result.mode !== 'draft'
                ? t('编辑建议 · 请核对', 'Editing suggestion · review')
                : t('待人工复核 · 未引用具体条款', 'Review required · no verified terms')
          }}
        </span>
        <span v-if="result.translation" class="wk-copilot-lang-chip">
          {{ result.target_lang === 'en' ? 'EN → ZH' : 'ZH → EN' }}
        </span>
        <div class="wk-copilot-card-cta push">
          <button
            type="button"
            class="wk-copilot-btn solid"
            :disabled="!canAct || busy"
            @click="applyText(result.draft)"
          >
            <t-icon :name="reviewing ? 'loading' : 'check'" :class="{ spin: reviewing }" size="14px" />
            {{ reviewing ? t('复核中…', 'Checking…') : t('复核并填入', 'Check & insert') }}
          </button>
          <button
            v-if="result.translation"
            type="button"
            class="wk-copilot-btn"
            :disabled="!canAct || busy"
            @click="applyText(result.translation)"
          >
            {{ t('用译文替换', 'Use translation') }}
          </button>
          <button type="button" class="wk-icon" :aria-label="t('收起建议', 'Dismiss')" @click="clear">
            <t-icon name="close" />
          </button>
        </div>
      </header>

      <button
        v-if="result.pending_checks?.length"
        type="button"
        class="wk-copilot-pending"
        :disabled="busy"
        @click="emit('handoff')"
      >
        <t-icon name="time" size="14px" />
        <strong>{{ t('待核对', 'Still to check') }} · {{ result.pending_checks.length }}</strong>
        <span>{{
          result.pending_checks
            .map((key) => tasks[key]?.[locale.startsWith('zh') ? 0 : 1])
            .join(t('、', ', '))
        }}</span>
        <t-icon name="chevron-right" size="16px" class="push" />
      </button>
      <div class="wk-copilot-grid" :class="{ single: !result.translation }">
        <div class="wk-copilot-pane">
          <small>{{
            result.target_lang === 'en' ? t('英文草稿', 'Draft (EN)') : t('中文草稿', 'Draft (ZH)')
          }}</small>
          <p>{{ result.draft }}</p>
        </div>
        <div v-if="result.translation" class="wk-copilot-pane muted">
          <small>{{
            result.target_lang === 'en'
              ? t('中文核对译文', 'Operator Check (ZH)')
              : t('英文参考译文', 'Reference (EN)')
          }}</small>
          <p>{{ result.translation }}</p>
        </div>
      </div>

      <footer v-if="result.evidence.length || result.specs?.length" class="wk-copilot-meta">
        <div v-if="result.specs?.length" class="wk-spec-row">
          <span v-for="sp in result.specs" :key="sp.label + ':' + sp.value" class="wk-spec-chip">
            <b>{{ sp.label }}</b
            >{{ sp.value }}
          </span>
        </div>
        <div v-if="result.evidence.length" class="wk-cite-row">
          <span>{{
            result.engine === 'llm+kb' ? t('模型参考：', 'Model context: ') : t('引用依据：', 'Cited: ')
          }}</span>
          <button
            v-for="ev in result.evidence"
            :key="ev.chunk_id"
            type="button"
            class="wk-cite-pill"
            @click="emit('openSource', ev.chunk_id)"
          >
            <t-icon name="book-open" size="12px" />
            {{ ev.title }}
          </button>
        </div>
      </footer>
      <p class="wk-copilot-note">
        {{
          t(
            '填入前自动复核会话、交接和原文版本，不会自动发送。',
            'Case, handoff and source versions are checked before insertion. No automatic sending.',
          )
        }}
      </p>
    </div>
  </section>
</template>
