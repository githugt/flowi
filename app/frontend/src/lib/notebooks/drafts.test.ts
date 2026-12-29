// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

import { notebookDrafts as drafts } from './drafts.svelte'
import { notebookNode } from './notebooks'

const node = notebookNode('C1', 'guides/start')

beforeEach(() => {
  fake.reset()
  drafts.forget(node)
  drafts.begin(node, 'one')
})

describe('the draft of a notebook', () => {
  it('is clean until something changes it, and the file is not written by a change', () => {
    // Before: every change was written to the file at once, so nothing could be unsaved or undone.
    expect(drafts.isDirty(node)).toBe(false)

    drafts.set(node, 'two')

    expect(drafts.isDirty(node)).toBe(true)
    expect(drafts.text(node)).toBe('two')
    expect(fake.callsTo('NotebooksService.SaveText')).toHaveLength(0)
  })

  it('goes back and forward one step at a time, and a new change drops what was undone', () => {
    drafts.set(node, 'two')
    drafts.set(node, 'three')

    drafts.undo(node)
    expect(drafts.text(node)).toBe('two')
    drafts.undo(node)
    expect(drafts.text(node)).toBe('one')
    expect(drafts.isDirty(node)).toBe(false)
    expect(drafts.canUndo(node)).toBe(false)
    drafts.redo(node)
    expect(drafts.text(node)).toBe('two')
    drafts.set(node, 'four')

    expect(drafts.canRedo(node)).toBe(false)
  })

  it('takes typing of one kind in a row as one step back', () => {
    drafts.set(node, 'o', 'text')
    drafts.set(node, 'on', 'text')
    drafts.set(node, 'one!', 'text')

    drafts.undo(node)

    expect(drafts.text(node)).toBe('one')
    expect(drafts.canUndo(node)).toBe(false)
  })

  it('writes the draft on save, and is clean after; a refused save leaves it unsaved', async () => {
    drafts.set(node, 'two')
    fake.answer('NotebooksService.SaveText', () => Promise.reject(new Error('disk full')))
    await expect(drafts.save(node)).rejects.toThrow('disk full')
    expect(drafts.isDirty(node)).toBe(true)

    fake.answer('NotebooksService.SaveText', () => undefined)
    await drafts.save(node)

    expect(fake.callsTo('NotebooksService.SaveText').at(-1)).toEqual(['C1', 'guides/start', 'two'])
    expect(drafts.isDirty(node)).toBe(false)
  })

  it('discards back to the file, and Undo brings the changes back', () => {
    drafts.set(node, 'two')

    drafts.discard(node)
    expect(drafts.text(node)).toBe('one')
    expect(drafts.isDirty(node)).toBe(false)
    drafts.undo(node)

    expect(drafts.text(node)).toBe('two')
  })

  it('keeps a draft with changes when the notebook is opened again, and follows the file when it is clean', () => {
    drafts.set(node, 'two')
    drafts.begin(node, 'from disk')
    expect(drafts.text(node)).toBe('two')

    drafts.discard(node)
    drafts.begin(node, 'from disk')

    expect(drafts.text(node)).toBe('from disk')
    expect(drafts.isDirty(node)).toBe(false)
  })
})
