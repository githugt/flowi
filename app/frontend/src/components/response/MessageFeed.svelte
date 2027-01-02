<script lang="ts">
  import EmptyState from '../display/EmptyState.svelte'
  // A compact feed of messages: one 28px row each (direction, time, preview, size), opened in place.
  // The live view keeps adding rows; Pause freezes the list and counts what arrived meanwhile.
  import Button from '../ui/Button.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import MessageDetail from './MessageDetail.svelte'
  import Icon from '../display/Icon.svelte'
  import { arrived, dwell, litrail } from '$lib/ui/motion'
  import { untrack } from 'svelte'
  import SearchField from '../ui/SearchField.svelte'
  import { positionChip, typeChip } from '$lib/response/messagetype'
  import { atEnd, droppedRows, isNewRun, messageMatches, toNdjson } from '$lib/response/feed'
  import { debounced } from '$lib/app/debounce'
  import { sizeText } from '$lib/format/bytesize'
  import { bodyBytes, type DetailMessage } from '$lib/response/messagedetail'
  import { copy } from '$lib/ui/clip'
  import { ui } from '$lib/app/ui.svelte'

  type Message = DetailMessage
  let { messages, live = false }: { messages: Message[]; live?: boolean } = $props()

  let query = $state('')
  // The filter is applied once typing pauses, so a long feed is not searched on every key.
  let applied = $state('')
  const apply = debounced((q: string) => (applied = q), 250)
  $effect(() => {
    if (query === '') applied = ''
    else apply(query)
  })
  let only = $state<'all' | 'sent' | 'received'>('all')
  let open = $state<number | null>(null)
  // While paused the list shows the first `frozen` messages; the rest wait behind the "N new" pill.
  let frozen = $state<number | null>(null)
  // Clear hides what has arrived so far. The messages belong to the run, so this only hides them here; a list that
  // becomes shorter than what was cleared is a new run, and shows whole again.
  let cleared = $state(0)

  const list = $derived(cleared > 0 && cleared <= messages.length ? messages.slice(cleared) : messages)
  // Opening a message in a live feed holds it too: the rows stay where they are while it is read, and the newer ones wait.
  let heldAt = $state<number | null>(null)
  // The message under a resting pointer shows too, while none is kept open.
  let over = $state<number | null>(null)
  const showing = $derived(open ?? over)
  const held = $derived(live && showing !== null ? heldAt : null)
  const visible = $derived(list.slice(0, frozen ?? held ?? list.length))
  // What had arrived when the feed was drawn does not count as new.
  const atStart = untrack(() => messages.length)
  function toggle(i: number) {
    const was = open
    open = open === i ? null : i
    if (was !== null && open === null) over = null
    heldAt = open === null && over === null ? null : (heldAt ?? list.length)
  }
  function catchUp() {
    frozen = null
    heldAt = null
    open = over = null
  }
  function rest(i: number) {
    if (open !== null) return
    heldAt ??= list.length
    over = i
  }
  function leave() {
    over = null
    if (open === null) heldAt = null
  }
  const waiting = $derived(list.length - visible.length)
  const shown = $derived(
    visible
      .map((m, i) => ({ m, i }))
      .filter(({ m }) => only === 'all' || m.direction === only)
      .filter(({ m }) => messageMatches(m, applied)),
  )

  // A shorter list is a new run: the open row, the pause and the clear belonged to the last one, and index i is another message now.
  let seen = 0
  $effect(() => {
    const n = messages.length
    if (isNewRun(seen, n)) {
      open = over = null
      heldAt = null
      frozen = null
      cleared = 0
    }
    seen = n
  })

  // Only the newest rows are drawn; the note says how many older ones are left out.
  const dropped = $derived(droppedRows(shown.length))
  const drawn = $derived(dropped ? shown.slice(dropped) : shown)

  // Follow keeps the newest row in view while the feed is live; scrolling up lets go, and the end takes hold again.
  let follow = $state(true)
  let rows = $state<HTMLElement>()
  $effect(() => {
    void drawn.length
    if (live && follow && rows) rows.scrollTop = rows.scrollHeight
  })
  function scrolled() {
    if (rows) follow = atEnd(rows.scrollTop, rows.clientHeight, rows.scrollHeight)
  }
  function copyAll() {
    void copy(toNdjson(shown.map(({ m }) => m)), `${shown.length} ${shown.length === 1 ? 'message' : 'messages'}`)
  }

  function togglePause() {
    frozen = frozen === null ? list.length : null
  }
  function clear() {
    cleared += list.length
    open = over = null
    heldAt = null
    if (frozen !== null) frozen = 0
  }
  function preview(body: string): string {
    return body.replace(/\s+/g, ' ').trim()
  }
  const size = (m: Message): string => sizeText(bodyBytes(m))
</script>

