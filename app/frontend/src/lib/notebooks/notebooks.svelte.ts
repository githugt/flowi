// The notebooks of every collection, kept in step with Go: the sidebar's section, the collection page's tab and the
// New notebook dialog all read this one copy. It is read once, when something first asks, and follows the "notebooks"
// event after that.
import { untrack } from 'svelte'
import { app } from '$lib/app/app.svelte'
import { live } from '$lib/app/live'
import { NotebooksService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
import type { NotebooksView } from '$lib/app/types'

class Notebooks {
  view = $state<NotebooksView>({ scopes: [], styles: [] })
  #off: (() => void) | null = null
  #follow: (() => void) | null = null

  /** Starts following Go; safe to call from every place that shows notebooks. */
  start() {
    if (this.#off) return
    this.#off = live<NotebooksView>('notebooks', () => NotebooksService.State(), (v) => (this.view = v ?? { scopes: [], styles: [] }))
    // A collection that is mounted, or opened as the example, changes the workspace tree but says nothing on "notebooks":
    // read the list again when the tree changes, so its notebooks are not missed.
    // Before: "Try example" left the Notebooks section at 0 until the window was reloaded.
    let first = true
    this.#follow = $effect.root(() => {
      $effect(() => {
        void app.tree
        if (first) first = false
        else untrack(() => void this.refresh())
      })
    })
  }

  /** Stops following Go and forgets what was read: for a test that starts from a window that has heard nothing. */
  stop() {
    this.#off?.()
    this.#off = null
    this.#follow?.()
    this.#follow = null
    this.view = { scopes: [], styles: [] }
  }

  /** Reads the list again, for a screen that wrote through a path with no event (the test backend). */
  async refresh() {
    this.view = ((await NotebooksService.State()) as NotebooksView | undefined) ?? { scopes: [], styles: [] }
  }

  /** How many notebooks there are in all. */
  get total(): number {
    return this.view.scopes.reduce((n, s) => n + s.notebooks.length, 0)
  }
}

export const notebooks = new Notebooks()
