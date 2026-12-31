<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { supportAPI as api, type CaseTopic, type PlaybookResult, type QueueHint } from '@/api/support'
import { suggestedRecipe, type MailRow } from './amazonQueue'
import { tasks, topics, topicKeys } from './caseGraph'
import { errorCode } from './state'

const props = defineProps<{ row: MailRow }>()
const emit = defineEmits<{
  close: []
  open: [row: MailRow]
  updated: [key: string, hint: QueueHint]
  resync: []
}>()
const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const t = (cn: string, en: string) => (zh.value ? cn : en)
const recipe = ref<CaseTopic | ''>(suggestedRecipe(props.row.chat) || '')
const plan = ref<PlaybookResult>()
const failure = ref(''),
  loading = ref(false),
  writing = ref(false)
const conflict = ref(false)
const canApply = computed(
  () =>
    !!plan.value &&
    !plan.value.conflict &&
    !plan.value.applied &&
    (plan.value.adds_topic || plan.value.add.length > 0) &&
    !failure.value &&
    !loading.value,
)
let request: AbortController | undefined
function close() {
  if (writing.value) return
  request?.abort()
  if (conflict.value) emit('resync')
  emit('close')
}
async function execute(apply: boolean) {
  const { box, chat, key } = props.row
  const selected = recipe.value
  if (!selected || !chat.triage || writing.value || (apply && !canApply.value)) return
  request?.abort()
  const scope = (request = new AbortController())
  failure.value = ''
  if (!apply) plan.value = undefined
  writing.value = apply
  loading.value = true
  try {
    const result = await api.playbook(
      box.id,
      chat.id,
      chat.revision,
      chat.triage.version,
      selected,
      apply,
      scope.signal,
    )
    if (scope.signal.aborted) return
    if (result.recipe !== selected || result.applied !== apply) throw Error('unexpected result')
    plan.value = result
    if (apply) emit('updated', key, result.hint)
  } catch (e) {
    if (scope.signal.aborted) return
    plan.value = undefined
    const { code, status } = errorCode(e)
    conflict.value = [401, 403, 404, 409].includes(status) || apply
    failure.value =
      status === 409 || code === 'CONVERSATION_CHANGED'
        ? t(
            '会话或清单已有变化，请刷新后重新预览。',
            'The case or checklist changed. Refresh and preview again.',
          )
        : [401, 403, 404].includes(status)
          ? t(
              '此会话已转交或权限已变更，请刷新队列。',
              'Ownership or permissions changed. Refresh the queue.',
            )
          : apply
            ? t(
                '无法确认保存结果，请先刷新核实，勿重复提交。',
                'Outcome unknown. Refresh to check before trying again.',
              )
            : t('暂时无法预览，请稍后重试。', 'Could not preview. Retry later.')
  } finally {
    if (scope === request) {
      loading.value = false
      writing.value = false
    }
  }
}
watch(recipe, () => void execute(false), { immediate: true })
onBeforeUnmount(() => request?.abort())
</script>

