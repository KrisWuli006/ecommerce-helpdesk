<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  supportAPI as api,
  type CaseTopic,
  type Binding,
  type SupportChat,
  type Article,
  type MemoryItem,
  type MemoryChange,
  type Handoff,
  type Recall,
  type PolicyCase,
} from '@/api/support'
import { caseGraph, pathTo, tasks, taskKeys, topics, topicKeys, type GraphView } from './caseGraph'
import { errorCode } from './state'
import './caseMemory.css'

const props = defineProps<{ box: Binding; chat: SupportChat; canAct: boolean }>()
const emit = defineEmits<{
  navigate: [id: number]
  sync: [m: Handoff]
  refresh: []
  resume: [data: Recall]
  source: [item: MemoryItem]
  lookup: []
  notice: [message: string]
}>()
const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const t = (cn: string, en: string) => (zh.value ? cn : en)
const visible = ref(false),
  busy = ref(false),
  warning = ref(''),
  selected = ref('case')
const view = ref<GraphView>('process')
const memory = ref<Handoff>()
const graph = computed(() =>
  memory.value ? caseGraph(view.value, props.box, props.chat, memory.value, zh.value) : undefined,
)
const chosen = computed(
  () => graph.value?.nodes.find((n) => n.id === selected.value) ?? graph.value?.nodes[0],
)
const route = computed(() => pathTo(graph.value?.nodes ?? [], chosen.value?.id ?? 'case'))
const pending = computed(() => memory.value?.tasks.filter((x) => x.state !== 'done').length ?? 0)
const currentCount = computed(() => memory.value?.evidence.filter((x) => x.state === 'current').length ?? 0)
const editable = computed(() => memory.value?.writable && props.canAct && !busy.value)
const available = computed(() => taskKeys.filter((key) => !memory.value?.tasks.some((x) => x.key === key)))
const checked = computed(() =>
  taskKeys
    .filter((key) => memory.value?.tasks.some((x) => x.key === key))
    .map((key) => ({ key, entry: memory.value!.tasks.find((x) => x.key === key)! })),
)
const impact = ref<PolicyCase[]>()
const canTrace = computed(
  () =>
    props.chat.mine &&
    (props.box.reply || props.box.amazon_review) &&
    (chosen.value?.evidence?.state === 'current' || chosen.value?.evidence?.state === 'changed'),
)
let trace: AbortController | undefined
const tracing = ref(false)
function clearTrace() {
  trace?.abort()
  trace = undefined
  tracing.value = false
  impact.value = undefined
}
watch(selected, clearTrace, { flush: 'sync' })
async function tracePolicy() {
  const data = memory.value,
    source = chosen.value?.evidence
  if (!data || !source || !canTrace.value || busy.value || tracing.value) return
  if (impact.value) {
    clearTrace()
    return
  }
  const ctrl = (trace = new AbortController())
  warning.value = ''
  tracing.value = true
  try {
    const result = await api.policyCases(
      props.box.id,
      props.chat.id,
      data.revision,
      data.version,
      source.key,
      ctrl.signal,
    )
    if (!ctrl.signal.aborted) impact.value = result
  } catch (e) {
    if (!ctrl.signal.aborted) handleError(e)
  } finally {
    if (trace === ctrl) tracing.value = false
  }
}
function openCase(id: number) {
  if (tracing.value || busy.value || !impact.value?.some((c) => c.conversation_id === id)) return
  close()
  emit('navigate', id)
}
const surface = ref<HTMLElement>()
const zoom = ref(1)
const fit = computed(() => ({
  width: Math.ceil((graph.value?.width ?? 0) * zoom.value) + 'px',
  height: Math.ceil((graph.value?.height ?? 0) * zoom.value) + 'px',
}))
function fitGraph() {
  if (surface.value && graph.value) {
    zoom.value = Math.max(
      0.75,
      Math.min(
        1.05,
        surface.value.clientWidth / graph.value.width,
        surface.value.clientHeight / graph.value.height,
      ),
    )
    surface.value.scrollTo(0, 0)
  }
}
function switchView(next: GraphView) {
  view.value = next
  if (!graph.value?.nodes.some((n) => n.id === selected.value)) selected.value = 'case'
  void nextTick(fitGraph)
}
function selectNode(id: string) {
  selected.value = id
}
let control: AbortController | undefined
let refreshTimer = 0
function clear() {
  clearTrace()
  control?.abort()
  window.clearTimeout(refreshTimer)
  busy.value = false
  memory.value = undefined
  warning.value = ''
}
function close() {
  visible.value = false
  clear()
}
function doResume(data: Recall) {
  close()
  emit('resume', data)
}
function viewSource(item: MemoryItem) {
  if (item.state !== 'current' || !item.chunk_id || !item.source_version) return
  close()
  emit('source', item)
}
function lookup() {
  close()
  emit('lookup')
}
function handleError(e: unknown) {
  const { code, status } = errorCode(e)
  const notes: Record<string, string> = {
    MEMORY_CHANGED: t('其他客服刚更新了交接，请刷新后重试。', 'Handoff changed. Reload before editing.'),
    SOURCE_CHANGED: t('政策刚有更新，请重新查看原文。', 'Policy changed. Open the current source again.'),
    MEMORY_FULL: t('最多关联 4 条依据，请先移除一条。', 'Remove an existing source before pinning a fifth.'),
    CONVERSATION_CHANGED: t('会话信息已更新，请重新查看。', 'The conversation changed. Reopen the handoff.'),
  }
  if ([401, 403, 404].includes(status) || code === 'CONVERSATION_CHANGED') {
    memory.value = undefined
    emit('refresh')
  }
  if (code === 'MEMORY_CHANGED') memory.value = undefined
  warning.value =
    notes[code] ||
    (status === 403 || status === 404
      ? t('没有权限或记录已失效。', 'Access or record unavailable.')
      : t('未能确认最新状态，请刷新后再试。', 'Could not verify the latest state. Reload to retry.'))
}
async function run(change?: MemoryChange | 'recall', pin?: Article) {
  if (busy.value || !visible.value) return
  clearTrace()
  const ctrl = (control = new AbortController())
  const { signal } = ctrl
  const { id: box } = props.box,
    { id, revision } = props.chat
  busy.value = true
  warning.value = ''
  window.clearTimeout(refreshTimer)
  try {
    let data = memory.value
    if (!data || !change) {
      data = await api.memory(box, id, signal)
      if (signal.aborted) return
      if (data.revision !== revision) throw { error: { code: 'CONVERSATION_CHANGED' }, status: 409 }
      memory.value = data
      emit('sync', data)
    }
    if (change === 'recall') {
      const result = await api.recall(box, id, revision, data.version, zh.value ? 'zh' : 'en', signal)
      if (!signal.aborted) doResume(result)
      return
    }
    if (pin?.version) change = { action: 'pin', key: pin.chunk_id, source_version: pin.version }
    if (change) {
      if (!data.writable || !props.canAct) throw { status: 403 }
      data = await api.editMemory(box, id, revision, data.version, change, signal)
      if (signal.aborted) return
      if (data.revision !== revision) throw { error: { code: 'CONVERSATION_CHANGED' }, status: 409 }
      memory.value = data
      emit('sync', data)
      if (change.action === 'topic') {
        selected.value = 'case'
      } else if (change.action === 'pin') {
        selected.value = data.evidence.find((x) => x.chunk_id === pin?.chunk_id)?.key || 'policy'
        switchView('assets')
      } else if (change.action === 'unpin') selected.value = 'policy'
      else if (change.action !== 'clear') {
        selected.value = 'task:' + change.key
        if (view.value !== 'process') switchView('process')
      }
    }
    await nextTick()
    if (!signal.aborted) fitGraph()
  } catch (e) {
    if (signal.aborted) return
    if (!change) memory.value = undefined
    handleError(e)
  } finally {
    if (!signal.aborted) {
      busy.value = false
      if (memory.value && visible.value) refreshTimer = window.setTimeout(() => void run(), 60_000)
    }
  }
}
function show(pin?: Article) {
  clear()
  selected.value = 'case'
  view.value = 'process'
  visible.value = true
  void run(undefined, pin)
}
function changeTopic(e: Event) {
  const key = (e.target as HTMLSelectElement).value as CaseTopic
  if (topicKeys.includes(key) && editable.value && key !== memory.value?.topic)
    void run({ action: 'topic', key })
}
function hideIfBackground() {
  if (document.hidden && visible.value) close()
}
watch(visible, (on) => {
  if (on) {
    document.addEventListener('visibilitychange', hideIfBackground)
    window.addEventListener('resize', fitGraph)
  } else {
    document.removeEventListener('visibilitychange', hideIfBackground)
    window.removeEventListener('resize', fitGraph)
  }
})
watch(
  () => [props.chat.revision, props.box.id, props.chat.id].join(':'),
  () => {
    if (visible.value) {
      close()
      emit('notice', t('会话有变化，请重新打开交接。', 'The conversation changed. Reopen handoff.'))
    }
  },
  { flush: 'sync' },
)
onBeforeUnmount(() => {
  clear()
  document.removeEventListener('visibilitychange', hideIfBackground)
  window.removeEventListener('resize', fitGraph)
})
defineExpose({ show, close })
</script>
<template>
  <t-dialog
    :visible="visible"
    :footer="false"
    width="min(1020px, calc(100vw - 24px))"
    placement="center"
    :close-on-overlay-click="!busy"
    :destroy-on-close="true"
    @close="close"
  >
    <template #header>
      <div class="cm-title">
        <t-icon name="tree-square-dot" />{{ t('交接记忆', 'Case memory') }}
        <span>{{ box.name }} · #{{ chat.id }}</span>
      </div>
    </template>
    <section v-if="visible" class="cm-shell" :aria-busy="busy">
      <div v-if="warning" class="cm-warning" role="alert">
        {{ warning }}<button :disabled="busy" @click="run()">{{ t('刷新', 'Reload') }}</button>
      </div>
      <div v-if="!memory || !graph" class="cm-skeleton">
        <t-loading v-if="busy" size="small" />{{
          busy ? t('恢复本次交接…', 'Restoring handoff…') : t('暂无可用记录', 'No current record')
        }}
      </div>
      <template v-else>
        <div class="cm-summary">
          <span
            ><strong>{{ pending }}</strong> {{ t('项待核对', 'to check') }}</span
          >
          <span
            ><strong>{{ currentCount }}</strong> {{ t('条有效依据', 'current sources') }}</span
          >
          <span v-if="memory.evidence.length > currentCount" class="cm-caution"
            >{{ memory.evidence.length - currentCount }}
            {{ t('条旧依据已排除', 'old sources excluded') }}</span
          >
          <span class="cm-push">{{ t('交接版本', 'Handoff') }} · v{{ memory.version }}</span>
          <button
            :disabled="busy"
            class="cm-reload"
            :aria-label="t('刷新交接', 'Reload handoff')"
            @click="run()"
          >
            <t-icon :name="busy ? 'loading' : 'refresh'" />
          </button>
        </div>
        <div class="cm-body">
          <div class="cm-map">
            <div class="cm-toolbar">
              <div class="cm-switch" role="group" :aria-label="t('双图切换', 'Graph view')">
                <button :aria-pressed="view === 'process'" @click="switchView('process')">
                  <t-icon name="tree-round-dot" />{{ t('处理图', 'Process') }}
                </button>
                <button :aria-pressed="view === 'assets'" @click="switchView('assets')">
                  <t-icon name="layers" />{{ t('资产图', 'Assets') }}
                </button>
              </div>
              <div class="cm-zoom">
                <button
                  :disabled="zoom <= 0.7"
                  :aria-label="t('缩小', 'Zoom out')"
                  @click="zoom = Math.max(0.7, zoom - 0.15)"
                >
                  <t-icon name="minus" />
                </button>
                <button :aria-label="t('适应宽度', 'Fit width')" @click="fitGraph">
                  {{ Math.round(zoom * 100) }}%
                </button>
                <button
                  :disabled="zoom >= 1.45"
                  :aria-label="t('放大', 'Zoom in')"
                  @click="zoom = Math.min(1.45, zoom + 0.15)"
                >
                  <t-icon name="add" />
                </button>
              </div>
            </div>
            <div
              class="cm-surface"
              ref="surface"
              tabindex="0"
              :aria-label="t('关系图，可滚动查看节点', 'Scrollable relationship graph')"
            >
              <div class="cm-compact">
                <button
                  v-for="n in graph.nodes"
                  :key="n.id"
                  :data-depth="!n.parent ? 0 : n.parent === 'case' ? 1 : 2"
                  :aria-pressed="chosen?.id === n.id"
                  @click="selectNode(n.id)"
                >
                  <b>{{ n.title }}</b
                  ><small>{{ n.note }}</small>
                </button>
              </div>
              <div class="cm-stage" :style="fit">
                <div
                  class="cm-graph"
                  :key="view"
                  :style="{
                    width: graph.width + 'px',
                    height: graph.height + 'px',
                    transform: 'scale(' + zoom + ')',
                  }"
                >
                  <svg :width="graph.width" :height="graph.height" aria-hidden="true">
                    <path
                      v-for="e in graph.edges"
                      :key="e.to"
                      :d="e.path"
                      :class="{ lit: route.has(e.to) }"
                    />
                  </svg>
                  <button
                    v-for="n in graph.nodes"
                    :key="n.id"
                    class="cm-node"
                    :data-tone="n.tone"
                    :style="{ left: n.x + 'px', top: n.y + 'px' }"
                    :aria-pressed="chosen?.id === n.id"
                    :title="n.title + ' · ' + n.note"
                    @click="selectNode(n.id)"
                  >
                    <span
                      ><i></i><b>{{ n.title }}</b
                      ><t-icon v-if="n.anchor" name="link" size="12px"
                    /></span>
                    <small>{{ n.note }}</small>
                  </button>
                </div>
              </div>
            </div>
            <div v-if="chosen" class="cm-detail" aria-live="polite">
              <div>
                <strong>{{ chosen.title }}</strong
                ><span>{{ chosen.detail }}</span>
              </div>
              <button
                v-if="canTrace"
                :disabled="busy || tracing"
                :aria-expanded="!!impact"
                @click="tracePolicy"
              >
                <t-icon :name="tracing ? 'loading' : 'link'" />{{
                  impact ? t('收起关联', 'Hide cases') : t('同店引用', 'Related cases')
                }}
              </button>
              <button
                v-if="chosen.evidence?.state === 'current'"
                :disabled="busy"
                @click="viewSource(chosen.evidence)"
              >
                {{ t('查看原文', 'View source') }}
              </button>
              <button
                v-else-if="chosen.anchor && !canTrace"
                @click="switchView(view === 'process' ? 'assets' : 'process')"
              >
                {{ view === 'process' ? t('看资产', 'Assets') : t('看处理', 'Process') }}
                <t-icon name="arrow-right" />
              </button>
            </div>
            <section v-if="impact" class="cm-related" aria-live="polite">
              <p>
                {{
                  t(
                    '最近 8 条同店引用中，只列出你负责的其他会话。',
                    'Your other cases among the last eight store references.',
                  )
                }}
              </p>
              <span v-if="!impact.length">{{ t('没有匹配的会话。', 'No matching cases.') }}</span>
              <button
                v-for="link in impact"
                :key="link.conversation_id"
                :disabled="busy"
                @click="openCase(link.conversation_id)"
              >
                <b>#{{ link.conversation_id }}</b>
                {{ link.status === 'resolved' ? t('已解决', 'Resolved') : t('处理中', 'Open') }} ·
                <span :class="{ 'cm-caution': link.state === 'changed' }">{{
                  link.state === 'changed'
                    ? t('政策已改版，待复查', 'Policy changed')
                    : t('版本一致', 'Same version')
                }}</span>
                <t-icon name="chevron-right" />
              </button>
            </section>
          </div>
          <aside class="cm-list">
            <label class="cm-topic">
              <strong>{{ t('当前问题', 'Current topic') }}</strong>
              <select
                :value="memory.topic || ''"
                :disabled="!editable"
                @change="changeTopic"
                :aria-label="t('当前问题', 'Current topic')"
              >
                <option value="" disabled>{{ t('选择问题类型', 'Choose topic') }}</option>
                <option v-for="topic in topicKeys" :key="topic" :value="topic">
                  {{ topics[topic][zh ? 0 : 1] }}
                </option></select
              ><t-icon name="chevron-down" />
            </label>
            <header>
              <h3>{{ t('接手清单', 'Handoff checks') }}</h3>
              <span v-if="!memory.writable">{{ t('只读', 'Read only') }}</span>
            </header>
            <p>
              {{
                t(
                  '有新来信时复查已完成项。更改问题类型后，需重新关联原文。',
                  'New mail flags completed checks. After changing topic, pin sources again.',
                )
              }}
            </p>
            <div v-for="row in checked" :key="row.key" class="cm-task">
              <button
                role="checkbox"
                :aria-checked="row.entry.state === 'done'"
                :disabled="!editable"
                @click="run({ action: row.entry.state === 'done' ? 'pending' : 'done', key: row.key })"
              >
                <t-icon :name="row.entry.state === 'done' ? 'check-circle-filled' : 'circle'" />
                <span>{{ tasks[row.key][zh ? 0 : 1] }}</span>
                <small v-if="row.entry.state === 'review'" class="cm-caution">{{
                  t('待复查', 'Recheck')
                }}</small>
              </button>
              <button
                v-if="memory.writable"
                :aria-label="t('移除', 'Remove ') + tasks[row.key][zh ? 0 : 1]"
                :disabled="!editable"
                @click="run({ action: 'clear', key: row.key })"
              >
                <t-icon name="close" />
              </button>
            </div>
            <div v-if="memory.writable && available.length" class="cm-add">
              <button
                v-for="key in available"
                :key="key"
                :disabled="!editable"
                @click="run({ action: 'pending', key })"
              >
                <t-icon name="add" />{{ tasks[key][zh ? 0 : 1] }}
              </button>
            </div>
            <section class="cm-pins">
              <header>
                <h3>{{ t('政策依据', 'Pinned policies') }}</h3>
                <button v-if="box.knowledge" :disabled="busy" @click="lookup">
                  {{ t('查知识库', 'Search KB') }} <t-icon name="chevron-right" />
                </button>
              </header>
              <p v-if="!memory.evidence.length">
                {{
                  box.knowledge
                    ? t(
                        '在政策原文中点「记到交接」，下次按当前版本复核。',
                        'Pin a source to recheck it next time.',
                      )
                    : t('本店暂未关联可用知识库。', 'No knowledge base available.')
                }}
              </p>
              <div v-for="source in memory.evidence" :key="source.key" class="cm-source">
                <button :disabled="busy || source.state !== 'current'" @click="viewSource(source)">
                  <t-icon name="file" /><span>{{
                    source.title ||
                    (source.state === 'review'
                      ? t('需重新关联', 'Pin again')
                      : source.state === 'changed'
                        ? t('版本已变更', 'Version changed')
                        : t('旧依据不可用', 'Unavailable'))
                  }}</span>
                </button>
                <button
                  v-if="memory.writable"
                  :disabled="!editable"
                  :aria-label="t('移除依据', 'Unpin source') + ' ' + source.key"
                  @click="run({ action: 'unpin', key: source.key })"
                >
                  <t-icon name="close" />
                </button>
              </div>
            </section>
            <div class="cm-resume">
              <button
                v-if="box.knowledge"
                class="cm-action"
                :disabled="busy || (!pending && !currentCount && !memory.topic)"
                @click="run('recall')"
              >
                <t-icon :name="busy ? 'loading' : 'search'" />{{ t('继续查证', 'Resume research') }}
              </button>
              <p>
                {{
                  t(
                    '按问题和待办检索本店知识，复核上次依据。不自动发送。',
                    'Search this store using pending tasks and revalidate pinned policies. No sending.',
                  )
                }}
              </p>
            </div>
          </aside>
        </div>
      </template>
    </section>
  </t-dialog>
</template>
