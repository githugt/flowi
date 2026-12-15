// The Run tab's state, held outside the tab: switching to another tab takes the screen down, and the run, its progress
// and its choices must still be there on the way back. Closing the tab is what ends it.
// Before: the Run window was a dialog that owned all this, so nothing else could be done while a run went.
import { RunnerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
import { errorText, isCancelled } from '$lib/app/errors'
import { onEvent } from '$lib/app/events'
import type { RunWindow } from './runner'

class RunnerState {
  view = $state.raw<RunWindow | null>(null)
  failed = $state('')
  /** A start was asked for and Go has not yet said the run is under way. */
  starting = $state(false)
  /** Called when a run that was going ends. */
  onfinished?: (view: RunWindow) => void

  // Which window the answers belong to: one that comes back after the tab was closed or another run opened is dropped.
  #window = 0
  #stop?: () => void

  get running(): boolean {
    return this.view?.phase === 'running'
  }

  /** Opens the window for a row of the tree, replacing the one before it (not while a run is going). */
  async open(row: string, mode: string) {
    await this.#begin(() => RunnerService.Open(row, mode))
  }

  /** Opens the window for requests picked one by one (the tabs of a group), in the order given. */
  async openGroup(rows: string[], title: string, mode: string) {
    await this.#begin(() => RunnerService.OpenGroup(rows, title, mode))
  }

  /** The step picked in the list or the sequence, and the call of it that was picked (-1: the one worth looking at). */
  picked = $state('')
  pickedCall = $state(-1)

  /** Asked for by a menu that wants the name of the flow to be typed next: the form takes the focus once it is drawn. */
  keepFocus = $state(false)

  async #begin(ask: () => Promise<unknown>) {
    this.#window++
    this.view = null
    this.picked = ''
    this.pickedCall = -1
    this.failed = ''
    this.starting = false
    this.#stop ??= onEvent('runner', (v: RunWindow) => {
      if (v && this.view && v.rev > this.view.rev) this.#show(v)
    })
    await this.call(ask())
  }

  /** Shows what an action answered: the whole window as it is now, or why it could not be done. */
  call = async (p: Promise<unknown>): Promise<void> => {
    const asked = this.#window
    try {
      const v = (await p) as RunWindow
      if (asked !== this.#window) return
      this.#show(v)
      this.failed = ''
    } catch (e) {
      if (asked === this.#window && !isCancelled(e)) this.failed = errorText(e)
    }
  }

  async start(p: () => Promise<unknown>) {
    const asked = this.#window
    this.starting = true
    try {
      await this.call(p())
    } finally {
      if (asked === this.#window) this.starting = false
    }
  }

  /** The tab was closed: a run that is going is cancelled, and nothing is kept. */
  forget() {
    this.#window++
    this.view = null
    this.picked = ''
    this.pickedCall = -1
    this.failed = ''
    this.starting = false
    this.#stop?.()
    this.#stop = undefined
    void RunnerService.Close()
  }

  // An answer and an event can arrive in either order, so what is older than what is shown is dropped: a start answers
  // "running" and a quick run may already have said "finished".
  #show(v: RunWindow) {
    if (this.view && v.rev < this.view.rev) return
    const was = this.view?.phase
    this.view = v
    if (was === 'running' && v.phase === 'finished') this.onfinished?.(v)
  }
}

export const runner = new RunnerState()
