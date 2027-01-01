import type { DraftReview } from '@/api/support'

type InsertRequest = {
  text: string
  previous: string
  review: DraftReview
  confirm: () => Promise<boolean>
  current: () => boolean
  verify: (stamp: DraftReview) => Promise<{ current: boolean }>
  insert: (text: string) => void
}

// Confirmation can stay open while an agent edits elsewhere. Verify after
// confirmation, then recheck the local editor synchronously before writing.
export async function reviewedInsert(request: InsertRequest) {
  const { text, previous, review, current, confirm, verify, insert } = request
  if (!current() || !text.trim() || !review) return 'cancelled'
  if (Array.from(text.trim()).length > 2000) return 'too-long'
  if (previous.trim() && previous.trim() !== text.trim() && !(await confirm())) return 'cancelled'
  if (!current()) return 'changed'
  const status = await verify(review)
  if (!current()) return 'changed'
  if (status?.current !== true) return 'unverified'
  insert(text.trim())
  return 'inserted'
}
