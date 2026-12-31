<script setup lang="ts">
import { computed, defineAsyncComponent, ref, onBeforeUnmount, watch, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { supportAPI as api, type Article, type Recall, type MemoryItem } from '@/api/support'
import { mask } from './state'
import { highlightText } from '@/components/GlobalCommandPalette/useHighlight'

const SourceView = defineAsyncComponent(() => import('@/components/ChatReferenceSourceView.vue'))
const props = defineProps<{
  binding: string
  conversation: number
  incoming: string
  insertable: boolean
  revision: string
}>()
const emit = defineEmits<{ close: []; insert: [value: string]; pin: [value: Article]; revoked: [] }>()
const { locale } = useI18n()
const t = (c: string, en: string) => (locale.value.startsWith('zh') ? c : en)
const input = ref<HTMLInputElement>()
const submittedQuery = ref('')
const restored = ref<Recall>()
const query = ref(''),
  looking = ref(false),
  searched = ref(false),
  warning = ref('')
const results = ref<Article[]>([]),
  source = ref<Article | null>(null),
  selected = ref<Article | null>(null)
const fragment = ref(''),
  original = ref(false)
let control: AbortController | undefined
const preview = computed(() => mask(props.incoming))
const target = computed(() =>
  source.value
    ? {
        knowledgeId: source.value.document_id,
        knowledgeBaseId: source.value.knowledge_base_id,
        chunkId: source.value.chunk_id,
        content: source.value.content,
        title: source.value.title,
      }
    : null,
)
function reset() {
  control?.abort()
  results.value = []
  restored.value = undefined
  submittedQuery.value = ''
  searched.value = false
  source.value = null
  original.value = false
  selected.value = null
  fragment.value = ''
  warning.value = ''
  looking.value = false
}
watch(
  () => props.revision,
  () => {
    reset()
    query.value = ''
  },
)
onBeforeUnmount(reset)
function handleError(e: unknown) {
  const status = (e as { status?: number })?.status
  if (status === 401 || status === 403 || status === 404) {
    reset()
    warning.value = t(
      '当前资料不可用或权限已变更，请重新检索。',
      'Source unavailable. Check access and search again.',
    )
    emit('revoked')
  } else
    warning.value = t(
      '暂时无法检索。请检查本店知识库、索引和模型配置。',
      'Search failed. Check the knowledge base, index and model.',
    )
}
async function search() {
  const q = mask(query.value)
  if (!q) {
    reset()
    warning.value = t('请移除个人信息，输入政策或商品关键词。', 'Enter a product or policy term.')
    return
  }
  reset()
  query.value = q
  const ctrl = (control = new AbortController())
  looking.value = true
  try {
    const data = await api.search(props.binding, props.conversation, q, ctrl.signal)
    if (!ctrl.signal.aborted) {
      submittedQuery.value = q
      results.value = data
      searched.value = true
    }
  } catch (e) {
    if (!ctrl.signal.aborted) handleError(e)
  } finally {
    if (control === ctrl) looking.value = false
  }
}
async function open(ref: Article, mode: 'show' | 'preview' | 'pick' | 'insert') {
  control?.abort()
  const ctrl = (control = new AbortController())
  looking.value = true
  warning.value = ''
  const chosen = window.getSelection()?.toString().trim()
  try {
    const src = await api.source(props.binding, props.conversation, ref.chunk_id, ctrl.signal)
    if (ctrl.signal.aborted) return
    if (src.knowledge_base_id !== ref.knowledge_base_id || src.document_id !== ref.document_id)
      throw { status: 404 }
    if (ref.version && src.version !== ref.version) {
      reset()
      warning.value = t(
        '原文版本已变更，已排除旧依据。请重新查证。',
        'Source changed. Old evidence excluded. Search again.',
      )
      return
    }
    if (mode === 'show' || mode === 'preview') {
      source.value = src
      original.value = mode === 'preview'
      return
    }
    if (!props.insertable) return
    if (mode === 'pick') {
      selected.value = src
      fragment.value = (chosen && src.content.includes(chosen) ? chosen : src.content).slice(0, 2000)
      return
    }
    if (src.content !== ref.content) {
      selected.value = null
      source.value = src
      warning.value = t('原文刚刚更新，请重新选取。', 'Source changed. Select again.')
      return
    }
    if (fragment.value.trim()) emit('insert', fragment.value.trim())
  } catch (e) {
    if (!ctrl.signal.aborted) handleError(e)
  } finally {
    if (control === ctrl) looking.value = false
  }
}
function onUnavailable() {
  original.value = false
  warning.value = t('无法预览文件，已显示对应原文片段。', 'Using the source excerpt instead.')
}
function back() {
  if (selected.value) {
    selected.value = null
    return
  }
  if (original.value) {
    original.value = false
    return
  }
  if (source.value) {
    source.value = null
    return
  }
  emit('close')
}
function fill() {
  query.value = preview.value
  nextTick(() => input.value?.focus())
}
function lookup(term: string) {
  query.value = term
  void search()
}
function prepare(text: string) {
  reset()
  query.value = mask(text)
  nextTick(() => {
    input.value?.focus()
    input.value?.select()
  })
}
function resume(data: Recall) {
  reset()
  query.value = data.query
  submittedQuery.value = data.query
  searched.value = true
  restored.value = data
  results.value = [...data.pinned, ...data.matches]
}
async function reopen(item: MemoryItem) {
  if (!item.chunk_id || !item.source_version || item.state !== 'current') return
  reset()
  query.value = ''
  const ctrl = (control = new AbortController())
  looking.value = true
  try {
    const fresh = await api.source(props.binding, props.conversation, item.chunk_id, ctrl.signal)
    if (ctrl.signal.aborted) return
    if (fresh.version !== item.source_version || fresh.chunk_id !== item.chunk_id) {
      warning.value = t('原文版本已变更，请重新检索。', 'Source changed. Search again.')
      return
    }
    source.value = fresh
  } catch (e) {
    if (!ctrl.signal.aborted) handleError(e)
  } finally {
    if (control === ctrl) looking.value = false
  }
}
defineExpose({ back, lookup, prepare, resume, reopen })
</script>
<template>
  <section class="wk-knowledge">
    <header class="wk-head">
      <button v-if="source || selected" class="wk-icon" :aria-label="t('返回', 'Back')" @click="back">
        <t-icon name="arrow-left" />
      </button>
      <t-icon v-else name="book-open" size="19px" class="wk-color" />
      <strong>{{
        selected
          ? t('预览摘录', 'Preview excerpt')
          : source
            ? t('查看原文', 'Source')
            : t('查知识库', 'Knowledge search')
      }}</strong>
      <button class="wk-icon push" :aria-label="t('关闭知识库', 'Close sources')" @click="emit('close')">
        <t-icon name="close" />
      </button>
    </header>
    <p v-if="warning" role="alert" class="wk-alert">{{ warning }}</p>
    <div v-if="selected" class="wk-content wk-excerpt">
      <small>{{ selected.knowledge_base }} · {{ selected.title }}</small>
      <textarea
        v-model="fragment"
        :aria-label="t('摘录内容', 'Excerpt')"
        maxlength="2000"
        rows="8"
      ></textarea>
      <p class="wk-fine">
        {{
          t(
            '仅插入可编辑的文字，不会自动发送。请核对敏感信息与链接。',
            'This only inserts text. Check sensitive details and links before sending.',
          )
        }}
      </p>
      <button
        class="wk-btn solid"
        @click="open(selected, 'insert')"
        :disabled="looking || !insertable || !fragment.trim()"
      >
        {{ t('插入回复框', 'Insert into reply') }}
      </button>
    </div>
    <div v-else-if="source" class="wk-content wk-source">
      <h3>{{ source.title }}</h3>
      <p class="wk-fine">
        {{ source.knowledge_base }} ·
        {{
          source.page
            ? t('第 ' + source.page + ' 页', 'Page ' + source.page)
            : t('片段 ', 'Section ') + (source.chunk_index + 1)
        }}
      </p>
      <div v-if="original && target" class="wk-reader">
        <SourceView :target="target" :active="true" @unavailable="onUnavailable" />
      </div>
      <p v-else class="wk-plain">{{ source.content }}</p>
      <div class="wk-row">
        <button
          class="wk-btn"
          :disabled="looking"
          @click="original ? (original = false) : open(source, 'preview')"
        >
          {{ original ? t('回到片段', 'Excerpt') : t('打开文档', 'Preview file') }}
        </button>
        <button v-if="insertable" class="wk-btn accent" :disabled="looking" @click="open(source, 'pick')">
          {{ t('插入摘录', 'Use excerpt') }}
        </button>
      </div>
      <button
        v-if="source.version && insertable"
        class="wk-btn wk-pin"
        :disabled="looking"
        @click="emit('pin', source)"
      >
        <t-icon name="tree-square-dot" />{{ t('记到交接', 'Pin for handoff') }}
      </button>
    </div>
    <template v-else>
      <div class="wk-query">
        <form class="wk-row" @submit.prevent="search">
          <input
            ref="input"
            v-model="query"
            type="search"
            maxlength="300"
            :aria-label="t('检索词', 'Query')"
            :placeholder="t('输入政策或商品关键词', 'Search policies or products')"
          />
          <button class="wk-btn solid" type="submit" :disabled="!query.trim() || looking">
            {{ t('检索', 'Search') }}
          </button>
        </form>
        <button v-if="preview" class="wk-last" @click="fill">
          <span><t-icon name="chat-message" />{{ t('填入最近来信', 'Use last message') }}</span
          ><span>{{ preview }}</span>
        </button>
        <p class="wk-fine">
          {{
            t(
              '只查当前收件箱绑定的知识库。提交前请移除个人信息。',
              'Search is limited to this inbox. Remove personal data first.',
            )
          }}
        </p>
      </div>
      <div class="wk-content" :aria-busy="looking">
        <div v-if="restored" role="status" class="wk-recall">
          <strong>{{ t('已恢复交接', 'Handoff restored') }}</strong> · {{ restored.pinned.length }}
          {{ t('条原文已复核', 'sources revalidated') }} · {{ restored.matches.length }}
          {{ t('条新结果', 'new matches') }}
          <div v-if="restored.skipped">
            {{ t('失效或变更的旧依据已排除：', 'Expired or changed pins excluded: ') }}{{ restored.skipped }}
          </div>
          <div v-if="restored.partial">
            {{
              t(
                '检索服务暂不可用，只展示已复核原文。',
                'Search unavailable. Only revalidated sources are shown.',
              )
            }}
          </div>
        </div>
        <div v-if="looking" class="wk-nothing">
          <t-loading size="small" />{{ t('正在查找依据…', 'Searching…') }}
        </div>
        <div v-else-if="!results.length" class="wk-nothing">
          <t-icon name="file-search" size="26px" />{{
            searched
              ? t('当前知识库未找到依据', 'No matching evidence')
              : t('输入关键词，或选用上面的客户问题。', 'Enter a query or use the last question.')
          }}
        </div>
        <div v-if="results.length && !looking" class="wk-results-count" role="status">
          {{ t('检索结果', 'Results') }} · {{ results.length }}
        </div>
        <article class="wk-hit" v-for="hit in results" :key="hit.chunk_id">
          <small v-if="restored">{{
            restored.pinned.some((p) => p.chunk_id === hit.chunk_id)
              ? t('上次依据 · 已复核', 'Revalidated pin')
              : t('本次检索 · 待确认', 'New search · review')
          }}</small>
          <strong v-html="highlightText(hit.title, submittedQuery)"></strong
          ><small>{{ hit.knowledge_base }}</small>
          <p>
            <span v-html="highlightText(hit.content.replace(/\s+/g, ' '), submittedQuery)"></span>
          </p>
          <div class="wk-row">
            <button class="wk-link" @click="open(hit, 'show')">
              {{ t('查看原文', 'View source') }} <t-icon name="chevron-right" />
            </button>
            <button class="wk-link push" v-if="insertable" @click="open(hit, 'pick')">
              {{ t('插入摘录', 'Use excerpt') }}
            </button>
          </div>
        </article>
      </div>
    </template>
  </section>
</template>
