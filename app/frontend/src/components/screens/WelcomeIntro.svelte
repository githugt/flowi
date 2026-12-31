<script lang="ts">
  // The Welcome screen's opening film: the icon's f turns into a snake boat in a woodblock print, the headline lands,
  // and the f of "flow" lifts out to become the icon again. A click, a scroll, any key or Skip ends it early, the same
  // way: the picture fades and the screen takes the icon up to its place.
  import { onMount } from 'svelte'
  import film from './welcome-intro.svg?raw'
  import Button from '../ui/Button.svelte'
  import { INTRO_MS, iconIn, type Box } from '$lib/home/intro'
  import { veil } from '$lib/ui/motion'

  let { onend, onfail }: { onend: (icon: Box) => void; onfail: () => void } = $props()

  // An address of its own each time, so the drawing starts from its first frame.
  const src = URL.createObjectURL(new Blob([film], { type: 'image/svg+xml' }))
  let drawing = $state<HTMLImageElement>()
  let timer: ReturnType<typeof setTimeout> | undefined

  // Over, by the clock or by the user: the icon leaves from the spot the film ends it in.
  const leave = () => drawing && onend(iconIn(drawing.getBoundingClientRect()))

  function started() {
    timer = setTimeout(leave, INTRO_MS)
  }

  onMount(() => () => {
    clearTimeout(timer)
    URL.revokeObjectURL(src)
  })
</script>

<svelte:window onkeydown={leave} onwheel={leave} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="intro" out:veil|global onclick={leave} ontouchmove={leave}>
  <img bind:this={drawing} {src} onload={started} onerror={onfail} alt="Go with the flow. Every protocol, backed by open standards. The f of the icon turns into a long boat of paddlers." />
  <div class="skip"><Button variant="link" onclick={leave}>Skip</Button></div>
</div>

<style>
  .intro { position: absolute; inset: 0; display: flex; justify-content: center; align-items: flex-start; padding-top: var(--sp-4); background: var(--bg); overflow: hidden; }
  img { width: min(94%, 1100px); max-height: 90%; aspect-ratio: 12 / 5; }
  .skip { position: absolute; right: var(--sp-4); bottom: var(--sp-4); }
</style>
