<script lang="ts">
  import TextInput from './TextInput.svelte'
  import Dropdown from './Dropdown.svelte'
  import Button from './Button.svelte'
  import Field from './Field.svelte'
  import { choiceOf } from './lib/authchoice'
  import type { AuthField } from './lib/types'

  // The parameters of an auth scheme: the one form behind a request's own auth block and a named authentication.
  let { fields, onparam }: { fields: AuthField[]; onparam: (name: string, value: string) => void } = $props()
</script>

{#each fields as f (f.name)}
  {@const choice = choiceOf(f)}
  {@const label = (f.label || f.name) + (f.known ? '' : ' (not a parameter of this scheme)')}
  <div class="param">
    {#if choice}
      <!-- Not inside a <label>: a click on a menu item would reach the label, which clicks the button and opens the menu again. -->
      <div class="choice"><span class="label">{label}</span><Dropdown title={f.label || f.name} options={choice} value={f.value.trim().toLowerCase()} onpick={(v) => onparam(f.name, v)} /></div>
    {:else}
      <Field {label}><TextInput secret={f.secret} mono placeholder={f.secret ? (f.suggest || '{{secret.' + f.name + '}}') : ''} value={f.value} ontext={(t) => onparam(f.name, t)} /></Field>
    {/if}
    {#if f.help}<p class="muted">{f.help}</p>{/if}
    {#if !f.value && f.emptyNote}<p class="muted">{f.emptyNote}</p>{/if}
    {#if f.secret && !f.value && f.suggest}
      <p class="muted">Keep it in the vault: <Button variant="link" small onclick={() => onparam(f.name, f.suggest ?? '')}>use {f.suggest}</Button> and Save offers to store its value.</p>
    {/if}
  </div>
{/each}
<p class="muted">Every value is a template. Keep credentials out of the file: {'{{secret.name}}'} reads the vault. The request is signed or authenticated as it is sent.</p>

<style>
  .param { display: flex; flex-direction: column; gap: 3px; }
  .choice { display: flex; flex-direction: column; gap: 3px; min-width: 0; }
  .label { color: var(--muted); font-size: var(--fs-xs); }
  .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0; }
</style>
