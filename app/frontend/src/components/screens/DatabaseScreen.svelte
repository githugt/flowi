<script module lang="ts">
  // The database, environment and table last looked at, kept while the app runs.
  const kept = { source: '', env: '', table: '' }
</script>

<script lang="ts">
  // What is in a database: its tables, their columns and keys, and a few rows. It only reads. Go asks the database.
  import { onMount } from 'svelte'
  import { DatabaseService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import ToolPage from '../display/ToolPage.svelte'
  import Pill from '../display/Pill.svelte'
  import Icon from '../display/Icon.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Button from '../ui/Button.svelte'
  import CopyButton from '../ui/CopyButton.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import SearchField from '../ui/SearchField.svelte'
  import Select from '../ui/Select.svelte'
  import { app } from '$lib/app/app.svelte'
  import { errorText } from '$lib/app/errors'

  interface Source { id: string; title: string; collection: string; envs: string[] }
  interface Key { text: string; tone: string; icon: string }
  interface Column { name: string; type: string; null: string; keys: Key[] }
  interface Table { schema: string; name: string; title: string; about: string; short: string; columns: Column[] }
  interface Rows { columns: string[]; rows: string[][] }

  let sources = $state<Source[] | null>(null)
  let sourceId = $state(kept.source)
  let env = $state(kept.env)
  let tables = $state<Table[]>([])
  let note = $state('')
  let picked = $state(kept.table)
  let query = $state('')
  let reading = $state(false)
  let failed = $state('')
  let sample = $state<Rows | null>(null)
  let sampleFailed = $state('')
  let asked = 0
  let askedRows = 0

  const source = $derived(sources?.find((s) => s.id === sourceId) ?? null)
  const table = $derived(tables.find((t) => t.title === picked) ?? null)
  // A schema is said only when there is more than one to tell apart.
  const schemas = $derived(new Set(tables.map((t) => t.schema)).size)
  const shown = $derived.by(() => {
    const q = query.trim().toLowerCase()
    if (!q) return tables
    return tables.filter((t) => t.title.toLowerCase().includes(q) || t.columns.some((c) => c.name.toLowerCase().includes(q)))
  })
  const guarded = $derived((app.tree?.protected ?? []).includes(env))

  async function read() {
    const s = source
    if (!s) return
    Object.assign(kept, { source: s.id, env })
    const n = ++asked
    reading = true
    failed = ''
    try {
      const view = (await DatabaseService.Read(s.id, env)) as unknown as { tables: Table[]; note: string }
      if (n !== asked) return
      tables = view.tables
      note = view.note
      pick(view.tables.find((t) => t.title === picked) ?? view.tables[0] ?? null)
    } catch (e) {
      if (n !== asked) return
      tables = []
      sample = null
      failed = errorText(e)
    } finally {
      if (n === asked) reading = false
    }
  }

  async function pick(t: Table | null) {
    picked = kept.table = t?.title ?? ''
    sample = null
    sampleFailed = ''
    const n = ++askedRows
    if (!t || !source) return
    try {
      const rows = (await DatabaseService.Rows(source.id, env, t.schema, t.name, t.columns.map((c) => c.name))) as unknown as Rows
      if (n === askedRows) sample = rows
    } catch (e) {
      if (n === askedRows) sampleFailed = errorText(e)
    }
  }

  // The environment a database opens in: the one asked for, else the one selected in the app, else its first.
  function envFor(s: Source, wanted: string) {
    return [wanted, app.tree?.selected ?? ''].find((e) => e && s.envs.includes(e)) ?? s.envs[0] ?? ''
  }

  function choose(id: string) {
    const s = sources?.find((x) => x.id === id)
    if (!s) return
    sourceId = s.id
    env = envFor(s, env)
    tables = []
    sample = null
    read()
  }

  function switchEnv(name: string) {
    env = name
    read()
  }

  onMount(() => {
    void (async () => {
      sources = ((await DatabaseService.Sources()) ?? []) as unknown as Source[]
      const s = sources.find((x) => x.id === sourceId) ?? sources[0]
      if (s) choose(s.id)
    })()
  })
</script>

<ToolPage title="Database browser" sub="Read-only" tone="var(--c-green)">
  {#snippet actions()}
    {#if sources?.length}
      <span class="db">
        <Icon name="database" size="sm" />
        <Select label="Database" value={sourceId} onchange={(e) => choose(e.currentTarget.value)}>
          {#each sources as s (s.id)}<option value={s.id}>{s.title}{sources.filter((x) => x.title === s.title).length > 1 ? ` · ${s.collection}` : ''}</option>{/each}
        </Select>
      </span>
      {#if source && source.envs.length}
        <Segmented label="Environment" items={source.envs.map((e) => ({ id: e, label: e }))} value={env} onpick={switchEnv} />
        {#if guarded}<Pill tone="var(--c-amber)" icon="lock">protected</Pill>{/if}
      {/if}
      <Button small loading={reading} onclick={read}>Read again</Button>
    {/if}
  {/snippet}

  {#if sources && !sources.length}
    <EmptyState icon="database" title="No database yet" hint="Make a database request, or a connection whose address starts with postgres://, mysql:// or mariadb://, and it is listed here." />
  {:else if failed}
    <div class="banner bad" role="alert">
      <Icon name="alert" size="sm" /><span class="grow">{failed}</span>
      <Button small onclick={read}>Try again</Button>
    </div>
  {:else if reading && !tables.length}
    <p class="muted" role="status">Reading {source?.title ?? 'the database'}…</p>
  {:else if source && !tables.length}
    <p class="muted">This database has no tables.</p>
  {:else if tables.length}
    {#if note}<div class="banner info">{note}</div>{/if}
    <div class="split s13">
      <div class="col">
        <SearchField bind:value={query} label="Find a table or column" placeholder="Find a table or column" />
        <div class="col list scroller">
          {#each shown as t (t.title)}
            <button type="button" class="pickrow" class:sel={t.title === picked} aria-pressed={t.title === picked} onclick={() => pick(t)}>
              <Icon name="table" size="sm" />
              <span class="name"><b class="mono" title={t.title}>{schemas > 1 ? t.title : t.name}</b>{#if t.short}<small>{t.short}</small>{/if}</span>
            </button>
          {:else}
            <p class="muted small">No table or column is called that.</p>
          {/each}
        </div>
      </div>

      {#if table}
        <div class="col">
          <div class="row wrap">
            <h3 class="mono">{table.title}</h3>
            {#if table.about}<Pill>{table.about}</Pill>{/if}
            <span class="grow"></span>
            <CopyButton text={table.title} what="the table name" label="Copy name" variant="ghost" />
            <Button variant="primary" onclick={() => source && DatabaseService.Start(source.id, table.schema, table.name)}>
              <Icon name="play" size="sm" /> Start a query
            </Button>
          </div>
          <div class="card flush wide">
            <table class="matrix" aria-label="Columns">
              <thead><tr><th scope="col">Column</th><th scope="col">Type</th><th scope="col">Null</th><th scope="col">Key</th></tr></thead>
              <tbody>
                {#each table.columns as c (c.name)}
                  <tr>
                    <td class="mono">{c.name}</td>
                    <td>{c.type}</td>
                    <td>{c.null}</td>
                    <td>
                      <span class="keys">
                        {#each c.keys as k (k.text)}<Pill tone={k.tone === 'grey' ? 'var(--muted)' : `var(--c-${k.tone})`} icon={k.icon}>{k.text}</Pill>{/each}
                      </span>
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
          <div class="row between wrap">
            <h4>First 3 rows</h4>
            <span class="muted small">values of columns named like a secret are hidden</span>
          </div>
          {#if sampleFailed}
            <div class="banner bad" role="alert">{sampleFailed}</div>
          {:else if !sample}
            <p class="muted small" role="status">Reading rows…</p>
          {:else if !sample.rows.length}
            <p class="muted small">This table is empty.</p>
          {:else}
            <div class="card flush wide">
              <table class="matrix" aria-label="First rows">
                <thead><tr>{#each sample.columns as name (name)}<th scope="col">{name}</th>{/each}</tr></thead>
                <tbody>
                  {#each sample.rows as row, i (i)}
                    <tr>{#each row as cell, j (j)}<td><span class="cut" class:muted={cell === 'NULL' || cell === '(hidden)'} title={cell}>{cell}</span></td>{/each}</tr>
                  {/each}
                </tbody>
              </table>
            </div>
          {/if}
        </div>
      {/if}
    </div>
  {/if}
</ToolPage>

<style>
  .db { display: inline-flex; align-items: center; gap: var(--sp-2); color: var(--muted); }
  .list { max-height: 68vh; overflow: auto; }
  .pickrow { display: flex; flex: none; align-items: center; gap: var(--sp-2-5); width: 100%; padding: var(--sp-2) var(--sp-3); text-align: left; font: inherit; color: var(--text); background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-lg); cursor: pointer; }
  .pickrow:hover { background: var(--tint-hover); }
  .pickrow.sel { border-color: var(--accent); background: var(--tint-sel); }
  .name { flex: 1; min-width: 0; }
  .name b { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .card.wide { overflow-x: auto; }
  table { width: 100%; border-collapse: collapse; }
  .keys { display: flex; flex-wrap: wrap; gap: var(--sp-1); }
  .cut { display: block; max-width: 240px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
