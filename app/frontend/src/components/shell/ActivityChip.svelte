<script lang="ts">
  // The footer's Activity chip and the list under it, as the mockup draws them. The chip is always there: "Idle" with nothing
  // going on, otherwise a spinner and "2 running" (flows and sends), a green dot that blinks and "3 live · 12 new" (open
  // connections, streams, the replayer and the schedules). A click opens the list over it: every flow, send and open connection
  // with how long it has gone on, a click that goes to its tab, a button that stops it with the call its own tab uses and, for
  // a list of messages, one that holds it still; under that, what finished since the window opened. "Keep open as a panel"
  // pins the same list beside Details and Run log. The state is in lib/activityhub, so the panel shows the same list.
  // Before: the chip was a single "3 live" and the list a plain popover of names, which could not be kept open.
  import Button from '../ui/Button.svelte'
  import Popover from '../ui/Popover.svelte'
  import ActivityList from './ActivityList.svelte'
  import LiveMark from '../display/LiveMark.svelte'
  import { app } from '$lib/app/app.svelte'
  import { onMount } from 'svelte'
  import { on } from '$lib/app/bus'
  import type { ActivityItem } from '$lib/run/activity'
  import { createActivityHub, type ActivityHub } from '$lib/run/activityhub.svelte'

  // `items` is what is going on (the footer lists it with lib/run/activity.activityItems). The footer makes the hub and hands it
  // to the panel as well; used alone, the chip makes its own.
  let { items: listed, hub: given, ondock }: { items: ActivityItem[]; hub?: ActivityHub; ondock?: () => void } = $props()
  // svelte-ignore state_referenced_locally
  const hub = given ?? createActivityHub(() => listed)
  const chip = $derived(hub.chip)

  let open = $state(false)
  let at = $state({ x: 0, y: 0 })
  $effect(() => hub.watch('popover', open))

  function toggle(e: MouseEvent & { currentTarget: HTMLElement }) {
    const r = e.currentTarget.getBoundingClientRect()
    at = { x: r.left, y: r.top }
    open = !open
  }

  // "Activity" in Find anything (and the Activity command) opens the panel over the chip, as a click on it does.
  let chipEl = $state<HTMLElement>()
  onMount(() =>
    on('activity', () => {
      const r = chipEl?.getBoundingClientRect()
      if (!r) return
      at = { x: r.left, y: r.top }
      open = true
    }),
  )

  function openScreen(id: string, title: string) {
    open = false
    app.openScreen(id, title)
  }
  function dock() {
    open = false
    ondock?.()
  }
</script>

<span class="chip" bind:this={chipEl}><Button variant="ghost" small title={chip.title} aria-label="Activity: {chip.text}" aria-haspopup="dialog" aria-expanded={open} onclick={toggle}><span class="groups">
  {#if chip.idle}<span class="idle">Idle</span>{/if}
  {#if chip.running}<span class="g"><LiveMark kind="spin" />{chip.running} running</span>{/if}
  {#if chip.live || chip.unread}<span class="g"><LiveMark kind="ok" />{chip.live ? `${chip.live} live` : ''}{chip.unread ? `${chip.live ? ' · ' : ''}${chip.unread} new` : ''}</span>{/if}
</span></Button></span>
{#if open}
  <Popover x={window.innerWidth - 8} y={at.y} above end flush width={Math.min(640, window.innerWidth - 16)} height={320} maxHeight="480px" label="Activity" onclose={() => (open = false)}>
    <div class="pophead">Activity<span class="what">sends, runs and open connections</span><span class="flex"></span>{#if ondock}<Button small variant="ghost" onclick={dock}>Keep open as a panel</Button>{/if}</div>
    <ActivityList {hub} compact ongo={() => (open = false)} onscreen={openScreen} />
  </Popover>
{/if}

<style>
  .chip { display: inline-flex; }
  .chip :global(button) { padding: var(--sp-0-5) var(--sp-2); font-size: var(--fs-sm); color: var(--text); }
  .chip :global(button[aria-expanded='true']) { background: var(--tint-hover); }
  .groups { display: inline-flex; align-items: center; gap: var(--sp-2-5); }
  .g { display: inline-flex; align-items: center; gap: var(--sp-1-5); }
  .idle { color: var(--muted); }
  .pophead { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-2) var(--sp-3); border-bottom: 1px solid var(--line); font-weight: var(--fw-strong); }
  .pophead .what { color: var(--muted); font-weight: var(--fw-normal); }
  .pophead .flex { flex: 1; }
</style>
