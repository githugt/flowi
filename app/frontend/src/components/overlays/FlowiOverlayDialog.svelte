<script lang="ts">
  import Modal from '../ui/Modal.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  // Save as scenario: the changes of the working copy against its saved version, each with a
  // choice. Ticked changes go to the overlay's shared part (every request that uses it gets them);
  // the others stay with this request. An existing overlay keeps what it holds for other requests.
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { errorText } from '$lib/app/errors'
  import { ui } from '$lib/app/ui.svelte'
  import type { FlowiOverlayDiff } from '$lib/app/types'

  let { node, onclose }: { node: string; onclose: () => void } = $props()

  let diff = $state<FlowiOverlayDiff | null>(null)
  let error = $state('')
  let name = $state('')
  let description = $state('')
  // The changes ticked to share, by their index in the diff.
  let shared = $state<Record<number, boolean>>({})

  $effect(() => {
    RequestService.FlowiOverlayDiff(node)
      .then((d) => {
        diff = d
        name = diff.open
        shared = {}
      })
      .catch((e) => (error = errorText(e)))
  })

  const sharedIndexes = $derived(Object.entries(shared).flatMap(([i, on]) => (on ? [Number(i)] : [])))
  const exists = $derived(!!diff && diff.names.includes(name))
  const nameProblem = $derived(name && !/^[A-Za-z0-9_-][A-Za-z0-9._-]*$/.test(name) ? 'Use letters, digits, “.”, “_” and “-”.' : '')
  const canSave = $derived(!!diff && !!name && !nameProblem && diff.ops.length > 0)

  async function save(drop = false) {
    try {
      const needsConfirm = await RequestService.SaveAsFlowiOverlay(node, name, description, sharedIndexes, drop)
      if (needsConfirm) {
        ui.confirm('Comments will be lost', 'The scenario file has comments; saving rewrites it without them. Save anyway?', () => save(true), 'Save')
        return
      }
      onclose()
    } catch (e) {
      error = errorText(e)
    }
  }
</script>

<Modal title="Save as scenario" width={540} maxHeight="82vh" scroll {onclose} onsubmit={() => save()}>
    {#if error}
      <p class="err">{error}</p>
    {:else if !diff}
      <p class="muted">Comparing with the saved variant…</p>
    {:else}
      <p class="muted">A scenario is the same request with some changes laid over it when it is sent: as a VIP customer, slow, with a bad token. The saved variant stays as it is.</p>
      <label class="field">
        <span>Scenario</span>
        <TextInput list="flowi-overlay-names" bind:value={name} placeholder="vip" label="Scenario name" />
        <datalist id="flowi-overlay-names">{#each diff.names as n}<option value={n}></option>{/each}</datalist>
      </label>
      {#if nameProblem}<p class="err">{nameProblem}</p>{/if}
      <label class="field">
        <span>About</span>
        <TextInput bind:value={description} placeholder={exists ? 'unchanged' : 'The VIP customer'} label="Description" />
      </label>
      <h4>Changes from the saved variant</h4>
      {#if diff.ops.length}
        <p class="muted small">Tick a change to share it: every request that uses this scenario gets it. The rest stay with this request.</p>
        <ul class="changes">
          {#each diff.ops as op}
            <li>
              <!-- Not bind:checked: nothing is ticked at first, and binding a value that is not there throws in Svelte.
                   Before: a request with any change stayed on "Comparing with the saved variant…" for good. -->
              <Checkbox checked={!!shared[op.index]} onchange={(on) => (shared[op.index] = on)}>
                {op.summary}
                <span class="tag">{shared[op.index] ? 'shared' : 'this request'}</span>
              </Checkbox>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="muted">Nothing differs from the saved version, so there is nothing to save.</p>
      {/if}
      {#if diff.unsupported.length}
        <h4>Not kept in a scenario</h4>
        <ul class="notes">{#each diff.unsupported as u}<li>{u}</li>{/each}</ul>
      {/if}
    {/if}
  {#snippet actions()}
    <Button type="button" onclick={onclose}>Cancel</Button>
    <Button variant="primary" type="submit" disabled={!canSave}>{exists ? 'Update overlay' : 'Save overlay'}</Button>
  {/snippet}
</Modal>

<style>
  h4 { margin: 0; font-size: var(--fs-sm); color: var(--muted); font-weight: var(--fw-strong); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  ul { margin: 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: var(--sp-1); }
  .notes li { color: var(--muted); font-size: var(--fs-sm); }
  label { display: flex; align-items: center; gap: var(--sp-2); }
  .field span { width: 64px; color: var(--muted); font-size: var(--fs-sm); }
  .tag { margin-left: auto; padding: 1px var(--sp-1-5); border-radius: var(--r-sm); font-size: var(--fs-sm); color: var(--muted); background: color-mix(in srgb, var(--muted) 14%, transparent); white-space: nowrap; }
  .muted { color: var(--muted); font-size: var(--fs-sm); }
  .small { font-size: var(--fs-sm); }
  .err { color: var(--fail-text); font-size: var(--fs-sm); }
</style>
