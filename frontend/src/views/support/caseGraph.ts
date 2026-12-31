import type { CaseTopic, Binding, Handoff, MemoryItem, MemoryTask, SupportChat } from '@/api/support'

export const topics: Record<CaseTopic, [string, string]> = {
  exchange: ['换货', 'Exchange'],
  return: ['退货退款', 'Refund'],
  shipping: ['物流配送', 'Shipping'],
  product: ['商品咨询', 'Product'],
  invoice: ['发票', 'Invoice'],
}
export const topicKeys = Object.keys(topics) as CaseTopic[]
export const tasks: Record<MemoryTask, [string, string]> = {
  product_specs: ['商品规格', 'Product specifications'],
  invoice_details: ['开票条件', 'Invoice eligibility'],
  delivery: ['签收时间', 'Delivery date'],
  packaging: ['包装与吊牌', 'Packaging & tags'],
  return_fee: ['寄回运费', 'Return postage'],
  replacement: ['换货库存', 'Replacement stock'],
  follow_up: ['售后回访', 'Follow-up'],
}
export const taskKeys = Object.keys(tasks) as MemoryTask[]
export type GraphView = 'process' | 'assets'
type Tone = 'case' | 'neutral' | 'verified' | 'pending' | 'evidence' | 'warning'
type Card = {
  id: string
  title: string
  note: string
  tone: Tone
  detail: string
  evidence?: MemoryItem
  anchor?: boolean
}
export type GraphNode = Card & { x: number; y: number; parent?: string }
export type GraphEdge = { from: string; to: string; path: string }
type Branch = { head: Card; children: Card[] }
const width = 160
const stride = 75
const columns = [16, 203, 390] as const
export function layout(root: Card, branches: Branch[]) {
  const nodes: GraphNode[] = []
  const edges: GraphEdge[] = []
  let y = 18
  function connect(start: GraphNode, end: GraphNode) {
    const left = start.x + width,
      right = end.x,
      middle = (left + right) / 2
    const sy = start.y + 27,
      ey = end.y + 27
    edges.push({
      from: start.id,
      to: end.id,
      path: `M${left},${sy} C${middle},${sy} ${middle},${ey} ${right},${ey}`,
    })
  }
  const heads: GraphNode[] = []
  for (const branch of branches) {
    const children = branch.children.map((c, i) => ({
      ...c,
      x: columns[2],
      y: y + i * stride,
      parent: branch.head.id,
    }))
    const height = Math.max(1, children.length) * stride
    const head = { ...branch.head, x: columns[1], y: y + (height - stride) / 2, parent: root.id }
    heads.push(head)
    nodes.push(head, ...children)
    for (const child of children) connect(head, child)
    y += height + 9
  }
  const origin = { ...root, x: columns[0], y: (y - 9 - stride + 18) / 2 }
  for (const head of heads) connect(origin, head)
  nodes.unshift(origin)
  return { nodes, edges, width: 566, height: y - 10 }
}

export function pathTo(nodes: GraphNode[], id: string) {
  const path = new Set<string>()
  const byID = new Map(nodes.map((n) => [n.id, n]))
  let current = byID.get(id)
  while (current && !path.has(current.id)) {
    path.add(current.id)
    current = current.parent ? byID.get(current.parent) : undefined
  }
  return path
}

