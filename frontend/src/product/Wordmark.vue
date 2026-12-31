<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { productName } from './identity'
import mark from '../../product/mark.svg'
const { locale } = useI18n()
</script>
<template>
  <span class="isle-wordmark">
    <img :src="mark" width="31" height="31" alt="" />
    <span>{{ productName(locale) }}</span>
  </span>
</template>
<style scoped>
.isle-wordmark {
  display: inline-flex;
  align-items: center;
  gap: 9px;
  color: var(--td-text-color-primary);
  font-size: var(--app-text-3xl);
  font-weight: 680;
  line-height: 1.25;
  letter-spacing: 0.06em;
  white-space: nowrap;
}
.isle-wordmark img {
  display: block;
  width: 1.52em;
  height: 1.52em;
}
</style>
