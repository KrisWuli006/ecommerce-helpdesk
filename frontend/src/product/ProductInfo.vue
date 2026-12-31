<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { product, productName } from './identity'
import Wordmark from './Wordmark.vue'
import notices from '../../product/OPEN-SOURCE-NOTICES.txt?url'

defineProps<{ visible: boolean }>()
const emit = defineEmits<{ close: [] }>()
const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
</script>
<template>
  <t-dialog
    :visible="visible"
    :header="(zh ? '关于' : 'About ') + productName(locale)"
    :footer="false"
    width="min(450px, calc(100vw - 30px))"
    @close="emit('close')"
  >
    <div class="isle-about">
      <div>
        <Wordmark /><span class="build">v{{ product.edition }}</span>
      </div>
      <p>
        {{
          zh
            ? '把客服收件箱、店铺知识与团队协作放在同一个工作台。'
            : 'Customer conversations and shared knowledge in one workspace.'
        }}
      </p>
      <h4>{{ zh ? '开源组件' : 'Open source' }}</h4>
      <p>
        {{
          zh
            ? '工作台基于 Tencent/WeKnora 修改，消息服务由 Chatwoot Community Edition 提供。'
            : 'Based on Tencent/WeKnora with messaging by Chatwoot Community Edition.'
        }}
      </p>
      <a :href="notices" target="_blank" rel="noopener"
        >{{ zh ? '查看版权与许可全文' : 'Read licenses and copyright notices' }} <t-icon name="jump"
      /></a>
    </div>
  </t-dialog>
</template>
<style scoped>
.isle-about {
  padding: 8px 0;
  color: var(--td-text-color-secondary);
  line-height: 1.8;
}
.isle-about div {
  display: flex;
  align-items: center;
  gap: 12px;
}
.isle-about .build {
  background: var(--td-bg-color-secondarycontainer);
  padding: 1px 8px;
  font-size: var(--app-text-sm);
  border-radius: var(--app-radius-sm);
}
.isle-about h4 {
  font-weight: 600;
  border-top: 1px solid var(--td-component-stroke);
  padding-top: 18px;
  margin: 18px 0 4px;
  color: var(--td-text-color-primary);
}
.isle-about p {
  margin: 10px 0;
}
.isle-about a {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--td-brand-color);
  text-decoration: none;
}
.isle-about a:hover {
  text-decoration: underline;
}
</style>
