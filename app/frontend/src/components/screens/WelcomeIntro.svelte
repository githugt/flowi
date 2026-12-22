<script lang="ts">
  // The Welcome screen's opening film: the icon turns into a snake boat, collects each kind of request and comes back
  // to the icon. It lies over the screen; a click, any key or Skip ends it at once, so it never holds anyone up.
  import { onMount } from 'svelte'
  import film from './welcome-intro.svg?raw'
  import Button from '../ui/Button.svelte'
  import { INTRO_MS, iconIn, type Box } from '$lib/home/intro'

  let { onend, onskip }: { onend: (icon: Box) => void; onskip: () => void } = $props()

  // An address of its own each time, so the drawing starts from its first frame.
  const src = URL.createObjectURL(new Blob([film], { type: 'image/svg+xml' }))
  let drawing = $state<HTMLImageElement>()
  let timer: ReturnType<typeof setTimeout> | undefined

  function started() {
    timer = setTimeout(() => drawing && onend(iconIn(drawing.getBoundingClientRect())), INTRO_MS)
  }

  onMount(() => () => {
    clearTimeout(timer)
    URL.revokeObjectURL(src)
  })
</script>

<svelte:window onkeydown={onskip} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="intro" onclick={onskip}>
  <img bind:this={drawing} {src} onload={started} onerror={onskip} alt="Go with the flow. Every protocol, backed by open standards: HTTP, GraphQL, gRPC, Kafka, SQL and files." />
  <div class="skip"><Button variant="link" onclick={onskip}>Skip</Button></div>
</div>

<style>
  .intro { position: absolute; inset: 0; display: flex; justify-content: center; align-items: flex-start; padding-top: var(--sp-4); background: var(--bg); overflow: hidden; }
  img { width: min(94%, 1100px); max-height: 90%; aspect-ratio: 12 / 5; }
  .skip { position: absolute; right: var(--sp-4); bottom: var(--sp-4); }
</style>