<div class="feed">
  <div class="tb">
    {#if live}<span class="live"><i></i>Live</span>{/if}
    <div class="find"><SearchField bind:value={query} placeholder="Filter by text or field…" label="Filter messages" /></div>
    <Segmented label="Direction" items={[{ id: 'all', label: 'All' }, { id: 'sent', label: 'Sent' }, { id: 'received', label: 'Received' }]} value={only} onpick={(id) => (only = id as typeof only)} />
    {#if live}
      <span class="grow"></span>
      <Button small variant={follow ? 'primary' : 'secondary'} aria-pressed={follow} title="Keep the newest message in view" onclick={() => { follow = !follow; if (follow && rows) rows.scrollTop = rows.scrollHeight }}>Follow</Button>
      <Button small onclick={togglePause}>{frozen === null ? 'Pause' : 'Resume'}</Button>
      <Button small disabled={!list.length} title="Hide what has arrived so far" onclick={clear}>Clear</Button>
    {/if}
    {#if !live}<span class="grow"></span>{/if}
    <Button small disabled={!shown.length} title="Copy the messages shown, one JSON object per line" onclick={copyAll}>Copy all</Button>
  </div>
  {#if waiting > 0}<button class="newpill key key-accent" onclick={catchUp}>{waiting} new</button>{/if}
  <div class="rows litlist" role="group" aria-label="Messages" bind:this={rows} onscroll={scrolled} use:litrail onpointerleave={leave}>
    {#if dropped}<p class="muted none">The oldest {dropped} {dropped === 1 ? 'message is' : 'messages are'} not shown. Copy all still has them.</p>{/if}
    {#each drawn as { m, i } (i)}
      <button class="r" class:open={showing === i} data-row data-open={showing === i ? '' : undefined} use:dwell={() => rest(i)} use:arrived={{ quiet: !live || i + cleared < atStart }} onclick={() => toggle(i)} aria-expanded={showing === i}>
        <span class="d {m.direction}" title={m.direction === 'sent' ? 'Sent' : 'Received'}><Icon name={m.direction === 'sent' ? 'up' : 'down'} size="sm" /></span>
        <span class="t">{m.at}</span>
        {#if m.kind}<span class="kind {m.kind}" title="What the body is">{m.kind}</span>{/if}
        {#if typeChip(m.type, m.kind)}<span class="ty" title="The protocol's name for this message">{typeChip(m.type, m.kind)}</span>{/if}
        {#if positionChip(m)}<span class="ty" title="Where the broker put this message: partition @ offset, or stream sequence">{positionChip(m)}</span>{/if}
        {#if m.key}<span class="k">{m.key}</span>{/if}
        <span class="p">{preview(m.body)}</span>
        <span class="z num">{size(m)}</span>
      </button>
      {#if showing === i}
        <MessageDetail message={m} />
      {/if}
    {:else}
      {#if list.length}<EmptyState kind="filtered" compact {query} onclear={() => { query = ''; only = 'all' }} />{:else}<EmptyState icon="stream" title="No messages yet" compact />{/if}
    {/each}
  </div>
</div>

<style>
  .feed { display: flex; flex-direction: column; min-height: 0; position: relative; }
  /* Wraps in a narrow pane. Before: "Copy all" and "Follow" were cut off past its edge. */
  .tb { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); padding: var(--sp-2) 0; flex: none; }
  .live { display: flex; align-items: center; gap: var(--sp-2); font-weight: var(--fw-strong); font-size: var(--fs-sm); color: var(--ok); margin-right: var(--sp-1); }
  .live i { width: 8px; height: 8px; border-radius: 50%; background: var(--ok); box-shadow: 0 0 0 4px var(--ok-t); }
  .find { flex: 0 1 260px; min-width: 140px; }
  .grow { flex: 1; }
  .newpill { position: absolute; left: 50%; bottom: 12px; transform: translateX(-50%); z-index: 3; border: 0; border-radius: var(--r-pill); height: 26px; padding: 0 var(--sp-3); background: var(--primary-fill); color: var(--on-primary); font-weight: var(--fw-strong); font-size: var(--fs-sm); cursor: pointer; box-shadow: var(--shadow-lift); }
  .rows { overflow: auto; min-height: 0; }
  /* A row is pressed, so the native look is taken off first. Before: a redesign dropped this and every message was a
     bordered box as narrow as its words. */
  .r { all: unset; box-sizing: border-box; display: flex; align-items: center; gap: var(--sp-3); width: 100%; height: var(--row-h-lg); padding: 0 var(--sp-2-5); border-radius: var(--r-sm); font-size: var(--fs-sm); cursor: pointer; }
  .rows > :nth-child(odd) { background: color-mix(in srgb, var(--text) 2.5%, transparent); }
  .r:hover, .r.open { background: var(--tint-hover); }
  .r:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .d { display: grid; place-items: center; width: 16px; flex: none; }
  .d.received { color: var(--ok); }
  .d.sent { color: var(--accent); }
  .t { width: 92px; flex: none; font: var(--fs-sm) var(--mono, ui-monospace, monospace); color: var(--muted); font-variant-numeric: tabular-nums; }
  .k { flex: none; padding: 0 var(--sp-1-5); border-radius: var(--r-pill); background: color-mix(in srgb, var(--muted) 20%, transparent); font-size: var(--fs-sm); line-height: 18px; }
  .ty { flex: none; max-width: 180px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; padding: 0 var(--sp-2); border-radius: var(--r-pill); font: var(--fs-sm) var(--mono, ui-monospace, monospace); line-height: 18px; border: 1px solid var(--line); color: var(--text); }
  .kind { flex: none; width: 50px; text-align: center; border-radius: var(--r-pill); font-size: var(--fs-sm); line-height: 18px; background: color-mix(in srgb, var(--muted) 18%, transparent); color: var(--muted); }
  .kind.json { background: var(--tint-accent); color: var(--accent); }
  .kind.binary { background: var(--warn-t); color: var(--warn); }
  .p { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: var(--fs-sm) var(--mono, ui-monospace, monospace); color: var(--text); opacity: 0.85; }
  .z { flex: none; font: var(--fs-sm) var(--mono, ui-monospace, monospace); color: var(--muted); }
  .none { padding: var(--sp-3) var(--sp-2-5); }
</style>
