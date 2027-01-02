<script lang="ts">
  import { folding } from '$lib/ui/motion'
  // The page of one collection: its requests (Overview), the values they read (Variables), what it plugs into (Uses),
  // what needs attention (Health) and the API documents that go with it (Documents). It gathers what the library already
  // measures; the only thing it edits is the collection's variables.
  import { onDestroy, untrack } from 'svelte'
  import Button from '../ui/Button.svelte'
  import Select from '../ui/Select.svelte'
  import Modal from '../ui/Modal.svelte'
  import SpecUpdateDialog from '../dialogs/SpecUpdateDialog.svelte'
  import SpecTextDialog from '../dialogs/SpecTextDialog.svelte'
  import CaptureSendDialog from '../response/CaptureSendDialog.svelte'
  import { captures, fileSender } from '$lib/response/capture.svelte'
  import Field from '../ui/Field.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import AreaField from '../ui/AreaField.svelte'
  import SearchField from '../ui/SearchField.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import StatusIcon from '../display/StatusIcon.svelte'
  import Verb from '../display/Verb.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import KVRows from '../request/KVRows.svelte'
  import ScreenPage from '../display/ScreenPage.svelte'
  import Status from '../display/Status.svelte'
  import VariableLink from '../env/VariableLink.svelte'
  import Tabs, { type TabItem } from '../ui/Tabs.svelte'
  import CollectionNotebooks from '../notebooks/CollectionNotebooks.svelte'
  import { notebooks } from '$lib/notebooks/notebooks.svelte'
  import { app } from '$lib/app/app.svelte'
  import { changesNode } from '$lib/collection/changes'
  import { agoText } from '$lib/format/ago'
  import { type Drift, type Endpoint, GROUPINGS, type GroupBy, type Impact, type FindingGroup, type FindingPlace, type PageAuth, type PageBlueprint, type PageDependency, type PageDocument, type LinkInput, type LinkSource, type PageFiles, type PageLinks, type PageSchemas, type PageWhere, type PageItem, type PageOverlay, authUseText, blueprintText, dependencyText, documentOrigin, fileKind, filesSummary, fileStateText, candidateWhy, linkState, linksSummary, schemaSource, schemasSummary, shapeFields, variantsText, whereText, documentOriginHint, driftText, endpointMatches, impactText, groupCount, groupEndpoints, headline, headlineChips, kindSummary, levelChoices, levelShown, namesSummary, ofTotal, overlayUseText, pageCollection, problemBadge, runTone, type SpecRule, usesText, fixableByWording, findingHint, findingTone, placeAt } from '$lib/collection/collectionpage'
  import { plural } from '$lib/format/plural'
  import { ignoredText } from '$lib/format/problemignore'
  import { debounced } from '$lib/app/debounce'
  import { checkedText, flowCheckQuestion, requestCheckQuestion } from '$lib/flow/driftcheck'
  import { errorText } from '$lib/app/errors'
  import { latest } from '$lib/app/latest'
  import { environmentNode, nodeById } from '$lib/tree/treewalk'
  import type { KeptSpec, KV } from '$lib/app/types'
  import type * as bridge from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models.js'
  import { ui } from '$lib/app/ui.svelte'
  import { CollectionService, ManagerService, WorkspaceService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'

  interface Count { label: string; count: number }
  type Page = bridge.CollectionPage

  interface NameRow {
    name: string
    namespace: string
    kind: string
    value: string
    source: string
    secret: boolean
    overrides: { env: string; value: string; secret: boolean }[]
    uses: { kind: string; name: string }[]
    state: string
    note: string
    description: string
  }
  interface NamesPage { environment: string; names: NameRow[] }

  let { node }: { node: string } = $props()
  const id = $derived(pageCollection(node))

  let page = $state<Page | null>(null)
  let error = $state('')
  let tab = $state('overview')
  let names = $state<NamesPage | null>(null)
  let variables = $state<KV[]>([])
  let variableError = $state('')
  let rules = $state<SpecRule[]>([])
  // The problems this collection chose not to be told about (ignored-problems.yaml): listed so a choice can be taken back.
  let ignored = $state<{ code: string; file: string; host: string }[]>([])
  let groupBy = $state<GroupBy>('path')
  let filter = $state('')
  const shown = $derived((page?.endpoints ?? []).filter((e) => endpointMatches(e, filter)))
  const groups = $derived(groupEndpoints(shown, groupBy))

  // An answer still on its way for another collection (or an older read) is dropped.
  const load = latest()
  // The variables are read only when the page opens: after that what is typed is the truth, and reading them back
  // would replace the row being typed in.
  async function reload(withVariables = false) {
    const current = load()
    error = ''
    try {
      const got = (await CollectionService.Page(id))
      const vars = withVariables ? ((await ManagerService.Variables(id))) : null
      const got2 = (await CollectionService.SpecRules(id))
      const got3 = (await CollectionService.IgnoredProblems(id))
      const got4 = (await CollectionService.VariableTable(id, app.tree?.selected ?? ''))
      if (!current()) return
      page = got
      names = got4
      rules = got2
      ignored = got3
      if (vars) variables = vars
    } catch (e) {
      if (current()) error = errorText(e)
    }
  }
  $effect(() => {
    if (id) void reload(true)
  })
  // More documents than this are folded, with a summary of what is in them.
  const FOLD_DOCUMENTS = 12
  const FOLD_SCHEMAS = 12
  const FOLD_FINDINGS = 12
  // More requests than this are folded on the Health tab; the problems above them are what to read first.
  const FOLD_REQUESTS = 12
  function removeDescription(d: PageDocument) {
    const made = d.requests > 0 ? ` The ${plural(d.requests, 'request')} it made stay.` : ''
    ui.confirm(
      `Remove ${d.name}?`,
      `Its file, its OpenAPI Overlays, Flowi's edits to it and the files kept with it are deleted from the collection folder. This cannot be undone.${made}`,
      () => void CollectionService.RemoveDescription(id, d.file).then(() => reload(), ui.fail),
      'Remove',
    )
  }
  function stopIgnoring(r: { code: string; file: string; host: string }) {
    CollectionService.StopIgnoring(id, r.code, r.file, r.host).then(() => reload(), ui.fail)
  }
  // The kept descriptions can be updated from here: the page lists them, so the action is beside them.
  let kept = $state<KeptSpec[]>([])
  let updating = $state<KeptSpec | null>(null)
  // The capture file open for sending (its token), and what Go says about it.
  let replaying = $state('')
  const replay = $derived(replaying ? captures.byNode[replaying] : undefined)
  async function sendFrom(file: string) {
    // Follow Go before asking: the file is read at once, and an event sent before the answer arrives would be missed.
    captures.start()
    try {
      const v = await CollectionService.ReplayOpen(id, file)
      captures.open(v)
      replaying = v.node
    } catch (e) {
      ui.fail(e)
    }
  }
  function closeReplay() {
    void CollectionService.ReplayClose(replaying).catch(ui.fail)
    captures.drop(replaying)
    replaying = ''
  }
  let comparing = $state<KeptSpec | null>(null)
  let texting = $state<KeptSpec | null>(null)
  $effect(() => {
    if (!id) return
    void page // read again after a reload: an update changes what is kept
    ManagerService.KeptSpecs(id).then((k) => (kept = k), () => (kept = []))
  })
  // The workspace tree changes when a file does: read the page again so it does not show what is gone.
  $effect(() => {
    void app.tree
    if (untrack(() => page)) void reload()
  })

  const head = $derived(page ? headline(page.state) : null)
  // Each part is a chip of its own tone, so a warning does not take the colour of a failing flow beside it.
  const headChips = $derived(page ? headlineChips(page.state) : [])
  const tabs = $derived<TabItem[]>([
    { id: 'overview', label: 'Overview' },
    { id: 'variables', label: 'Variables', count: names?.names.length || undefined },
    { id: 'uses', label: 'Uses' },
    { id: 'notebooks', label: 'Notebooks', count: notebooks.view.scopes.find((s) => s.scope === id)?.notebooks.length || undefined },
    { id: 'health', label: 'Health', count: page?.state.problems.length || undefined, tone: page?.state.problems.some((p) => p.kind !== 'drift') ? 'fail' : undefined, title: head?.text },
    { id: 'documents', label: 'Documents', count: page ? page.state.specTotal || undefined : undefined },
    { id: 'schemas', label: 'Schemas', count: page?.schemas.total || undefined },
  ])

  function open(nodeId: string) {
    const n = nodeById(app.tree?.roots, nodeId)
    if (n) void app.open(n)
  }

  // The variables live in the collection's file: typing is saved after a pause, as in the Collections screen.
  const save = debounced(async (rows: KV[]) => {
    variableError = ''
    try {
      const needsConfirm = await ManagerService.SetVariables(id, rows.filter((r) => r.Key), false)
      if (needsConfirm) {
        ui.confirm('Comments will be lost', 'The collection file has comments; saving rewrites it without them. Save anyway?', async () => {
          try {
            await ManagerService.SetVariables(id, rows.filter((r) => r.Key), true)
            await reload()
          } catch (e) {
            variableError = errorText(e)
          }
        }, 'Save')
        return
      }
      await reload()
    } catch (e) {
      variableError = errorText(e)
    }
  }, 700)
  function typed(rows: KV[]) {
    variables = rows
    save(rows)
  }
  onDestroy(() => save.flush())

  async function copyIn() {
    try {
      const names = (await WorkspaceService.ImportEnvironments(id))
      ui.toast(names.length ? `Copied ${names.join(', ')} into the workspace` : 'Nothing to copy')
      await reload()
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }
  async function setRule(rule: string, level: string) {
    try {
      await CollectionService.SetSpecRule(id, rule, level)
      await reload()
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }
  let exporting = $state('')
  async function saveExport(what: string) {
    exporting = what
    try {
      const file = await CollectionService.SaveExport(id, what)
      if (file) ui.toast(`Saved ${file}`)
    } catch (e) {
      ui.toast(errorText(e), 'error')
    } finally {
      exporting = ''
    }
  }
  // A drift check runs a flow, so it is asked for, one flow at a time or all of them.
  let drifting = $state('')
  async function checkDrift(flow: string) {
    drifting = flow || '*'
    try {
      const run = (await CollectionService.CheckDrift(id, flow))
      await reload()
      const done = `Checked ${run.checked} ${run.checked === 1 ? 'flow' : 'flows'}`
      if (run.problems.length) ui.toast(`${done}. ${run.problems[0]}${run.problems.length > 1 ? ` (and ${run.problems.length - 1} more)` : ''}`, 'error')
      else ui.toast(done)
    } catch (e) {
      ui.toast(errorText(e), 'error')
    } finally {
      drifting = ''
    }
  }
  // A check sends for real, so it asks first, naming what it would change: a flow's steps, or a request's method.
  async function askFlowCheck(flow: string, name: string) {
    let lines: string[] | null
    try {
      lines = ((await CollectionService.DriftWrites(id, flow))) ?? []
    } catch {
      lines = null
    }
    const q = flowCheckQuestion(name, lines, app.tree?.selected ?? '', app.tree?.protected ?? [])
    ui.confirm(q.title, q.text, () => void checkDrift(flow), q.action, q.danger)
  }
  let checking = $state('')
  function askRequestCheck(e: Endpoint) {
    const q = requestCheckQuestion(e.path, e.writes, app.tree?.selected ?? '', app.tree?.protected ?? [])
    ui.confirm(q.title, q.text, () => void checkRequest(e), q.action, q.danger)
  }
  async function checkRequest(e: Endpoint) {
    checking = e.node
    try {
      const sent = (await CollectionService.CheckRequestDrift(id, e.node))
      await reload()
      ui.toast(checkedText(e.path, sent.status, sent.compared))
    } catch (err) {
      ui.toast(errorText(err), 'error')
    } finally {
      checking = ''
    }
  }
  // A decision is the person's word and is written to link-decisions.yaml in the collection; it changes nothing a run does.
  async function decideLink(i: LinkInput, c: LinkSource, rejected: boolean) {
    try {
      await CollectionService.DecideLink(id, i.request, i.name, c.from, c.field, rejected)
      await reload()
    } catch (err) {
      ui.toast(errorText(err), 'error')
    }
  }
  async function forgetLink(i: LinkInput, c: LinkSource) {
    try {
      await CollectionService.ForgetLinkDecision(id, i.request, i.name, c.from, c.field)
      await reload()
    } catch (err) {
      ui.toast(errorText(err), 'error')
    }
  }
  const canCopy = $derived(page?.setup.own.some((e) => !e.have) ?? false)
  const now = () => new Date()
  const firstEnvironment = (name: string) => environmentNode(app.tree?.roots, name)

  // The name and the description are written to flowi.yaml from here (a hand edit of the file was the only way).
  let editing = $state<{ name: string; description: string; error: string } | null>(null)
  function editDetails() {
    if (page) editing = { name: page.about.name, description: page.about.description, error: '' }
  }
  async function saveDetails(drop = false) {
    if (!editing) return
    const { name, description } = editing
    try {
      if (await ManagerService.SetDetails(id, name, description, drop)) {
        ui.confirm('Comments will be lost', 'The collection file has comments; saving rewrites it without them. Save anyway?', () => void saveDetails(true), 'Save')
        return
      }
      editing = null
      await reload()
    } catch (e) {
      if (editing) editing.error = errorText(e)
    }
  }
</script>

{#if replay}<CaptureSendDialog capture={replay} sender={fileSender(replaying)} onclose={closeReplay} />{/if}
{#if updating}<SpecUpdateDialog collection={id} spec={updating} onclose={() => (updating = null)} />{/if}
{#if comparing}<SpecUpdateDialog mode="check" collection={id} spec={comparing} onclose={() => (comparing = null)} />{/if}
{#if texting}<SpecTextDialog collection={id} spec={texting} onclose={() => (texting = null)} onsaved={() => void reload()} />{/if}
<ScreenPage width={900}>
  {#if error}
    <p class="err" role="alert">{error}</p>
  {:else if !page}
    <p class="muted" role="status" aria-busy="true">Reading the collection…</p>
  {:else}
    <!-- The buttons sit beside the heading, not in it: inside the <h2> they took its font size.
         Before: "Edit details…" and "Review changes…" were drawn as large as the collection's name. -->
    <div class="title"><h2>{page.about.name}</h2><Button small variant="ghost" title="Change the name and the description of the collection" onclick={editDetails}>Edit details…</Button><Button small variant="ghost" title="What differs from the last git commit, what uses it and what looks like a credential. Read only" onclick={() => app.openScreen(changesNode(id), `Changes · ${page?.about.name ?? ''}`)}>Review changes…</Button></div>
    {#if editing}
      <Modal title="Name and description" width={460} onclose={() => (editing = null)}>
        <Field label="Name"><TextInput bind:value={editing.name} label="Collection name" onenter={() => void saveDetails()} /></Field>
        <AreaField label="Description" mono={false} rows={5} value={editing.description} oninput={(t) => editing && (editing.description = t)} />
        {#if editing.error}<p class="err" role="alert">{editing.error}</p>{/if}
        {#snippet actions()}
          <Button variant="ghost" onclick={() => (editing = null)}>Cancel</Button>
          <Button variant="primary" disabled={!editing?.name.trim()} onclick={() => void saveDetails()}>Save</Button>
        {/snippet}
      </Modal>
    {/if}
    {#if head}
      <p class="headline">
        {#each headChips as c (c.text)}<Status tone={c.tone}>{c.text}</Status>{/each}
      </p>
    {/if}
    <Tabs items={tabs} active={tab} onpick={(t) => (tab = t)} label="Collection" />

    {#if tab === 'overview'}
      <section>
        {#if page.about.description}<p>{page.about.description}</p>{:else}<p class="muted">This collection has no description. Say what it is for with Edit details….</p>{/if}
        <dl class="counts">
          {#each page.about.counts as c (c.label)}<div><dt>{c.label}</dt><dd>{c.count}</dd></div>{/each}
        </dl>
        <h3>Endpoints</h3>
        <div class="bar">
          <span class="muted">Group by</span>
          <Segmented label="Group endpoints by" items={GROUPINGS} value={groupBy} onpick={(g) => (groupBy = g as GroupBy)} />
          <SearchField bind:value={filter} placeholder="Filter endpoints…" label="Filter endpoints" small style="margin-left: auto; width: 240px" />
        </div>
        {#if page.endpoints.length === 0}
          <EmptyState icon="list" title="No requests yet" hint="Import an API description or make a request, and it is listed here." compact />
        {:else if groups.length === 0}
          <EmptyState kind="filtered" query={filter} onclear={() => (filter = '')} compact />
        {:else}
          <p class="muted">{shown.length} of {page.endpoints.length} endpoints</p>
          {#each groups as g (g.key)}
            <h3 class="group">{g.key} <span class="muted">{groupCount(g.endpoints.length, groupBy)}</span></h3>
            {#each g.endpoints as e (e.node)}
              <details use:folding class="ep">
                <summary>
                  <Verb verb={e.verb || '—'} short />
                  <span class="where">{groupBy === 'path' ? e.name || e.path : e.where}</span>
                  {#if e.status}<StatusIcon mark={e.status} size="sm" />{/if}
                  <span class="sum">{e.summary}</span>
                </summary>
                <div class="body">
                  <dl>
                    <dt>Request</dt><dd><Button variant="link" onclick={() => open(e.node)}>{e.path}</Button></dd>
                    {#if e.where !== e.path}<dt>Address</dt><dd><code>{e.where}</code></dd>{/if}
                    {#if e.operation}<dt>Operation</dt><dd><code>{e.operation}</code></dd>{/if}
                    {#if e.versions.length > 1}<dt>Variants</dt><dd>{e.versions.join(', ')}</dd>{/if}
                    {#if e.tags.length}<dt>Tags</dt><dd>{e.tags.join(', ')}</dd>{/if}
                    <dt>Flows</dt><dd>{#if e.used.length}{e.used.join(', ')}{:else}<span class="muted">no flow calls it</span>{/if}</dd>
                    <dt>Assertions</dt><dd>{#each e.assertions as a (a)}<code>{a}</code>{' '}{:else}<span class="muted">none of its own</span>{/each}</dd>
                    {@render reading(e.impact, e.drift)}
                    {#if e.statuses.length}
                      <dt>Responses</dt>
                      <dd class="codes">{#each e.statuses as s (s.status)}<span class="chip" class:seen={s.seen} title={s.seen ? 'A saved run got this status' : 'No saved run got this status'}>{s.status}</span>{/each}{#if e.unread}{' '}<span class="muted">{e.unread} fields unread</span>{/if}</dd>
                    {/if}
                  </dl>
                </div>
              </details>
            {/each}
          {/each}
        {/if}
      </section>
    {:else if tab === 'variables'}
      <section>
        <div class="bar">
          <span class="muted">Values under</span>
          <Select label="Environment the values are shown under" size="sm" value={app.tree?.selected ?? ''} onchange={(e) => void app.selectEnvironment(e.currentTarget.value)}>
            <option value="">No environment</option>
            {#each page.setup.environments as e (e.name)}<option value={e.name}>{e.name}</option>{/each}
          </Select>
          <Button small style="margin-left: auto" onclick={() => app.openScreen('screen:secrets', 'Secrets')}>Open Secrets</Button>
        </div>
        {#if names && names.names.length}
          <p class="muted">Every value this collection's requests, flows and authentications read, and what it comes to under {names.environment ? `the ${names.environment} environment` : 'no environment'}. {namesSummary(names.names)}</p>
          <table class="names">
            <thead><tr><th scope="col">Name</th><th scope="col">Value</th><th scope="col">Read by</th></tr></thead>
            <tbody>
              {#each names.names as n (n.namespace + '.' + n.name)}
                <tr>
                  <td>
                    <!-- An environment variable or a secret opens its card: its value in every environment, and a box to set it. -->
                    {#if n.namespace === 'env' || n.namespace === 'secret'}<VariableLink expr="{n.namespace}.{n.name}" label="{n.name}: show it in every environment" onchanged={() => void reload()}><code>{n.name}</code></VariableLink>{:else}<code>{n.name}</code>{/if}
                    <span class="kind">{n.kind}</span>
                    {#if n.state === 'undefined'}<span title={n.note}><Status tone="warn" plain>not defined</Status></span>{:else if n.state === 'unused'}<span class="kind orphan" title={n.note}>unused</span>{/if}
                  </td>
                  <td>
                    {#if n.secret}<span class="muted">secret</span>{:else if (n.state === 'ok' || n.state === 'unused') && (n.source || n.value)}<code>{n.value}</code>{:else}<span class="muted" title={n.note}>{n.state === 'no-environment' ? 'no environment' : '—'}</span>{/if}
                    {#if n.source}<span class="muted">from {n.source}</span>{/if}
                    {#if n.state === 'ok' && n.note}<span class="muted" title={n.note}>(default used)</span>{/if}
                  </td>
                  <td class="muted" title={n.uses.map((u) => u.name).join('\n')}>{usesText(n.uses)}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        {:else}
          <EmptyState icon="list" title="Nothing is read yet" hint="A request or flow reads a value with env., collection_var. or secret. between double braces; each one is listed here with what it comes to." compact />
        {/if}
        <h3>Collection variables</h3>
        <p class="muted">Values every request and flow here can read as <code>{'{{collection_var.name}}'}</code>. An environment's variable of the same name overrides one.</p>
        <KVRows rows={variables} keyLabel="name" onchange={typed} describe
          empty={{ icon: 'list', title: 'No collection variables', hint: 'A base URL or a region that belongs to this collection, not to an environment.', add: 'Add variable' }} />
        {#if variableError}<p class="err">{variableError}</p>{/if}
        {#each page.setup.variables.filter((v) => v.perEnv.length) as v (v.name)}
          <p class="over"><code>{v.name}</code> is overridden in {v.perEnv.map((e) => `${e.env}${e.secret ? ' (secret)' : ` = ${e.value}`}`).join(', ')}</p>
        {/each}
        <h3>Environments</h3>
        {#if page.setup.environments.length}
          <ul class="rows">
            {#each page.setup.environments as e (e.name)}
              {@const row = firstEnvironment(e.name)}
              <li>
                {#if row}<Button variant="link" onclick={() => void app.open(row)}>{e.name}</Button>{:else}{e.name}{/if}
                <span class="muted">{e.overrides ? `overrides ${e.overrides} of the variables` : 'overrides none'}</span>
                {#if app.tree?.selected === e.name}<Status tone="ok" plain>in use</Status>{:else}<Button small onclick={() => void app.selectEnvironment(e.name)}>Use</Button>{/if}
              </li>
            {/each}
          </ul>
        {:else}
          <p class="muted">The workspace has no environment yet.</p>
        {/if}
        {#if page.setup.own.length}
          <h3>Shipped with the collection</h3>
          <p class="muted">Environment files in its own <code>environments/</code> folder. The workspace's environments are shared by every collection, so these are only copied in.</p>
          <ul class="rows">{#each page.setup.own as e (e.name)}<li>{e.name}<span class="muted">{e.have ? 'the workspace has one of that name' : 'not in the workspace'}</span></li>{/each}</ul>
          {#if canCopy}<Button small onclick={copyIn}>Copy into the workspace</Button>{/if}
        {/if}
      </section>
    {:else if tab === 'uses'}
      <section>
        <p class="muted">The shared parts this collection defines, and where each is used, then the collections it depends on.</p>
        <h3>Authentications</h3>
        {#if page.uses.auths.length}
          <ul class="rows">
            {#each page.uses.auths as a (a.name)}
              <li><span>{a.name}</span>{#if a.kind}<span class="kind">{a.kind}</span>{/if}<span class="muted" title={a.requests.join('\n')}>{authUseText(a)}</span></li>
            {/each}
          </ul>
        {:else}<p class="muted">This collection has no named authentication.</p>{/if}
        <Button small onclick={() => app.openScreen('screen:auths', 'Authentications')}>Open Authentications</Button>
        <h3>Blueprints</h3>
        {#if page.uses.blueprints.length}
          <ul class="rows">{#each page.uses.blueprints as b (b.name)}<li><span>{b.name}</span><span class="muted">{blueprintText(b)}</span></li>{/each}</ul>
          <p class="muted">A flow or hook made from a blueprint is a copy and does not remember it, so where each is used is not known.</p>
        {:else}<p class="muted">This collection has no blueprint.</p>{/if}
        <p class="muted">A blueprint is a flow template or a set of hooks. Make a flow one from its ⋯ menu with "Save as blueprint…", or start a hook blueprint on the Blueprints screen.</p>
        <Button small onclick={() => app.openScreen('screen:blueprints', 'Blueprints')}>Open Blueprints</Button>
        <h3>Scenarios</h3>
        {#if page.uses.overlays.length}
          <ul class="rows">{#each page.uses.overlays as o (o.name)}<li><span>{o.name}</span><span class="muted" title={o.flows.join('\n')}>{overlayUseText(o)}</span></li>{/each}</ul>
        {:else}<p class="muted">This collection has no scenario.</p>{/if}
        <h3>Files it reads</h3>
        <p class="muted">{filesSummary(page.uses.files)}</p>
        {#if page.uses.files.files.length}
          <ul class="rows">
            {#each page.uses.files.files as f (f.kind + f.path)}
              <li>
                <code title={f.requests.join('\n')}>{f.path}</code>
                <span class="kind">{fileKind(f.kind)}</span>
                <Status tone={f.state === 'missing' ? 'bad' : f.state === 'outside' ? 'warn' : 'ok'} plain>{fileStateText(f)}</Status>
                <span class="muted">{f.requests.length ? plural(f.requests.length, 'request') : 'no request reads it'}</span>
                {#if f.capture && f.state === 'found'}<Button small title="Send the messages of this recording with a message request, to replay it without recording again" onclick={() => void sendFrom(f.path)}>Send to…</Button>{/if}
              </li>
            {/each}
          </ul>
        {/if}
        {#if page.uses.dependsOn.length}
          <h3>Depends on</h3>
          <ul class="rows">
            {#each page.uses.dependsOn as d (d.name)}
              <li>
                <span>{d.name}</span>
                <Status tone={d.mounted ? 'ok' : 'warn'} plain>{d.mounted ? 'open' : 'not open'}</Status>
                <span class="muted" title={d.reaches.join('\n')}>{dependencyText(d)}</span>
                {#if !d.mounted && d.repo}<span class="muted">clone <code>{d.repo}</code></span>{/if}
              </li>
            {/each}
          </ul>
        {/if}
      </section>
    {:else if tab === 'health'}
      <section>
        <h3>Needs attention{#if page.state.problems.length}&nbsp;<span class="muted">({page.state.problems.length})</span>{/if}</h3>
        {#if page.state.problems.length === 0}
          <p class="muted">Nothing needs attention: no file is unreadable, no flow failed its last run, no request something reads has changed under it, and no checked response moved.</p>
        {:else}
          <ul class="rows">
            {#each page.state.problems as p (p.kind + '\n' + p.subject)}
              {@const badge = problemBadge(p.kind)}
              <li>
                <Status tone={badge.tone}>{badge.label}</Status>
                {#if p.node}<Button variant="link" onclick={() => open(p.node)}>{p.subject}</Button>{:else}<code>{p.subject}</code>{/if}
                <span class="muted">{p.why}</span>
                {#if p.notes.length}<ul class="notes wide">{#each p.notes as n (n)}<li>{n}</li>{/each}</ul>{/if}
              </li>
            {/each}
          </ul>
        {/if}
        {#if page.state.notExercised.length}
          <details use:folding class="rules">
            <summary>Not exercised ({page.state.notExercised.length})</summary>
            <p class="muted">These are not problems: nothing has put them to the test yet. A flow that never ran, a request no flow calls, a status a document lists that no saved run returned, a response field no flow reads.</p>
            <ul class="rows">
              {#each page.state.notExercised as q (q.kind + '\n' + q.subject)}
                <li>
                  <Button variant="link" onclick={() => open(q.node)}>{q.subject}</Button>
                  <span class="muted">{q.why}</span>
                </li>
              {/each}
            </ul>
          </details>
        {/if}
        <h3>Requests{#if page.endpoints.length}&nbsp;<span class="muted">({page.endpoints.length})</span>{/if}</h3>
        {#if page.endpoints.length === 0}
          <EmptyState icon="checks" title="No requests yet" hint="Add a request and how it is used and whether its responses moved show here." compact />
        {:else}
          <p class="muted">Which flows call each request, who reads its responses, and whether they moved. Check drift sends one request for real, to the selected environment, and compares the response with the stored schema; nothing is saved. A request that changes data asks more strictly.</p>
          {#if page.endpoints.length > FOLD_REQUESTS}
            <details use:folding class="rules">
              <summary>Show the {page.endpoints.length} requests</summary>
              {@render requestRows(page.endpoints)}
            </details>
          {:else}
            {@render requestRows(page.endpoints)}
          {/if}
        {/if}
        <h3>Flows</h3>
        {#if page.state.flows.length > 0}
          <p class="muted">Drift is what a response has that its stored schema does not, or lacks that it has. Checking runs the flow for real, with the selected environment, and shows the result per request; nothing is stored. The result is kept until the app closes. A flow that changes data asks more strictly.</p>
          <Button small loading={drifting === '*'} disabled={!!drifting} onclick={() => void askFlowCheck('', '')}>Check drift on every flow</Button>
        {/if}
        {#if page.state.flows.length === 0}
          <EmptyState icon="flow" title="No flows yet" hint="A flow runs requests in order; its saved runs show here." compact />
        {:else}
          <ul class="rows">
            {#each page.state.flows as f (f.node)}
              <li>
                <Button variant="link" onclick={() => open(f.node)}>{f.name}</Button>
                {#if f.status}<Status tone={runTone(f.status)}>{f.status}</Status><span class="muted">{[agoText(f.ran, now()), f.env].filter(Boolean).join(' · ')}</span>{:else}<span class="muted">never ran</span>{/if}
                <Button variant="ghost" small loading={drifting === f.node} disabled={!!drifting} title="Run this flow and compare each response with its stored schema" onclick={() => void askFlowCheck(f.node, f.name)}>Check drift…</Button>
              </li>
            {/each}
          </ul>
        {/if}
        {#if ignored.length}
          <details use:folding class="rules">
            <summary>Ignored problems ({ignored.length})</summary>
            <p class="muted">Problems this collection is not told about. They are listed in <code>ignored-problems.yaml</code>, which can be shared through git. Right-click a problem in the Problems panel to ignore one.</p>
            {#each ignored as r (r.code + '\n' + r.file + '\n' + r.host)}
              <div class="rule">
                <span class="what"><code>{ignoredText(r)}</code></span>
                <Button small variant="ghost" onclick={() => stopIgnoring(r)}>Stop ignoring</Button>
              </div>
            {/each}
          </details>
        {/if}
      </section>
    {:else if tab === 'notebooks'}
      <CollectionNotebooks collection={id} />
    {:else if tab === 'documents'}
      <section>
        <div class="headrow">
          <h3>Documents{#if page.about.documents.length}&nbsp;<span class="muted">({page.about.documents.length})</span>{/if}</h3>
          <Button small title="Write the requests, flows and notebooks as a folder of plain HTML pages, for people who do not have Flowi" onclick={() => (ui.publishDocs = { scope: id })}>Publish docs…</Button>
        </div>
        {#if page.about.documents.length}
          <p class="muted">Every API document of this collection. Imported ones are kept so an update can be compared with them, and their wording can be edited. Generated ones are written from your requests and rewritten when a request changes, so they are always current; change their wording in each request's Docs. Save… hands a copy to someone who does not use Flowi: a generated one holds what Flowi has seen (values and credentials are never written).</p>
          {#if page.about.documents.length > FOLD_DOCUMENTS}
            <details use:folding class="rules">
              <summary>{kindSummary(page.about.documents)}</summary>
              {@render documentRows(page.about.documents)}
            </details>
          {:else}
            {@render documentRows(page.about.documents)}
          {/if}
        {:else}
          <p class="muted">This collection holds no API document yet. Import one, or add an HTTP or message request and its description is written here.</p>
        {/if}
        {#if page.about.notIncluded.length}
          <p class="muted">Not included, because there is no standard description to write for them:</p>
          <ul>
            {#each page.about.notIncluded as n (n.what)}<li>{n.what}. <span class="muted">{n.why}</span></li>{/each}
          </ul>
        {/if}
        <h3>Document checks{#if page.state.specTotal || page.state.specNotes}&nbsp;<span class="muted">{[page.state.specTotal ? `(${page.state.specTotal})` : '', page.state.specNotes ? plural(page.state.specNotes, 'note') : ''].filter(Boolean).join(' · ')}</span>{/if}</h3>
        <p class="muted">The rules check the imported documents and the <code>.proto</code> files. The documents Flowi writes are not checked: a gap in them is a gap in a request, to fix there.</p>
        {#if page.state.specTotal === 0 && page.state.specNotes === 0}
          {#if page.about.documents.some((d) => d.origin !== 'generated')}
            <p class="muted">Every imported document passes its rules.</p>
          {:else}
            <p class="muted">No imported document to check.</p>
          {/if}
        {:else}
          {#if page.state.specTotal === 0}<p class="muted">No problems, only suggestions.</p>{/if}
          {#each page.state.spec as g (g.rule)}
            <details use:folding class="ep" open={g.severity !== 'note'}>
              <summary>
                <Status tone={findingTone(g.severity)}>{g.severity}</Status>
                <span class="where">{g.about}</span>
                <span class="sum">{plural(g.count, 'place')}</span>
              </summary>
              {#if g.hint}<p class="muted">{findingHint(g.hint)}</p>{/if}
              {@render findingPlaces(g, g.places.slice(0, FOLD_FINDINGS))}
              {#if g.places.length > FOLD_FINDINGS}
                <details use:folding class="rules"><summary>{g.places.length - FOLD_FINDINGS} more</summary>{@render findingPlaces(g, g.places.slice(FOLD_FINDINGS))}</details>
              {/if}
            </details>
          {/each}
        {/if}
        <details use:folding class="rules">
          <summary>Rules ({rules.filter((r) => r.chosen).length} chosen)</summary>
          <p class="muted">How seriously each rule is taken for this collection. Warning and Error reach the Problems panel and <code>flowi validate</code>; Note is listed on this page only; Off hides it. A choice is saved in <code>descriptions/lint.yaml</code>, which can be shared through git.</p>
          {#each rules as r (r.name)}
            <div class="rule">
              <span class="what"><code>{r.name}</code><span class="muted">{r.about}</span></span>
              <Select label={`Level of ${r.name}`} size="sm" value={levelShown(r)} onchange={(e) => setRule(r.name, e.currentTarget.value)}>
                {#each levelChoices(r) as c (c.value)}<option value={c.value}>{c.label}</option>{/each}
              </Select>
            </div>
          {/each}
        </details>
      </section>
    {:else if tab === 'schemas'}
      <section>
        <p class="muted">{schemasSummary(page.schemas)}</p>
        <p class="muted">What Flowi has seen, put side by side. Nothing here says two things are the same: that is for you to decide.</p>
        <h3>Shapes in more than one request{#if page.schemas.shapes.length}&nbsp;<span class="muted">({page.schemas.shapes.length})</span>{/if}</h3>
        {#if page.schemas.shapes.length}
          <p class="muted">Objects with the same field names (at least three) in different requests, so probably the same thing.</p>
          {#each page.schemas.shapes as sh (sh.fields.join(','))}
            <details use:folding class="ep">
              <summary><span class="where">{sh.name}</span><span class="muted">{shapeFields(sh.fields)}</span><span class="sum">{plural(sh.requests, 'request')}</span></summary>
              {@render whereList(sh.where)}
            </details>
          {/each}
        {:else}<p class="muted">No object with three or more of the same fields turns up in more than one request.</p>{/if}
        <h3>Fields that are not always the same type{#if page.schemas.conflicts.length}&nbsp;<span class="muted">({page.schemas.conflicts.length})</span>{/if}</h3>
        {#if page.schemas.conflicts.length}
          <p class="muted">The same field name, a different type in different places: a number in one response and text in another, say. Often a real inconsistency; sometimes two unrelated fields.</p>
          {#each page.schemas.conflicts as cf (cf.field)}
            <details use:folding class="ep">
              <summary><span class="where"><code>{cf.field}</code></span><span class="sum">{variantsText(cf.variants)}</span></summary>
              {#each cf.variants as v (v.type)}
                <p class="muted"><b>{v.type}</b></p>
                {@render whereList(v.where)}
              {/each}
            </details>
          {/each}
        {:else}<p class="muted">No field name has more than one type across the stored schemas.</p>{/if}
        <h3>Where inputs come from{#if page.schemas.links.inputs.length}&nbsp;<span class="muted">({page.schemas.links.inputs.length})</span>{/if}</h3>
        <p class="muted">{linksSummary(page.schemas.links)}</p>
        <p class="muted">An input is a value a request reads that no environment or collection variable gives: <code>{'{{orderId}}'}</code>, <code>{'{{with.page}}'}</code>. Where a flow feeds it from another step, that is a fact. Anything else is a guess, shown with its reasons, from names and shapes and from the responses Flowi stored (a value the request was sent with that came back in another request's response counts most, and the values themselves are never shown here): it feeds nothing, not a run and not an export, until you confirm it, and even then it is a note, not a flow step. The decisions are kept in <code>link-decisions.yaml</code> in the collection, so your team shares them.</p>
        {#if page.schemas.links.inputs.length > FOLD_SCHEMAS}
          <details use:folding class="rules"><summary>Show every input</summary>{@render linkRows(page.schemas.links.inputs)}</details>
        {:else if page.schemas.links.inputs.length}{@render linkRows(page.schemas.links.inputs)}{/if}
        {#if page.schemas.links.stale.length}
          <p class="muted">Decisions that no longer match the collection (kept so you see them):</p>
          <ul class="rows">
            {#each page.schemas.links.stale as d (d.request + d.input + d.from + d.field)}
              <li><code>{d.request}</code><span>{d.input}</span><span class="muted">{d.rejected ? 'rejected' : 'confirmed'} {d.from} {d.field}: {d.why}</span></li>
            {/each}
          </ul>
        {/if}
        <h3>Requests{#if page.schemas.requests.length}&nbsp;<span class="muted">({page.schemas.requests.length} with schemas)</span>{/if}</h3>
        {#if page.schemas.requests.length > FOLD_SCHEMAS}
          <details use:folding class="rules"><summary>Show every request's schemas</summary>{@render schemaRows(page.schemas.requests)}</details>
        {:else}{@render schemaRows(page.schemas.requests)}{/if}
        {#if page.schemas.without.length}
          <p class="muted">{plural(page.schemas.without.length, 'request')} {page.schemas.without.length === 1 ? 'has' : 'have'} no stored schema. Send {page.schemas.without.length === 1 ? 'it' : 'them'} once, or import a description.</p>
          <details use:folding class="rules">
            <summary>{plural(page.schemas.without.length, 'request')} without a schema</summary>
            <ul class="rows">{#each page.schemas.without as w (w.node)}<li><Button variant="link" onclick={() => open(w.node)}>{w.name}</Button></li>{/each}</ul>
          </details>
        {/if}
      </section>
    {/if}
  {/if}
</ScreenPage>

  {#snippet requestRows(list: Endpoint[])}
    <ul class="rows">
      {#each list as e (e.node)}
        <li>
          <Button variant="link" onclick={() => open(e.node)}>{e.path}</Button>
          {#if e.writes}<span class="kind writes" title="Sending this request changes data">{e.writes}</span>{/if}
          {#if e.used.length}<span class="muted">called by {e.used.join(', ')}</span>{:else if page && page.state.flows.length}<span class="muted">no flow calls it</span>{/if}
          {#if e.statuses.length}<span class="muted">{ofTotal(e.statuses.filter((x) => x.seen).length, e.statuses.length)} statuses{#if e.unread} · {e.unread} fields unread{/if}</span>{/if}
          {#if e.impact.consumers > 0}{@const w = impactText(e.impact)}<span title={e.impact.notes.join('\n')}><Status tone={w.tone} plain>{w.text}</Status></span>{/if}
          {#if e.drift.checked}{@const w = driftText(e.drift)}<span title={e.drift.notes.join('\n')}><Status tone={w.tone} plain>drift: {w.text}</Status></span>{/if}
          {#if e.checkable}
            <span class="acts"><Button variant="ghost" small loading={checking === e.node} disabled={!!checking} title={e.writes ? 'Send this request, which changes data, and compare the response with its stored schema' : 'Send this request and compare the response with its stored schema'} onclick={() => askRequestCheck(e)}>Check drift…</Button></span>
          {/if}
        </li>
      {/each}
    </ul>
  {/snippet}

  {#snippet findingPlaces(g: FindingGroup, places: FindingPlace[])}
    <ul class="rows">
      {#each places as p (p.file + p.path + p.line + p.what)}
        {@const k = fixableByWording(g.rule) ? kept.find((x) => x.spec === p.file) : undefined}
        <li>
          {#if p.node}<Button variant="link" title="Open the request made from this operation" onclick={() => open(p.node)}>{p.what}</Button>{:else}<span>{p.what}</span>{/if}
          <code class="at" title={p.path ? `${p.file}, at ${p.path}` : p.file}>{placeAt(p)}</code>
          {#if k}<span class="acts"><Button small title="Change the API's title and description and each operation's summary and description, in an OpenAPI Overlay beside the document" onclick={() => (texting = k)}>Edit wording…</Button></span>{/if}
        </li>
      {/each}
    </ul>
  {/snippet}

  {#snippet linkRows(inputs: LinkInput[])}
    <ul class="rows">
      {#each inputs as i (i.request + '\n' + i.name)}
        {@const st = linkState(i.state)}
        <li class="input">
          <Button variant="link" onclick={() => open(i.node)}>{i.request}</Button>
          <span class="muted">reads</span><code>{i.name}</code>
          <span class="kind" title="Where the request reads it">{i.where.join(', ')}</span>
          <Status tone={st.tone} plain>{st.text}</Status>
          {#each i.candidates as c (c.from + c.field + c.status)}
            <div class="cand">
              <Button variant="link" onclick={() => open(c.node)}>{c.from}</Button><code>{c.field}</code>
              {#if c.type}<span class="kind">{c.type}</span>{/if}
              <span class="muted">{candidateWhy(c)}</span>
              <span class="acts">
                {#if c.status === 'suggested'}
                  <Button small onclick={() => void decideLink(i, c, false)}>Confirm</Button>
                  <Button small onclick={() => void decideLink(i, c, true)}>Not this</Button>
                {:else if c.status === 'confirmed'}
                  <Button small onclick={() => void forgetLink(i, c)}>Take back</Button>
                {/if}
              </span>
            </div>
          {/each}
          {#if i.candidates.length === 0}<div class="cand muted">Nothing produces it that Flowi knows of: you give it a value, it is a constant, or the request that makes it is missing.</div>{/if}
          {#each i.rejected as c (c.from + c.field)}
            <div class="cand muted">Not <code>{c.from}</code> <code>{c.field}</code>, you said <Button small onclick={() => void forgetLink(i, c)}>Take back</Button></div>
          {/each}
        </li>
      {/each}
    </ul>
  {/snippet}

  {#snippet whereList(where: PageWhere[])}
    <ul class="rows">
      {#each where as w (w.request + w.part + w.where)}
        <li><Button variant="link" onclick={() => open(w.node)}>{w.request}</Button><span class="muted">{whereText(w)}</span></li>
      {/each}
    </ul>
  {/snippet}

  {#snippet schemaRows(rows: PageSchemas['requests'])}
    <ul class="rows">
      {#each rows as r (r.node)}
        <li>
          <Button variant="link" onclick={() => open(r.node)}>{r.request}</Button>
          {#each r.parts as p (p.label)}<span class="kind" title={`${schemaSource(p.source)} · ${plural(p.fields, 'field')}`}>{p.label}</span>{/each}
        </li>
      {/each}
    </ul>
  {/snippet}

  {#snippet documentRows(docs: PageDocument[])}
    <ul class="rows">
      {#each docs as d (d.origin + '\n' + d.file + '\n' + d.name)}
        {@const k = d.origin === 'imported' ? kept.find((x) => x.name === d.name || x.spec === d.file) : undefined}
        <li>
          <span title={d.file}>{d.name}</span>
          {#if d.kind}<span class="kind">{d.kind}</span>{/if}
          <span class="kind" title={documentOriginHint(d.origin)}>{documentOrigin(d.origin)}</span>
          {#if d.orphan}<span class="kind orphan" title="No request of this collection has a path this document produces: they were deleted, or renamed (a renamed request is not recognised). It still serves for updating, comparing and saving. Removing it deletes none of your requests.">no request uses it</span>{:else if d.covers}<span class="muted">{d.covers}</span>{:else if d.requests > 0}<span class="muted" title="Requests of this collection whose path this document produces">{plural(d.requests, 'request')}</span>{/if}
          <span class="acts">
            {#if k}<Button small title="Change the API's title and description and each operation's summary and description, in an OpenAPI Overlay beside the document" onclick={() => (texting = k)}>Edit wording…</Button><Button small title="Compare a newer version of this document with the kept copy: what changed, what breaks and what it reaches. Nothing is written" onclick={() => (comparing = k)}>Check for changes…</Button><Button small title="Import this document again, from the kept copy or a newer version of it" onclick={() => (updating = k)}>Update from spec…</Button>{/if}
            {#if d.export}<Button small loading={exporting === d.export} disabled={!!exporting} title={d.origin === 'imported' ? "Save it as a file, with its OpenAPI Overlays and Flowi's own edits applied" : `Save ${d.file}`} onclick={() => saveExport(d.export)}>Save…</Button>{/if}
            {#if d.removable}<Button small variant="ghost" title="Delete this document and what belongs to it from the collection; the requests made from it stay" onclick={() => removeDescription(d)}>Remove…</Button>{/if}
          </span>
        </li>
      {/each}
    </ul>
  {/snippet}

{#snippet reading(impact: Impact, drift: Drift)}
  {@const read = impactText(impact)}
  {@const moved = driftText(drift)}
  <dt>Read by</dt>
  <dd><Status tone={read.tone} plain>{read.text}</Status>{#if impact.notes.length}<ul class="notes">{#each impact.notes as n (n)}<li>{n}</li>{/each}</ul>{/if}</dd>
  <dt>Drift</dt>
  <dd>
    <Status tone={moved.tone} plain>{moved.text}</Status>
    {#if drift.checked}<span class="muted">via {drift.via.join(', ')}{drift.at ? `, ${drift.at}` : ''}</span>{/if}
    {#if drift.notes.length}<ul class="notes">{#each drift.notes as n (n)}<li>{n}</li>{/each}</ul>{/if}
  </dd>
{/snippet}

<style>
  .title { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); margin: 0 0 var(--sp-1-5); }
  h2 { margin: 0; }
  h3 { margin: calc(var(--sp-5) + var(--sp-0-5)) 0 var(--sp-1); }
  .headrow { display: flex; align-items: flex-end; justify-content: space-between; gap: var(--sp-3); }
  .headline { margin: 0 0 var(--sp-3); display: flex; flex-wrap: wrap; gap: var(--sp-2); }
  section { margin-top: var(--sp-3); }
  .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0 0 var(--sp-1-5); }
  .counts { display: flex; flex-wrap: wrap; gap: var(--sp-2-5); margin: calc(var(--sp-3) + var(--sp-0-5)) 0; }
  .counts div { border: 1px solid var(--line); border-radius: var(--r-lg); padding: var(--sp-2) calc(var(--sp-3) + var(--sp-0-5)); min-width: 96px; }
  .counts dt { color: var(--muted); font-size: var(--fs-sm); }
  .counts dd { margin: 0; font-size: var(--fs-lg, 1.25em); font-weight: var(--fw-strong); }
  .rows { list-style: none; padding: 0; margin: var(--sp-1-5) 0; }
  .rows li { display: flex; align-items: center; flex-wrap: wrap; gap: var(--sp-2-5); padding: var(--sp-1-5) var(--sp-0-5); border-bottom: 1px solid var(--line); font-size: var(--fs-sm); }
  .rows li .muted { margin: 0; }
  .rows li .acts { display: flex; flex-wrap: wrap; gap: var(--sp-1-5); margin-left: auto; }
  .kind { font-size: var(--fs-sm); color: var(--muted); border: 1px solid var(--line); border-radius: var(--r-lg); padding: 0 var(--sp-2); }
  .kind.orphan { color: var(--warn); border-color: var(--warn); }
  .names { width: 100%; border-collapse: collapse; margin: var(--sp-1-5) 0 var(--sp-3); }
  .names th { text-align: left; font-weight: var(--fw-strong); font-size: var(--fs-xs); color: var(--muted); padding: var(--sp-2) var(--sp-3) var(--sp-2) 0; border-bottom: 1px solid var(--line); }
  .names td { padding: var(--sp-2) var(--sp-3) var(--sp-2) 0; border-bottom: 1px solid var(--line); vertical-align: top; }
  .bar { display: flex; align-items: center; gap: var(--sp-2-5); margin: var(--sp-1-5) 0 var(--sp-3); }
  .group { margin: calc(var(--sp-4) + var(--sp-0-5)) 0 var(--sp-1-5); font-size: var(--fs-md, 1em); }
  .group .muted { margin-left: var(--sp-1-5); font-weight: var(--fw-normal); }
  .ep { border: 1px solid var(--line); border-radius: var(--r-lg); margin: var(--sp-1) 0; }
  .ep summary { display: flex; align-items: center; gap: var(--sp-2-5); padding: var(--sp-2) var(--sp-3); cursor: pointer; list-style: none; font-size: var(--fs-sm); }
  .ep summary::-webkit-details-marker { display: none; }
  .ep summary::before { content: '›'; color: var(--muted); width: 8px; transition: transform 0.12s; }
  .ep[open] summary::before { transform: rotate(90deg); }
  .rows li.input { align-items: baseline; }
  .cand { display: flex; align-items: center; flex-wrap: wrap; gap: var(--sp-2); width: 100%; padding-left: calc(var(--sp-3) + var(--sp-0-5)); }
  .cand .acts { display: flex; gap: var(--sp-1-5); margin-left: auto; }
  .ep > .rows, .ep > .muted { margin-left: var(--sp-3); margin-right: var(--sp-3); }
  .where { font-weight: var(--fw-strong); }
  summary .where { min-width: 0 }
  summary .sum { flex-shrink: 0; overflow: visible }
  .sum { margin-left: auto; color: var(--muted); text-align: right; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .body { padding: var(--sp-1) calc(var(--sp-3) + var(--sp-0-5)) var(--sp-2-5) calc(var(--sp-6) + var(--sp-1-5)); border-top: 1px solid var(--line); font-size: var(--fs-sm); }
  .body dl { display: grid; grid-template-columns: 90px 1fr; gap: var(--sp-1) var(--sp-3); margin: var(--sp-2) 0 0; }
  .body dt { color: var(--muted); }
  .body dd { margin: 0; }
  .codes { display: flex; gap: var(--sp-1-5); flex-wrap: wrap; align-items: center; }
  .chip { border: 1px solid var(--line); border-radius: var(--r-pill); padding: 0 var(--sp-2); font-size: var(--fs-sm); color: var(--muted); }
  .chip.seen { color: var(--text); border-color: var(--accent); }
  .rules { margin: var(--sp-2) 0; }
  .rules summary { cursor: pointer; }
  .rule { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-3); padding: var(--sp-1-5) 0; border-bottom: 1px solid var(--line); font-size: var(--fs-sm); }
  .what { display: flex; flex-direction: column; gap: var(--sp-0-5); }
  .over { font-size: var(--fs-sm); color: var(--muted); margin: var(--sp-1) 0; }
  code { font: var(--fs-sm) var(--mono); }
  .at { margin-left: auto; color: var(--muted); }
  .rows li .at + .acts { margin-left: 0 }
  .notes.wide { flex-basis: 100%; }
  .kind.writes { color: var(--warn); border-color: var(--warn); }
  .notes { margin: var(--sp-0-5) 0 0; padding-left: var(--sp-4); color: var(--muted); font-size: var(--fs-sm); }
</style>
