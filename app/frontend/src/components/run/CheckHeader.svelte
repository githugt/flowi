<script lang="ts">
  // The top of the matrix, access and drift dialogs: where the check runs and the values it runs with. They are runs of
  // the flow, so they say the environment, mark a protected one, and ask for the flow's inputs as Run does.
  // Before: the three dialogs ran in the engine's default environment with no inputs and did not say so.
  import Checkbox from '../ui/Checkbox.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import { envText } from '$lib/flow/checkgate'
  import { missingInputs } from '$lib/run/runinputs'

  let {
    envs,
    selected,
    picked = false,
    protectedEnvs,
    inputs,
    skip = [],
    values = $bindable({}),
    empty = $bindable([]),
  }: {
    /** The environments the check runs in. */
    envs: string[]
    /** The environment chosen at the top bar. */
    selected: string
    /** The environments were picked in the dialog, not taken from the top bar. */
    picked?: boolean
    /** The environments that ask before data is changed. */
    protectedEnvs: string[]
    /** The flow's inputs: a name and its default; no default means the check cannot run without a value. */
    inputs: { key: string; value: string }[]
    /** Inputs the dialog varies itself, so they are not asked for here. */
    skip?: string[]
    values?: Record<string, string>
    empty?: string[]
  } = $props()

  const asked = $derived(inputs.filter((i) => !skip.includes(i.key)))
  const required = $derived(asked.filter((i) => i.value === '').map((i) => i.key))
  const missing = $derived(missingInputs(required, values, empty))
  const guarded = $derived(envs.filter((e) => !!e && protectedEnvs.includes(e)))
</script>

<div class="ctx">
  <div class="row">
    <strong>Runs in</strong>
    <span>{envText(envs, selected, picked)}</span>
    {#each guarded as e (e)}<span class="prot" title={`${e} is protected: you are asked before a check that changes data runs there`}>{e}: protected</span>{/each}
  </div>
  {#if asked.length}
    <div class="inputs">
      <strong>Inputs</strong>
      {#each asked as i (i.key)}
        <div class="in">
          <label for={`chk-${i.key}`}>{i.key}{#if required.includes(i.key)}{' '}<span class="req" class:todo={missing.includes(i.key)}>required</span>{/if}</label>
          <TextInput id={`chk-${i.key}`} bind:value={() => values[i.key] ?? '', (v) => (values[i.key] = v)} placeholder={i.value || 'a value'} disabled={empty.includes(i.key)} label={i.key} />
          <Checkbox checked={empty.includes(i.key)} onchange={(v) => (empty = v ? [...empty, i.key] : empty.filter((k) => k !== i.key))}>∅ send empty</Checkbox>
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .ctx { display: flex; flex-direction: column; gap: var(--sp-1-5); padding: var(--sp-2) var(--sp-2-5); border: 1px solid var(--line); border-radius: var(--r-md); background: var(--raised); font-size: var(--fs-sm); }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-2-5); }
  .row > strong, .inputs > strong { min-width: 70px; }
  .prot { padding: 0 var(--sp-2); border-radius: var(--r-pill); background: var(--warn-t); color: var(--warn); font-size: var(--fs-sm); }
  .inputs { display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .in { display: grid; grid-template-columns: 110px 1fr auto; gap: var(--sp-2); align-items: center; }
  .in label { color: var(--muted); font-size: var(--fs-sm); }
  .req { color: var(--muted); }
  .req.todo { color: var(--fail-text); }
</style>
