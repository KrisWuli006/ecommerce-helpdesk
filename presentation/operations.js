'use strict'
// This public tour is entirely client-side. Its cases, people and deadlines
// are fictional. No login, user information, real ticket IDs or remote I/O.
const el = (id) => document.getElementById(id)
const en = document.documentElement.lang === 'en'
const t = (zh, english) => (en ? english : zh)
const cases = [
  [
    'UK',
    304,
    'Iris W.',
    'shipping',
    -22,
    false,
    t('包裹显示已送达，但我还没收到。', 'The parcel shows delivered, but I cannot find it.'),
    [t('物流签收时间', 'Delivery scan'), t('跟进回访', 'Follow-up')],
  ],
  [
    'US',
    215,
    'Casey M.',
    'returns',
    38,
    true,
    t(
      '外套只试穿了一次。我想换小一码，寄回运费谁付？',
      'I only tried the jacket on once. Who pays return postage if I exchange it for a smaller size?',
    ),
    [
      t('签收时间', 'Delivery date'),
      t('包装与吊牌', 'Packaging and tags'),
      t('寄回运费', 'Return postage'),
      t('换货库存', 'Replacement stock'),
    ],
  ],
  [
    'UK',
    315,
    'Jamie S.',
    'returns',
    116,
    false,
    t(
      '台灯还没有拆封，第一次换货可以上门取件吗？',
      'The lamp is still sealed. Can you arrange pickup for my first exchange?',
    ),
    [
      t('首次换货', 'First exchange'),
      t('配件与包装', 'Parts and packaging'),
      t('预约取件', 'Pickup appointment'),
    ],
  ],
  [
    'US',
    221,
    'River L.',
    'product',
    376,
    false,
    t('M 码胸围和衣长分别是多少？', 'What are the chest and length measurements for size M?'),
    [t('商品规格', 'Product dimensions'), t('售后回访', 'Follow-up')],
  ],
  [
    'UK',
    319,
    'Alex R.',
    'product',
    620,
    true,
    t('灯罩和底座的包装都要保留吗？', 'Should I keep both the shade and base packaging?'),
    [t('产品型号', 'Product model'), t('包装说明', 'Packing guide')],
  ],
  [
    'US',
    228,
    'Drew T.',
    'invoice',
    720,
    true,
    t('订单完成后怎么申请电子发票？', 'How can I request an e-invoice after the order is complete?'),
    [t('开票条件', 'Invoice eligibility'), t('售后回访', 'Follow-up')],
  ],
]
const shops = { US: t('青岚户外', 'Trail'), UK: t('栖木家居', 'Lumin') }
const blank = () => ({ market: 'all', topic: 'all', priority: 'all' })
const recipes = [
  ['exchange', t('换货处理', 'Exchange'), t('签收 · 包装 · 运费 · 库存', 'Delivery · packaging · postage · stock')],
  ['return', t('退货退款', 'Return'), t('签收 · 包装 · 寄回运费', 'Delivery · packaging · return postage')],
  ['shipping', t('物流跟进', 'Shipping'), t('签收 · 回访', 'Delivery · follow-up')],
  ['product', t('商品咨询', 'Product'), t('规格 · 售后跟进', 'Specs · follow-up')],
  ['invoice', t('发票申请', 'Invoice'), t('开票条件 · 回访', 'Eligibility · follow-up')],
]
let filters = blank(),
  saved = null,
  selected = 215
const makeState = () =>
  cases.map(([market, id, name, topic, minutes, mine, question, checks]) => ({
    market,
    id,
    name,
    topic,
    minutes,
    mine,
    question,
    checks,
    recorded: id === 215 ? 2 : 0,
    done: id === 215 ? 1 : 0,
    version: 0,
    editor: '',
  }))
