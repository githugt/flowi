<script lang="ts">
  // Before a recording starts: the one place it is started from. The first line says plainly what the recorder is: an
  // address of Flowi's that passes calls on to the API.
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Icon from '../display/Icon.svelte'
  import RecordPipe from './RecordPipe.svelte'
  import RecordRules from './RecordRules.svelte'
  import { RecorderService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { RecorderForm, RecorderView } from '$lib/app/types'
  import { keptLine, notReady } from '$lib/run/recorder'

  let { view, form = $bindable() }: { view: RecorderView; form: RecorderForm } = $props()

  // The port is what a person changes; the recorder always listens on this machine only.
  const port = $derived(form.addr.slice(form.addr.lastIndexOf(':') + 1))
  const reason = $derived(notReady(form))
  const known = $derived(view.upstreams.some((u) => u.url === form.upstream.trim()))
  const place = $derived(view.places.find((p) => p.row === form.place))

  const push = () => void RecorderService.SetForm({ ...form })
  function setPort(p: string) {
    form.addr = `127.0.0.1:${p.replace(/\D/g, '')}`
    push()
  }
  function start() {
    if (!reason) void RecorderService.Start({ ...form })
  }
</script>

<form class="setup" onsubmit={(e) => { e.preventDefault(); start() }}>
  {#if view.kept}
    <p class="kept" role="status">{keptLine(view.kept)}{#if place}{" "}They are in {place.label}.{/if}
      {#if view.kept.undoable}<Button small type="button" onclick={() => RecorderService.Undo()} title="Put back what was replaced and take away the versions that were added">Undo</Button>{/if}
      {#if view.kept.notice}{" "}{view.kept.notice}{/if}</p>
    {#each view.kept.notes as note (note)}<p class="kept" role="status">{note}</p>{/each}
  {/if}
  <header class="hero">
    <span class="badge" aria-hidden="true"><Icon name="record" size={22} /></span>
    <div>
      <h2>Record calls as requests</h2>
      <p>Calls sent to the recorder are passed on to the API, and a copy of each is kept. When you stop, you choose what to keep.</p>
    </div>
  </header>

  <RecordPipe mode="idle" {port} bind:upstream={form.upstream} bind:place={form.place} places={view.places} onplace={push} apis={view.upstreams} onport={setPort} onupstream={push} />
    {#if known}<p class="note ok">Your saved requests already call this API: the new ones take its address from the environment’s base_url.</p>{/if}

  <section class="card">
  <div class="check">
    <Checkbox bind:checked={form.examples} onchange={push}>Save the answers as examples</Checkbox>
    <p class="note">One for each status code an endpoint answered with. Credentials in them are replaced. The examples live in the collection, so they can hold personal data the API returned: look before you share the collection.</p>
  </div>

  </section>

  <section class="card rules">
    <strong>Leave out</strong>
    <p class="note">Calls like these are still passed on and answered, but do not become requests. They are listed under Ignored, where you can add them back.</p>
    <RecordRules rules={view.rules} />
  </section>

  {#if view.error}<p class="err" role="alert">{view.error}</p>{/if}
  <div class="go">
    <Button type="submit" variant="go" disabled={!!reason || view.state === 'starting'} title={reason}>{view.state === 'starting' ? 'Starting…' : 'Start recording'}</Button>
    {#if reason}<span class="note" role="status">{reason}</span>{/if}
  </div>
</form>

<style>
  .setup { display: flex; flex-direction: column; gap: var(--sp-3); }
  .note { margin: 0; color: var(--muted); font-size: var(--fs-sm); }
  .note.ok { color: var(--ok); }
  .kept { margin: 0; padding: var(--sp-2) var(--sp-3); border: 1px solid var(--ok); border-radius: var(--r-md); color: var(--ok); }
  .hero { display: flex; align-items: center; gap: var(--sp-3); }
  .hero h2 { margin: 0; font-size: var(--fs-xl); }
  .hero p { margin: var(--sp-0-5) 0 0; color: var(--muted); }
  .badge { flex: none; display: grid; place-items: center; width: 44px; height: 44px; border-radius: var(--r-lg); background: color-mix(in srgb, var(--fail) 16%, transparent); color: var(--fail-text); }
  .card { display: flex; flex-direction: column; gap: var(--sp-3); padding: var(--sp-3) var(--sp-4); border: 1px solid var(--line); border-radius: var(--r-lg); }
  .check { display: flex; flex-direction: column; gap: var(--sp-1); }
  .rules { gap: var(--sp-1-5); }
  .go { display: flex; align-items: center; gap: var(--sp-3); }
  .err { color: var(--fail-text); margin: 0; }
</style>
