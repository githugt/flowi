<script lang="ts">
  import { reported } from '$lib/app/reported'
  import { onMount } from 'svelte'
  import { live } from '$lib/app/live'
  import { AuthsService, SecretsService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import { app } from '$lib/app/app.svelte'
  import AuthFields from '../request/AuthFields.svelte'
  import AuthPreview from '../request/AuthPreview.svelte'
  import { authDirty, draftOf, type AuthDraft } from '$lib/request/authdraft'
  import Button from '../ui/Button.svelte'
  import Dropdown from '../ui/Dropdown.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Icon from '../display/Icon.svelte'
  import Pill from '../display/Pill.svelte'
  import Tile from '../display/Tile.svelte'
  import ToolPage from '../display/ToolPage.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Field from '../ui/Field.svelte'
  import type { AuthField, AuthPreview as AuthPreviewView, AuthStatus, AuthsView, FlowTrial, NamedAuth, TokenView } from '$lib/app/types'
  import { trialHeadline, trialSummary } from '$lib/flow/flowtrial'

  let view = $state<AuthsView>({ auths: [], collections: [], schemes: [], forms: {} })

  let arrived = $state(false)
  onMount(() => live<AuthsView>('auths', () => AuthsService.State(), (v) => ((view = v), (arrived = true), void loadStatus())))

  // Whether each would work now. It reads the vault, so it is its own call and never holds up the list.
  let statuses = $state<Record<string, AuthStatus>>({})
  async function loadStatus() {
    try {
      statuses = Object.fromEntries((await AuthsService.Status()).map((x) => [x.key, x]))
    } catch {
      statuses = {}
    }
  }
  const STATE_TONES: Record<string, string> = { ok: 'var(--c-green)', bad: 'var(--fail)', warn: 'var(--c-amber)', idle: 'var(--muted)' }

  // The mark, colour and short name of each scheme. The first of them have a tile of their own; the rest are under More.
  const KINDS = [
    { scheme: 'scheme:apikey', label: 'API key', icon: 'keyround', tone: 'var(--c-amber)' },
    { scheme: 'scheme:basic', label: 'Basic', icon: 'keyround', tone: 'var(--muted)' },
    { scheme: 'scheme:oauth2', label: 'OAuth 2.0', icon: 'seal', tone: 'var(--c-blue)' },
    { scheme: 'scheme:aws_sigv4', label: 'AWS SigV4', icon: 'seal', tone: 'var(--warn)' },
    { scheme: 'scheme:jwt', label: 'JWT', icon: 'code', tone: 'var(--c-pink)' },
    { scheme: 'scheme:mtls', label: 'Client cert', icon: 'file', tone: 'var(--c-green)' },
    { scheme: 'scheme:flow', label: 'Sign-in flow', icon: 'layers', tone: 'var(--c-purple)' },
  ]
  const TILES = 7
  const kindOf = (scheme: string) => KINDS.find((k) => k.scheme === scheme) ?? { scheme, label: view.schemes.find((x) => x.id === scheme)?.label ?? 'Unknown scheme', icon: 'seal', tone: 'var(--c-teal)' }
  const tiles = $derived(KINDS.slice(0, TILES))
  const more = $derived(view.schemes.filter((x) => !KINDS.some((k) => k.scheme === x.id)))

  // The sign-ins a person approved and the app kept (the vault holds them), listed with when each runs out. Reading the
  // vault may ask for its passphrase, so this is its own call and never holds up the list above.
  let tokens = $state<TokenView[]>([])
  async function loadTokens() {
    try {
      tokens = ((await AuthsService.Tokens())) ?? []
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
  let adding = $state(false)
  // A tile starts a new one of its kind; the same tile again puts the form away.
  function startNew(kind: string) {
    adding = !(adding && scheme === kind)
    scheme = kind
  }
  function moreKinds(e: MouseEvent) {
    const at = (e.currentTarget as HTMLElement).getBoundingClientRect()
    ui.openMenu(at.left, at.bottom + 4, more.map((x) => ({ label: x.label, run: () => ((scheme = x.id), (adding = true)) })))
  }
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
    adding = false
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
  }

  // A test of a saved authentication: works out what it would send without sending the request, and shows it on the card.
  // Only OAuth 2.0 and a sign-in flow talk to a server for that, so only theirs is called a sign-in.
  const signsIn = (scheme: string) => scheme === 'scheme:oauth2' || scheme === 'scheme:flow'
  let trials = $state<Record<string, FlowTrial>>({})
  let trying = $state<string | null>(null)
  async function tryIt(a: NamedAuth) {
    trying = a.key
    delete trials[a.key]
    try {
      trials[a.key] = (await AuthsService.Try(a.key, app.tree?.selected ?? ''))
      await loadStatus()
    } catch (e) {
      ui.toast(String((e as Error)?.message ?? e).replace(/^Error: /, ''), 'error')
    } finally {
      trying = null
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
      (p) => seq === previewSeq && (preview = p),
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
    delete trials[a.key] // what was tested is not what is saved now
    const saved = await reported(AuthsService.Save(a.key, draft.description, draft.scheme, valuesOf(a)), ui.toast, `Saved ${a.name}`)
    if (saved) await loadStatus()
    return saved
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

<ToolPage title="Authentications" sub="Define once, use everywhere" tone="var(--c-amber)">
  <div class="kinds k8" role="group" aria-label="Add an authentication">
    {#each tiles as k (k.scheme)}
      <button type="button" class="kind" class:sel={adding && scheme === k.scheme} aria-pressed={adding && scheme === k.scheme} style:--c={k.tone} disabled={!into} onclick={() => startNew(k.scheme)}>
        <Tile icon={k.icon} tone={k.tone} size={36} />
        <span>{k.label}</span>
      </button>
    {/each}
    <button type="button" class="kind" class:sel={adding && !tiles.some((k) => k.scheme === scheme)} style:--c="var(--c-teal)" aria-haspopup="menu" disabled={!into || !more.length} onclick={moreKinds}>
      <Tile icon="plus" tone="var(--c-teal)" size={36} />
      <span>More ({more.length})</span>
    </button>
  </div>
  {#if arrived && !view.collections.length}<p class="banner info">Open or create a collection first: an authentication belongs to one.</p>{/if}

  {#if adding}
    <div class="card" style:--edge={kindOf(scheme).tone}>
      <h3>New {kindOf(scheme).label} authentication</h3>
      <div class="row new">
        <div class="grow"><Field label="Name (what a request picks it by: no spaces)"><TextInput placeholder="partner-api" value={name} ontext={(t) => (name = t)} onenter={add} /></Field></div>
        {#if view.collections.length > 1}
          <Dropdown title="Collection" options={view.collections.map((c) => ({ value: c.id, label: c.label }))} value={into} onpick={(v) => (collection = v)} />
        {/if}
        <Button variant="primary" disabled={!name.trim() || !into} onclick={add}>Add authentication</Button>
        <Button variant="ghost" onclick={() => (adding = false)}>Cancel</Button>
      </div>
    </div>
  {/if}

  {#if arrived && !view.auths.length}
    <EmptyState icon="auth" title="No authentications yet" hint="Pick a kind above, name it, then fill in its values. A request picks it under Auth, Named authentication." compact />
  {/if}
  <div class="grid3">
    {#each view.auths as a (a.key)}
      {@const kind = kindOf(a.scheme)}
      {@const status = statuses[a.key]}
      {@const trial = trials[a.key]}
      <article class="card lift" class:wide={opened === a.key} style:--edge={kind.tone}>
        <div class="row between">
          <Tile icon={kind.icon} tone={kind.tone} size={40} />
          {#if status}<Pill tone={STATE_TONES[status.state]}>{status.text}</Pill>{/if}
        </div>
        <h3 title={a.description || undefined}>{a.name}</h3>
        <small>{#if opened !== a.key}<span class="shell-kind">{kind.label}</span>{' · '}{/if}{a.collectionName}</small>
        <div class="used">
          <span class="bar"><i style:width="{Math.min(100, a.uses.length * 14)}%" style:background={kind.tone}></i></span>
          <span class="muted small" title={a.uses.join(', ')}>{a.uses.length ? `${a.uses.length} ${a.uses.length === 1 ? 'request uses' : 'requests use'} it` : 'not used yet'}</span>
        </div>
        {#if opened === a.key}
          <div class="form">
            <!-- A div, not a Field: the menu is inside it, and a click on a menu item must not reach a <label>, which would open the menu again. -->
            <div class="typebar"><span class="label">Type</span><Dropdown title="Type" options={schemeOptions} value={draft.scheme} onpick={(v) => (draft.scheme = v)} /></div>
            <Field label="Description"><TextInput value={draft.description} ontext={(t) => (draft.description = t)} /></Field>
            <AuthFields fields={fieldsOf(a)} onparam={(n, t) => (draft.values[n] = t)} />
            <AuthPreview {preview} />
            {#if a.uses.length}<p class="muted small">Used by {a.uses.join(', ')}.</p>{/if}
          </div>
        {/if}
        {#if trial}
          <div class="banner trial {!trial.ok ? 'bad' : trial.proof === 'signed-in' ? 'ok' : 'info'}" role="status">
            <Icon name={trial.ok && trial.proof !== 'send-only' ? 'check' : 'alert'} size="sm" />
            <div>
              <strong>{trialHeadline(trial)}</strong>
              <span>{trialSummary(trial)}</span>
              {#each trial.items as it}<code>{it.where === 'cookie' ? 'Cookie: ' + it.name + '=' + it.value : it.where === 'query' ? '?' + it.name + '=' + it.value : it.name + ': ' + it.value}</code>{/each}
            </div>
          </div>
        {/if}
        <div class="row foot">
          <Button disabled={trying === a.key || (opened === a.key && dirty)} title={opened === a.key && dirty ? 'Save first: it tests what is saved' : signsIn(a.scheme) ? 'Signs in and shows what it would add. Your request is not sent.' : 'Shows what it adds to a request. No server is contacted.'} onclick={() => tryIt(a)}><Icon name="play" size="sm" />{signsIn(a.scheme) ? (trying === a.key ? 'Signing in…' : 'Test sign-in') : 'Show what it sends'}</Button>
          <Button variant="ghost" aria-expanded={opened === a.key} onclick={() => edit(a)}>{opened === a.key ? 'Close' : 'Edit'}</Button>
          {#if opened === a.key}
            <Button variant="primary" onclick={() => saveAndClose(a)}>Save</Button>
            {#if dirty}<span class="muted small" role="status">Unsaved changes</span>{/if}
            <span class="grow"></span>
            <Button variant="ghost" onclick={() => rename(a)}>Rename…</Button>
            <Button variant="danger" onclick={() => remove(a)}><Icon name="trash" size="sm" />Delete…</Button>
          {/if}
        </div>
      </article>
    {/each}
  </div>

  {#if tokens.length}
    <h4>Saved sign-ins</h4>
    <p class="muted small">A sign-in you approved in a browser is kept in the vault, encrypted, so a restart does not ask again.</p>
    {#each tokens as t (t.id)}
      <div class="line">
        <Tile icon="seal" tone="var(--c-blue)" size={32} />
        <span class="grow">{t.label}</span>
        <Pill tone={t.expired ? 'var(--c-amber)' : 'var(--c-green)'}>{t.status}</Pill>
        <Button variant="ghost" onclick={() => forget(t)}>Forget…</Button>
      </div>
    {/each}
  {/if}
</ToolPage>

<style>
  .wide { grid-column: 1 / -1; }
  .grow { flex: 1; min-width: 0; }
  .new { align-items: flex-end; }
  .form { display: flex; flex-direction: column; gap: var(--sp-2); }
  .typebar { display: flex; flex-direction: column; align-items: flex-start; gap: var(--sp-1); }
  .label { color: var(--muted); font-size: var(--fs-sm); }
  .trial { align-items: flex-start; }
  .trial div { display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  code { font: var(--fs-sm) var(--mono); overflow-wrap: anywhere; }
</style>