let rows = makeState()
const options = [
  ['all', t('全部待办', 'Open'), () => true],
  ['urgent', t('需优先处理', 'Urgent'), (r) => r.minutes <= 240],
  ['unassigned', t('待接手', 'Unassigned'), (r) => !r.mine],
  ['mine', t('我负责的', 'Mine'), (r) => r.mine],
]
const node = (tag, text, cls = '') => {
  const item = document.createElement(tag)
  item.textContent = text
  item.className = cls
  return item
}
const button = (title, fn) => {
  const b = node('button', title)
  b.type = 'button'
  b.onclick = fn
  return b
}
const pressed = (b, v) => b.setAttribute('aria-pressed', String(v))
function describe(f) {
  return [
    shops[f.market],
    f.topic === 'all' ? '' : Array.from(el('topic').options).find((o) => o.value === f.topic)?.text,
    f.priority === 'all' ? '' : options.find((v) => v[0] === f.priority)[1],
  ]
    .filter(Boolean)
    .join(' · ')
}
function report(text = '') {
  el('outcome').textContent = text
}
function render() {
  const held = document.activeElement?.dataset?.focus
  el('store').value = filters.market
  el('topic').value = filters.topic
  const inStore = rows.filter((r) => filters.market === 'all' || r.market === filters.market)
  const urgent = options.find((v) => v[0] === filters.priority)
  const filtered = inStore.filter(
    (r) => urgent[2](r) && (filters.topic === 'all' || filters.topic === r.topic),
  )
  if (!filtered.find((r) => r.id === selected)) selected = filtered[0]?.id
  el('counts').replaceChildren(
    ...options.map(([key, title, fn]) => {
      const b = button('', () => {
        filters.priority = key === filters.priority ? 'all' : key
        render()
      })
      b.append(node('span', title), node('b', String(inStore.filter(fn).length)))
      b.dataset.key = key
      b.dataset.focus = key
      pressed(b, key === filters.priority)
      return b
    }),
  )
  el('total').textContent = t('待办队列', 'Queue') + ' · ' + filtered.length
  el('empty').hidden = !!filtered.length
  el('save').disabled = !describe(filters)
  el('next').disabled = !filtered.length
  el('recipes').replaceChildren(
    ...recipes.map(([key, title, summary]) => {
      const b = button('', () => {
        report(t('已预览「' + title + '」方案，只补本条会话待办。', 'Previewed ' + title + '; only this case gets missing checks.'))
        b.classList.add('selected')
      })
      b.dataset.key = key
      b.append(node('b', title), node('small', summary))
      return b
    }),
  )
  el('saved').hidden = !saved
  if (saved) el('restore').textContent = describe(saved)
  el('records').replaceChildren(
    ...filtered.map((r) => {
      const b = button('', () => {
        selected = r.id
        render()
      })
      b.dataset.focus = String(r.id)
      const person = node('span', '', 'ops-customer')
      person.append(node('strong', r.name + ' · ' + r.market), node('small', r.question))
      const tag = r.minutes < 0 ? t('已超 ', 'Overdue ') : t('剩余 ', 'Due in ')
      const mins = Math.abs(r.minutes)
      const amount =
        mins < 60
          ? mins + t(' 分钟', 'm')
          : Math.floor(mins / 60) + t(' 小时 ', 'h ') + (mins % 60) + t(' 分钟', 'm')
      const badge = node('span', '', 'ops-time')
      badge.append(
        node('b', tag + amount, r.minutes < 0 ? 'late' : r.minutes <= 240 ? 'urgent' : ''),
        node(
          'small',
          r.mine
            ? r.recorded
              ? t('待核对 ', 'Checks ') + (r.recorded - r.done)
              : t('我负责', 'Mine')
            : t('待接手', 'Unassigned'),
        ),
      )
      b.append(node('i', r.name[0]), person, badge)
      pressed(b, r.id === selected)
      return b
    }),
  )
  if (held) document.querySelector('[data-focus="' + held + '"]')?.focus({ preventScroll: true })
  const active = filtered.find((r) => r.id === selected)
  el('case').hidden = !active
  el('idle').hidden = !!active
  if (!active) return
  el('draft-open').hidden = !active.mine || active.topic !== 'returns'
  el('selected').textContent = active.name + ' · #' + active.id
  el('local').textContent = shops[active.market] + ' · ' + active.market
  el('question').textContent = active.question
  el('plan').replaceChildren(
    ...active.checks.map((name, index) => {
      const item = node('div', '')
      const marker = index < active.done ? 'done' : index < active.recorded ? 'keep' : 'add'
      item.dataset.state = marker
      item.append(
        node('i', marker === 'done' ? '✓' : marker === 'keep' ? '●' : '+'),
        node('span', name),
        node(
          'small',
          marker === 'done'
            ? t('已核对', 'Done')
            : marker === 'keep'
              ? t('保留待办', 'Keep')
              : t('新增待办', 'Add'),
        ),
      )
      return item
    }),
  )
  const full = active.recorded === active.checks.length
  el('apply').disabled = full
  el('apply').textContent = !active.mine
    ? t('模拟接手这条会话', 'Claim demo case')
    : full
      ? t('已补齐交接清单', 'All checks recorded')
      : t('确认补齐 ', 'Add ') + (active.checks.length - active.recorded) + t(' 项待办', ' checks')
  report(
    full
      ? t('已核对项保留，未发信，未修改订单。', 'Completed work preserved. No message or order changes.')
      : t('仅本页模拟，不发送消息。', 'Simulation only. Nothing sent.'),
  )
}
el('apply').onclick = () => {
  const row = rows.find((r) => r.id === selected)
  if (!row) return
  if (!row.mine) {
    row.mine = true
    if (filters.priority === 'unassigned') filters.priority = 'mine'
    render()
    report(
      t('模拟接手成功。确认预览后再补齐待办。', 'Case claimed in this demo. Review the proposed checks.'),
    )
    return
  }
  row.recorded = row.checks.length
  render()
}
el('store').onchange = (e) => {
  filters.market = e.target.value
  render()
}
el('topic').onchange = (e) => {
  filters.topic = e.target.value
  render()
}
el('quick').onclick = () => {
  filters = { market: 'all', topic: 'returns', priority: 'urgent' }
  selected = 215
  render()
}
el('next').onclick = () => {
  const first = filtered.find((r) => r.mine) || filtered[0]
  if (first) {
    selected = first.id
    render()
    report(t('已打开下一条优先会话，先预览处理方案。', 'Opened the next priority case. Preview its playbook first.'))
  }
}
el('save').onclick = () => {
  saved = { ...filters }
  render()
  el('restore').focus({ preventScroll: true })
}
el('restore').onclick = () => {
  if (saved) filters = { ...saved }
  render()
}
el('remove').onclick = () => {
  saved = null
  render()
  el('quick').focus({ preventScroll: true })
}
el('clear').onclick = () => {
  filters = blank()
  render()
}
el('reset').onclick = () => {
  filters = blank()
  selected = 215
  rows = makeState()
  saved = null
  render()
}

