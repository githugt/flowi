// The recording of each open message request, kept in step with Go: the live panel, its bar and its two dialogs read
// this one copy. A node's state is read once, when its panel first asks, and the "capture" event follows it after that.
import { onEvent } from '$lib/app/events'
import type { CaptureView } from '$lib/app/types'
import { CollectionService, RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'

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

  /** Follows a capture file opened for sending (ReplayOpen): its first view, which later events replace. */
  open(v: CaptureView) {
    this.start()
    if (!this.byNode[v.node]) this.byNode[v.node] = v
  }

  /** Forgets what was kept for a node, once its dialog is closed. */
  drop(node: string) {
    delete this.byNode[node]
  }
}

export const captures = new Captures()

/** What the send dialog asks of whatever it sends the messages of: a recording of a feed, or a capture file of the collection. */
export interface Sender {
  send(to: string, first: number, dry: boolean): Promise<void>
  cancel(): Promise<void>
  dismiss(): Promise<void>
}

/** The send of a recording kept for the request of `node`. */
export const recordingSender = (node: string): Sender => ({
  send: (to, first, dry) => RequestService.CaptureSend(node, to, first, dry),
  cancel: () => RequestService.CaptureCancelSend(node),
  dismiss: () => RequestService.CaptureDismiss(node),
})

/** The send of a capture file opened with ReplayOpen, named by its token. */
export const fileSender = (token: string): Sender => ({
  send: (to, first, dry) => CollectionService.ReplaySend(token, to, first, dry),
  cancel: () => CollectionService.ReplayCancel(token),
  dismiss: () => CollectionService.ReplayDismiss(token),
})
