<script lang="ts">
  import { leaveThen } from '$lib/ui/motion'
  import Button from '../ui/Button.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import HiddenChars from '../ui/HiddenChars.svelte'
  import type { Pair } from '$lib/app/types'

  let {
    rows,
    onchange,
    keyLabel = 'name',
    valueLabel = 'value',
  }: { rows: Pair[]; onchange: (rows: Pair[]) => void; keyLabel?: string; valueLabel?: string } = $props()

  let local = $state<Pair[]>([])
  let within = $state(false)
  $effect(() => {
    if (!within) local = rows.map((r) => ({ ...r }))
  })

  let box = $state<HTMLDivElement>()
  // Focus moving between this form's own controls is not leaving it (see KVRows).
  function leave(e: FocusEvent) {
    if (!box?.contains(e.relatedTarget as Node | null)) within = false
  }

  // Blank rows stay in the form until they get a name; Go only hears of named ones.
  function commit() {
    onchange(local.filter((r) => r.key.trim() !== ''))
  }
</script>

<div class="pairs" bind:this={box} onfocusin={() => (within = true)} onfocusout={leave}>
  {#each local as row, i}
    <div class="row">
      <input class="k" placeholder={keyLabel} bind:value={row.key} oninput={commit} spellcheck="false" />
      <span class="cell"><input class="v" placeholder={valueLabel} bind:value={row.value} oninput={commit} spellcheck="false" /><HiddenChars value={row.value} onclean={(t) => { row.value = t; commit() }} /></span>
      <IconButton icon="close" size="xs" danger label="Remove row" onclick={(e: MouseEvent) => leaveThen((e.currentTarget as Element).closest('.row') as HTMLElement | null, () => { local.splice(i, 1); commit() })} />
    </div>
  {/each}
  <Button variant="link" onclick={() => local.push({ key: '', value: '' })}>+ Add</Button>
</div>

<style>
  .pairs { display: flex; flex-direction: column; gap: var(--sp-1); }
  .row { display: flex; gap: var(--sp-1); }
  input {
    flex: 1;
    min-width: 0;
    background: var(--panel);
    color: var(--text);
    border: 1px solid transparent;
    border-radius: var(--r-md);
    padding: var(--sp-1-5) var(--sp-2);
    min-height: var(--ctl-h);
    box-sizing: border-box;
    font: var(--fs-sm) var(--mono);
    -webkit-user-select: text;
    user-select: text;
  }
  input:focus { border-color: var(--accent); }
  input:hover:not(:focus) { border-color: var(--line); }
  .k { flex: 0 0 38%; }
  .cell { position: relative; flex: 1; display: flex; min-width: 0; }
</style>
