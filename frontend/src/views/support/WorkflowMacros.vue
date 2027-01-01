<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { supportAPI as api, type CaseTopic, type PlaybookResult } from '@/api/support'
import { tasks, topics } from './caseGraph'
import { errorCode } from './state'
import { workflowMacros } from './workflowMacros'

const props = defineProps<{
  binding: string
  conversation: number
  revision: string
  editable: boolean
  canAct: boolean
  amazon?: boolean
}>()
const emit = defineEmits<{
  updated: []
  draft: []
  handoff: []
  notice: [text: string]
}>()
const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const t = (cn: string, en: string) => (zh.value ? cn : en)
const visible = ref(false)
const selected = ref<CaseTopic>()
const plan = ref<PlaybookResult>()
const busy = ref(false)
const errorText = ref('')
let controller: AbortController | undefined

const title = computed(() => {
  const item = workflowMacros.find((row) => row.key === selected.value)
  return item ? item.label[zh.value ? 0 : 1] : t('工作流方案', 'Workflow playbook')
})
const canApply = computed(
  () =>
    !!plan.value &&
    !plan.value.conflict &&
    !plan.value.applied &&
    (plan.value.adds_topic || plan.value.add.length > 0) &&
    !busy.value,
)

function close() {
  if (busy.value) return
  controller?.abort()
  visible.value = false
  plan.value = undefined
  errorText.value = ''
}
function reset() {
  controller?.abort()
  plan.value = undefined
  errorText.value = ''
}
function handleError(e: unknown) {
  const { code, status } = errorCode(e)
  errorText.value =
    status === 409 || code === 'CONVERSATION_CHANGED' || code === 'MEMORY_CHANGED'
      ? t('会话或交接已变化，请重新预览。', 'The case or handoff changed. Preview again.')
      : [401, 403, 404].includes(status)
        ? t('会话权限已变化，请刷新后重试。', 'Access changed. Refresh and try again.')
        : t('暂时无法读取方案，请稍后重试。', 'Could not load the playbook. Retry later.')
}
async function preview(key: CaseTopic) {
  if (!props.editable || !props.canAct || busy.value) return
  reset()
  selected.value = key
  visible.value = true
  const ctrl = (controller = new AbortController())
  busy.value = true
  try {
    const memory = await api.memory(props.binding, props.conversation, ctrl.signal)
    if (ctrl.signal.aborted) return
    if (memory.revision !== props.revision) throw { error: { code: 'CONVERSATION_CHANGED' }, status: 409 }
    const result = await api.playbook(
      props.binding,
      props.conversation,
      props.revision,
      memory.version,
      key,
      false,
      ctrl.signal,
    )
    if (!ctrl.signal.aborted) plan.value = result
  } catch (e) {
    if (!ctrl.signal.aborted) handleError(e)
  } finally {
    if (controller === ctrl) busy.value = false
  }
}
async function apply() {
  const key = selected.value
  const preview = plan.value
  if (!key || !preview || !canApply.value || !props.canAct) return
  const ctrl = (controller = new AbortController())
  busy.value = true
  errorText.value = ''
  try {
    const result = await api.playbook(
      props.binding,
      props.conversation,
      props.revision,
      preview.hint.version,
      key,
      true,
      ctrl.signal,
    )
    if (ctrl.signal.aborted) return
    plan.value = result
    emit('updated')
    emit('handoff')
    emit('notice', t('处理方案已保存；草稿仍需复核后填入。', 'Playbook saved; the draft still needs review before insertion.'))
    visible.value = false
    // The parent reloads the current case before asking Copilot to draft.
    emit('draft')
  } catch (e) {
    if (!ctrl.signal.aborted) handleError(e)
  } finally {
    if (controller === ctrl) busy.value = false
  }
}
watch(
  () => [props.binding, props.conversation, props.revision, props.editable, props.canAct].join(':'),
  () => {
    if (visible.value) close()
  },
)
onBeforeUnmount(() => controller?.abort())
</script>

<template>
  <section v-if="editable" class="wk-workflow-macros" :aria-label="t('安全工作流方案', 'Safe workflow playbooks')">
    <div class="wk-workflow-head">
      <div>
        <strong>{{ t('工作流方案', 'Workflow playbooks') }}</strong>
        <small>{{ t('预览待办，再由坐席确认', 'Preview checks, then confirm as an agent') }}</small>
      </div>
      <span>{{ amazon ? t('Amazon 仅草稿', 'Amazon draft only') : t('不自动发送', 'No auto-send') }}</span>
    </div>
    <div class="wk-workflow-grid">
      <button
        v-for="item in workflowMacros"
        :key="item.key"
        type="button"
        :disabled="!canAct || busy"
        @click="preview(item.key)"
      >
        <b>{{ item.label[zh ? 0 : 1] }}</b>
        <small>{{ item.summary[zh ? 0 : 1] }}</small>
        <t-icon name="chevron-right" size="14px" />
      </button>
    </div>
  </section>

  <t-dialog
    v-if="visible"
    :visible="true"
    :header="title"
    width="min(580px, calc(100vw - 22px))"
    placement="center"
    :footer="false"
    :close-on-esc-keydown="!busy"
    :close-on-overlay-click="!busy"
    @close="close"
  >
    <section class="qx-dialog qx-workflow-dialog" :aria-busy="busy">
      <p class="qx-note">
        {{
          t(
            '这是可回滚前的预览。只追加当前会话缺失的核对项，保留已完成和已移除的记录，不发消息、不改订单。',
            'Preview only. It adds missing checks to this case, preserves completed and removed items, and never sends or changes an order.',
          )
        }}
      </p>
      <div v-if="errorText" class="qx-error" role="alert">{{ errorText }}</div>
      <div v-else-if="busy" class="qx-note" role="status"><t-loading size="small" /> {{ t('正在核对权限与版本…', 'Checking access and versions…') }}</div>
      <template v-else-if="plan">
        <div v-if="plan.conflict" class="qx-error" role="alert">
          {{ t('当前问题类型与已有交接冲突，请进入会话手动确认。', 'This topic conflicts with the handoff. Review the case manually.') }}
        </div>
        <div v-else class="qx-checks">
          <div v-if="plan.adds_topic"><t-icon name="bookmark" />{{ topics[plan.recipe][zh ? 0 : 1] }}<em>{{ t('记录问题', 'Set topic') }}</em></div>
          <div v-for="item in plan.add" :key="'add:' + item"><t-icon name="add-circle" />{{ tasks[item][zh ? 0 : 1] }}<em>{{ t('新增待办', 'Add check') }}</em></div>
          <div v-for="item in plan.keep" :key="'keep:' + item" class="kept"><t-icon name="check-circle" />{{ tasks[item][zh ? 0 : 1] }}<em>{{ t('保留进度', 'Preserve') }}</em></div>
          <div v-for="item in plan.skipped" :key="'skip:' + item" class="kept"><t-icon name="minus-circle" />{{ tasks[item][zh ? 0 : 1] }}<em>{{ t('已移除，不重加', 'Keep removed') }}</em></div>
        </div>
        <p v-if="!plan.conflict && !plan.adds_topic && !plan.add.length" class="qx-note">
          {{ t('没有新的待办，现有交接保持不变。', 'There is nothing new to add. The current handoff stays unchanged.') }}
        </p>
      </template>
      <footer>
        <button type="button" :disabled="busy" @click="close">{{ t('取消', 'Cancel') }}</button>
        <button type="button" class="qx-main" :disabled="!canApply" @click="apply">{{ t('确认方案', 'Confirm playbook') }}</button>
      </footer>
    </section>
  </t-dialog>
</template>
