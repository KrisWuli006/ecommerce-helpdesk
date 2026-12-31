'use strict'
const el = (id) => document.getElementById(id)
const composer = el('input')
const timeline = el('scroll')
const form = el('compose')
const messages = new Map()
const clock = new Intl.DateTimeFormat('zh-CN', { hour: '2-digit', minute: '2-digit', hour12: false })
let visit = ''
let started = false
let initialized = false
let busy = false
let uncertain = false
let expired = false
let changed = false
let composing = false
let before = 0
let after = 0
let lastSeen = 0
let marking = false
let refreshing = false
let generation = 0
let timer = 0
let failures = 0
let lastFull = 0

async function request(path, method = 'GET', data) {
  const res = await fetch('/portal/' + path, {
    method,
    headers: { 'X-Portal': '1', 'X-Visit': visit, 'Content-Type': 'application/json' },
    credentials: 'same-origin',
    cache: 'no-store',
    signal: AbortSignal.timeout(16000),
    body: data === undefined ? undefined : JSON.stringify(data),
  })
  if (!res.ok) {
    const error = new Error('channel unavailable')
    error.status = res.status
    throw error
  }
  if (res.status !== 204) return res.json()
}

function update() {
  const length = Array.from(composer.value).length
  el('count').textContent = length ? length + ' / 2000' : ''
  el('send').disabled =
    !initialized || busy || expired || uncertain || !composer.value.trim() || length > 2000
  el('reset').hidden = changed || (!started && !expired)
  el('reset').disabled = busy
  el('refresh').disabled = refreshing || busy
  el('more').disabled = refreshing || busy
  composer.readOnly = busy
  el('welcome').hidden = messages.size > 0
}
function status(text, ok = false) {
  el('presence').textContent = text
  el('presence').dataset.ok = ok ? '1' : '0'
}
function warn(text, action = '刷新记录') {
  el('alert').querySelector('span').textContent = text
  el('alert').hidden = !text
  el('recover').textContent = action
}
function failed(e) {
  failures++
  if (e.status === 412) {
    expired = true
    composer.value = ''
    messages.clear()
    render()
    status('本次访问已切换')
    warn('另一标签页已切换会话，请重新打开页面。', '重新打开')
    el('reset').hidden = true
    changed = true
    return
  }
  if (e.status === 401 || e.status === 403) {
    expired = true
    status('会话已结束')
    warn('请结束本次访问，再重新发起咨询。', '结束访问')
  } else if (e.status === 429) {
    status('连接繁忙')
    warn('请求过于频繁，请稍候再试。')
  } else {
    status('暂时无法同步')
    warn(uncertain ? '提交结果待确认，先刷新记录，避免重复发送。' : '暂时无法获取记录，已保留当前内容。')
  }
}
function nearEnd() {
  return timeline.scrollHeight - timeline.scrollTop - timeline.clientHeight < 50
}
function bottom() {
  timeline.scrollTop = timeline.scrollHeight
  el('newer').hidden = true
  void markRead()
}
async function markRead() {
  if (marking || !started || document.hidden || !document.hasFocus() || expired || !nearEnd()) return
  let latest = 0
  for (const m of messages.values()) if (!m.mine) latest = Math.max(m.id, latest)
  if (!latest || latest <= lastSeen) return
  const ticket = generation
  marking = true
  try {
    await request('seen', 'POST')
    if (ticket === generation) lastSeen = latest
  } catch {
    /* An unconfirmed read is retried on the next visible poll. */
  } finally {
    marking = false
  }
}
function render(older = false) {
  const height = timeline.scrollHeight
  const top = timeline.scrollTop
  const pinned = nearEnd() || !el('messages').childElementCount
  const rows = [...messages.values()].sort((a, b) => a.time - b.time || a.id - b.id)
  const root = el('messages')
  const nodes = new Map(Array.from(root.children, (n) => [Number(n.dataset.id), n]))
  let anchor = root.firstElementChild
  let added = false
  for (const m of rows) {
    let node = nodes.get(m.id)
    if (!node) {
      added = true
      node = document.createElement('article')
      node.dataset.id = String(m.id)
      node.append(document.createElement('small'), document.createElement('p'))
    }
    node.className = m.mine ? 'turn mine' : 'turn'
    const byline = (m.mine ? '我' : '客服') + '  ·  ' + clock.format(m.time * 1000)
    if (node.firstElementChild.textContent !== byline) node.firstElementChild.textContent = byline
    if (node.lastElementChild.textContent !== m.text) node.lastElementChild.textContent = m.text
    if (node !== anchor) root.insertBefore(node, anchor)
    anchor = node.nextElementSibling
    nodes.delete(m.id)
  }
  for (const n of nodes.values()) n.remove()
  update()
  if (older) timeline.scrollTop = top + timeline.scrollHeight - height
  else if (pinned) bottom()
  else if (added) el('newer').hidden = false
}
function schedule() {
  clearTimeout(timer)
  if (expired || document.hidden || (!started && initialized && !uncertain)) return
  const delay = failures ? Math.min(60000, 4000 * 2 ** Math.min(failures, 4)) : 3500
  timer = window.setTimeout(() => sync(), delay)
}
async function sync(older = false, manual = false) {
  if (busy || refreshing || expired || (older && !before)) return
  refreshing = true
  update()
  const ticket = generation
  try {
    const full = !older && (manual || !after || Date.now() - lastFull > 60000)
    const q = older ? '?before=' + before : full ? '' : '?after=' + after
    const page = await request('messages' + q)
    if (ticket !== generation) return
    if (!page.started && started) {
      messages.clear()
      before = after = 0
      render()
      expired = true
      failed({ status: 401 })
      return
    }
    visit = page.ref || ''
    started = page.started
    initialized = true
    if (full) {
      const replace = !before || !page.more || page.before > after || before >= page.before
      if (replace) messages.clear()
      else for (const id of messages.keys()) if (id >= page.before) messages.delete(id)
      if (replace) {
        before = page.before
        el('more').hidden = !page.more
      }
      lastFull = Date.now()
    }
    for (const m of page.messages) messages.set(m.id, m)
    if (older) {
      before = page.before
      el('more').hidden = !page.more
    } else {
      after = full ? page.after : Math.max(page.after, after)
    }
    failures = 0
    status(started ? '消息已同步' : '在线咨询', started)
    if (uncertain && manual) {
      uncertain = false
      warn('记录已刷新，请核对上一条消息后再决定是否重发。')
    } else if (!uncertain) warn('')
    render(older)
  } catch (e) {
    if (ticket === generation) failed(e)
  } finally {
    refreshing = false
    update()
    schedule()
  }
}

