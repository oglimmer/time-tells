import type { StoryBlock } from '../types'

// Editor-side block: a stable key for v-for/focus, and an image block may have no image yet.
export type EditBlock = { key: number; busy?: boolean } & (
  | { type: 'text'; text: string }
  | { type: 'image'; imageId: string | null; caption: string }
)

let nextKey = 1
export const newKey = () => nextKey++

export const toEditBlocks = (story: StoryBlock[] | undefined): EditBlock[] =>
  (story ?? []).map((b) => ({ ...b, key: newKey() }))

/** Moves list[i] by delta (-1 up, +1 down) in place; returns false at the ends. */
export function moveBlock<T>(list: T[], i: number, delta: number): boolean {
  const j = i + delta
  if (i < 0 || i >= list.length || j < 0 || j >= list.length) return false
  list.splice(j, 0, ...list.splice(i, 1))
  return true
}

/** What the server gets: no editor fields, no image blocks without an image, no blank text. */
export function cleanStory(blocks: EditBlock[]): StoryBlock[] {
  const out: StoryBlock[] = []
  for (const b of blocks) {
    if (b.type === 'text') {
      if (b.text.trim()) out.push({ type: 'text', text: b.text })
    } else if (b.imageId) {
      out.push({ type: 'image', imageId: b.imageId, caption: b.caption.trim() })
    }
  }
  return out
}
