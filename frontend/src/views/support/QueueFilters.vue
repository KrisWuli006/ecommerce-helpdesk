<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { supportAPI as api, type QueueView, type QueueConditions } from '@/api/support'
import {
  initialConditions,
  filterRows,
  viewLabel,
  intentLabels,
  intents,
  type StorePage,
} from './amazonQueue'
import { errorCode } from './state'
const props = defineProps<{ stores: StorePage[]; binding: string; filter: QueueConditions; now: number }>()
const emit = defineEmits<{
  select: [id: string, filter: QueueConditions]
  close: []
  saved: [view: QueueView]
  refresh: []
}>()
const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const t = (cn: string, en: string) => (zh.value ? cn : en)
const local = ref({ ...props.filter })
const chosen = ref(props.binding)
const current = computed(() => props.stores.find((s) => s.box.id === chosen.value))
const allowed = computed(() => !!(current.value?.box.manage || current.value?.box.amazon_review))
const count = computed(
  () => filterRows(current.value?.rows ?? props.stores.flatMap((s) => s.rows), local.value, props.now).length,
)
const sharing = ref<QueueView['visibility']>('personal')
const save = ref(false)
const busy = ref(false)
const note = ref('')
let ctrl: AbortController | undefined
const isDefault = computed(() => viewLabel(local.value, false) === viewLabel(initialConditions(), false))
watch(isDefault, (value) => {
  if (value) save.value = false
})
function changeStore() {
  sharing.value = 'personal'
  save.value = false
  note.value = ''
}
function close() {
  if (!busy.value) emit('close')
}
function reset() {
  local.value = initialConditions()
  chosen.value = ''
  save.value = false
  sharing.value = 'personal'
  note.value = ''
}
async function deliver() {
  if (busy.value) return
  const filter = { ...local.value }
  if (!save.value) {
    emit('select', chosen.value, filter)
    return
  }
  if (!allowed.value || !current.value || isDefault.value) return
  const id = chosen.value
  const request = (ctrl = new AbortController())
  busy.value = true
  note.value = ''
  try {
    const result = await api.saveView(id, filter, sharing.value, request.signal)
    if (request.signal.aborted || result.binding !== id) return
    emit('saved', result)
  } catch (e) {
    if (request.signal.aborted) return
    const { code, status } = errorCode(e)
    if ([401, 403, 404].includes(status)) {
      emit('refresh')
      return
    }
    note.value =
      code === 'VIEW_EXISTS'
        ? t('这个范围已有相同视图，直接使用即可。', 'This view is already saved.')
        : code === 'VIEW_LIMIT'
          ? t(
              '当前范围已保存 12 个视图，请先删除不再使用的视图。',
              'This scope already has 12 views. Remove an old one first.',
            )
          : t('保存结果未确认，请关闭后刷新队列。', 'Save not confirmed. Close and refresh the queue.')
  } finally {
    if (!request.signal.aborted) busy.value = false
  }
}
onBeforeUnmount(() => ctrl?.abort())
</script>

