'use strict'
const id = (name) => document.getElementById(name)
const en = document.documentElement.lang === 'en'
const text = (zh, english) => (en ? english : zh)
// Preserve links shared before the English tour had its own crawlable page.
if (!en && new URLSearchParams(location.search).get('lang') === 'en') {
  const next = new URL(id('lang').href)
  next.hash = location.hash
  location.replace(next.href)
}
const assets = new URL('.', document.currentScript.src)
const stores = [
  {
    person: text('林小满', 'Lin'),
    initial: text('林', 'L'),
    library: text('青岚户外 · 售后知识', 'Outdoor apparel · Service policy'),
    doc: text('防风外套换货与运费说明', 'Windbreaker exchanges'),
    question: text(
      '外套只试穿了一次，想换小一码。寄回运费谁承担？',
      'I only tried my jacket on once. Who pays for shipping if I exchange it for a smaller size?',
    ),
    policy: text(
      '签收后 7 天内，仅试穿、未水洗，吊牌和包装完整，不影响二次销售的防风外套可申请换货。',
      'Within seven days, a jacket that was only tried on and has not been washed may be exchanged if it still has its tags and packaging and can be resold.',
    ),
    evidence: text(
      '尺码不合适等个人原因换货，寄回运费由买家承担，换出商品的运费由店铺承担。',
      'For a size exchange, the buyer pays the cost of returning the jacket. The store pays to send the replacement.',
    ),
    draft: text(
      '您好！如果是因为尺码不合适换货，寄回运费由您承担，换出商品的运费由店铺承担。请问签收是否在 7 天内，吊牌和包装还在吗？',
      'For a size exchange, you pay to return the jacket and we pay to ship the replacement. Was it delivered within the past seven days, with the packaging and tags still intact?',
    ),
  },
  {
    person: text('方雨', 'Fang'),
    initial: text('方', 'F'),
    library: text('栖木家居 · 售后知识', 'Home lighting · Service policy'),
    doc: text('月白台灯换货服务', 'Desk lamp exchanges'),
    question: text(
      '台灯买大了，没安装也没通电。这是第一次换货，寄回要自己付运费吗？',
      'The lamp is bigger than I expected. It has not been installed or powered on. Do I pay for my first exchange?',
    ),
    policy: text(
      '月白台灯未安装、未通电，包装及配件完整，签收后 7 天内可申请换货。',
      'Within seven days of delivery you may request an exchange for an uninstalled, unpowered lamp if all parts and packaging are intact.',
    ),
    evidence: text(
      '首次换货可预约店铺指定的免费上门取件服务，寄回运费由店铺承担，请保留灯罩与底座的保护包装。',
      'On the first exchange, you can book the store’s free pickup. The store pays for return shipping. Keep the protective packaging for the shade and base.',
    ),
    draft: text(
      '您好！首次换货符合条件时，可以预约我们指定的免费上门取件，寄回运费由店铺承担。请保留灯罩和底座的保护包装，确认是否在签收后 7 天内、配件齐全。',
      'For an eligible first exchange, we cover return shipping through our designated pickup service. Please keep the protective packaging and confirm that delivery was within seven days and all parts are included.',
    ),
  },
]
const drafts = ['', '']
let selected = 0
const editor = id('draft')
function update() {
  drafts[selected] = editor.value
  id('length').textContent = editor.value.length + ' / 800'
  id('preview').disabled = !editor.value.trim()
  id('clear').disabled = !editor.value
  id('insert').disabled = editor.value.includes(stores[selected].draft)
  id('feedback').textContent = ''
}
function chooseStore(n) {
  selected = n
  const record = stores[n]
  id('avatar').textContent = record.initial
  for (const prop of ['person', 'library', 'doc', 'question', 'policy', 'evidence'])
    id(prop).textContent = record[prop]
  document
    .querySelectorAll('[data-store]')
    .forEach((el) => el.setAttribute('aria-pressed', String(Number(el.dataset.store) === selected)))
  editor.value = drafts[n]
  update()
}
document.querySelectorAll('[data-store]').forEach((el) => {
  el.onclick = () => chooseStore(Number(el.dataset.store))
})
editor.addEventListener('input', update)
id('insert').onclick = () => {
  const addition = stores[selected].draft
  const result = editor.value ? editor.value + '\n' + addition : addition
  if (result.length > 800) {
    id('feedback').textContent = text('请先把草稿缩短到 800 字以内。', 'Shorten the draft before inserting.')
    return
  }
  editor.value = result
  update()
  editor.focus()
  editor.setSelectionRange(result.length, result.length)
  id('feedback').textContent = text('已插入草稿，尚未发送。', 'Inserted in the draft. Not sent.')
}
id('clear').onclick = () => {
  editor.value = ''
  update()
  editor.focus()
}
const modal = id('modal')
id('preview').onclick = () => {
  if (!editor.value.trim()) return
  id('photo').hidden = true
  id('visitor').hidden = false
  id('customer').textContent = stores[selected].question
  id('answer').textContent = editor.value.trim()
  modal.showModal()
}
chooseStore(0)

