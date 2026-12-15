<script lang="ts">
  // Where a secret variable's value comes from: the workspace vault, or an external provider such as a password manager's
  // command line. The providers are the ones the person defined in their own settings (secrets.providers); this form can
  // only choose one and give the reference it reads, never define or change a provider. A provider the file names that
  // the personal settings do not define is shown as such, because the run would stop on it (FLW-SEC-007).
  import { app } from '$lib/app/app.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Button from '../ui/Button.svelte'

  let { provider = $bindable(''), ref = $bindable(''), providers, note, name, onchange }: { provider: string; ref: string; providers: string[]; note: string; name: string; onchange: () => void } = $props()
  const unknown = $derived(provider !== '' && !providers.includes(provider))
</script>

<div class="source" role="group" aria-label="Where {name || 'the secret'} is read from">
  <label class="from"><span>Value comes from</span>
    <Select size="sm" bind:value={provider} label="Provider of {name || 'the secret'}" onchange={() => { if (!provider) ref = ''; onchange() }}>
      <option value="">The vault (typed here)</option>
      {#each providers as p (p)}<option value={p}>{p} (provider)</option>{/each}
      {#if unknown}<option value={provider}>{provider} (not defined)</option>{/if}
    </Select>
  </label>
  {#if provider}
    <label class="ref"><span>Reference</span>
      <TextInput mono bind:value={ref} label="Reference for {provider}" placeholder="op://vault/item/field" oninput={onchange} />
    </label>
  {/if}
  {#if unknown}<p class="bad" role="alert">The provider {provider} is not defined in your personal settings, so a run stops here (FLW-SEC-007).</p>{/if}
  <p class="muted note">{note} <Button variant="link" onclick={() => app.onMenu('settings')}>Open Settings</Button></p>
</div>

<style>
  .source { grid-column: 2 / -1; display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-3); align-items: flex-end; padding: 0 0 var(--sp-1); }
  .from, .ref { display: flex; flex-direction: column; gap: var(--sp-0-5); font-size: var(--fs-sm); color: var(--muted); }
  .ref { flex: 1; min-width: 14em; }
  .note, .bad { margin: 0; flex-basis: 100%; font-size: var(--fs-sm); }
  .bad { color: var(--fail-text); }
</style>
