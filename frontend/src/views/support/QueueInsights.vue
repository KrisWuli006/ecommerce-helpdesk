<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { QueueConditions } from '@/api/support'
import { intents, intentLabels, queueIntent, workload, type StorePage } from './amazonQueue'
const props = defineProps<{ stores: StorePage[]; now: number }>()
const emit = defineEmits<{ select: [binding: string, filter: Partial<QueueConditions>]; close: [] }>()
const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const t = (cn: string, en: string) => (zh.value ? cn : en)
const summary = computed(() => props.stores.map((s) => ({ ...s, counts: workload(s.rows, props.now) })))
const rows = computed(() => props.stores.flatMap((s) => s.rows))
const groups = computed(() =>
  intents
    .map((intent) => ({ intent, count: rows.value.filter((r) => queueIntent(r.chat) === intent).length }))
    .filter((r) => r.count > 0)
    .sort((a, b) => b.count - a.count),
)
const cols = computed(
  () =>
    [
      { key: 'total', label: t('处理中', 'Open'), filter: {} },
      { key: 'late', label: t('已逾期', 'Overdue'), filter: { urgency: 'late' } },
      { key: 'soon', label: t('4 小时内', 'Due soon'), filter: { urgency: 'soon' } },
      { key: 'unassigned', label: t('待接手', 'Unassigned'), filter: { ownership: 'unassigned' } },
      { key: 'pending', label: t('有待办', 'Pending'), filter: { handoff: 'pending' } },
    ] as const,
)
</script>
<template>
  <t-dialog
    :visible="true"
    :footer="false"
    placement="center"
    width="min(780px,calc(100vw - 22px))"
    :header="t('多店负载', 'Store workload')"
    @close="emit('close')"
  >
    <section class="qx-dialog qx-stats">
      <p class="qx-note">
        {{
          t(
            '当前已加载的全部站点 · 点数字筛选会话。逾期与临期按内部目标计算，不代表平台绩效。',
            'Loaded stores only. Select a count to filter. Deadlines are internal, not marketplace metrics.',
          )
        }}
      </p>
      <div class="qx-report-scroll">
        <table>
          <thead>
            <tr>
              <th>{{ t('店铺', 'Store') }}</th>
              <th v-for="c in cols" :key="c.key">{{ c.label }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="s in summary" :key="s.box.id">
              <th scope="row">{{ s.box.name }}<small v-if="s.more"> +</small></th>
              <td v-for="c in cols" :key="c.key">
                <button
                  :data-column="c.key"
                  :aria-label="s.box.name + ' · ' + c.label + ' ' + s.counts[c.key]"
                  :disabled="!s.counts[c.key]"
                  @click="emit('select', s.box.id, c.filter)"
                >
                  {{ s.counts[c.key] }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <h3>{{ t('咨询分布', 'Topic mix') }} · {{ rows.length }}</h3>
      <div class="qx-bars">
        <button v-for="g in groups" :key="g.intent" @click="emit('select', '', { intent: g.intent })">
          <span>{{ intentLabels[g.intent][zh ? 0 : 1] }}</span
          ><i><b :style="{ width: (100 * g.count) / rows.length + '%' }"></b></i
          ><strong>{{ g.count }}</strong>
        </button>
      </div>
      <p class="qx-note">
        {{
          t(
            '人工标记优先，其余根据来信预览和标签建议。+ 表示还有未加载的会话。未同步的店铺不计入。',
            'Agent topics override preview and label suggestions. + means more cases are available. Failed stores are excluded.',
          )
        }}
      </p>
    </section>
  </t-dialog>
</template>