<template>
  <t-dialog
    :visible="true"
    :header="t('处理方案', 'Case playbook')"
    width="min(570px, calc(100vw - 22px))"
    placement="center"
    :close-on-esc-keydown="!writing"
    :close-on-overlay-click="!writing"
    :footer="false"
    @close="close"
  >
    <div class="qx-dialog qx-plan" :aria-busy="loading">
      <div class="qx-target">
        <strong>{{ row.chat.customer || t('买家', 'Buyer') }} · #{{ row.chat.id }}</strong>
        <span>{{ row.box.name }} · {{ row.box.amazon.site }}</span>
        <p>{{ row.chat.preview || t('打开会话查看公开邮件。', 'Open the case to read this email.') }}</p>
      </div>
      <label class="qx-picker"
        >{{ t('选择问题', 'Topic') }}
        <select v-model="recipe" :disabled="writing || conflict || plan?.applied">
          <option value="" disabled>{{ t('请先判断问题类型', 'Choose a topic') }}</option>
          <option v-for="kind in topicKeys" :key="kind" :value="kind">{{ topics[kind][zh ? 0 : 1] }}</option>
        </select>
      </label>
      <div class="qx-note" v-if="row.chat.triage?.topic">
        {{ t('已记录的问题：', 'Recorded topic: ') }}{{ topics[row.chat.triage.topic][zh ? 0 : 1] }}
      </div>
      <div v-if="failure" class="qx-error" role="alert">{{ failure }}</div>
      <div v-else-if="loading && !writing" class="qx-note" role="status">
        <t-loading size="small" /> {{ t('核对本人会话与交接版本…', 'Checking access and handoff version…') }}
      </div>
      <template v-else-if="plan">
        <div v-if="plan.conflict" role="alert" class="qx-error">
          {{
            t(
              '问题类型与交接记录不同。请回会话核实，避免让原有政策依据失效。',
              'Different topic. Review in the case before changing existing evidence.',
            )
          }}
        </div>
        <template v-else>
          <div class="qx-preview-title">
            <strong>{{
              plan.applied ? t('已保存到交接记忆', 'Saved to handoff') : t('操作预览', 'Preview changes')
            }}</strong
            ><span>v{{ plan.hint.version }}</span>
          </div>
          <div class="qx-checks">
            <div v-if="plan.adds_topic">
              <t-icon name="bookmark" />{{ topics[plan.recipe][zh ? 0 : 1]
              }}<em>{{ t('记录问题', 'Set topic') }}</em>
            </div>
            <div v-for="item in plan.add" :key="item">
              <t-icon name="add-circle" />{{ tasks[item][zh ? 0 : 1]
              }}<em>{{ plan.applied ? t('已加入', 'Added') : t('新增待办', 'Add check') }}</em>
            </div>
            <div v-for="item in plan.keep" :key="item" class="kept">
              <t-icon name="check-circle" />{{ tasks[item][zh ? 0 : 1]
              }}<em>{{ t('保留进度', 'Preserve') }}</em>
            </div>
            <div v-for="item in plan.skipped" :key="item" class="kept">
              <t-icon name="minus-circle" />{{ tasks[item][zh ? 0 : 1]
              }}<em>{{ t('已移除，不重加', 'Keep removed') }}</em>
            </div>
          </div>
          <p class="qx-note" v-if="!plan.applied && !plan.adds_topic && !plan.add.length">
            {{
              t('没有需要新增的项目。已有记录保持不变。', 'Nothing to add. Existing checks are unchanged.')
            }}
          </p>
          <p class="qx-note" v-if="!row.chat.triage?.topic && !plan.adds_topic">
            {{
              t(
                '已有证据或完成记录，仅补待办，不改问题类型。',
                'Existing checks or evidence are protected. Only tasks will be added.',
              )
            }}
          </p>
        </template>
      </template>
      <p class="qx-note">
        {{
          t(
            '仅补齐本次会话的待办，不替买家确认条件，不发信、不改订单。',
            'Add missing checks only. No buyer confirmation, messages or order changes.',
          )
        }}
      </p>
      <footer>
        <button @click="close" :disabled="writing">{{ t('关闭', 'Close') }}</button>
        <button v-if="conflict" class="qx-main" @click="close">{{ t('刷新队列', 'Refresh queue') }}</button>
        <button v-else-if="failure" @click="execute(false)">{{ t('重试', 'Retry') }}</button>
        <template v-else>
          <button v-if="!writing" @click="emit('open', row)" :class="{ 'qx-main': plan && !canApply }">
            {{ t('进入会话', 'Open case') }} <t-icon name="arrow-right" />
          </button>
          <button v-if="canApply || writing" class="qx-main" :disabled="writing" @click="execute(true)">
            {{ writing ? t('保存中…', 'Saving…') : t('确认补齐', 'Apply checks') }}
          </button>
        </template>
      </footer>
    </div>
  </t-dialog>
</template>
