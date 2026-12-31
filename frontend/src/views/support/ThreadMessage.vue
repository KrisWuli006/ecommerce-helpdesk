<script setup lang="ts">
import {computed,ref} from 'vue'
import {useI18n} from 'vue-i18n'
import {avatarColor,formatTime} from './state'
import type {Message} from '@/api/support'

const props = defineProps<{message:Message;customer:string;knowledge:boolean;showId:boolean}>()
const emit = defineEmits<{prepare:[value:string];notice:[text:string];draft:[]}>()
const {locale} = useI18n()
const t = (cn:string,en:string)=>locale.value.startsWith('zh') ? cn : en
const text = ref<HTMLElement>()
const outgoing = computed(()=>props.message.side==='out')
const timestamp = computed(() => {
  const value = new Date(props.message.created_at * 1000)
  return Number.isFinite(value.getTime()) ? value.toISOString() : undefined
})
const author = computed(()=>props.message.sender || (outgoing.value ? t('客服','Agent') : props.customer))
const avatar = computed(()=>Array.from(author.value)[0]?.toUpperCase()||'?')
const status = computed(()=>{
  switch(props.message.status) {
    case 'read': return t('已读','Read')
    case 'failed': return t('发送失败','Failed')
    case 'delivered':return t('已送达','Delivered')
    default:return t('已提交','Submitted')
  }
})
// Use only a selection rooted in the current public message. A selection from
// another thread, or a partial selection of its metadata, is never transferred.
function content() {
  const selection=window.getSelection()
  if (selection && !selection.isCollapsed && selection.rangeCount===1 && text.value?.contains(selection.getRangeAt(0).commonAncestorContainer)) {
    const value=selection.toString().trim()
    if (value && props.message.content.includes(value)) return value
  }
  return props.message.content
}
async function copy() {
  try {
    await navigator.clipboard.writeText(content())
    emit('notice',t('已复制消息文字。','Message copied.'))
  } catch {
    emit('notice',t('请选中消息文字后手动复制。','Select the message to copy it manually.'))
  }
}
</script>

<template>
  <article class="wk-turn" :class="message.side">
    <span :class="['wk-avatar', outgoing ? 'agent' : avatarColor(customer)]">{{ avatar }}</span>
    <div class="wk-col">
      <div class="wk-row wk-byline">
        <span>{{ author }}</span>
        <time :datetime="timestamp">{{ formatTime(message.created_at,true) }}</time>
        <span v-if="outgoing" :class="['wk-delivery',message.status]" :title="status">
          <t-icon v-if="message.status==='read' || message.status==='delivered'" name="check-circle" size="13px"/>{{ status }}
        </span>
      </div>
      <div class="wk-bubble">
        <span v-if="message.content" ref="text">{{ message.content }}</span><span v-if="message.attachment" class="wk-file"><t-icon name="file"/>{{t('含附件，请在渠道后台查看','Open the original channel for attachments')}}</span>
      </div>
      <small v-if="outgoing && showId">#{{message.id}}</small>
      <div class="wk-row wk-message-actions" v-if="message.content">
        <button class="wk-link" v-if="knowledge && !outgoing" @mousedown.prevent @click="emit('prepare',content())"
          :title="t('先选中文字可仅带入选区，核对后再检索','Select part of the message to use it as a query')">
          <t-icon name="book-open" size="14px"/>{{ t('用这句查知识','Look up') }}
        </button>
        <button class="wk-link" v-if="!outgoing" @mousedown.prevent @click="emit('draft')"
          :title="t('按店铺知识生成建议草稿（不自动发送）','Suggest grounded reply (never auto-sends)')">
          <t-icon name="ai-edit-1" size="14px"/>{{ t('AI 拟稿','Copilot') }}
        </button>
        <button class="wk-link" @mousedown.prevent @click="copy" :aria-label="t('复制消息','Copy message')">
          <t-icon name="copy" size="14px"/>{{t('复制','Copy')}}
        </button>
      </div>
    </div>
  </article>
</template>
