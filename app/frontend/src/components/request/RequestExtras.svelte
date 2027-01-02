<script lang="ts">
  import { sectionTone } from '$lib/request/sectiontones'
  import Icon from '../display/Icon.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import Button from '../ui/Button.svelte'
  import { snippetCopied } from '$lib/request/snippetnote'
  import { snippetLang } from '$lib/code/snippetlang'
  import Select from '../ui/Select.svelte'
  import Toggle from '../ui/Toggle.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Code from '../code/Code.svelte'
  // The request's side tabs: the code snippet, who uses it, and the cookie jar.
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { copy } from '$lib/ui/clip'
  import { maskValue, REVEAL_MS } from '$lib/settings/masked'
  import { onDestroy } from 'svelte'
  import type { CookiesView, RequestView, UsedByView } from '$lib/app/types'

  let { view, which }: { view: RequestView; which: 'snippet' | 'usedby' | 'cookies' | 'settings' | 'schema' } = $props()
  const node = $derived(view.node)

  let used = $state<UsedByView | null>(null)
  let cookies = $state<CookiesView | null>(null)
  // Cookie values are secrets: they show as dots, and a value is shown for a short time on request.
  let revealed = $state(new Set<string>())
  const timers = new Map<string, ReturnType<typeof setTimeout>>()
  function reveal(key: string) {
    const next = new Set(revealed)
    clearTimeout(timers.get(key))
    if (next.has(key)) next.delete(key)
    else {
      next.add(key)
      timers.set(key, setTimeout(() => ((revealed = new Set([...revealed].filter((k) => k !== key)))), REVEAL_MS))
    }
    revealed = next
  }
  onDestroy(() => timers.forEach((t) => clearTimeout(t)))

  interface SettingsView {
    rows: { key: string; raw: string }[]
    available: { key: string; description: string; default: string; choices?: string[]; set: boolean }[]
    problems: string[]
  }
  interface SchemaView {
    title: string
    source: string
    text: string
    kind: string
    status: number
  }
  let settings = $state<SettingsView | null>(null)
  let rows = $state<{ key: string; raw: string }[]>([])
  let problems = $state<string[]>([])
  let schemas = $state<SchemaView[] | null>(null)
  let add = $state('')

  async function loadSettings() {
    settings = (await RequestService.Settings(node))
    rows = settings.rows.map((r) => ({ ...r }))
  }
  async function pushRows() {
    problems = (await RequestService.SetSettings(node, $state.snapshot(rows))) as string[]
  }
  async function loadSchemas() {
    schemas = (await RequestService.Schemas(node))
  }

  async function loadCookies() {
    cookies = (await RequestService.Cookies(node))
  }

  $effect(() => {
    if (which === 'usedby') RequestService.UsedBy(node).then((v) => (used = v))
    if (which === 'cookies') loadCookies()
    if (which === 'settings') loadSettings()
    if (which === 'schema') loadSchemas()
  })

  const copyText = (text: string) => void copy(text, snippetCopied(!!view.snippet.secrets, view.snippet.exclude))

  function openRow(row?: string) {
    const n = row && app.find(row)
    if (n) app.open(n)
  }
</script>

