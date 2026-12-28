<script lang="ts">
  // The Activity list, drawn as the mockup has it: Running (flows, sends, the replayer and the schedules), Connections kept
  // open, and Finished lately. Each row is a dot or spinner, the verb of what it is, its name, one line of what it is doing and
  // the buttons that act on it. A click on a row goes to its tab. It is the same list in the footer's popover (`compact`: a
  // little narrower) and kept open as a panel beside Details and Run log.
  // Before: the popover was a plain list of names with two buttons each, and could not be kept open.
  import { onMount } from 'svelte'
  import Button from '../ui/Button.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import Verb from '../display/Verb.svelte'
  import LiveMark from '../display/LiveMark.svelte'
  import { app } from '$lib/app/app.svelte'
  import { arrived, row } from '$lib/ui/motion'
  import { rowNote, type ActivityItem } from '$lib/run/activity'
  import { STOP_WORDS, type ActivityHub } from '$lib/run/activityhub.svelte'

  let { hub, compact = false, ongo, onscreen }: { hub: ActivityHub; compact?: boolean; ongo?: () => void; onscreen?: (id: string, title: string) => void } = $props()

  // The rows that are there when the list opens are not announced: only one that comes or goes while it is open opens or closes
  // its place and, arriving, is washed in the accent for a moment (the mockup's list rows).
  const life = { open: false }
  onMount(() => {
    life.open = true
  })
  const running = $derived(hub.items.filter((i) => i.kind === 'flow' || i.kind === 'send' || i.kind === 'service'))
  const kept = $derived(hub.items.filter((i) => i.kind === 'connection' || i.kind === 'stream'))
  const lately = $derived(hub.finished.slice(0, compact ? 3 : 8))

  function go(node: string, name: string) {
    ongo?.()
    hub.go(node, name)
  }
  // A click on the row goes there; the buttons on it do their own thing.
  function rowClick(e: MouseEvent, node: string, name: string) {
    if ((e.target as HTMLElement).closest('button')) return
    go(node, name)
  }
  const failed = (node: string) => !!app.flows[node]?.run.error || Object.values(app.flows[node]?.run.statuses ?? {}).includes('failed')
</script>