async function submit(e) {
  e.preventDefault()
  if (el('send').disabled || composing) return
  const text = composer.value.trim()
  if (!text) return
  const id = Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) =>
    b.toString(16).padStart(2, '0'),
  ).join('')
  generation++
  busy = true
  clearTimeout(timer)
  warn('')
  status('正在发送…')
  update()
  let attempted = false
  try {
    if (!started) {
      visit = (await request('session', 'POST')).ref
      started = true
    }
    attempted = true
    const msg = await request('messages', 'POST', { text, id })
    messages.set(msg.id, msg)
    composer.value = ''
    failures = 0
    status('消息已提交', true)
    render()
    bottom()
    lastFull = 0
  } catch (error) {
    uncertain = attempted && (!error.status || error.status >= 500 || error.status === 409)
    failed(error)
  } finally {
    busy = false
    update()
    schedule()
    composer.focus({ preventScroll: true })
  }
}
function end() {
  if (busy) return
  el('confirm').returnValue = 'cancel'
  el('confirm').showModal()
}
el('confirm').addEventListener('close', async () => {
  if (el('confirm').returnValue !== 'reset') return
  busy = true
  generation++
  update()
  try {
    await request('session', 'DELETE')
    composer.value = ''
    location.replace('/')
  } catch {
    busy = false
    warn('结束访问失败，请重试。')
    update()
  }
})
el('reset').addEventListener('click', end)
el('newer').addEventListener('click', bottom)
el('refresh').addEventListener('click', () => sync(false, true))
el('recover').addEventListener('click', () =>
  changed ? location.reload() : expired ? end() : sync(false, true),
)
el('more').addEventListener('click', () => sync(true))
timeline.addEventListener(
  'scroll',
  () => {
    if (!nearEnd()) return
    el('newer').hidden = true
    void markRead()
  },
  { passive: true },
)
document.querySelectorAll('[data-prompt]').forEach((button) =>
  button.addEventListener('click', () => {
    if (busy || expired) return
    const next = (composer.value ? composer.value + '\n' : '') + button.dataset.prompt
    if (next.length > 2000) {
      warn('内容较长，请缩短后再插入。')
      return
    }
    composer.value = next
    update()
    composer.focus()
    composer.setSelectionRange(composer.value.length, composer.value.length)
  }),
)
composer.addEventListener('input', update)
composer.addEventListener('compositionstart', () => {
  composing = true
})
composer.addEventListener('compositionend', () => {
  composing = false
})
composer.addEventListener('keydown', (e) => {
  if (e.key === 'Enter' && !e.shiftKey && !e.isComposing && !composing && e.keyCode !== 229) {
    e.preventDefault()
    if (!e.repeat) form.requestSubmit()
  }
})
form.addEventListener('submit', submit)
document.addEventListener('visibilitychange', () => {
  if (document.hidden) clearTimeout(timer)
  else void sync()
})
window.addEventListener('focus', () => void markRead())
void sync()
