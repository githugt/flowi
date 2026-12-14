<script lang="ts">
  import Icon from '../display/Icon.svelte'
  import { onDestroy, type ComponentProps } from 'svelte'
  import Button from './Button.svelte'
  import { copy } from '$lib/ui/clip'

  // A Copy button that says "Copied" on itself, under the pointer, instead of in a toast in the corner. The label and
  // "Copied ✓" sit in one grid cell, so the button is as wide as the longer of the two and nothing around it moves; the
  // swap is a fade and the tick pops in (opacity and transform only). It goes back after a moment. A failure still gets
  // its toast, and a screen reader is told by the live region of Toasts (lib/ui/clip, `inPlace`). Props are Button's.
  // Before: every Copy button said "Copied" in a toast at the far corner of the window.
  type Props = Omit<ComponentProps<typeof Button>, 'children' | 'onclick' | 'loading' | 'pressed' | 'el'> & {
    /** What is put on the clipboard, read when the button is clicked. */
    text: string
    /** Completes the sentence for a screen reader and for a failure: "the body" gives "Copied the body". */
    what?: string
    label?: string
  }
  let { text, what = '', label = 'Copy', ...rest }: Props = $props()

  const SHOWN_MS = 1200
  let done = $state(false)
  let timer: ReturnType<typeof setTimeout> | undefined

  async function click() {
    if (!(await copy(text, what, '', true))) return
    done = true
    clearTimeout(timer)
    timer = setTimeout(() => (done = false), SHOWN_MS)
  }
  onDestroy(() => clearTimeout(timer))
</script>

<Button {...rest} onclick={click}><span class="swap"><span class="label" class:gone={done}>{label}</span><span class="said" class:on={done} aria-hidden="true"><span class="tick"><Icon name="check" size="xs" /></span> Copied</span></span></Button>

<style>
  .swap { display: inline-grid; justify-items: center; }
  .swap > * { grid-area: 1 / 1; }
  .label { transition: opacity var(--t-fast) var(--ease-out); }
  .label.gone { opacity: 0; }
  .said { opacity: 0; white-space: nowrap; transform: translateY(3px); transition: opacity var(--t-fast) var(--ease-out), transform var(--t-base) var(--ease-out); pointer-events: none; }
  .said.on { opacity: 1; transform: none; }
  .tick { display: inline-block; color: var(--ok); transform: scale(0.4); transition: transform var(--t-base) var(--ease-pop); }
  .on .tick { transform: none; }
</style>
