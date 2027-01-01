<script lang="ts">
  // Before a recording starts: the one place it is started from. The first line says plainly what the recorder is: an
  // address of Flowi's that passes calls on to the API.
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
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
    <p class="banner ok" role="status"><span class="grow">{keptLine(view.kept)}{#if place}{" "}They are in {place.label}.{/if}{#if view.kept.notice}{" "}{view.kept.notice}{/if}</span>
      {#if view.kept.undoable}<Button small type="button" onclick={() => RecorderService.Undo()} title="Put back what was replaced and take away the versions that were added">Undo</Button>{/if}</p>
    {#each view.kept.notes as note (note)}<p class="banner ok" role="status">{note}</p>{/each}
  {/if}

  <RecordPipe mode="idle" {port} bind:upstream={form.upstream} bind:place={form.place} places={view.places} onplace={push} apis={view.upstreams} onport={setPort} onupstream={push} />
  {#if known}<p class="banner info">Your saved requests already call this API: the new ones take its address from the environment’s base_url.</p>{/if}

  <div class="grid2">
    <section class="card" style:--edge="var(--c-green)">
      <h4>Examples</h4>
      <Checkbox bind:checked={form.examples} onchange={push}>Save the answers as examples</Checkbox>
      <p class="muted small">One for each status code an endpoint answered with. Credentials in them are replaced. The examples live in the collection, so they can hold personal data the API returned: look before you share the collection.</p>
    </section>

    <section class="card" style:--edge="var(--c-amber)">
      <h4>Leave out</h4>
      <p class="muted small">Calls like these are still passed on and answered, but do not become requests. They are listed under Ignored, where you can add them back.</p>
      <RecordRules rules={view.rules} />
    </section>
  </div>

  {#if view.error}<p class="banner bad" role="alert">{view.error}</p>{/if}
  <div class="row wrap">
    <Button type="submit" variant="go" disabled={!!reason || view.state === 'starting'} title={reason}><Icon name="record" size="sm" />{view.state === 'starting' ? 'Starting…' : 'Start recording'}</Button>
    {#if reason}<span class="muted small" role="status">{reason}</span>{/if}
  </div>
</form>

<style>
  .setup { display: flex; flex-direction: column; gap: calc(var(--sp-3) + var(--sp-0-5)); }
</style>
