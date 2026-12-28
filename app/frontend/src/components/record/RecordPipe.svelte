<script lang="ts">
  // The recorder drawn as what it is: a middleman. Your app calls Flowi's address, Flowi passes each call on to the real API
  // and keeps a copy of both sides. Before a recording the real API's address is typed in the last box; while it records
  // the same picture shows the calls going through, so what is happening is the first thing on the screen.
  import type { Snippet } from 'svelte'
  import Icon from '../display/Icon.svelte'
  import Hint from '../display/Hint.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Select from '../ui/Select.svelte'
  import type { RecorderView } from '$lib/app/types'
  import Button from '../ui/Button.svelte'
  import { suggest, usedBy } from '$lib/run/recorder'

  let {
    mode,
    port,
    upstream = $bindable(''),
    place = $bindable(''),
    places = [],
    onplace,
    apis = [],
    onport,
    onupstream,
    stats,
  }: {
    /** idle: the two addresses are typed; recording and paused: they are read. */
    mode: 'idle' | 'recording' | 'paused'
    port: string
    upstream?: string
    /** The row of the collection or folder the requests are saved in, and the rows to choose from. */
    place?: string
    places?: RecorderView['places']
    onplace?: () => void
    /** The APIs the saved requests call, the most used first. */
    apis?: { url: string; requests: number }[]
    onport?: (port: string) => void
    onupstream?: () => void
    /** What the recorder has caught, under its box while it records. */
    stats?: Snippet
  } = $props()

  let showAll = $state(false)
  const offered = $derived(suggest(apis, upstream, showAll))
  const placeLabel = $derived(places.find((p) => p.row === place)?.label ?? '')
  const editing = $derived(mode === 'idle')
  const flowing = $derived(mode === 'recording')
</script>