{#snippet stopButton(item: ActivityItem)}
  <IconButton stop icon="stop" size="xs" disabled={hub.stopping.includes(item.id)} label="{STOP_WORDS[item.stop]} {item.name}" hint={hub.stopping.includes(item.id) ? 'Stopping…' : `${STOP_WORDS[item.stop]} ${item.name}`} onclick={() => hub.stop(item)} />
{/snippet}

<div class="act" class:compact>
  <h4>Running<span class="count">{running.length}</span></h4>
  {#each running as item (item.id)}
    <div class="arow" role="presentation" in:row={{ quiet: !life.open }} out:row use:arrived={{ quiet: !life.open }} onclick={(e) => rowClick(e, item.node, item.name)}>
      <span class="ind"><LiveMark kind="spin" /></span>
      <span class="vb">{#if item.verb}<Verb verb={item.verb} compact short />{/if}</span>
      <span class="nm"><span class="name">{item.name}</span>{@render stopButton(item)}</span>
      <span class="sub">{#each rowNote(item, hub.elapsed(item.since)) as p}{#if p.b}<b>{p.t}</b>{:else}{p.t}{/if}{/each}</span>
      <span class="acts">
        <Button small aria-label="{item.kind === 'send' ? 'Open' : 'Show'} {item.name}" onclick={() => go(item.node, item.name)}>{item.kind === 'send' ? 'Open' : 'Show'}</Button>
      </span>
    </div>
  {:else}
    <div class="arow empty" role="status">
      <span></span><span></span>
      <span class="sub wide">Nothing is running. Flows, sends in progress, the replayer and the schedules show here while they work.</span>
      <span class="acts">
        <Button small variant="ghost" onclick={() => onscreen?.('screen:schedules', 'Schedules')}>Schedules</Button>
        <Button small variant="ghost" onclick={() => onscreen?.('screen:replayer', 'Replayer')}>Replayer</Button>
      </span>
    </div>
  {/each}

  {#if kept.length}
    <h4>Connections kept open<span class="count">{kept.length}</span></h4>
    {#each kept as item (item.id)}
      <div class="arow" class:unread={!!item.unread && !item.paused} role="presentation" in:row={{ quiet: !life.open }} out:row use:arrived={{ quiet: !life.open }} onclick={(e) => rowClick(e, item.node, item.name)}>
        <span class="ind"><LiveMark kind={item.kind === 'stream' ? 'info' : 'ok'} /></span>
        <span class="vb">{#if item.verb}<Verb verb={item.verb} compact short />{/if}</span>
        <span class="nm"><span class="name">{item.name}</span>{@render stopButton(item)}</span>
        <span class="sub">{#each rowNote(item, hub.elapsed(item.since)) as p}{#if p.b}<b>{p.t}</b>{:else}{p.t}{/if}{/each}</span>
        <span class="acts">
          {#if item.unread && !item.paused}<span class="new" title="Messages not seen yet">{item.unread} new</span>{/if}
          {#if item.pausable}<IconButton icon={item.paused ? 'play' : 'pause'} size="xs" label="{item.paused ? 'Resume the list of' : 'Pause the list of'} {item.name}" hint={item.paused ? 'Let the list move again, with the messages that came meanwhile' : 'Pause the list (the connection stays, messages wait)'} onclick={() => hub.togglePause(item)} />{/if}
        </span>
      </div>
    {/each}
  {/if}

  {#if lately.length}
    <h4>Finished lately<span class="count">{hub.finished.length}</span><span class="flex"></span><Button small variant="ghost" onclick={() => hub.clear()}>Clear</Button></h4>
    {#each lately as f (f.id)}
      {@const ok = f.kind === 'flow' ? !failed(f.node) : null}
      <div class="arow" role="presentation" in:row={{ quiet: !life.open }} out:row use:arrived={{ quiet: !life.open }} onclick={(e) => rowClick(e, f.node, f.name)}>
        <span class="ind"><span class="dot done" class:ok={ok === true} class:fail={ok === false} aria-hidden="true"></span></span>
        <span class="vb">{#if f.verb}<Verb verb={f.verb} compact short />{/if}</span>
        <span class="name">{f.name}</span>
        <span class="sub">{#if f.note}<span class="chip" class:ok={ok === true} class:fail={ok === false}>{f.note}</span>{' '}{/if}{hub.kindWord(f.kind)} · {hub.finishedNote(f)}</span>
        <span class="acts"><Button small variant="ghost" disabled={!hub.reachable(f.node)} title={hub.reachable(f.node) ? `Go to ${f.name}` : `${f.name} is no longer open`} aria-label="Open {f.name}" onclick={() => go(f.node, f.name)}>Open</Button></span>
      </div>
    {/each}
  {:else if !running.length && !kept.length}
    <div class="arow empty"><span></span><span></span><span class="sub wide">What finishes while the window is open is listed here for a while.</span></div>
  {/if}
</div>

<style>
  .act { font-size: var(--fs-sm); }
  h4 { display: flex; align-items: center; gap: var(--sp-2); margin: 0; padding: var(--sp-2) var(--sp-3) var(--sp-1); color: var(--muted); font-size: var(--fs-xs); font-weight: var(--fw-bold); letter-spacing: var(--ls-caps); text-transform: uppercase; }
  h4 .count { margin-left: 0; }
  h4 .flex { flex: 1; }
  h4 :global(button) { letter-spacing: 0; text-transform: none; font-weight: var(--fw-strong); }
  .arow { display: grid; grid-template-columns: 22px 78px minmax(130px, 220px) 1fr auto; align-items: center; gap: var(--sp-2-5); padding: var(--sp-1-5) var(--sp-3); border-top: 1px solid transparent; }
  .compact .arow { grid-template-columns: 22px 70px minmax(120px, 180px) 1fr auto; }
  .arow:not(.empty) { cursor: pointer; }
  .arow:hover { background: var(--tint-hover); }
  .arow.empty:hover { background: none; }
  .ind { display: inline-flex; align-items: center; justify-content: center; }
  /* The verb fills its column, as the mockup's pill does. */
  .vb { display: flex; }
  .vb :global(.verb) { flex: 1; }
  /* The stop sits next to the name it stops, not at the far end of the row. */
  .nm { display: flex; align-items: center; gap: var(--sp-2); min-width: 0; }
  .name { min-width: 0; font-weight: var(--fw-strong); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .arow.unread .name::after { content: ''; display: inline-block; width: 6px; height: 6px; margin-left: var(--sp-1-5); border-radius: 50%; background: var(--info); vertical-align: middle; }
  .sub { color: var(--muted); font-size: var(--fs-sm); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sub b { color: var(--text); font-weight: var(--fw-strong); font-variant-numeric: tabular-nums; }
  .sub.wide { grid-column: 3 / span 2; white-space: normal; line-height: 1.45; }
  .arow.empty .acts { grid-column: 5; }
  .acts { display: flex; align-items: center; justify-content: flex-end; gap: var(--sp-1); }
  .new { margin-left: var(--sp-1); padding: 0 var(--sp-1-5); border-radius: var(--r-pill); background: var(--info-t); color: var(--info); font: var(--fw-strong) var(--fs-xs) / 16px var(--font, system-ui); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .chip { display: inline-flex; align-items: center; padding: 0 var(--sp-2); border-radius: var(--r-pill); background: color-mix(in srgb, var(--muted) 18%, transparent); color: var(--text); font-size: var(--fs-sm); line-height: 18px; }
  .chip.ok { background: var(--ok-t); color: var(--ok); }
  .chip.fail { background: var(--fail-t); color: var(--fail-text); }

  /* What is over is a still dot: green when it went well, red when it failed (the working and held-open marks are LiveMark). */
  .dot { flex: none; display: inline-block; width: 8px; height: 8px; border-radius: 50%; background: var(--muted); }
  .dot.ok { background: var(--ok); }
  .dot.fail { background: var(--fail); }
</style>
