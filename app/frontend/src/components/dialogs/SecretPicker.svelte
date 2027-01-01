<script lang="ts">
  import Modal from '../ui/Modal.svelte'
  import Button from '../ui/Button.svelte'
  import Field from '../ui/Field.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import HiddenChars from '../ui/HiddenChars.svelte'
  import { PassphraseService, SecretsService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { errorText } from '$lib/app/errors'
  import { envSwatch } from '$lib/env/envcolours'
  import { secretAsk, type PendingAsk } from '$lib/secrets/ask.svelte'
  import { blocked, plan, startingChoices, stateWords, type Give, type Place } from '$lib/secrets/plan'

  const ask = $derived(secretAsk.current)

  let mode = $state<'secret' | 'plain'>('secret')
  let name = $state('')
  let shared = $state('')
  let own = $state<Record<string, string>>({})
  let choices = $state<Record<string, Give>>({})
  let places = $state<Place[]>([])
  let loaded = $state(false)
  let failed = $state('')
  let saving = $state(false)

  const envs = $derived(app.tree?.environments ?? [])
  const current = $derived(envs.includes(app.tree?.selected ?? '') ? (app.tree?.selected ?? '') : (envs[0] ?? ''))

  // A new question starts over.
  let asked: PendingAsk | null = null
  $effect(() => {
    if (ask === asked) return
    asked = ask
    if (!ask) return
    mode = 'secret'
    name = ask.name
    shared = ask.value ?? ''
    own = {}
    choices = {}
    places = []
    loaded = false
    failed = ''
    saving = false
    void read(ask.name, true)
  })

  // Where the name has a value. A slow answer for a name since changed is dropped.
  let reads = 0
  async function read(of: string, start = false) {
    const mine = ++reads
    try {
      const got = await SecretsService.Places(of)
      if (mine !== reads) return
      // The environment saved with the form can always take the value: saving it is what makes the row a secret.
      places = (got ?? []).map((p) => (p.environment === ask?.ownEnv && blocked(p.state) ? { ...p, state: 'absent' } : p))
      const meant = ask?.ownEnv ?? ask?.forEnv
      if (start || !loaded) choices = startingChoices(places, meant ?? current, !!ask?.value || !!meant)
      loaded = true
    } catch (e) {
      if (mine === reads) failed = errorText(e)
    }
  }

  const result = $derived(plan(places, choices, shared, own, current))
  const validName = $derived(/^[A-Za-z_][A-Za-z0-9_-]*$/.test(name))
  const usesShared = $derived(Object.values(choices).includes('same'))
  const ready = $derived(mode === 'plain' ? !!shared : validName && loaded && !result.problem && (!ask?.needsValue || result.values.length > 0))
  const preview = $derived(`${ask?.prefix ?? ''}{{secret.${name || 'name'}}}`)

  function give(env: string, choice: string) {
    choices = { ...choices, [env]: choice as Give }
  }
  function sameInAll() {
    choices = Object.fromEntries(places.map((p) => [p.environment, blocked(p.state) ? 'skip' : 'same']))
  }

  async function save() {
    const a = ask
    if (!a || !ready || saving) return
    if (mode === 'plain') return a.done({ kind: 'plain', value: shared })
    saving = true
    failed = ''
    try {
      const store = result.values.filter((v) => v.environment !== a.ownEnv)
      if (store.length) {
        await PassphraseService.Unlock()
        const problem = await SecretsService.Keep(name, store)
        if (problem) {
          failed = problem
          return void read(name)
        }
      }
      a.done({ kind: 'secret', name, reference: preview, own: result.values.find((v) => v.environment === a.ownEnv)?.value, stored: result.values.map((v) => v.environment) })
    } catch (e) {
      failed = errorText(e)
    } finally {
      saving = false
    }
  }
</script>

{#if ask}
  <Modal title="Keep this value" width={520} layer="above" scroll onclose={() => ask.done(null)} onsubmit={() => void save()}>
    {#if ask.plainIn}
      <Segmented label="Save as" items={[{ id: 'secret', label: 'Secret' }, { id: 'plain', label: 'Plain text' }]} value={mode} onpick={(m) => (mode = m as 'secret' | 'plain')} />
    {/if}
    {#if ask.use}<p class="use">Used as <b>{ask.use}</b>{#if mode === 'secret'}, written as <code>{preview}</code>{/if}</p>{/if}

    {#if mode === 'plain'}
      <Field label="Value"><TextInput mono secret bind:value={shared} /></Field>
      <HiddenChars value={shared} onclean={(t) => (shared = t)} />
      <p class="warning" role="alert">Saved in {ask.plainIn} exactly as typed. Anyone who can read the file can read it, git keeps it in its history even after you change it, and every environment sends the same value.</p>
    {:else}
      {#if ask.fixedName}
        <p class="use">Secret <code>{name}</code></p>
      {:else}
        <Field label="Secret name"><TextInput mono bind:value={name} oninput={() => void read(name)} error={validName || !name ? '' : 'Letters, digits, _ and -, starting with a letter or _.'} /></Field>
      {/if}
      {#if !envs.length}
        <p class="warning" role="alert">A secret's value is kept for an environment, and there is none yet. Create one under Environments in the sidebar{ask.plainIn ? ', or save as plain text' : ''}.</p>
      {:else}
        <Field label={usesShared ? 'Value' : 'Value (for the environments set to Same)'}><TextInput mono secret bind:value={shared} /></Field>
        <HiddenChars value={shared} onclean={(t) => (shared = t)} />
        <div class="envs" role="group" aria-label="Environments">
          <div class="envhead"><span>Which environments get it</span><Button type="button" variant="link" onclick={sameInAll}>Same value in all</Button></div>
          {#each places as p (p.environment)}
            <div class="env">
              <span class="dot" style:background={envSwatch(p.colour)}></span>
              <span class="envname">{p.environment}{#if p.environment === current}<small> in use</small>{/if}</span>
              <span class="state" class:has={p.state === 'stored'}>{stateWords(p.state)}{ask.ownEnv === p.environment && choices[p.environment] !== 'skip' ? ', saved with the form' : ''}</span>
              {#if !blocked(p.state)}
                <Segmented size="xs" label="Value for {p.environment}" value={choices[p.environment] ?? 'skip'} onpick={(c) => give(p.environment, c)}
                  items={[{ id: 'skip', label: p.state === 'stored' ? 'Keep' : 'Empty' }, { id: 'same', label: 'Same' }, { id: 'own', label: 'Different' }]} />
              {/if}
              {#if choices[p.environment] === 'own'}
                <div class="own"><TextInput mono secret label="Value for {p.environment} only" placeholder="value for {p.environment}" bind:value={() => own[p.environment] ?? '', (v) => (own = { ...own, [p.environment]: v })} /><HiddenChars value={own[p.environment] ?? ''} onclean={(t) => (own = { ...own, [p.environment]: t })} /></div>
              {/if}
            </div>
          {/each}
        </div>
        {#if loaded}
          {#each result.warnings as w (w)}<p class="warning">{w}</p>{/each}
          {#if result.problem}<p class="use" role="status">{result.problem}</p>{/if}
        {/if}
      {/if}
    {/if}
    {#if failed}<p class="failed" role="alert">{failed}</p>{/if}

    {#snippet actions()}
      <Button type="button" onclick={() => ask.done(null)}>Cancel</Button>
      <Button type="submit" variant="primary" loading={saving} disabled={!ready}>{mode === 'plain' ? 'Save as plain text' : 'Save as secret'}</Button>
    {/snippet}
  </Modal>
{/if}

<style>
  .use { margin: 0; color: var(--muted); font-size: var(--fs-sm); line-height: 1.45; overflow-wrap: anywhere; }
  .use b { color: var(--text); font-weight: var(--fw-strong); }
  code { font: var(--fs-sm) var(--mono); }
  .envs { display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .envhead { display: flex; justify-content: space-between; align-items: center; color: var(--muted); font-size: var(--fs-sm); }
  .env { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-2); background: var(--sunk); border-radius: var(--r-md); font-size: var(--fs-sm); }
  .dot { width: 8px; height: 8px; border-radius: 50%; flex: none; }
  .envname { min-width: 72px; }
  .envname small { margin-left: var(--sp-1); color: var(--muted); }
  .state { flex: 1; color: var(--muted); }
  .state.has { color: var(--ok-text); }
  .own { flex-basis: 100%; }
  .warning, .failed { margin: 0; padding: var(--sp-1-5) var(--sp-2); border: 1px solid color-mix(in srgb, var(--warn) 60%, transparent); border-radius: var(--r-md); background: color-mix(in srgb, var(--warn) 12%, transparent); font-size: var(--fs-sm); line-height: 1.45; }
  .failed { border-color: color-mix(in srgb, var(--fail) 60%, transparent); background: color-mix(in srgb, var(--fail) 10%, transparent); }
</style>