// Static samples illustrate a version conflict, not a live AI call.
// In-progress text stays only in its own fictional case until this page reloads.
const policies = {
  US: [
    [
      'For a size exchange, you pay to return the jacket and we cover shipping the replacement. Is it unwashed, with its tags and packaging intact?',
      '因尺码换货，寄回运费由您承担，店铺承担换出运费。请问外套是否未水洗，吊牌和包装是否完整？',
    ],
    [
      'Which size would you like? We need to check stock before sharing return instructions. Please keep the tags and original packaging.',
      '您想更换哪个尺码？我们需要先确认库存，再告知寄回方式。请保留吊牌和原包装。',
    ],
  ],
  UK: [
    [
      'Eligible first exchanges include free pickup. Has the lamp been delivered within the past seven days, with all parts and packaging intact?',
      '符合条件的首次换货可以免费上门取件。请问台灯是否在签收七天内，配件和包装是否齐全？',
    ],
    [
      'We will check collection availability in your area before confirming a time. Please keep the protective packaging for the shade and base.',
      '我们会先核对您所在地区是否支持上门取件，再确认时间。请保留灯罩和底座的保护包装。',
    ],
  ],
}
const review = el('review')
const editor = el('review-editor')
let reviewing = null
let suggestedVersion = 0
let replacing = false
function reviewStatus(text, warn = false) {
  el('review-status').textContent = text
  el('review-status').classList.toggle('warning', warn)
}
function cancelReplace() {
  replacing = false
  el('review-insert').textContent = t('复核并填入', 'Check & insert')
}
function suggest() {
  suggestedVersion = reviewing.version
  const [english, chinese] = policies[reviewing.market][suggestedVersion]
  el('review-en').textContent = english
  el('review-zh').textContent = chinese
  el('review-stamp').textContent =
    shops[reviewing.market] + ' · ' + t('换货条款', 'Exchange policy') + ' v' + (suggestedVersion + 1)
  el('simulate').disabled = suggestedVersion > 0
  el('regenerate').hidden = true
  el('review-insert').disabled = false
  cancelReplace()
  reviewStatus(
    suggestedVersion === 0
      ? t('试试模拟政策改版，再复核填入。', 'Try a policy change before inserting.')
      : t('已按新版拟稿，请核对后填入。', 'A new draft is ready for review.'),
  )
}
el('draft-open').onclick = () => {
  const active = rows.find((r) => r.id === selected)
  if (!active?.mine || active.topic !== 'returns') return
  reviewing = active
  editor.value = reviewing.editor
  el('review-case').textContent = active.name + ' · ' + active.market + ' · #' + active.id
  el('review-inbound').textContent = active.question
  suggest()
  review.showModal()
}
el('review-close').onclick = () => review.close()
review.addEventListener('close', () => {
  reviewing = null
  editor.value = ''
})
editor.oninput = () => {
  if (!reviewing) return
  reviewing.editor = editor.value
  if (replacing) {
    cancelReplace()
    reviewStatus(t('内容有变化，填入前会重新确认。', 'Your edits are safe. Confirm again before replacing.'))
  }
}
el('simulate').onclick = () => {
  if (!reviewing || reviewing.version !== 0) return
  reviewing.version = 1
  cancelReplace()
  el('simulate').disabled = true
  reviewStatus(
    t('本店条款已更新至 v2。试试复核现有草稿。', 'Policy v2 is now live. Check the earlier draft.'),
    true,
  )
  el('review-insert').focus({ preventScroll: true })
}
el('regenerate').onclick = () => {
  if (!reviewing) return
  suggest()
  el('review-insert').focus({ preventScroll: true })
}
el('review-insert').onclick = () => {
  if (!reviewing || reviewing.id !== selected) return
  if (suggestedVersion !== reviewing.version) {
    el('review-insert').disabled = true
    el('regenerate').hidden = false
    reviewStatus(
      t(
        '未填入：v1 已失效。原有文字不变，请按新版重新拟稿。',
        'Not inserted: v1 is out of date. Your text was preserved. Draft again from v2.',
      ),
      true,
    )
    el('regenerate').focus({ preventScroll: true })
    return
  }
  const next = policies[reviewing.market][suggestedVersion][0]
  if (!replacing && editor.value.trim() && editor.value !== next) {
    replacing = true
    el('review-insert').textContent = t('确认替换', 'Confirm replacement')
    reviewStatus(
      t('回复框已有内容，再点一次才会替换。', 'There is text in the editor. Confirm to replace it.'),
      true,
    )
    return
  }
  editor.value = reviewing.editor = next
  cancelReplace()
  reviewStatus(t('已复核并填入英文草稿，未发送。', 'English draft checked and inserted. Nothing sent.'))
  editor.focus({ preventScroll: true })
}
render()
