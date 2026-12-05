import { describe, expect, it } from 'vitest'
import { parseDiffView } from './diffview.svelte'

describe('the send-and-see diff view preference', () => {
  it.each<{ name: string; raw: string | null | undefined; want: boolean }>([
    { name: 'nothing stored: off', raw: null, want: false },
    { name: 'undefined: off', raw: undefined, want: false },
    { name: 'stored off', raw: 'off', want: false },
    { name: 'stored on', raw: 'on', want: true },
    { name: 'junk: off', raw: 'yes', want: false },
  ])('should read $name', ({ raw, want }) => {
    // Before: the diff view was always on and had no preference to read.
    const got = parseDiffView(raw)

    expect(got).toBe(want)
  })
})
