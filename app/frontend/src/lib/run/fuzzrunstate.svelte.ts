// The fuzz of the Run window, held outside the tab like the run and the load test are: it goes on while other tabs are worked in,
// and what was typed is still there on the way back.
import { RunnerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
import { errorText } from '$lib/app/errors'
import { onEvent } from '$lib/app/events'
import type { FuzzRunView } from '$lib/app/types'
import { FUZZ_EXPECTS, fuzzCount } from '$lib/request/fuzz'

class FuzzRunState {
  count = $state('20')
  expect = $state<string>(FUZZ_EXPECTS[0].value)
  /** The environment's name, typed, for a protected environment. */
  confirm = $state('')
  view = $state.raw<FuzzRunView | null>(null)
  /** Why the last start was refused. */
  refused = $state('')
  #stop?: () => void

  get running(): boolean {
    return this.view?.phase === 'running'
  }

  /** Listens for the fuzz going, and asks for where it stands (a tab opened late has it). */
  async watch() {
    this.#stop ??= onEvent('fuzzrun', (v: FuzzRunView) => (this.view = v))
    try {
      this.view = await RunnerService.FuzzRunState()
    } catch {
      /* the window shows the form either way */
    }
  }

  async start() {
    this.refused = ''
    try {
      this.view = await RunnerService.StartFuzzRun({ count: fuzzCount(this.count), expect: this.expect, confirmEnv: this.confirm.trim() })
    } catch (e) {
      this.refused = errorText(e)
    }
  }

  cancel = () => void RunnerService.CancelFuzzRun()

  async clear() {
    this.refused = ''
    this.view = await RunnerService.ForgetFuzzRun()
  }
}

export const fuzzRun = new FuzzRunState()