export function caseGraph(view: GraphView, box: Binding, chat: SupportChat, m: Handoff, zh: boolean) {
  const t = (cn: string, en: string) => (zh ? cn : en)
  const stamp = (value: string | number) =>
    new Date(value).toLocaleString(zh ? 'zh-CN' : 'en-GB', {
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    })
  const card = (
    id: string,
    title: string,
    note: string,
    tone: Tone,
    detail: string,
    anchor = false,
  ): Card => ({ id, title, note, tone, detail, anchor })
  const goal = m.topic ? topics[m.topic]?.[zh ? 0 : 1] : undefined
  const remaining = m.tasks
    .filter((x) => x.state !== 'done')
    .map((x) => tasks[x.key as MemoryTask]?.[zh ? 0 : 1])
    .filter(Boolean)
  const origin = card(
    'case',
    (goal || t('会话', 'Case')) + ' #' + chat.id,
    chat.status === 'open' ? t('处理中', 'Open') : t('已解决', 'Resolved'),
    'case',
    remaining.length
      ? t('下一步核对：', 'Next checks: ') + remaining.join(zh ? '、' : ', ')
      : box.name + ' · ' + (chat.assignee || t('未分配', 'Unassigned')),
    true,
  )
  const checks = m.tasks.map((x) => {
    const done = x.state === 'done',
      review = x.state === 'review'
    return card(
      'task:' + x.key,
      tasks[x.key as MemoryTask]?.[zh ? 0 : 1] || t('待办', 'Task'),
      done ? t('已核对', 'Done') : review ? t('待复查', 'Revisit') : t('待核对', 'Pending'),
      done ? 'verified' : review ? 'warning' : 'pending',
      stamp(x.at) +
        ' · ' +
        (review
          ? t('来信或问题类型已变化，请重新核对。', 'Mail or topic changed. Review this condition.')
          : x.mine
            ? t('由我记录', 'Recorded by me')
            : t('上一位客服记录', 'Recorded by a teammate')),
    )
  })
  const sources = m.evidence.map((x) => {
    const ok = x.state === 'current' && !!x.chunk_id && !!x.source_version
    const state = ok
      ? t('版本一致', 'Version verified')
      : x.state === 'review'
        ? t('需重新关联', 'Pin again')
        : x.state === 'changed'
          ? t('原文已变更', 'Version changed')
          : t('暂不可用', 'Unavailable')
    return {
      ...card(
        x.key,
        ok && x.title ? x.title : t('历史政策依据', 'Past policy'),
        state,
        ok ? 'evidence' : 'warning',
        stamp(x.at) +
          ' · ' +
          (ok
            ? t('已按当前权限核对原文。', 'Revalidated against the current source.')
            : t('已排除旧内容。请按本店最新政策重新查证。', 'Old text excluded. Check the current policy.')),
        true,
      ),
      evidence: x,
    }
  })
  const order = m.order
  const linkedOrder =
    order && box.amazon
      ? [
          card(
            'order',
            order.suffix ? t('尾号 ', 'Ends in ') + order.suffix : t('订单待复查', 'Recheck order'),
            (box.amazon.mode === 'demo' ? t('模拟', 'Sample') : box.amazon.site) +
              ' · ' +
              (order.state === 'checked' ? t('核对记录', 'Past check') : t('待复查', 'Review')),
            order.state === 'checked' ? 'verified' : 'warning',
            stamp(order.at) +
              ' · ' +
              t(
                '这是历史核对时间，最新履约状态请回到会话再查。',
                'Past check only. Recheck in the thread for current fulfillment.',
              ),
            true,
          ),
        ]
      : []
  const branch = (head: Card, children: Card[]): Branch => ({ head, children })
  const knowledge = branch(
    card(
      'policy',
      t('政策依据', 'Policy sources'),
      sources.length ? t('已关联 ', 'Linked: ') + sources.length : t('尚未关联', 'None pinned'),
      'evidence',
      t(
        '从「查知识库」打开原文，选择「记到交接」。',
        'Open a source in Knowledge and choose Pin for handoff.',
      ),
    ),
    sources,
  )
  const store = card(
    'store',
    box.name,
    box.amazon ? 'Amazon · ' + box.amazon.site : t('店铺收件箱', 'Store inbox'),
    'neutral',
    t('按当前店铺和收件箱授权，不跨店恢复。', 'Scoped to this authorized inbox only.'),
    true,
  )
  const stream = card(
    'stream',
    m.last_side === 'in'
      ? t('买家来信', 'Buyer message')
      : m.last_side === 'out'
        ? t('客服回复', 'Agent response')
        : t('暂无公开消息', 'No public messages'),
    m.last_at ? stamp(m.last_at * 1000) : t('最近公开记录', 'Public history'),
    'neutral',
    m.last_side === 'out'
      ? t('最近一条为客服回复，渠道状态：', 'Last response; channel status: ') +
          (m.last_status || t('未知', 'unknown'))
      : t(
          '只读取最近一页的公开记录，不复制正文到记忆。',
          'Only the latest public page is used. No message text is copied.',
        ),
    true,
  )
  if (view === 'assets') {
    const site = card(
      'channel',
      box.amazon ? 'Amazon · ' + box.amazon.site : chat.channel,
      box.amazon ? t('邮件收件箱', 'Email inbox') : t('接待渠道', 'Channel'),
      'neutral',
      t('来自当前收件箱配置。', 'From the current inbox binding.'),
    )
    const owner = card(
      'owner',
      chat.assignee || t('未分配', 'Unassigned'),
      t('当前负责人', 'Current owner'),
      'neutral',
      t('每次恢复都向渠道重新核对负责人。', 'Ownership is read again from the channel.'),
    )
    return layout(origin, [
      branch(store, [site, owner]),
      branch(
        card(
          'record',
          t('会话记录', 'Thread history'),
          t('授权范围内', 'Authorized only'),
          'neutral',
          stream.detail,
        ),
        [stream, ...linkedOrder],
      ),
      knowledge,
    ])
  }
  const operation = (k: string) =>
    k === 'reply' ? t('回复', 'Reply') : k === 'claim' ? t('接手', 'Claim') : t('状态变更', 'Status change')
  const receipts = m.operations.slice(0, 2).map((op, i) => {
    const label =
      op.state === 'accepted'
        ? t('渠道接受', 'Accepted')
        : op.state === 'rejected'
          ? t('被拒绝', 'Rejected')
          : t('结果待确认', 'Verify outcome')
    return card(
      'op:' + i,
      operation(op.kind) + ' · ' + label,
      stamp(op.at),
      op.state === 'accepted' ? 'verified' : 'warning',
      t(
        '渠道接受不代表买家已读。结果不明时不要重复提交。',
        'Accepted is not read. Do not repeat an uncertain operation.',
      ),
    )
  })
  const pending = checks.filter((x) => x.tone !== 'verified').length
  return layout(origin, [
    branch(
      card(
        'activity',
        t('处理进展', 'Activity'),
        chat.assignee || t('未分配', 'Unassigned'),
        'neutral',
        t('公开消息与最近的操作回执。', 'Public messages and recent receipts.'),
      ),
      [stream, ...receipts],
    ),
    branch(
      card(
        'steps',
        t('接手清单', 'Checklist'),
        checks.length ? t('待核对 ', 'Pending: ') + pending : t('未添加待办', 'No tasks'),
        pending ? 'pending' : 'neutral',
        t(
          '在右侧记录条件，来信变化后已完成项会提示复查。',
          'Track checks here. New messages trigger a review.',
        ),
      ),
      checks,
    ),
    branch(
      {
        ...knowledge.head,
        title: t('核对依据', 'Evidence'),
        note: sources.length + linkedOrder.length + ' ' + t('项关联', 'linked'),
      },
      [...linkedOrder, ...sources],
    ),
  ])
}
