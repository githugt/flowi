<script lang="ts">
  import { reported } from './lib/reported'
  import { onMount } from 'svelte'
  import { live } from './lib/live'
  import { AuthsService, SecretsService } from '../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from './lib/ui.svelte'
  import { app } from './lib/app.svelte'
  import AuthFields from './AuthFields.svelte'
  import AuthPreview from './AuthPreview.svelte'
  import { authDirty, draftOf, type AuthDraft } from './lib/authdraft'
  import Button from './Button.svelte'
  import Dropdown from './Dropdown.svelte'
  import EmptyState from './EmptyState.svelte'
  import TextInput from './TextInput.svelte'
  import Field from './Field.svelte'
  import type { AuthField, AuthPreview as AuthPreviewView, AuthsView, FlowTrial, NamedAuth, TokenView } from './lib/types'
  import { trialSummary } from './lib/flowtrial'

  let view = $state<AuthsView>({ auths: [], collections: [], schemes: [], forms: {} })

  onMount(() => live<AuthsView>('auths', () => AuthsService.State(), (v) => (view = v)))

  // The sign-ins a person approved and the app kept (the vault holds them), listed with when each runs out. Reading the
  // vault may ask for its passphrase, so this is its own call and never holds up the list above.
  let tokens = $state<TokenView[]>([])
  async function loadTokens() {
    try {
      tokens = ((await AuthsService.Tokens()) as unknown as TokenView[]) ?? []
    } catch {
      tokens = []
    }
  }
  onMount(loadTokens)
  function forget(t: TokenView) {
    ui.confirm('Forget this sign-in?', `${t.label}\n\nThe next send that needs it asks you to sign in again.`, async () => {
      if (await reported(AuthsService.ForgetToken(t.id), ui.toast)) await loadTokens()
    }, 'Forget')
  }

  // The new one: where it goes, what requests call it, and its scheme.
  let collection = $state('')
  let name = $state('')
  let scheme = $state('scheme:apikey')
  const into = $derived(view.collections.some((c) => c.id === collection) ? collection : (view.collections[0]?.id ?? ''))
  const schemeOptions = $derived(view.schemes.map((s) => ({ value: s.id, label: s.label })))

  // The name just made: its form opens as soon as the list shows it, so its values can be filled in at once.
  let justMade = $state<string | null>(null)
  // The name stays in the field until the authentication is made, so a refusal (a name already taken) can be mended.
  async function add() {
    if (!name.trim() || !into) return
    const made = `${into}\u0000${name.trim()}`
    if (!(await reported(AuthsService.Create(into, name, scheme), ui.toast))) return
    justMade = made
    opened = null
    name = ''
  }
  $effect(() => {
    if (justMade === null) return
    const [coll, made] = justMade.split('\u0000')
    const a = view.auths.find((x) => x.collection === coll && x.name === made)
    if (a) {
      justMade = null
      edit(a)
    }
  })

  // The one being edited, and what the form holds until Save.
  let opened = $state<string | null>(null)
  let draft = $state<AuthDraft>({ description: '', scheme: '', values: {} })
  const dirty = $derived.by(() => {
    const a = view.auths.find((x) => x.key === opened)
    return !!a && authDirty(a, draft)
  })

  function open(a: NamedAuth) {
    opened = a.key
    draft = draftOf(a)
    trial = null
  }

  // "Try it" of a flow authentication: runs the saved flow for real (it makes its calls) and shows what it would send.
  let trial = $state<FlowTrial | null>(null)
  let trying = $state(false)
  async function tryIt(a: NamedAuth) {
    trying = true
    trial = null
    try {
      trial = (await AuthsService.Try(a.key, app.tree?.selected ?? '')) as unknown as FlowTrial
    } catch (e) {
      ui.toast(String((e as Error)?.message ?? e).replace(/^Error: /, ''), 'error')
    } finally {
      trying = false
    }
  }

  // Closing the form, or opening another authentication's, asks first when the form holds edits that are not saved.
  function edit(a: NamedAuth) {
    const leaving = view.auths.find((x) => x.key === opened)
    const go = () => (opened === a.key ? void (opened = null) : open(a))
    if (!leaving || !dirty) return go()
    ui.unsaved('Unsaved changes', `${leaving.name} has changes that are not saved.`, async () => (await save(leaving)) && go(), go, { save: 'Save', discard: 'Discard' })
  }

  // The stored fields while the scheme is the stored one (they keep a mistyped parameter in view), else the scheme's own.
  const fieldsOf = (a: NamedAuth): AuthField[] =>
    (draft.scheme === a.scheme ? a.fields : (view.forms[draft.scheme] ?? [])).map((f) => ({ ...f, value: draft.values[f.name] ?? '' }))

  // The example of what the form sends, asked of Go as the form changes; a reply that comes late for an older form is dropped.
  let preview = $state<AuthPreviewView | null>(null)
  let previewSeq = 0
  $effect(() => {
    const a = view.auths.find((x) => x.key === opened)
    if (!a) return
    const scheme = draft.scheme
    const values = valuesOf(a)
    const seq = ++previewSeq
    AuthsService.Preview(scheme, values).then(
      (p) => seq === previewSeq && (preview = p as unknown as AuthPreviewView),
      () => seq === previewSeq && (preview = null),
    )
  })

  const valuesOf = (a: NamedAuth) => Object.fromEntries(fieldsOf(a).map((f) => [f.name, draft.values[f.name] ?? '']))

  // What a question about a secret ends in: the credential went into one, the person chose to leave it as it is, or
  // they gave up and the save does not happen.
  type Answer = 'moved' | 'asis'
  // Thrown into the question's promise when the prompt is closed without an answer.
  class Cancelled extends Error {}
  const environmentChoice = (envs: string[], selected: string) => ({ label: 'For the environment', options: [selected, ...envs.filter((e) => e !== selected)].map((e) => ({ id: e, label: e })) })

  // A credential typed into the form would be written into the file, which is often committed: offer to keep it in a
  // secret and write {{secret.name}} in its place. The value goes to the vault through Declare; the file only gets the name.
  function askKeep(field: string, suggested: string, envs: string[], selected: string): Promise<Answer> {
    return new Promise((resolve, giveUp) => {
      ui.unsaved(
        'Credential in the file',
        `“${field}” holds a credential typed as text. Saved like that, it is written into this authentication's file, which is often committed. Keep it in a secret and write {{secret.name}} in its place?`,
        () =>
          ui.prompt({
            title: 'Keep it in a secret',
            label: 'Name of the secret (its value is stored in the vault, never in a file)',
            initial: suggested,
            select: environmentChoice(envs, selected),
            cancel: () => giveUp(new Cancelled()),
            done: async (name, _protocol, env) => {
              const key = name.trim()
              const problem = await SecretsService.Declare(env || selected, key, draft.values[field] ?? '')
              if (problem) throw new Error(problem)
              draft.values[field] = '{{secret.' + key + '}}'
              resolve('moved')
            },
          }),
        () => resolve('asis'),
        { save: 'Keep in a secret…', discard: 'Save as is' },
      )
    })
  }

  // A {{secret.name}} the environment holds no value for would fail at the first send: offer to store the value now.
  function askStore(m: { field: string; secret: string; declared: boolean }, envs: string[], selected: string): Promise<Answer> {
    return new Promise((resolve, giveUp) => {
      ui.unsaved(
        'Secret has no value yet',
        `“${m.field}” reads {{secret.${m.secret}}}, which has no value in the environment ${selected}${m.declared ? '' : ' (it is not declared there either)'}. A send that needs it fails. Store a value for it now?`,
        () =>
          ui.prompt({
            title: `Value for the secret ${m.secret}`,
            label: 'Stored in the vault, never in a file',
            initial: '',
            secret: true,
            select: environmentChoice(envs, selected),
            cancel: () => giveUp(new Cancelled()),
            done: async (value, _protocol, env) => {
              const problem = await SecretsService.Declare(env || selected, m.secret, value)
              if (problem) throw new Error(problem)
              resolve('moved')
            },
          }),
        () => resolve('asis'),
        { save: 'Store a value…', discard: 'Save anyway' },
      )
    })
  }

  // Asks about each typed credential and each secret with no value, one at a time; false when the person gave up.
  async function settleSecrets(a: NamedAuth): Promise<boolean> {
    const envs = app.tree?.environments ?? []
    const selected = envs.includes(app.tree?.selected ?? '') ? (app.tree?.selected ?? '') : (envs[0] ?? '')
    let review
    try {
      review = await AuthsService.Review(a.key, draft.scheme, valuesOf(a), selected)
    } catch {
      return true // the questions are a help; a failed look does not stop the save
    }
    try {
      if (review.literals.length && !envs.length) {
        ui.toast('A credential is saved in the authentication file as typed. To keep it in a secret, create an environment first (Environments in the sidebar), then save again.', 'error')
      } else {
        for (const l of review.literals) await askKeep(l.field, l.suggested, envs, selected)
      }
      for (const m of review.missing) await askStore(m, envs, selected)
    } catch (e) {
      if (e instanceof Cancelled) return false
      throw e
    }
    return true
  }

  // Save: asks about credentials and secrets first, writes, and says whether it worked. The form closes after a save
  // that worked (see saveAndClose); a refusal keeps it open with what was typed.
  async function save(a: NamedAuth): Promise<boolean> {
    if (!(await settleSecrets(a))) return false
    return reported(AuthsService.Save(a.key, draft.description, draft.scheme, valuesOf(a)), ui.toast, `Saved ${a.name}`)
  }

  async function saveAndClose(a: NamedAuth) {
    if (await save(a)) opened = null
  }

  function rename(a: NamedAuth) {
    const uses = a.uses.length ? ` The ${a.uses.length === 1 ? 'request' : `${a.uses.length} requests`} that use it will follow.` : ''
    ui.prompt({ title: 'Rename authentication', label: `New name for ${a.name}.${uses}`, initial: a.name, done: (name) => reported(AuthsService.Rename(a.key, name), ui.toast, `Renamed ${a.name} to ${name.trim()}`) })
  }

  function remove(a: NamedAuth) {
    const used = a.uses.length
      ? ` ${a.uses.length === 1 ? 'One request uses' : `${a.uses.length} requests use`} it (${a.uses.join(', ')}) and cannot be sent until another authentication is picked there.`
      : ' No request uses it.'
    ui.confirm('Delete authentication', `Delete the authentication ${a.name}?${used}`, () => void reported(AuthsService.Delete(a.key), ui.toast, `Deleted ${a.name}`))
  }