<div class="wrap">
<div class="pipe" class:on={mode !== 'idle'} class:paused={mode === 'paused'} role="group" aria-label="The recorder and the API it passes calls on to">
  <div class="card rec">
    <span class="kicker"><Icon name="record" size="sm" /> Flowi recorder
      <Hint>
        <strong>How to use it</strong><br />
        Send your calls to Flowi’s address instead of the API’s:<br />
        curl: <code>curl http://localhost:{port}/orders</code> instead of <code>{upstream || 'https://api.example.com'}/orders</code><br />
        Your app: change its API base URL (a setting or an environment variable) to <code>http://localhost:{port}</code>.<br />
        Flowi environment: when your saved requests already call this API through <code>{'{{env.base_url}}'}</code>, the new requests use it too, so they follow the environment you pick.
      </Hint>
    </span>
    <span class="addr">
      <code>http://localhost:</code>
      {#if editing}<TextInput mono label="Port" value={port} inputmode="numeric" style="width: 9ch" oninput={(e) => onport?.((e.currentTarget as HTMLInputElement).value)} />{:else}<code class="port">{port}</code>{/if}
    </span>
    {#if stats}<div class="stats">{@render stats()}</div>{:else}<span class="sub">Send your calls here instead</span>{/if}
  </div>

  <span class="wire" class:flowing aria-hidden="true"></span>

  <div class="card api" class:empty={editing && !upstream.trim()}>
    <span class="kicker">Passes calls on to</span>
    {#if editing}
      <TextInput mono label="API to pass calls on to" placeholder="https://api.example.com" bind:value={upstream} oninput={onupstream} />
      {#if offered.rows.length}
        <div class="offer" role="group" aria-label="APIs your saved requests call">
          <span class="sub">{upstream.trim() ? 'Matching your saved requests' : 'Your saved requests call'}</span>
          <ul>
            {#each offered.rows as a (a.url)}
              <li><Button type="button" variant="ghost" class="row" onclick={() => { upstream = a.url; onupstream?.() }}><span class="line"><code>{a.url}</code><span class="n">{usedBy(a.requests)}</span></span></Button></li>
            {/each}
          </ul>
          {#if offered.more}<Button type="button" small variant="link" onclick={() => (showAll = true)}>Show {offered.more} more</Button>{/if}
        </div>
      {:else if !apis.length}
        <span class="sub">Paste the address your app calls today</span>
      {/if}
    {:else}
      <code class="target" title={upstream}>{upstream}</code>
    {/if}
  </div>

  <span class="wire" class:flowing aria-hidden="true"></span>

  <div class="card save" class:empty={editing && !place}>
    <span class="kicker">Saved as requests in</span>
    {#if editing}
      <Select fill label="Collection and folder to save the requests in" bind:value={place} onchange={onplace}>
        <option value="" disabled>Choose a collection or a folder</option>
        {#each places as p (p.row)}<option value={p.row}>{'\u00a0\u00a0\u00a0'.repeat(p.depth)}{p.label.split(' / ').pop()}{p.draft ? ' (draft)' : ''}</option>{/each}
      </Select>
      <span class="sub">A collection, and a folder in it if you like</span>
    {:else}
      <span class="dest" title={placeLabel}>{placeLabel || 'No place chosen'}</span>
    {/if}
  </div>
</div>
</div>

<style>
  .wrap { container-type: inline-size; }
  .pipe { display: grid; grid-template-columns: minmax(max-content, 1fr) 28px minmax(0, 1.5fr) 28px minmax(0, 1.2fr); align-items: stretch; }
  .card { display: flex; flex-direction: column; justify-content: center; gap: var(--sp-1-5); min-width: 0; padding: var(--sp-3) var(--sp-4); border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--sunk); }
  .kicker { display: flex; align-items: center; gap: var(--sp-1-5); color: var(--muted); font-size: var(--fs-xs); font-weight: var(--fw-bold); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .sub { color: var(--muted); font-size: var(--fs-sm); }
  /* The recorder is the middle of it and the part that is Flowi's: tinted, and red while it records. */
  .rec { background: var(--tint-accent); border-color: color-mix(in srgb, var(--accent) 45%, var(--line)); }
  .rec .kicker { color: var(--text); }
  .on .rec { background: color-mix(in srgb, var(--fail) 12%, var(--sunk)); border-color: color-mix(in srgb, var(--fail) 55%, var(--line)); }
  .on .rec .kicker :global(svg) { color: var(--fail-text); animation: recpulse 1.4s var(--ease-inout) infinite; }
  .paused .rec { background: color-mix(in srgb, var(--warn) 12%, var(--sunk)); border-color: color-mix(in srgb, var(--warn) 55%, var(--line)); }
  .paused .rec .kicker :global(svg) { animation: none; color: var(--warn); }
  .addr { display: flex; flex-wrap: wrap; align-items: center; font-family: var(--mono); font-size: var(--fs-md); }
  .port { font-weight: var(--fw-strong); }
  .stats { display: flex; flex-wrap: wrap; gap: var(--sp-1-5); margin-top: var(--sp-0-5); }
  /* The real API is what has to be filled in: its box is the largest thing on the page until it is. */
  .api { font-size: var(--fs-md); }
  .api.empty, .save.empty { border-color: var(--accent); box-shadow: 0 0 0 1px var(--accent); }
  .api.empty :global(input) { border-color: var(--accent); }
  .offer { display: flex; flex-direction: column; gap: var(--sp-1); }
  .offer ul { list-style: none; margin: 0; padding: 0; max-height: 11em; overflow-y: auto; border: 1px solid var(--line); border-radius: var(--r-md); background: var(--bg); }
  .offer li + li { border-top: 1px solid var(--line); }
  .offer :global(button.row) { display: block; width: 100%; text-align: left; border-radius: 0; font-size: var(--fs-sm); }
  .line { display: flex; justify-content: space-between; align-items: baseline; gap: var(--sp-3); }
  .line code { font-family: var(--mono); overflow-wrap: anywhere; white-space: normal; }
  .n { flex: none; color: var(--muted); }
  .target { font-family: var(--mono); font-size: var(--fs-lg); font-weight: var(--fw-strong); overflow-wrap: anywhere; }
  .dest { font-size: var(--fs-lg); font-weight: var(--fw-strong); overflow-wrap: anywhere; }
  /* The wire between two boxes: a dashed line with an arrowhead, and dashes that run along it while calls can pass. */
  .wire { align-self: center; position: relative; height: 2px; background: repeating-linear-gradient(90deg, var(--muted) 0 6px, transparent 6px 11px); background-size: 11px 2px; }
  .wire::after { content: ''; position: absolute; right: -1px; top: -4px; border: 5px solid transparent; border-left: 7px solid var(--muted); border-right: 0; }
  .on .wire { background-image: repeating-linear-gradient(90deg, var(--fail-text) 0 6px, transparent 6px 11px); }
  .on .wire::after { border-left-color: var(--fail-text); }
  .paused .wire { background-image: repeating-linear-gradient(90deg, var(--warn) 0 6px, transparent 6px 11px); }
  .paused .wire::after { border-left-color: var(--warn); }
  .wire.flowing { animation: wirerun 0.7s linear infinite; }
  @keyframes wirerun { to { background-position-x: 11px; } }
  @keyframes recpulse { 50% { opacity: 0.35; } }
  @container (max-width: 780px) {
    .pipe { grid-template-columns: minmax(0, 1fr); }
    .card { padding: var(--sp-2) var(--sp-3); }
    .wire { height: 22px; width: 2px; justify-self: center; background: repeating-linear-gradient(180deg, var(--muted) 0 6px, transparent 6px 11px); }
    .wire::after { right: auto; top: auto; bottom: -1px; left: -4px; border: 5px solid transparent; border-top: 7px solid var(--muted); border-bottom: 0; }
    .on .wire { background-image: repeating-linear-gradient(180deg, var(--fail-text) 0 6px, transparent 6px 11px); }
    .on .wire::after { border-top-color: var(--fail-text); border-left-color: transparent; }
    .paused .wire { background-image: repeating-linear-gradient(180deg, var(--warn) 0 6px, transparent 6px 11px); }
    .paused .wire::after { border-top-color: var(--warn); border-left-color: transparent; }
    .wire.flowing { animation: none; }
  }
  @media (prefers-reduced-motion: reduce) { .wire.flowing, .on .rec .kicker :global(svg) { animation: none; } }
  :global([data-animations='off']) :is(.wire.flowing, .on .rec .kicker svg) { animation: none; }
</style>
