import type { SupportChat } from '../../api/support'

type Entry = Pick<SupportChat, 'preview' | 'revision'>
type Preview = (box: string, id: number, signal: AbortSignal) => Promise<Entry>

/**
 * Initial history is only requested for the visible queue's first eight missing
 * excerpts. Never keep a cross-store cache or let a late response patch a new
 * version. There is no background retry loop and no persistent message cache.
 */
export function createPreviews(
  fetch: Preview,
  patch: (id: number, revision: string, text: string) => void,
  onError: (err: unknown) => void,
) {
  const cache = new Map<string, { text: string; expires: number }>()
  let selectedBox = ''
  let controller: AbortController | undefined
  function clear() {
    controller?.abort()
    controller = undefined
    cache.clear()
    selectedBox = ''
  }
  function update(box: string, rows: SupportChat[], selected: number) {
    if (box !== selectedBox) clear()
    selectedBox = box
    controller?.abort()
    const ctrl = (controller = new AbortController())
    const queue = rows.slice(0, 8).filter((row) => row.id !== selected && !row.preview)
    const valid = new Set(queue.map((row) => row.revision))
    for (const [key, value] of cache) if (!valid.has(key) || value.expires <= Date.now()) cache.delete(key)
    async function worker() {
      while (!ctrl.signal.aborted) {
        const row = queue.shift()
        if (!row) return
        const { id, revision } = row
        const hit = cache.get(revision)
        if (hit) {
          patch(id, revision, hit.text)
          continue
        }
        try {
          const result = await fetch(box, id, ctrl.signal)
          if (ctrl.signal.aborted) return
          if (result.revision !== revision) continue
          cache.set(revision, { text: result.preview, expires: Date.now() + 60000 })
          patch(id, revision, result.preview)
        } catch (error) {
          if (!ctrl.signal.aborted) {
            ctrl.abort()
            onError(error)
          }
        }
      }
    }
    return Promise.all([worker(), worker()])
  }
  return { clear, update }
}