</script>

<div class="page shell-page">
  <p class="note">An authentication defined here has a name. A request uses it by that name instead of repeating the values: in the request's Auth section, pick Named authentication. Each is a file in the collection's <code>auths</code> folder, so its name uses letters, digits, <code>.</code>, <code>_</code> or <code>-</code>, without spaces.</p>

  <div class="new">
    {#if view.collections.length > 1}
      <Dropdown title="Collection" options={view.collections.map((c) => ({ value: c.id, label: c.label }))} value={into} onpick={(v) => (collection = v)} />
    {/if}
    <div class="grow"><Field label="Name"><TextInput placeholder="partner-api" value={name} ontext={(t) => (name = t)} onenter={add} /></Field></div>
    <Dropdown title="Scheme" options={schemeOptions} value={scheme} onpick={(v) => (scheme = v)} />
    <Button variant="primary" disabled={!name.trim() || !into} onclick={add}>Add authentication</Button>
  </div>
  {#if !view.collections.length}<p class="note">Open or create a collection first: an authentication belongs to one.</p>{/if}

  {#if !view.auths.length}
    <EmptyState icon="auth" title="No authentications yet" hint="Name one above, then fill in its values." compact />
  {/if}
  {#each view.auths as a (a.key)}
    <div class="shell-card">
      <div class="shell-top">
        <strong>{a.name}</strong>{#if opened !== a.key}<span class="shell-tag">{a.schemeLabel || 'Unknown scheme'}</span>{/if}<span class="muted">{a.collectionName}</span>
        <span class="muted">{a.uses.length ? `Used by ${a.uses.length} ${a.uses.length === 1 ? 'request' : 'requests'}` : 'Not used yet'}</span>
        <span class="shell-spacer"></span>
        <Button aria-expanded={opened === a.key} onclick={() => edit(a)}>{opened === a.key ? 'Close' : 'Edit'}</Button>
        <Button onclick={() => rename(a)}>Rename…</Button>
        <Button variant="danger" onclick={() => remove(a)}>Delete…</Button>
      </div>
      {#if a.description && opened !== a.key}<p class="muted">{a.description}</p>{/if}
      {#if opened === a.key}
        <div class="form">
          <!-- A div, not a Field: the menu is inside it, and a click on a menu item must not reach a <label>, which would open the menu again. -->
          <div class="typebar"><span class="label">Type</span><Dropdown title="Type" options={schemeOptions} value={draft.scheme} onpick={(v) => (draft.scheme = v)} /></div>
          <Field label="Description"><TextInput value={draft.description} ontext={(t) => (draft.description = t)} /></Field>
          <AuthFields fields={fieldsOf(a)} onparam={(n, t) => (draft.values[n] = t)} />
          <AuthPreview {preview} />
          {#if a.scheme === 'scheme:flow' && draft.scheme === 'scheme:flow'}
            <div class="try">
              <Button disabled={trying || dirty} title={dirty ? 'Save first: it tries the saved authentication' : 'Run the flow and show what it would send'} onclick={() => tryIt(a)}>{trying ? 'Signing in…' : 'Try it'}</Button>
              {#if dirty}<span class="muted">Save to try the changes.</span>{/if}
            </div>
            {#if trial}
              <div class="trial" class:bad={!trial.ok} role="status">
                <strong>{trial.ok ? 'Signed in' : 'Did not sign in'}</strong>
                <span class="muted">{trialSummary(trial)}</span>
                {#each trial.items as it}<code>{it.where === 'cookie' ? 'Cookie: ' + it.name + '=' + it.value : it.where === 'query' ? '?' + it.name + '=' + it.value : it.name + ': ' + it.value}</code>{/each}
              </div>
            {/if}
          {/if}
          {#if a.uses.length}<p class="muted">Used by {a.uses.join(', ')}.</p>{/if}
          <div class="actions"><Button variant="primary" onclick={() => saveAndClose(a)}>Save</Button>{#if dirty}<span class="muted" role="status">Unsaved changes</span>{/if}</div>
        </div>
      {/if}
    </div>
  {/each}

  {#if tokens.length}
    <h3 class="tokens-head">Saved sign-ins</h3>
    <p class="note">A sign-in you approved in a browser is kept in the vault, encrypted, so a restart does not ask again.</p>
    {#each tokens as t (t.id)}
      <div class="shell-card">
        <div class="shell-top">
          <strong>{t.label}</strong>
          <span class="token-status" class:bad={t.expired}>{t.status}</span>
          <span class="shell-spacer"></span>
          <Button variant="danger" onclick={() => forget(t)}>Forget…</Button>
        </div>
      </div>
    {/each}
  {/if}
</div>

<style>
  .tokens-head { margin: calc(var(--sp-4) + var(--sp-0-5)) 0 var(--sp-1); font-size: var(--fs-md); }
  .token-status { color: var(--ok); font-size: var(--fs-sm); }
  .token-status.bad { color: var(--warn); }
  .note, .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0 0 var(--sp-1); }
  .new { display: flex; align-items: flex-end; gap: var(--sp-2-5); margin: var(--sp-3) 0; }
  .grow { flex: 1; min-width: 0; }
  .form { display: flex; flex-direction: column; gap: var(--sp-2); padding: var(--sp-2-5) 0 var(--sp-1); }
  .try { display: flex; align-items: center; gap: var(--sp-2-5); }
  .trial { display: flex; flex-direction: column; gap: var(--sp-1); padding: var(--sp-2) var(--sp-2-5); border: 1px solid var(--line); border-radius: var(--r-md); }
  .trial.bad strong { color: var(--warn); }
  .trial code { overflow-wrap: anywhere; }
  .typebar, .actions { display: flex; align-items: center; gap: var(--sp-2-5); }
  .typebar { flex-direction: column; align-items: flex-start; gap: var(--sp-1); }
  .label { color: var(--muted); font-size: var(--fs-sm); }
  code { font: var(--fs-sm) var(--mono); }
</style>