const screens = [
  [
    'amazon-access',
    '商家授权',
    'Seller access',
    '商家授权不等于坐席权限。',
    'Grant access to the right agents.',
    '先核验站点、选择坐席，再核对本店买家消息收件地址与渠道抽样。',
    'Verify the marketplace, select agents, and check the dedicated buyer-message inbox.',
  ],
  [
    'amazon-queue',
    '多店队列',
    'Amazon inbox',
    '按时限查看两店来信。',
    'Triage multiple Amazon stores.',
    '店铺、站点、负责人和等待时限一屏可见。只统计已加载的待办。',
    'Check the marketplace, assignee and time left. Only loaded cases count.',
  ],
  [
    'store-workload',
    '多店负载',
    'Workload',
    '从数字直接回到待办。',
    'Open the cases behind each number.',
    '查看各站点逾期、临期和待接手的会话。选择数字即可过滤队列。',
    'Compare overdue, upcoming and unassigned cases. Select a count to filter the queue.',
  ],
  [
    'case-playbook',
    '处理方案',
    'Playbooks',
    '只补缺项，保留已核对的进度。',
    'Add missing checks without losing progress.',
    '预览将新增和保留的条件。确认后只更新本店该会话的交接，不发信、不改订单。',
    'Preview new and existing checks. Only the selected case changes. Nothing is sent.',
  ],
  [
    'draft-review',
    '双语复核',
    'Draft review',
    '改过的政策，不能当作旧承诺。',
    'Check for changes before inserting a draft.',
    '并排查看英文建议、中文对照和待办。填入前重查会话、交接和原文，版本不一致时保留手写文字。',
    'Compare both languages and see remaining checks. A stale message, handoff or source leaves the editor untouched.',
  ],
  [
    'amazon-order',
    '订单核对',
    'Order check',
    '先核对，再起草。',
    'Check the order before drafting.',
    '订单取自模拟来信。核对履约、站点与政策后人工复制草稿。',
    'A sample email supplies the order. Check the site and fulfillment, then copy a draft.',
  ],
  [
    'case-process',
    '交接清单',
    'Process',
    '哪些条件还要问？',
    'What still needs checking?',
    '上次已核对签收时间，还需要确认吊牌、包装和运费。',
    'The prior agent checked delivery. Tags, packaging and return postage remain open.',
  ],
  [
    'case-assets',
    '资产图',
    'Assets',
    '每个依据都能查回原文。',
    'Follow the policy back to its source.',
    '选择一个依据再切换视图，保留同一锚点。撤权后不再显示旧内容。',
    'The selected source survives a view change. Revoked material is not restored.',
  ],
  [
    'case-recall',
    '继续查证',
    'Recall',
    '区分上次依据和新候选。',
    'Separate prior evidence from new candidates.',
    '按问题与未完成项检索，旧依据重查版本，新候选等待人工判断。',
    'Unfinished checks drive a new search. Prior citations are revalidated.',
  ],
  [
    'guest',
    '网站咨询',
    'Website',
    '顾客从网站发来第一条消息。',
    'The first message arrives.',
    '访客可以自己提问，也可以选一个常见问题，修改后再决定是否发送。',
    'Visitors can write a question or start from a suggestion and edit it before sending.',
  ],
  [
    'chat',
    '客服会话',
    'Inbox',
    '回复对象和店铺始终可见。',
    'Know who you are replying to.',
    '会话上方显示当前用户和渠道。切换店铺时，系统会检查未发草稿。',
    'See the current customer and channel. Switching stores triggers an unsent-draft check.',
  ],
  [
    'native',
    '原文定位',
    'Sources',
    '答案和原句并排核对。',
    'Review the actual source.',
    '点击「打开文档」查看命中段落。只有客服确认采用后，摘录才进入回复框。',
    'Open a document to inspect its highlighted passage. Excerpts enter the draft only when selected.',
  ],
  [
    'quick',
    '快捷回复',
    'Quick replies',
    '用斜杠找到店铺常用语。',
    'Find the right quick reply.',
    '输入 / 选择话术。Enter 插入而不发送，草稿仍能修改。',
    'Type / to find a response. Enter inserts it without sending, so the agent can make edits.',
  ],
  [
    'dark',
    '深色模式',
    'Dark mode',
    '深夜也能看清会话状态。',
    'A calmer view at night.',
    '等待中和已读都有文字标记，当前会话和来源高亮跟随主题变化。',
    'Text labels distinguish waiting and read states. Selected conversations and sources follow the active theme.',
  ],
  [
    'operator-phone',
    '手机坐席',
    'Mobile agent',
    '窄屏只看当前会话。',
    'Focus on one conversation.',
    '从列表进入详情，按需展开知识侧栏，回复区留在会话内。',
    'Open a conversation from the queue and bring up knowledge on demand.',
  ],
  [
    'guest-phone',
    '手机访客',
    'Mobile visitor',
    '回到同一浏览器，继续咨询。',
    'Pick up where you left off.',
    '访客可以在移动端回看已发送的咨询与回复，也可主动结束本次访问。',
    'On mobile, visitors can check prior messages and replies, or end their current visit.',
  ],
  [
    'keys',
    '键盘操作',
    'Keyboard',
    '不用离开键盘就能切换。',
    'Navigate from the keyboard.',
    '用 J / K 切换客户，R 聚焦回复，B 查知识，? 查看快捷键。',
    'Use J / K to switch customers, R to compose, B to open knowledge, and ? for shortcuts.',
  ],
]
let active = 0
const buttons = screens.map((s, i) => {
  const b = document.createElement('button')
  b.type = 'button'
  b.textContent = text(s[1], s[2])
  b.onclick = () => show(i)
  id('tabs').appendChild(b)
  return b
})
function show(n) {
  active = (n + screens.length) % screens.length
  const [file, zh, english, title, etitle, summary, esummary] = screens[active]
  const img = id('frame')
  img.src = new URL('showcase/' + file + '.png', assets).href
  img.alt = text(zh, english)
  img.removeAttribute('width')
  img.removeAttribute('height')
  id('screen').textContent = text(title, etitle)
  id('summary').textContent = text(summary, esummary)
  id('counter').textContent = String(active + 1).padStart(2, '0') + '  /  ' + screens.length
  buttons.forEach((b, i) => b.setAttribute('aria-pressed', String(i === active)))
  const current = buttons[active],
    tabs = id('tabs')
  if (tabs.scrollWidth > tabs.clientWidth) tabs.scrollLeft = current.offsetLeft - tabs.offsetLeft - 12
}
id('previous').onclick = () => show(active - 1)
id('next').onclick = () => show(active + 1)
show(0)
document.querySelectorAll('[data-full]').forEach(
  (b) =>
    (b.onclick = () => {
      id('photo').src = b.querySelector('img').src
      id('photo').alt = b.querySelector('img').alt
      id('photo').hidden = false
      id('visitor').hidden = true
      modal.showModal()
    }),
)
modal.addEventListener('click', (e) => {
  if (e.target === modal || e.target === id('photo')) modal.close()
})
id('copy').onclick = async () => {
  try {
    await navigator.clipboard.writeText(id('code').textContent)
    id('copy').textContent = text('已复制', 'Copied')
    setTimeout(() => {
      id('copy').textContent = text('复制命令', 'Copy commands')
    }, 2000)
  } catch {
    const range = document.createRange()
    range.selectNodeContents(id('code'))
    const selection = window.getSelection()
    selection.removeAllRanges()
    selection.addRange(range)
    id('copy').textContent = text('已选中，请手动复制', 'Selected · Copy manually')
  }
}
