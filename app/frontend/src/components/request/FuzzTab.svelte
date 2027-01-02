<script lang="ts">
  // The Fuzz tab of a request (under More): send it with bad bodies made from its good one (too long, wrong type, missing,
  // null) and see which of them the server cannot take. Three steps: where bad values go (the places of the body, with values
  // of your own if you like), what that would send (a preview, nothing sent yet), and how many to send. It is the same step a flow
  // has, run on the request as it is now in the environment selected in the window. Nothing is saved; what was chosen
  // and the answers stay with the request until the app is closed.
  import { untrack } from 'svelte'
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { errorText } from '$lib/app/errors'
  import { ui } from '$lib/app/ui.svelte'
  import { FUZZ_EXPECTS, FUZZ_MAX, fuzzCount, placesKey, placesOf, rowsFrom } from '$lib/request/fuzz'
  import { fuzzForm } from '$lib/request/fuzzform.svelte'
  import type { FuzzResult, RequestView } from '$lib/app/types'
  import Button from '../ui/Button.svelte'
  import Field from '../ui/Field.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import FuzzPlaces from './FuzzPlaces.svelte'
  import FuzzPreview from './FuzzPreview.svelte'
  import FuzzResultView from './FuzzResultView.svelte'

  let { view }: { view: RequestView } = $props()
  const node = $derived(view.node)
  const form = $derived(fuzzForm(node))
  const places = $derived(placesOf(form.rows))
  const key = $derived(placesKey(places))
  const count = $derived(fuzzCount(form.count))

  // Go says what would be sent whenever the places change (and when the tab opens): a call and a timer, so an effect. It reads
  // only the key and the node; what comes back is written outside the effect's reads.
  $effect(() => {
    const n = node
    const k = key
    const wait = untrack(() => (form.plan ? 250 : 0))
    const t = setTimeout(() => void refresh(n, k), wait)
    return () => clearTimeout(t)
  })

  async function refresh(n: string, k: string) {
    const f = fuzzForm(n)
    f.planning = true
    try {
      const plan = await RequestService.FuzzPlan(n, placesOf(f.rows))
      if (placesKey(placesOf(f.rows)) !== k) return // the places moved on while Go worked: its answer is for the old ones
      f.plan = plan
      f.rows = rowsFrom(plan, f.rows)
    } catch (e) {
      f.problem = errorText(e)
    } finally {
      f.planning = false
    }
  }

  async function send(confirmed: boolean) {
    const f = form
    f.running = true
    f.problem = ''
    try {
      const r = await RequestService.Fuzz(node, count, f.expect, placesOf(f.rows), confirmed)
      if (r.ask) {
        ui.confirm('Send bad bodies here?', r.ask, () => void send(true), 'Send them')
        return
      }
      f.result = r
    } catch (e) {
      f.problem = errorText(e)
    } finally {
      f.running = false
    }
  }
  // One failure sent again; the list stays as it was, so the answer is said on its own row.
  async function again(name: string, done: (r: FuzzResult) => void, confirmed = false): Promise<void> {
    const r = await RequestService.FuzzAgain(node, name, form.expect, placesOf(form.rows), confirmed)
    if (!r.ask) return done(r)
    ui.confirm('Send a bad body here?', r.ask, () => void again(name, done, true).catch((e) => (form.problem = errorText(e))), 'Send it')
  }
  const hint = $derived(FUZZ_EXPECTS.find((e) => e.value === form.expect)?.hint ?? '')
  const planned = $derived(form.plan?.planned ?? 0)
  const canSend = $derived(!!form.plan && !form.plan.problem && planned > 0)
</script>

<section class="fuzz" aria-label="Fuzz the request">
  <p class="lede">Sends this request with bad bodies, each one the good body with one thing wrong, and shows which ones the server cannot take. It uses the request as it is now and the environment you have selected.</p>

  {#if form.plan?.problem}
    <p class="problem" role="alert">{form.plan.problem}</p>
  {:else if form.plan}
    <FuzzPlaces {form} />
    <FuzzPreview plan={form.plan} {count} planning={form.planning} />
  {:else}
    <p class="muted">Reading the body…</p>
  {/if}

  <section class="send" aria-label="Send the bad bodies">
    <h3>3. Send</h3>
    <div class="controls">
      <Field label="At most this many bad bodies, in all">
        <TextInput label="At most this many bad bodies, in all" bind:value={form.count} inputmode="numeric" style="width: 6rem" />
      </Field>
      {#if planned > count && planned <= FUZZ_MAX}
        <Button type="button" small onclick={() => (form.count = String(planned))}>All {planned}</Button>
      {/if}
      <Field label="A pass means">
        <Select label="A pass means" bind:value={form.expect}>
          {#each FUZZ_EXPECTS as e (e.value)}<option value={e.value}>{e.label}</option>{/each}
        </Select>
      </Field>
      {#if form.running}
        <Button onclick={() => void RequestService.CancelFuzz(node)}>Cancel</Button>
      {:else}
        <Button variant="primary" disabled={!canSend} onclick={() => void send(false)}>Send bad bodies</Button>
      {/if}
    </div>
    <p class="muted">The number is the total sent, not a number for each field: every bad body has one thing wrong in one place, and they are taken one place at a time, so a small number still reaches many places before it tries any twice. Most is {FUZZ_MAX}. {hint}</p>
  </section>
  {#if form.problem}<p class="problem" role="alert">{form.problem}</p>{/if}

  <div aria-live="polite">
    {#if form.running}
      <p class="muted">Sending…</p>
    {:else if form.result}
      <FuzzResultView result={form.result} onagain={again} />
    {/if}
  </div>
</section>

<style>
  .fuzz { padding: var(--sp-3) var(--sp-4); display: flex; flex-direction: column; gap: var(--sp-4); max-width: 820px; }
  .lede { margin: 0; color: var(--muted); }
  h3 { margin: 0; font-size: var(--fs-md); font-weight: var(--fw-strong); }
  .send { display: flex; flex-direction: column; gap: var(--sp-2); }
  .controls { display: flex; flex-wrap: wrap; align-items: flex-end; gap: var(--sp-3); }
  .muted { margin: 0; color: var(--muted); font-size: var(--fs-sm); line-height: 1.45; }
  .problem { margin: 0; color: var(--fail-text); }
</style>