{#if which === 'snippet'}
  <div class="bar">
    <Select tone="raised" value={view.snippet.format} onchange={(e) => RequestService.SetSnippetFormat(node, e.currentTarget.value)} label="Format">
      {#each view.snippet.formats as f}<option value={f}>{f}</option>{/each}
    </Select>
    <Toggle checked={view.snippet.exclude} onchange={(on) => RequestService.SetSnippetExclude(node, on)}>Leave secrets out</Toggle>
    {#if view.snippet.secrets}<span class="secretmark" title="This snippet has your real secret values in it. Do not paste it where others can read it."><Icon name="alert" size="xs" /> contains real secrets</span>{/if}
    <span class="spacer"></span>
    <Button disabled={!view.snippet.text} onclick={() => copyText(view.snippet.text)}>Copy</Button>
  </div>
  {#if view.snippet.error}<p class="err">{view.snippet.error}</p>{/if}
  <Code text={view.snippet.text} lang={snippetLang(view.snippet.format)} />
  {#if view.snippet.leftOut?.length}<p class="muted-note">Left out: {view.snippet.leftOut.join(', ')}.</p>{/if}
{:else if which === 'usedby'}
  {#if !used}<p class="muted-note">Looking…</p>
  {:else}
    {#if used.error}<p class="err">{used.error}</p>{/if}
    {#if !used.rows.length}<EmptyState icon="usedby" tone={sectionTone('Used by')} title="Nothing uses this request yet" compact />{/if}
    {#each used.rows as r}
      {#if r.header}<h5>{r.header}</h5>
      {:else}
        <button class="row" disabled={!r.opens} onclick={() => openRow(r.row)}>
          <span>{r.text}</span>{#if r.detail}<span class="muted-note">{r.detail}</span>{/if}
        </button>
      {/if}
    {/each}
  {/if}
{:else if which === 'settings'}
  <div class="bar">
    <Select tone="raised" bind:value={add}>
      <option value="">Add a setting…</option>
      {#each settings?.available.filter((a) => !rows.some((r) => r.key === a.key)) ?? [] as a}<option value={a.key}>{a.key}</option>{/each}
    </Select>
    <Button disabled={!add} onclick={async () => { await RequestService.AddSetting(node, add); add = ''; await loadSettings() }}>Add</Button>
  </div>
  {#if rows.length}
    <p class="muted-note">Settings this variant sets for itself; everything else comes from the layers above (collection, workspace, you).</p>
  {:else}
    <EmptyState icon="settings" tone={sectionTone('Settings')} title="No settings of its own" hint="Everything comes from the collection, the workspace and your own settings. Add one above to change it for this variant only." compact />
  {/if}
  {#each rows as r, i}
    {@const spec = settings?.available.find((a) => a.key === r.key)}
    <div class="scard">
      <div class="shead">
        <code>{r.key}</code>
        <IconButton icon="close" size="xs" danger label="Remove setting" hint="Remove this setting" onclick={() => { rows.splice(i, 1); pushRows() }} />
      </div>
      {#if spec}<p class="muted-note">{spec.description}</p>{/if}
      {#if spec?.choices?.length}
        <Select fill bind:value={r.raw} onchange={pushRows} label={r.key}>{#each spec.choices as c}<option value={c}>{c}</option>{/each}</Select>
      {:else}
        <input bind:value={r.raw} oninput={pushRows} spellcheck="false" aria-label={r.key} />
      {/if}
    </div>
  {/each}
  {#each problems as p}<p class="err">{p}</p>{/each}
{:else if which === 'schema'}
  {#if schemas && !schemas.length}
    <EmptyState icon="schema" tone={sectionTone('Schema')} title="No schema yet" hint="A send learns one from the request and response bodies while “Learn schemas from sends” is on (Settings → Requests), and checks later sends against it." compact />
  {:else}
    <p class="muted-note">What a send learned about this version's request and responses, or what a spec said. Contracts are used to check what flows read from them.</p>
  {/if}
  {#each schemas ?? [] as sc}
    <div class="schema">
      <div class="bar"><strong>{sc.title}</strong><span class="muted-note">{sc.source}</span><span class="spacer"></span>
        <Button onclick={async () => { await RequestService.DeleteSchema(node, sc.kind, sc.status); loadSchemas() }}>Delete</Button></div>
      <Code text={sc.text} lang="json" />
    </div>
  {/each}
{:else}
  <div class="bar">
    <span class="muted-note">Saved cookies of this collection</span><span class="spacer"></span>
    <Button disabled={!cookies?.cookies.length} onclick={() => ui.confirm('Clear all cookies?', `Remove all ${cookies?.cookies.length ?? 0} saved cookies of this collection? Signed-in sessions end.`, async () => { await RequestService.ClearCookies(node); loadCookies() }, 'Clear all')}>Clear all</Button>
  </div>
  {#if cookies?.error}<p class="err">{cookies.error}</p>{/if}
  {#if cookies && !cookies.cookies.length}<EmptyState icon="cookie" tone={sectionTone('Cookies')} title="The jar is empty" hint="Cookies a server sets are kept here for later sends." compact />{/if}
  {#each cookies?.cookies ?? [] as c (c.key)}
    <div class="cookie">
      <div><strong>{c.name}</strong> <span class="muted-note">{c.domain}{c.path}</span>
        <IconButton icon="close" size="xs" danger label="Delete cookie" onclick={async () => { await RequestService.DeleteCookie(node, c.key); loadCookies() }} /></div>
      <div class="valrow">
        <code>{revealed.has(c.key) ? c.value : maskValue(c.value)}</code>
        {#if c.value}<Button small onclick={() => reveal(c.key)}>{revealed.has(c.key) ? 'Hide' : 'Show 15 s'}</Button>{/if}
      </div>
      <div class="muted-note">expires {c.expires}{c.secure ? ' · secure' : ''}{c.httpOnly ? ' · http-only' : ''}</div>
    </div>
  {/each}
{/if}

<style>
  .bar { display: flex; align-items: center; gap: var(--sp-2-5); }
  button { background: var(--raised); color: var(--text); border: 0; box-shadow: inset 0 0 0 1px var(--line); border-radius: var(--r-md); padding: 0 var(--sp-2-5); min-height: var(--ctl-h); font: inherit; font-weight: var(--fw-strong); }
  button:disabled { opacity: var(--op-disabled); }
  .err { color: var(--fail-text); margin: 0; }
  h5 { margin: var(--sp-2) 0 var(--sp-0-5); color: var(--muted); font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .row { display: flex; flex-direction: column; align-items: flex-start; gap: var(--sp-0-5); width: 100%; text-align: left; background: none; border: 0; padding: var(--sp-1) 0; }
  .row:enabled:hover { background: var(--tint-hover); }
  .valrow { display: flex; align-items: center; gap: var(--sp-2); }
  .cookie { border: 1px solid var(--line); border-radius: var(--r-lg); padding: var(--sp-1-5) var(--sp-2-5); margin: var(--sp-1-5) 0; display: flex; flex-direction: column; gap: var(--sp-0-5); }
  code { font: var(--fs-sm) var(--mono); word-break: break-all; -webkit-user-select: text; user-select: text; }
  .scard { margin-top: var(--sp-2-5); padding: var(--sp-3) calc(var(--sp-3) + var(--sp-0-5)); display: flex; flex-direction: column; gap: var(--sp-2); background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-lg); }
  .shead { display: flex; align-items: center; gap: var(--sp-2); }
  .shead code { flex: 1; font-size: var(--fs-md); font-weight: var(--fw-strong); }
  .scard input { width: 100%; box-sizing: border-box; min-height: var(--ctl-h); background-color: var(--bg); color: var(--text); border: 1px solid var(--line); border-radius: var(--r-md); padding: 0 var(--sp-2-5); font: inherit; }
  .schema { margin: var(--sp-2) 0; }
  .secretmark { color: var(--warn); font-size: var(--fs-sm); font-weight: var(--fw-strong); }
</style>
