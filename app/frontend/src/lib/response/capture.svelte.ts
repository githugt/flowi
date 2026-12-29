// The recording of each open message request, kept in step with Go: the live panel, its bar and its two dialogs read
// this one copy. A node's state is read once, when its panel first asks, and the "capture" event follows it after that.
import { onEvent } from '$lib/app/events'
import type { CaptureView } from '$lib/app/types'
import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'

class Captures {
  byNode = $state<Record<string, CaptureView>>({})
  #off: (() => void) | null = null

  /** Starts following Go; safe to call from every panel. */
  start() {
    if (this.#off) return
    this.#off = onEvent('capture', (data) => {
      const v = data as CaptureView
      this.byNode[v.node] = v
    })
  }

  /** Stops following and forgets what was read: for a test that starts from a window that has heard nothing. */
  stop() {
    this.#off?.()
    this.#off = null
    this.byNode = {}
  }

  /** Reads the state of one request, unless an event already brought it (the state call can answer after a newer event). */
  async load(node: string) {
    this.start()
    const v = (await RequestService.CaptureState(node)) as CaptureView | undefined
    if (v && !this.byNode[node]) this.byNode[node] = v
  }
}

export const captures = new Captures()
