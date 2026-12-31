'use strict'
// Static examples: no backend, network requests or mailbox authentication.
// Only booleans for the synthetic cases survive a tab reload; drafts never do.
const byId = (id) => document.getElementById(id)
const en = document.documentElement.lang === 'en'
const t = (zh, english) => (en ? english : zh)
const memory = !!byId('memory')
const samples = [
  {
    title: t('青岚户外 · 美国站', 'Trail · United States'),
    site: 'US',
    buyer: 'Casey M.',
    id: 12,
    body: t(
      '外套只试穿了一次，换小一码寄回去的运费谁付？',
      'I tried the jacket on once. Who pays for return shipping if I exchange it for a smaller size?',
    ),
    detail: '••• 1001   ·   FBM   ·   1 × B0DEMO1001',
    name: t('防风外套换货说明', 'Jacket exchanges'),
    policy: t(
      '示例：签收 7 天内，吊牌、包装完整且未水洗。尺码原因换货，买家付寄回运费，商家付换出运费。',
      'Example: within seven days, unwashed, with tags and packaging. For a size change the buyer covers the return and the store covers the replacement shipment.',
    ),
    revised: t(
      '模拟新版：部分尺码需先确认库存，再告知寄回方式。',
      'Sample update: confirm stock for the requested size before advising on returns.',
    ),
    draft: t(
      '您好，若是尺码不合适，寄回邮费由您承担，换出运费由店铺承担。请问吊牌和原包装还在吗？',
      'Hi Casey, for a size change you cover return postage and we cover shipping the replacement. Are the original packaging and tags intact?',
    ),
    tasks: [
      t('签收时间', 'Delivery date'),
      t('包装与吊牌', 'Tags & packaging'),
      t('寄回运费', 'Return postage'),
    ],
    change: t('我发现袖口也有一处破损。', 'I just noticed a tear in the cuff.'),
  },
  {
    title: t('栖木家居 · 英国站', 'Lumin · United Kingdom'),
    site: 'UK',
    buyer: 'Jamie S.',
    id: 14,
    body: t(
      '台灯买大了，没有拆封。第一次换货可以上门取件吗？',
      'The desk lamp is too large and still sealed. Is collection included in the first exchange?',
    ),
    detail: '••• 2002   ·   FBA   ·   2 × B0DEMO2002',
    name: t('台灯换货服务', 'Lamp collection'),
    policy: t(
      '示例：签收 7 天内，未安装、未通电，包装及配件完整。符合条件的首次换货可预约免费上门取件。',
      'Example: within seven days, uninstalled and unused, with all parts and packaging. Eligible first exchanges include pickup at no charge.',
    ),
    revised: t(
      '模拟新版：免费取件需核对地区和取件时段。',
      'Sample update: confirm the pickup zone and time before promising free collection.',
    ),
    draft: t(
      '您好，首次换货符合条件时可预约免费取件。请确认还在签收 7 天内，并保留灯罩和底座的保护包装。',
      'Hi Jamie, eligible first exchanges include free pickup. Please confirm it has been less than seven days and keep the protective packaging for the shade and base.',
    ),
    tasks: [
      t('首次换货', 'First exchange'),
      t('配件与包装', 'Parts & packaging'),
      t('预约取件', 'Pickup booking'),
    ],
    change: t('我刚发现少了一个配件。', 'I just noticed that a part is missing.'),
  },
]
let store = 0,
  view = 'process',
  focus = 'case'
