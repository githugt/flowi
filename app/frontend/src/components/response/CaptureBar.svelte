<script lang="ts">
  // The bar over the live feed that records it: the setup (when to stop, where to save), the recording as it runs, and what
  // was recorded with what can be done next. It is a bar and not a dialog, so the messages keep arriving while it is set up.
  // Go keeps the recording (internal/vm/capture.go); this draws it and says what the person asked.
  // Before: a live feed could be read and cleared, but a set of its messages could not be kept, changed or sent on.
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import Field from '../ui/Field.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Icon from '../display/Icon.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { countText, recordedText, timeText, wholeNumber } from '$lib/response/capture'
  import type { CaptureView } from '$lib/app/types'

  let { node, capture, setup = $bindable(false), onedit, onsend }: { node: string; capture: CaptureView; setup?: boolean; onedit: () => void; onsend: () => void } = $props()

  let max = $state('100')
  let seconds = $state('30')
  let save = $state(false)
  // The file is the suggestion until the person types another.
  let typed = $state<string | null>(null)
  const file = $derived(typed ?? capture.suggestedFile)
  let busy = $state(false)

  async function start() {
    busy = true
    try {
      await RequestService.CaptureStart(node, wholeNumber(max, 100), wholeNumber(seconds, 0), save ? file : '')
      setup = false
    } catch (e) {
      ui.fail(e)
    } finally {
      busy = false
    }
  }
  // Go saves the recording when it is not saved, then opens the choice of the request: the "capture" event says when.
  async function useAsData() {
    try {
      await RequestService.CaptureUseAsData(node)
    } catch (e) {
      ui.fail(e)
    }
  }
  async function discard() {
    try {
      await RequestService.CaptureDiscard(node)
    } catch (e) {
      ui.fail(e)
    }
  }
</script>

{#if capture.phase === 'recording'}
  <div class="bar rec" role="status" aria-label="Recording">
    <span class="dot blink" aria-hidden="true"></span>
    <strong>Recording</strong>
    <span>{countText(capture)}</span>
    <span class="muted">{timeText(capture)}</span>
    <div class="track" role="progressbar" aria-label="How far the recording has come" aria-valuemin={0} aria-valuemax={100} aria-valuenow={capture.percent}><div class="fill" style:width="{capture.percent}%"></div></div>
    <Button small variant="stop" onclick={() => RequestService.CaptureStop(node)}><Icon name="stop" size="sm" /> Stop</Button>
  </div>
{:else if capture.phase === 'recorded'}
  <div class="bar done" role="status" aria-label="Recording finished">
    <span class="tick"><Icon name="check" size="sm" /></span>
    <span class="what"><strong>{recordedText(capture)}</strong>{#if capture.file} <span class="muted">·</span> <code>{capture.file}</code>{/if}</span>
    {#if capture.unsaved}<span class="muted">changed since saved</span>{/if}
    {#if capture.partial}<span class="muted" title="These arrived as the recording began and were too long to have been kept whole">{capture.partial} left out, too long</span>{/if}
    <span class="grow"></span>
    <Button small disabled={!capture.messages.length} onclick={onedit}>Edit…</Button>
    <Button small disabled={!capture.ticked || !!capture.busy} onclick={onsend}>Send to…</Button>
    <Button small disabled={!capture.ticked || !!capture.busy} title="Save the messages as a file and choose the data file request that reads it" onclick={useAsData}>Use as data</Button>
    <Button small variant="ghost" onclick={discard}>Discard</Button>
  </div>
  {#if capture.problem}<p class="problem" role="alert">{capture.problem}</p>{/if}
{:else if setup}
  <form class="bar setup" aria-label="Record messages" onsubmit={(e) => { e.preventDefault(); void start() }}>
    <div class="row">
      <div class="stop">
        <span class="cap">Stop after</span>
        <span class="limits">
          <span class="num"><TextInput mono label="Messages" inputmode="numeric" bind:value={max} /></span>
          <span class="muted">messages ({capture.hold} at most), or</span>
          <span class="num"><TextInput mono label="Seconds" inputmode="numeric" bind:value={seconds} /></span>
          <span class="muted">seconds (0 for no time limit), or when the connection ends</span>
        </span>
      </div>
      <div class="file">
        <Checkbox bind:checked={save}>Save as a file</Checkbox>
        <Field label="File in the collection"><TextInput mono label="File in the collection" disabled={!save} value={file} ontext={(t) => (typed = t)} /></Field>
      </div>
      <span class="go">
        <Button variant="primary" small type="submit" loading={busy}>Start recording</Button>
        <Button small onclick={() => (setup = false)}>Cancel</Button>
      </span>
    </div>
    <p class="muted note">The file is written inside the collection. Credential-named fields in the messages are written as <code>(redacted)</code>.</p>
  </form>
{/if}

<style>
  .bar { display: flex; align-items: center; flex-wrap: wrap; gap: var(--sp-3); padding: var(--sp-2) var(--sp-3); border-bottom: 1px solid var(--line); font-size: var(--fs-sm); }
  .rec { background: var(--fail-t); }
  .done { background: var(--ok-t); }
  .setup { display: block; background: var(--sunk); }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--fail); box-shadow: 0 0 0 4px var(--fail-t); }
  .tick { color: var(--ok-text); display: inline-flex; }
  .muted { color: var(--muted); }
  .grow { flex: 1; }
  .what { min-width: 0; overflow-wrap: anywhere; }
  .track { flex: 1; min-width: 80px; height: 6px; border-radius: var(--r-sm); background: var(--tint-hover); overflow: hidden; }
  .fill { height: 100%; background: var(--fail); }
  .row { display: flex; align-items: flex-end; flex-wrap: wrap; gap: var(--sp-4); }
  .stop { display: flex; flex-direction: column; gap: var(--sp-1); }
  .cap { color: var(--muted); }
  .limits { display: flex; align-items: center; flex-wrap: wrap; gap: var(--sp-2); }
  .num { width: 72px; }
  .file { display: flex; flex-direction: column; gap: var(--sp-1); flex: 1; min-width: 220px; }
  .go { display: flex; gap: var(--sp-2); }
  .note { margin: var(--sp-2) 0 0; }
  .problem { margin: 0; padding: var(--sp-1-5) var(--sp-3); color: var(--fail-text); font-size: var(--fs-sm); border-bottom: 1px solid var(--line); }
  code { font-family: var(--mono); }
</style>
