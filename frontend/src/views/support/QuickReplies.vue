<script setup lang="ts">
import { ref, computed, watch, nextTick, onMounted, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import { supportAPI, type Snippet } from '@/api/support'
import { matchesSnippet } from './inboxTools'
const props = defineProps<{ binding: string; conversation: number; disabled: boolean }>()
const emit = defineEmits<{ insert: [body: string]; close: []; revoked: [] }>()
const { locale } = useI18n()
const t = (zh: string, en: string) => (locale.value.startsWith('zh') ? zh : en)
const query = ref('')
const active = ref(0)
const input = ref<HTMLInputElement>()
const list = ref<HTMLDivElement>()
const loading = ref(false)
const error = ref(false)
const remote = ref<Snippet[]>([])
const fallback = computed<Snippet[]>(() => [
  { code: 'hello', text: t('您好，请问有什么可以帮您？', 'Hello, how can I help?') },
  {
    code: 'checking',
    text: t('收到，我先核实一下，请稍等。', 'Thank you. Please give me a moment to check.'),
  },
  {
    code: 'thanks',
    text: t(
      '感谢您的耐心等待，如果还有问题随时联系我。',
      'Thanks for waiting. Let me know if you need anything else.',
    ),
  },
])
const choices = computed(() => matchesSnippet([...remote.value, ...fallback.value], query.value))
let controller: AbortController | undefined
async function refresh() {
  controller?.abort()
  const ctrl = (controller = new AbortController())
  loading.value = true
  error.value = false
  remote.value = []
  try {
    const rows = await supportAPI.snippets(props.binding, props.conversation, ctrl.signal)
    if (!ctrl.signal.aborted) remote.value = rows
  } catch (e) {
    if (ctrl.signal.aborted) return
    if ([401, 403, 404].includes((e as { status: number }).status)) {
      emit('revoked')
      return
    }
    error.value = true
  } finally {
    if (!ctrl.signal.aborted) loading.value = false
  }
}
function choose(n: number) {
  const row = choices.value[n]
  if (row && !props.disabled && !loading.value) emit('insert', row.text)
}
function onKey(e: KeyboardEvent) {
  if (e.isComposing || e.keyCode === 229) return
  if (e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    emit('close')
    return
  }
  if (e.key === 'Enter') {
    e.preventDefault()
    if (!e.repeat) choose(active.value)
    return
  }
  if (!['ArrowDown', 'ArrowUp'].includes(e.key) || !choices.value.length) return
  e.preventDefault()
  active.value =
    (active.value + (e.key === 'ArrowDown' ? 1 : -1) + choices.value.length) % choices.value.length
  nextTick(() => list.value?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' }))
}
watch(choices, () => {
  active.value = 0
})
onMounted(() => {
  void refresh()
  input.value?.focus({ preventScroll: true })
})
onBeforeUnmount(() => controller?.abort())
</script>
<template>
  <div
    class="wk-phrases"
    role="dialog"
    :aria-label="t('选择快捷回复', 'Pick a quick reply')"
    @keydown="onKey"
  >
    <div class="wk-row wk-phrase-search">
      <t-icon name="search" size="16px" />
      <input
        ref="input"
        role="combobox"
        aria-autocomplete="list"
        aria-expanded="true"
        aria-controls="isle-presets"
        :aria-activedescendant="choices[active] ? 'isle-choice-' + active : undefined"
        :aria-label="t('查找快捷回复', 'Find a quick reply')"
        :placeholder="t('搜索常用语或短码', 'Search by text or code')"
        v-model="query"
      />
      <button class="wk-icon" :aria-label="t('关闭快捷回复', 'Close quick replies')" @click="emit('close')">
        <t-icon name="close" />
      </button>
    </div>
    <p v-if="error" class="wk-alert" role="status">
      {{ t('店铺常用语加载失败，当前仅显示通用回复。', 'Showing built-in replies only.') }}
      <button class="wk-link" @click="refresh">{{ t('重试', 'Retry') }}</button>
    </p>
    <div id="isle-presets" ref="list" role="listbox" :aria-busy="loading">
      <div v-if="loading" class="wk-loading-phrases">
        <t-loading size="small" />{{ t('读取店铺常用语…', 'Loading…') }}
      </div>
      <template v-else>
        <div v-if="!choices.length" class="wk-loading-phrases">{{ t('没有匹配的常用语', 'No matches') }}</div>
        <button
          v-for="(option, i) in choices"
          role="option"
          :aria-selected="active === i"
          :id="'isle-choice-' + i"
          :key="option.code + ':' + i"
          :disabled="disabled"
          @pointermove="active = i"
          @click="choose(i)"
        >
          <small
            >{{ remote.includes(option) ? t('本店', 'Store') : t('通用', 'General') }} · /{{
              option.code
            }}</small
          >
          <span>{{ option.text }}</span>
        </button>
      </template>
    </div>
    <div class="wk-phrase-footer">
      {{ t('↑ ↓ 选择 · Enter 插入草稿 · Esc 关闭', '↑ ↓ Select · Enter insert · Esc close') }}
    </div>
  </div>
</template>
