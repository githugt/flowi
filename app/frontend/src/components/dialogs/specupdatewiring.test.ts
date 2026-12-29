import { describe, expect, it } from 'vitest'
import dialog from './SpecUpdateDialog.svelte?raw'
import collectionScreen from '../screens/CollectionScreen.svelte?raw'

describe('Update from spec dialog wiring', () => {
  it('should apply the source that was previewed, with whether the breaking changes were read', () => {
    // Before: Apply took only the spec's name, and the breakages were in another screen.
    expect(dialog).toContain("ApplySpecUpdate(collection, spec.name, preview?.source ?? '', ticked)")
  })

  it('should hold a breaking update until the tick, in the danger colour, and keep the plain button when nothing breaks', () => {
    // Before: Update was one press, whatever the spec broke, and only its label said "anyway".
    expect(dialog).toContain("variant={review.breaking ? 'danger' : 'primary'}")
    expect(dialog).toContain('disabled={!canUpdate(review, ticked, busy)}')
    expect(dialog).toContain('{ackLabel(review.breaking)}')
  })

  it('should move through the changes with the arrow keys and tick with Space, on a listbox that is one tab stop', () => {
    // Before: n/a. The review is a list of changes a keyboard can walk.
    expect(dialog).toContain('role="listbox"')
    expect(dialog).toContain('aria-activedescendant')
    expect(dialog).toContain('moveChange(rows')
    expect(dialog).toContain("e.key === ' '")
  })

  it('should read without writing in Check for changes, and prepare the write only from "Update from this…"', () => {
    // Before: n/a. Looking at what a newer spec does meant starting an update.
    expect(dialog).toContain('ManagerService.CheckSpecChanges(')
    expect(dialog).toContain('Update from this…')
    expect(dialog.indexOf('CheckSpecChanges(')).toBeLessThan(dialog.indexOf('PreviewSpecUpdate('))
  })

  it('should offer Check for changes beside Update on the collection page', () => {
    // Before: the only action on a kept description that touched a newer spec was the one that writes.
    expect(collectionScreen).toContain('mode="check"')
    expect(collectionScreen).toContain('Check for changes…')
  })
})
