// The lists every flow offers alike (the step popup's choices, the palette of step types). They do not change while the
// app runs, so they are asked of Go once and kept, not carried by every flow view.
// Before: each FlowView held both, and a view goes out on every edit.
import { FlowService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
import type { PaletteEntry, StepChoice } from '$lib/app/types'

class FlowCatalogs {
  steps = $state.raw<StepChoice[]>([])
  palette = $state.raw<PaletteEntry[]>([])
  #asked: Promise<void> | null = null

  /** Asks Go once; a failed ask is tried again by the next call. */
  load(): Promise<void> {
    this.#asked ??= FlowService.Catalogs().then(
      (c) => {
        const got = (c ?? {}) as { steps?: StepChoice[]; palette?: PaletteEntry[] }
        this.steps = got.steps ?? []
        this.palette = got.palette ?? []
      },
      () => {
        this.#asked = null
      },
    )
    return this.#asked
  }
}

export const flowCatalogs = new FlowCatalogs()
