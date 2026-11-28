import { describe, expect, it } from 'vitest'
import { cleanStory, moveBlock, type EditBlock } from './story'

describe('moveBlock', () => {
  it('moves up and down, refuses at the ends', () => {
    const l = ['a', 'b', 'c']
    expect(moveBlock(l, 2, -1)).toBe(true)
    expect(l).toEqual(['a', 'c', 'b'])
    expect(moveBlock(l, 0, 1)).toBe(true)
    expect(l).toEqual(['c', 'a', 'b'])
    expect(moveBlock(l, 0, -1)).toBe(false)
    expect(moveBlock(l, 2, 1)).toBe(false)
    expect(l).toEqual(['c', 'a', 'b'])
  })
})

describe('cleanStory', () => {
  it('drops empty images and blank text, strips editor fields', () => {
    const blocks: EditBlock[] = [
      { key: 1, type: 'text', text: 'Hello\n' },
      { key: 2, type: 'image', imageId: null, caption: 'nothing' },
      { key: 3, type: 'text', text: '  \n ' },
      { key: 4, type: 'image', imageId: 'abc', caption: ' A cap ', busy: false },
    ]
    expect(cleanStory(blocks)).toEqual([
      { type: 'text', text: 'Hello\n' },
      { type: 'image', imageId: 'abc', caption: 'A cap' },
    ])
  })
})