<template>
  <t-dialog
    :visible="true"
    placement="center"
    width="min(580px, calc(100vw - 22px))"
    :header="t('组合筛选', 'Filter queue')"
    :footer="false"
    :close-on-esc-keydown="!busy"
    :close-on-overlay-click="!busy"
    @close="close"
  >
    <form class="qx-dialog qx-filter" @submit.prevent="deliver">
      <fieldset :disabled="busy">
        <div class="qx-conditions">
          <label
            >{{ t('店铺范围', 'Store') }}
            <select v-model="chosen" @change="changeStore">
              <option value="">{{ t('全部站点', 'All stores') }}</option>
              <option v-for="s in stores" :key="s.box.id" :value="s.box.id">{{ s.box.name }}</option>
            </select>
          </label>
          <label
            >{{ t('负责人', 'Owner')
            }}<select v-model="local.ownership">
              <option value="any">{{ t('全部负责人', 'Any owner') }}</option>
              <option value="mine">{{ t('我负责的', 'Mine') }}</option>
              <option value="unassigned">{{ t('待接手', 'Unassigned') }}</option>
            </select></label
          >
          <label
            >{{ t('咨询类型', 'Topic')
            }}<select v-model="local.intent">
              <option value="any">{{ t('所有类型', 'All topics') }}</option>
              <option v-for="i in intents" :key="i" :value="i">{{ intentLabels[i][zh ? 0 : 1] }}</option>
            </select></label
          >
          <label
            >{{ t('内部时限', 'Internal deadline')
            }}<select v-model="local.urgency">
              <option value="any">{{ t('不限时限', 'Any deadline') }}</option>
              <option value="due">{{ t('需优先处理（含逾期）', 'Urgent incl. overdue') }}</option>
              <option value="late">{{ t('仅已逾期', 'Overdue only') }}</option>
              <option value="soon">{{ t('剩余 4 小时内', 'Due within 4 hours') }}</option>
              <option value="waiting">{{ t('正在等待回复', 'Awaiting a reply') }}</option>
            </select></label
          >
          <label
            >{{ t('交接进度', 'Handoff')
            }}<select v-model="local.handoff">
              <option value="any">{{ t('全部进度', 'Any progress') }}</option>
              <option value="pending">{{ t('有待核对条件', 'Pending checks') }}</option>
              <option value="review">{{ t('来信或问题变更待复查', 'Recheck after changes') }}</option>
              <option value="missing">{{ t('未关联政策原文', 'No pinned source') }}</option>
            </select></label
          >
          <label
            >{{ t('排列顺序', 'Order by')
            }}<select v-model="local.ordering">
              <option value="deadline">{{ t('最早到期', 'Earliest deadline') }}</option>
              <option value="recent">{{ t('最新活动', 'Recent activity') }}</option>
              <option value="waiting">{{ t('等待最久', 'Longest wait') }}</option>
            </select></label
          >
        </div>
        <div class="qx-save">
          <label class="qx-save-line"
            ><input type="checkbox" v-model="save" :disabled="!allowed || isDefault" />{{
              t('保存为常用视图', 'Save as a view')
            }}</label
          >
          <p v-if="!allowed || isDefault" class="qx-note">
            {{
              t(
                '选一家你有操作权限的店铺和至少一个筛选或排序条件，就能保存视图。',
                'Choose one managed store and a non-default filter or order to save a view.',
              )
            }}
          </p>
          <template v-if="save && allowed && !isDefault">
            <div class="qx-radios">
              <label
                ><input type="radio" v-model="sharing" value="personal" />{{ t('仅自己', 'Private') }}</label
              >
              <label v-if="current?.box.manage"
                ><input type="radio" v-model="sharing" value="team" />{{
                  t('共享给本店坐席', 'Share with store agents')
                }}</label
              >
            </div>
            <div class="qx-name"><t-icon name="bookmark" />{{ viewLabel(local, zh) }}</div>
          </template>
          <p class="qx-note">
            {{
              t(
                '只看已加载会话。应用时清空临时搜索词，不保存客户信息。',
                'Loaded cases only. Applying clears temporary searches. No buyer data is saved.',
              )
            }}
          </p>
        </div>
      </fieldset>
      <p v-if="note" role="alert" class="qx-error">{{ note }}</p>
      <footer>
        <button type="button" :disabled="busy" @click="reset">{{ t('重置', 'Reset') }}</button>
        <button type="button" :disabled="busy" @click="close">{{ t('取消', 'Cancel') }}</button>
        <button class="qx-main" type="submit" :disabled="busy || (save && (!allowed || isDefault))">
          {{ save ? t('保存并查看', 'Save & view') : t('查看', 'Show') }} · {{ count }}
        </button>
      </footer>
    </form>
  </t-dialog>
</template>