const initial = () => ({
  checks: [true, false, false],
  seen: [true, false, false],
  updated: false,
  rechecked: false,
  newMail: false,
})
const states = samples.map(() => initial())
const newMail = () => ({ checked: false, draft: '', followed: false, duplicate: false })
const mail = samples.map(newMail)
const storageKey = 'isle.case.example.v2:'
function save() {
  try {
    sessionStorage.setItem(storageKey + store, JSON.stringify(states[store]))
  } catch {
    /* privacy mode: in-memory only */
  }
}
function recover(index) {
  try {
    const saved = JSON.parse(sessionStorage.getItem(storageKey + index))
    if (!saved) return
    const stable = initial()
    for (const k of ['checks', 'seen']) {
      if (!Array.isArray(saved[k]) || saved[k].length !== 3 || !saved[k].every((v) => typeof v === 'boolean'))
        return
      stable[k] = saved[k]
    }
    for (const k of ['updated', 'rechecked', 'newMail']) stable[k] = saved[k] === true
    states[index] = stable
  } catch {
    /* Ignore a malformed demo record. */
  }
}
const list = (selector) => Array.from(document.querySelectorAll(selector))
function mark() {
  for (const b of list('[data-shop]')) b.setAttribute('aria-pressed', String(Number(b.dataset.shop) === store))
  for (const b of list('[data-view]')) b.setAttribute('aria-pressed', String(b.dataset.view === view))
}
function drawMail() {
  const s = samples[store],
    m = mail[store]
  byId('shop-title').textContent = s.title
  byId('shop-site').textContent = 'Amazon · ' + s.site
  byId('buyer').textContent = s.buyer + '  —  ' + s.body
  byId('route-address').textContent = store === 0 ? 'trail@support.example' : 'lamp@support.example'
  const count = m.followed ? 2 : 1
  byId('route-thread').textContent = '#' + s.id + ' · ' + count + t(' 封', count === 1 ? ' email' : ' emails')
  byId('follow').disabled = m.followed
  byId('buyer-followup').hidden = !m.followed
  byId('buyer-followup').textContent =
    s.buyer +
    '  —  ' +
    (store === 0
      ? t('吊牌还在，原包装也完整。', 'The tags are attached and I kept the packaging.')
      : t('灯罩和底座的包装都在。', 'I kept the packaging for both the shade and the base.'))
  byId('trace').textContent = m.duplicate
    ? t('Message-ID 相同，已去重，会话数不变。', 'Same Message-ID. Duplicate skipped; no new case.')
    : m.followed
      ? t('追问引用原消息，归入同一会话。', 'The reply references the original and stays in this case.')
      : t('虚构地址，未连接外部邮箱。', 'Fictional address; no external mailbox.')
  byId('policy-example').textContent = s.policy
  byId('mail-draft').value = m.draft
  byId('order').textContent = m.checked ? s.detail : t('尚未核对订单', 'Order not checked')
  byId('verify').textContent = m.checked
    ? t('已核对 · 模拟', 'Checked · sample')
    : t('核对模拟订单', 'Check sample order')
  byId('verify').disabled = m.checked
  byId('review').disabled = !m.draft.trim()
  byId('suggest').disabled = !!m.draft.trim()
  byId('delivery').textContent = m.checked
    ? t('已核对尾号，不等于确认买家身份。', 'Order checked, not proof of buyer identity.')
    : t('草稿仅保留在本页面。', 'Drafts stay on this page.')
  mark()
}
function renderGraph() {
  const s = samples[store],
    state = states[store]
  const left = s.tasks.filter((_, i) => !state.checks[i])
  const active = !state.updated || state.rechecked
  const latest = state.newMail ? s.change : s.body
  const policy = state.updated ? s.revised : s.policy
  const review = state.checks.some((ok, i) => !ok && state.seen[i])
  const summary = left.length
    ? t('下一步：', 'Next: ') + left.join(t('、', ', '))
    : t('核对完成，仍需人工决定如何回复。', 'Checks complete. The agent still decides how to reply.')
  const verified = active ? t('版本一致', 'Version verified') : t('旧依据已排除', 'Old pin excluded')
  const order = state.newMail ? t('请重新查单', 'Check order again') : s.detail
  const cards = {
    case: [t('换货 #', 'Exchange #') + s.id, s.buyer, summary, 'blue'],
    one:
      view === 'process'
        ? [t('处理进展', 'Activity'), s.site, s.title + ' · ' + latest, 'quiet']
        : [
            s.title,
            t('店铺收件箱', 'Store inbox'),
            t('按卖家、站点、邮箱隔离。', 'Scoped by seller, site and mailbox.'),
            'blue',
          ],
    first:
      view === 'process'
        ? [
            t('买家来信', 'Buyer email'),
            state.newMail ? t('新增条件', 'New condition') : s.buyer,
            latest,
            state.newMail ? 'amber' : 'quiet',
          ]
        : [
            t('订单核对', 'Order check'),
            state.newMail ? t('需复查', 'Review') : s.detail.split('   ·')[0],
            order,
            state.newMail ? 'amber' : 'green',
          ],
    two:
      view === 'process'
        ? [t('接手清单', 'Checklist'), 3 - left.length + ' / 3', summary, review ? 'amber' : 'quiet']
        : [t('会话记录', 'Conversation'), s.buyer, latest, 'quiet'],
    second:
      view === 'process'
        ? [
            left[0] || t('已核对', 'Checks complete'),
            review ? t('待复查', 'Review') : left.length ? t('待核对', 'Pending') : t('已完成', 'Done'),
            summary,
            left.length ? 'amber' : 'green',
          ]
        : [
            t('最近来信', 'Last message'),
            state.newMail ? t('条件有变化', 'Changed') : t('公开消息', 'Public'),
            latest,
            state.newMail ? 'amber' : 'quiet',
          ],
    three: [
      view === 'process' ? t('核对依据', 'Evidence') : t('知识库', 'Knowledge'),
      active ? t('有效 1 条', '1 verified') : t('需复核', 'Review'),
      t(
        '两张图引用同一政策；切换视角不会更换店铺。',
        'Both views reference the same policy within this store.',
      ),
      'purple',
    ],
    policy: [
      s.name,
      verified,
      active
        ? policy
        : t(
            '原文已更新，旧版不再使用。查看新版后重新关联。',
            'The policy changed. Review the new version before reusing it.',
          ),
      active ? 'green' : 'amber',
    ],
  }
  for (const button of list('[data-node]')) {
    const key = button.dataset.node,
      [title, note, detail, tone] = cards[key]
    const heading = document.createElement('b'),
      sub = document.createElement('small')
    heading.textContent = title
    sub.textContent = note
    button.replaceChildren(heading, sub)
    button.setAttribute('aria-pressed', String(focus === key))
    button.dataset.tone = tone
    button.title = detail
  }
  byId('inspect').textContent = cards[focus][2]
  byId('next-step').textContent = summary
  for (const [i, input] of list('#task-list input').entries()) {
    input.checked = state.checks[i]
    input.nextElementSibling.textContent =
      s.tasks[i] + (!state.checks[i] && state.seen[i] ? t(' · 待复查', ' · review') : '')
  }
  byId('new-message').disabled = state.newMail
  byId('new-message').textContent = state.newMail
    ? t('已收到新来信', 'Email received')
    : t('模拟新来信', 'New buyer email')
  byId('new-policy').textContent = !state.updated
    ? t('模拟政策更新', 'Change policy')
    : state.rechecked
      ? t('已重新关联', 'Pinned again')
      : t('复核并关联新版', 'Pin new version')
  byId('new-policy').disabled = state.rechecked
  const outcome = byId('handoff-result')
  outcome.hidden = active
  outcome.textContent = active ? '' : t('需人工确认 · ', 'Check before pinning · ') + policy
  mark()
}
function switchShop(index) {
  store = index
  focus = 'case'
  if (memory) renderGraph()
  else drawMail()
}
if (memory) {
  samples.forEach((_, i) => recover(i))
  for (let i = 0; i < 3; i++) {
    const label = document.createElement('label'),
      box = document.createElement('input')
    box.type = 'checkbox'
    label.append(box, document.createElement('span'))
    byId('task-list').append(label)
    box.onchange = () => {
      const state = states[store]
      state.checks[i] = box.checked
      state.seen[i] = box.checked
      focus = 'two'
      save()
      renderGraph()
    }
  }
  for (const b of list('[data-node]'))
    b.onclick = () => {
      focus = b.dataset.node
      renderGraph()
    }
  for (const b of list('[data-view]'))
    b.onclick = () => {
      view = b.dataset.view
      renderGraph()
    }
  byId('new-message').onclick = () => {
    const state = states[store]
    state.newMail = true
    state.checks.fill(false)
    focus = 'first'
    view = 'process'
    save()
    renderGraph()
  }
  byId('new-policy').onclick = () => {
    const state = states[store]
    if (state.updated) state.rechecked = true
    state.updated = true
    focus = 'policy'
    view = 'asset'
    save()
    renderGraph()
  }
  byId('restore').onclick = () => {
    recover(store)
    focus = 'case'
    view = 'process'
    renderGraph()
    const state = states[store],
      result = byId('handoff-result')
    result.hidden = false
    result.textContent = [
      samples[store].title,
      t('已恢复交接', 'Handoff restored'),
      byId('next-step').textContent,
      state.updated && !state.rechecked
        ? t('不使用旧依据。请复核：', 'Old source excluded. Check: ') + samples[store].revised
        : t('当前依据：', 'Current evidence: ') +
          (state.updated ? samples[store].revised : samples[store].policy),
    ].join(' · ')
  }
} else {
  byId('follow').onclick = () => {
    mail[store].followed = true
    mail[store].duplicate = false
    mail[store].checked = false
    drawMail()
  }
  byId('duplicate').onclick = () => {
    mail[store].duplicate = true
    drawMail()
  }
  byId('verify').onclick = () => {
    mail[store].checked = true
    drawMail()
  }
  byId('suggest').onclick = () => {
    mail[store].draft = samples[store].draft
    drawMail()
    byId('mail-draft').focus()
  }
  byId('mail-draft').oninput = (e) => {
    const v = e.target.value
    mail[store].draft = v
    byId('review').disabled = !v.trim()
    byId('suggest').disabled = !!v.trim()
    byId('delivery').textContent = t('已编辑 · 未发送', 'Edited · not sent')
  }
  byId('review').onclick = () => {
    const sample = samples[store]
    byId('delivery').textContent = mail[store].checked
      ? sample.site +
        ' · ' +
        sample.buyer +
        ' · ' +
        t('请到正确站点人工回复。此处没有发送。', 'Review in Seller Central. Nothing sent.')
      : t('先核对本店订单。没有发送。', 'Check this order first. Nothing sent.')
  }
}
byId('reset').onclick = () => {
  if (memory) {
    states[store] = initial()
    view = 'process'
    save()
  } else mail[store] = newMail()
  switchShop(store)
}
for (const b of list('[data-shop]')) b.onclick = () => switchShop(Number(b.dataset.shop))
switchShop(0)
