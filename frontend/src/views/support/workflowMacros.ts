import type { CaseTopic } from '@/api/support'

export type WorkflowMacro = {
  key: CaseTopic
  label: [string, string]
  summary: [string, string]
}

// Safe, human-confirmed workflow shortcuts. They preview a handoff plan;
// they never send a channel message or change an order.
export const workflowMacros: WorkflowMacro[] = [
  {
    key: 'exchange',
    label: ['换货处理', 'Exchange'],
    summary: ['核对签收、包装、运费与库存', 'Check delivery, packaging, postage and stock'],
  },
  {
    key: 'return',
    label: ['退货退款', 'Return'],
    summary: ['核对签收、包装和寄回运费', 'Check delivery, packaging and return postage'],
  },
  {
    key: 'shipping',
    label: ['物流跟进', 'Shipping'],
    summary: ['记录签收时间并安排回访', 'Record delivery timing and follow up'],
  },
  {
    key: 'product',
    label: ['商品咨询', 'Product'],
    summary: ['补齐规格核对与售后跟进', 'Check product specifications and follow up'],
  },
  {
    key: 'invoice',
    label: ['发票申请', 'Invoice'],
    summary: ['核对开票条件并安排跟进', 'Check invoice eligibility and follow up'],
  },
]

export function workflowMacro(key: CaseTopic) {
  return workflowMacros.find((item) => item.key === key)
}
