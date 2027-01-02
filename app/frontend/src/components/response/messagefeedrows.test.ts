import { describe, expect, it } from 'vitest'
import feed from './MessageFeed.svelte?raw'

describe('the rows of the message list', () => {
  // Before: the base style of the row button was removed, so each message drew as a narrow native button. Layout is not
  // computed in the test environment, so the rule itself is looked for.
  it('Given a message row is a button Then its native look is taken off and it spans the list', () => {
    const rule = /\n\s*\.r \{([^}]*)\}/.exec(feed)?.[1] ?? ''

    expect(rule).toContain('all: unset')
    expect(rule).toContain('display: flex')
    expect(rule).toContain('width: 100%')
  })
})
