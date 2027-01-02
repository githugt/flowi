<script lang="ts">
  // One box for a value from a log or a ticket: Go works out what it is and undoes each encoding. Nothing is kept,
  // so leaving the page forgets what was pasted.
  import { onMount } from 'svelte'
  import { DecoderService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import ToolPage from '../display/ToolPage.svelte'
  import Pill from '../display/Pill.svelte'
  import Icon from '../display/Icon.svelte'
  import Button from '../ui/Button.svelte'
  import CopyButton from '../ui/CopyButton.svelte'

  interface Decoded {
    chips: { text: string; tone: string; icon?: string }[]
    note?: string
    cards: { title: string; text: string; copy: string }[]
  }
  const EMPTY: Decoded = { chips: [], cards: [] }
  const TONES: Record<string, string> = { sky: 'var(--c-sky)', red: 'var(--c-red)', green: 'var(--c-green)', amber: 'var(--c-amber)', grey: 'var(--muted)' }

  let value = $state('')
  let read = $state<Decoded>(EMPTY)
  let examples = $state<{ value: string; detail: string }[]>([])
  let box = $state<HTMLInputElement>()
  let asked = 0

  // Answers can come back out of order while the person types: only the latest one is shown.
  function decode() {
    const n = ++asked
    DecoderService.Read(value).then((d) => n === asked && (read = d as Decoded))
  }
  function fill(v: string) {
    value = v
    decode()
    box?.focus()
  }
  function clear() {
    asked++
    value = ''
    read = EMPTY
    box?.focus()
  }

  onMount(() => {
    DecoderService.Examples().then((e) => (examples = e ?? []))
    box?.focus()
  })
</script>

<ToolPage title="Decoder" sub="Nothing is sent or saved" tone="var(--c-sky)">
  {#snippet actions()}
    <Button disabled={!value} onclick={clear}><Icon name="close" size="sm" />Clear</Button>
  {/snippet}

  <div class="omni">
    <Icon name="search" />
    <input bind:this={box} class="mono" bind:value oninput={decode} spellcheck="false" autocomplete="off" aria-label="The value to read" placeholder="Paste a token, a time, Base64, an error code…" />
  </div>

  {#if read.chips.length}
    <div class="row wrap" role="status">
      {#each read.chips as c (c.text)}<Pill tone={TONES[c.tone] ?? 'var(--muted)'} icon={c.icon}>{c.text}</Pill>{/each}
      {#if read.note}<span class="muted small">{read.note}</span>{/if}
    </div>
  {/if}

  {#if read.cards.length}
    <div class="split" class:s2={read.cards.length > 1}>
      {#each read.cards as c, i (i)}
        <section class="card">
          <div class="row between">
            <h4>{c.title}</h4>
            <CopyButton variant="ghost" small text={c.copy} what={`the ${c.title.toLowerCase()}`} />
          </div>
          <pre class="code mono">{c.text}</pre>
        </section>
      {/each}
    </div>
  {/if}

  <h4>Other things it reads</h4>
  <div class="grid3">
    {#each examples as e (e.value)}
      <button type="button" class="card lift try" onclick={() => fill(e.value)}><span class="mono">{e.value}</span><small>{e.detail}</small></button>
    {/each}
  </div>
</ToolPage>

<style>
  pre { max-height: 320px; overflow: auto; overflow-wrap: anywhere; }
  .try { text-align: left; font: inherit; color: var(--text); cursor: pointer; gap: var(--sp-1); }
  .try span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .omni { color: var(--muted); }
  .omni input { color: var(--text); }
</style>
