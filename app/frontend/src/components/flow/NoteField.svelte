<script lang="ts">
  // A one-line text field drawn inside the canvas SVG: a step's note, a group's name or note. Enter or leaving the field
  // keeps what was typed; Escape puts it back as it was.
  import { onMount } from 'svelte'

  let { x, y, w, value = '', label, placeholder = '', centred = false, onsave, oncancel }: {
    x: number
    y: number
    w: number
    value?: string
    label: string
    placeholder?: string
    centred?: boolean // the typed text sits in the middle, as a note over a step does once it is kept
    onsave: (text: string) => void
    oncancel: () => void
  } = $props()

  let text = $state('')
  let input: HTMLInputElement | undefined
  let done = false
  onMount(() => {
    text = value
    input?.focus()
    input?.select()
  })
  function finish(keep: boolean) {
    if (done) return
    done = true
    if (keep) onsave(text.trim())
    else oncancel()
  }
</script>

<foreignObject {x} {y} width={w} height="30">
  <input
    bind:this={input}
    bind:value={text}
    class="field"
    class:centred
    type="text"
    aria-label={label}
    {placeholder}
    spellcheck="false"
    onpointerdown={(e) => e.stopPropagation()}
    onkeydown={(e) => {
      e.stopPropagation()
      if (e.key === 'Enter') finish(true)
      else if (e.key === 'Escape') finish(false)
    }}
    onblur={() => finish(true)}
  />
</foreignObject>

<style>
  .field.centred { text-align: center; }
  .field { box-sizing: border-box; width: 100%; height: 28px; padding: 0 var(--sp-2-5); border: 1px solid var(--accent); border-radius: var(--r-md); background: var(--panel); color: var(--text); font: inherit; font-size: var(--cv-md); outline: none; }
</style>
