// The load test of the Run tab, held outside the tab like the run is: a test goes on while other tabs are worked in, and
// what was typed is still there on the way back.
import { RunnerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
import { errorText } from '$lib/app/errors'
import { onEvent } from '$lib/app/events'
import type { LoadView } from '$lib/app/types'
import { loadDefaults, loadRequest, type LoadForm } from './load'

class LoadState {
  form = $state<LoadForm>({ ...loadDefaults })
  view = $state.raw<LoadView | null>(null)
  /** Why the last start was refused. */
  refused = $state('')
  #stop?: () => void

  get running(): boolean {
    return this.view?.phase === 'running'
  }

  /** Listens for the test going, and asks for where it stands (a tab opened late has it). */
  async watch() {
    this.#stop ??= onEvent('load', (v: LoadView) => (this.view = v))
    try {
      this.view = await RunnerService.LoadState()
    } catch {
      /* the window shows the form either way */
    }
  }

  async start() {
    this.refused = ''
    try {
      this.view = await RunnerService.StartLoad(loadRequest(this.form))
    } catch (e) {
      this.refused = errorText(e)
    }
  }

  cancel = () => void RunnerService.CancelLoad()

  async clear() {
    this.refused = ''
    this.view = await RunnerService.ForgetLoad()
  }
}

export const load = new LoadState()
