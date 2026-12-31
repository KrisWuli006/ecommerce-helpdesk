'use strict'
// Local synthetic flow only. No external login, credentials or network I/O.
const byId = (id) => document.getElementById(id)
const t = (zh, en) => (document.documentElement.lang === 'en' ? en : zh)
const sellers = [
  { name: t('青岚户外', 'Trail'), site: 'US', suffix: 'RAIL', currency: 'USD', language: 'en_US', case: 12 },
  { name: t('栖木家居', 'Lumin'), site: 'UK', suffix: 'LAMP', currency: 'GBP', language: 'en_GB', case: 14 },
]
const start = () => ({ connected: false, active: [], selected: [], paused: false })
const access = sellers.map(() => start())
const agents = [t('林一然', 'Lin'), t('何书宁', 'He')]
let market = 0
const inputs = Array.from(document.querySelectorAll('#agents input'))
const markets = Array.from(document.querySelectorAll('[data-market]'))
function line(parent, headline, detail) {
  const title = document.createElement('strong'),
    note = document.createElement('span')
  title.textContent = headline
  note.textContent = detail
  parent.replaceChildren(title, note)
}
function render(message = '') {
  const state = access[market],
    s = sellers[market]
  const staffed = state.active.length > 0
  const changed = inputs.some((_, i) => state.active.includes(i) !== state.selected.includes(i))
  const label = staffed
    ? t('接待中', 'Staffed')
    : state.paused
      ? t('已暂停', 'Paused')
      : state.connected
        ? t('待分配坐席', 'Choose agents')
        : t('未连接', 'Not connected')
  markets.forEach((b, i) => b.setAttribute('aria-pressed', String(i === market)))
  byId('state').textContent = s.site + ' · ' + label
  byId('state').classList.toggle('live', staffed)
  byId('link').disabled = state.connected
  byId('link').textContent = state.connected
    ? t('模拟店铺已核验', 'Sample store verified')
    : t('模拟商家授权', 'Simulate consent')
  byId('assign').disabled = !state.connected || !changed
  byId('pause').disabled = !staffed
  byId('unlink').disabled = !state.connected
  line(
    byId('profile'),
    s.name + ' · ' + s.site,
    state.connected
      ? '••••' + s.suffix + '  /  ' + s.currency + '  /  ' + s.language
      : t('授权后核对站点和币种', 'Verify site and currency after consent'),
  )
  inputs.forEach((field, i) => {
    field.disabled = !state.connected
    field.checked = state.selected.includes(i)
  })
  line(
    byId('access'),
    staffed ? state.active.map((i) => agents[i]).join(' · ') : t('暂无坐席可见', 'No agents have access'),
    staffed
      ? '#' +
          s.case +
          ' · ' +
          (state.active.includes(0)
            ? t('可核对订单，不能自动发送', 'Check orders; no automatic sending')
            : t('仅可查看公开来信', 'Read-only public mail'))
      : t('买家消息和订单均不可见。', 'No buyer mail or order access.'),
  )
  const helper = !state.connected
    ? t('先点「模拟商家授权」，再选一位坐席。', 'Start with simulated consent, then select an agent.')
    : changed
      ? t('选择已更改，保存后生效。', 'Unsaved changes. Save to apply.')
      : staffed
        ? t('试试暂停接待，观察本店和另一站点的权限。', 'Try pausing this inbox and compare the other site.')
        : t('店铺已连接，还没有坐席获得接待权限。', 'Store connected. No agent has inbox access yet.')
  byId('outcome').textContent = message || helper
}
markets.forEach(
  (b, i) =>
    (b.onclick = () => {
      market = i
      render()
    }),
)
inputs.forEach(
  (box) =>
    (box.onchange = () => {
      access[market].selected = inputs.flatMap((input, i) => (input.checked ? [i] : []))
      render()
    }),
)
byId('link').onclick = () => {
  access[market].connected = true
  render()
}
byId('assign').onclick = () => {
  const state = access[market]
  state.active = [...state.selected]
  state.paused = state.active.length === 0
  render(t('已保存本店的接待权限。', 'Store-specific permissions saved.'))
}
byId('pause').onclick = () => {
  access[market] = { ...start(), connected: true, paused: true }
  render(t('已移除本店坐席访问，店铺授权仍保留。', 'Agents removed. Seller consent retained.'))
}
byId('unlink').onclick = () => {
  access[market] = start()
  render(
    t(
      '已清除本地连接。真实商家还需在 Amazon 侧停用授权并关闭独立的邮件转发。',
      'Local grant removed. A real merchant must separately disable the app on Amazon and stop mail routing.',
    ),
  )
}
byId('reset').onclick = () => {
  access[market] = start()
  render()
}
render()
