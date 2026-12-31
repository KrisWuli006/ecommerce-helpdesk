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
  refresh: []
  notice: [text: string]
  openSource: [chunkId: string]
}>()

const { locale } = useI18n()
const t = (cn: string, en: string) => (locale.value.startsWith('zh') ? cn : en)

const tone = ref<CopilotTone>('professional')
const targetLang = ref<CopilotLang>('auto')
const loading = ref(false)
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
  loading.value = false
  result.value = null
  errorText.value = ''
}

watch(
  () => [props.binding, props.conversation, props.revision].join(':'),
  () => {
    clear()
  },
)

onBeforeUnmount(clear)

async function run(mode: CopilotMode, chunkId?: string) {
  if (!props.editable || !props.canAct || loading.value) return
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
    if (!ctrl.signal.aborted) {
      result.value = data
    }
  } catch (e) {
    if (ctrl.signal.aborted) return
    const { code, status } = errorCode(e)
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

function applyText(text: string) {
  if (!text.trim() || !props.editable || !props.canAct) return
  emit('apply', text.trim())
  result.value = null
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
            :disabled="loading"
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
            :disabled="loading"
            @click="targetLang = lang.key"
          >
            {{ lang.label }}
          </button>
        </div>

        <button
          type="button"
          class="wk-copilot-btn primary"
          :disabled="!canAct || loading"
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
          :disabled="!canAct || loading"
          @click="run('rewrite')"
        >
          <t-icon name="brush" size="14px" />
          <span>{{ t('润色', 'Polish') }}</span>
        </button>

        <button
          v-if="draft.trim()"
          type="button"
          class="wk-copilot-btn"
          :disabled="!canAct || loading"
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
      role="region"
      :aria-label="t('建议草稿预览', 'Suggested draft preview')"
    >
      <header class="wk-copilot-card-head">
        <span class="wk-copilot-engine">
          <t-icon :name="result.grounded ? 'verified' : 'info-circle'" size="14px" />
          {{
            result.grounded
              ? result.engine === 'llm+kb'
                ? t('模型草稿 · 请核对来源', 'Model draft · review sources')
                : t('知识直出 · 依据已核', 'KB-Grounded Draft')
              : result.mode !== 'draft'
                ? t('编辑建议 · 请核对', 'Editing suggestion · review')
                : t('待人工复核 · 未引用具体条款', 'Review required · no verified terms')
          }}
        </span>
        <span class="wk-copilot-lang-chip">
          {{ result.target_lang === 'en' ? 'EN → ZH 对照' : 'ZH → EN 对照' }}
        </span>
        <div class="wk-copilot-card-cta push">
          <button
            type="button"
            class="wk-copilot-btn solid"
            :disabled="!canAct"
            @click="applyText(result.draft)"
          >
            <t-icon name="check" size="14px" />
            {{ t('填入回复框', 'Use draft') }}
          </button>
          <button
            v-if="result.translation"
            type="button"
            class="wk-copilot-btn"
            :disabled="!canAct"
            @click="applyText(result.translation)"
          >
            {{ t('用译文替换', 'Use translation') }}
          </button>
          <button type="button" class="wk-icon" :aria-label="t('收起建议', 'Dismiss')" @click="result = null">
            <t-icon name="close" />
          </button>
        </div>
      </header>

      <div class="wk-copilot-grid" :class="{ single: !result.translation }">
        <div class="wk-copilot-pane">
          <small>{{
            result.target_lang === 'en' ? t('待发英文草稿', 'Draft (EN)') : t('待发中文草稿', 'Draft (ZH)')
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
          <span>{{ t('引用依据：', 'Cited: ') }}</span>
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
      <p class="wk-copilot-note">{{ result.note }}</p>
    </div>
  </section>
</template>
