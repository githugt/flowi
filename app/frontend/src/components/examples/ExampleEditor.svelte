<script lang="ts">
  // Edits one example: its name, the scenario it stands for, the outcome and the answer. Advanced adds the call it
  // answers, "used when" conditions, headers, the delay, an Insert value menu and the Schema panel with what the edit
  // would change in it. The words and the choices for each kind of request come from Go (vm.ExampleKind); the check of
  // the body and the schema's impact come from Go too, a moment after the last keystroke.
  import AreaField from '../ui/AreaField.svelte'
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import CodeEditor from '../code/CodeEditor.svelte'
  import ExampleSchema from './ExampleSchema.svelte'
  import Field from '../ui/Field.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import Icon from '../display/Icon.svelte'
  import Menu, { type MenuItem } from '../ui/Menu.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import { onMount } from 'svelte'
  import { anchorAt, type MenuAt } from '$lib/menu/menuanchor'
  import { errorText } from '$lib/app/errors'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { exampleChanges } from '$lib/app/examplechanges.svelte'
  import { ExamplesService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { ExampleDoc, ExampleEdit, ExampleTest, ExampleSchema as SchemaView, RequestView } from '$lib/app/types'

  let { view, name, draft, ondraft, onclose }: { view: RequestView; name: string; draft: ExampleDoc | null; ondraft: (d: ExampleDoc | null) => void; onclose: () => void } = $props()
  const node = $derived(view.node)

  let edit = $state.raw<ExampleEdit | null>(null)
  let doc = $state<ExampleDoc | null>(null)
  let saved = $state('') // the document as it is on disk, for telling what changed
  let loadError = $state('')
  const kind = $derived(edit?.kind)
  const dirty = $derived(!!doc && JSON.stringify(doc) !== saved)
  const outcome = $derived(kind?.outcomes.find((o) => o.key === doc?.outcome))
  const noBody = $derived(!!outcome?.noBody)

  onMount(async () => {
    try {
      const got = (await ExamplesService.Open(node, name))
      edit = got
      saved = JSON.stringify(got.doc)
      doc = draft ? { ...draft } : { ...got.doc }
    } catch (e) {
      loadError = errorText(e)
    }
  })

  /** Changes the document and keeps what was typed for the next time this tab is shown. */
  function change(patch: Partial<ExampleDoc>) {
    if (!doc) return
    Object.assign(doc, patch)
    ondraft(dirty ? $state.snapshot(doc) : null)
  }

  // What Go says of the body and of the schema, a moment after the last change; a late answer to an older edit is dropped.
  let schema = $state.raw<SchemaView | null>(null)
  let schemaTick = $state(0)
  let latest = 0
  $effect(() => {
    if (!doc) return
    const d = $state.snapshot(doc)
    void schemaTick
    const mine = ++latest
    const timer = setTimeout(async () => {
      try {
        const got = (await ExamplesService.Schema(node, d, true))
        if (mine === latest) schema = got
      } catch {
        if (mine === latest) schema = null
      }
    }, 250)
    return () => clearTimeout(timer)
  })

  async function save() {
    if (!doc) return
    try {
      await ExamplesService.Save(node, $state.snapshot(doc))
      exampleChanges.noted()
      const fresh = (await ExamplesService.Open(node, name))
      edit = fresh
      saved = JSON.stringify(fresh.doc)
      doc = { ...fresh.doc }
      ondraft(null)
      schemaTick++
      ui.toast(`Saved “${fresh.doc.title}”.${fresh.kind.served ? ' The replayer uses it now.' : ''}`)
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }
  function discard() {
    if (!edit) return
    doc = JSON.parse(saved) as ExampleDoc
    ondraft(null)
  }
  function back() {
    if (!dirty) return onclose()
    ui.confirm('Leave without saving?', 'The changes to this example are lost.', () => {
      ondraft(null)
      onclose()
    }, 'Leave')
  }
  async function beautify() {
    if (!doc) return
    try {
      change({ body: (await ExamplesService.Beautify(doc.body)) as string })
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }

  // The answer's tabs.
  let part = $state<'body' | 'headers' | 'more'>('body')
  const parts = $derived.by(() => {
    const k = kind
    if (!k) return []
    const out = [{ id: 'body', label: k.bodyTab }]
    if (app.advanced && !k.noHeaders && !noBody) out.push({ id: 'headers', label: `${k.headersTab} ${doc?.headers.length ?? 0}` })
    if (k.more && (app.advanced || k.more === 'delivery')) out.push({ id: 'more', label: k.more === 'delivery' ? 'Delivery' : 'Delay' })
    return out
  })
  const shownPart = $derived(parts.some((p) => p.id === part) ? part : 'body')

  let schemaOpen = $state(true)
  let editor = $state<CodeEditor>()
  let menu = $state(false)
  let at = $state<MenuAt>({ x: 0, y: 0 })
  function openInsert(e: MouseEvent) {
    at = anchorAt((e.currentTarget as HTMLElement).getBoundingClientRect())
    menu = !menu
  }
  const insertItems = $derived.by<MenuItem[]>(() => [
    ...(kind?.echo ? [{ label: 'Echo a value from the call', detail: '{{request.body.…}}', onselect: () => editor?.insert('{{request.body.name}}') }] : []),
    { label: 'A random id', detail: '{{uuid}}', onselect: () => editor?.insert('{{uuid}}') },
    { label: 'The current time', detail: '{{now}}', onselect: () => editor?.insert('{{now}}') },
  ])

  const scenarios = $derived(kind && doc && !kind.scenarios.includes(doc.scenario) && doc.scenario ? [...kind.scenarios, doc.scenario] : (kind?.scenarios ?? []))
  const outcomes = $derived(kind && doc && !outcome ? [...kind.outcomes, { key: doc.outcome, label: doc.outcome, tone: 'ok' as const, status: 0 }] : (kind?.outcomes ?? []))

  // Rows of a dataset's body, as the app will show them.
  const rows = $derived.by(() => {
    if (!kind?.table || !doc) return null
    try {
      const v = JSON.parse(doc.body)
      return Array.isArray(v) && v.length && typeof v[0] === 'object' && v[0] ? v : null
    } catch {
      return null
    }
  })
  const columns = $derived(rows ? Object.keys(rows[0]) : [])

  const addWhen = () => change({ when: [...(doc?.when ?? []), { path: 'body.name', test: 'missing', value: '', expr: undefined }] })
  const setWhen = (i: number, patch: Partial<ExampleDoc['when'][number]>) => change({ when: doc!.when.map((w, j) => (j === i ? { ...w, ...patch } : w)) })
  const setHeader = (i: number, patch: Partial<ExampleDoc['headers'][number]>) => change({ headers: doc!.headers.map((h, j) => (j === i ? { ...h, ...patch } : h)) })
</script>

{#if loadError}
  <p class="err">{loadError}</p>
  <Button onclick={onclose}>Back to the examples</Button>
{:else if !doc || !kind || !edit}
  <p class="muted-note">Opening the example…</p>
{:else}
  <div class="top">
    <Button small onclick={back}>← Examples</Button>
    <span class="muted-note">Editing an example of <b>{view.name}</b></span>
    {#if dirty}<span class="pill" role="status">unsaved</span>{/if}
    <span class="spacer"></span>
    {#if dirty}<Button small onclick={discard}>Discard</Button>{/if}
    <Button variant="go" disabled={!dirty} onclick={save}>Save example</Button>
  </div>

  <div class="wrap"><div class="ed" class:withschema={app.advanced && schemaOpen && !noBody}>
    <div class="main">
      <div class="card">
        <div class="row3">
          <Field label="Name"><TextInput value={doc.title} ontext={(t) => change({ title: t })} label="Name" /></Field>
          <Field label="Scenario">
            <Select value={doc.scenario} label="Scenario" onchange={(e) => change({ scenario: e.currentTarget.value })}>{#each scenarios as s (s)}<option value={s}>{s}</option>{/each}</Select>
          </Field>
          <Field label={kind.outcomeLabel}>
            <Select value={doc.outcome} label={kind.outcomeLabel} onchange={(e) => change({ outcome: e.currentTarget.value })}>{#each outcomes as o (o.key)}<option value={o.key}>{o.label}</option>{/each}</Select>
          </Field>
        </div>
        <label class="def">
          <Checkbox checked={doc.default} label={kind.defaultText} onchange={(on) => change({ default: on })} />
          <span>{kind.defaultText}<small>{kind.defaultHelp}</small></span>
        </label>
      </div>

      {#if kind.callCard && app.advanced}
        <div class="card">
          <div class="head"><h4>{kind.callTitle}</h4><span class="muted-note">Used to pick this example, and shown in the docs.</span></div>
          <AreaField mono label="Sample call" rows={4} value={doc.callBody} oninput={(t) => change({ callBody: t })} />
          {#if kind.conditions}
            <div class="lb muted-note">Used when the {kind.callNoun}…</div>
            {#each doc.when as w, i (i)}
              <div class="cond">
                <TextInput mono label="Field" value={w.path} ontext={(t) => setWhen(i, { path: t })} />
                <Select size="sm" label="Test" value={w.test} onchange={(e) => setWhen(i, { test: e.currentTarget.value as ExampleTest, ...(e.currentTarget.value === 'jsonpath' ? { path: 'body' } : {}) })}>
                  <option value="missing">is missing</option>
                  <option value="present">is present</option>
                  <option value="equals">equals</option>
                  <option value="contains">contains</option>
                  <option value="regex">matches (regex)</option>
                  <option value="jsonpath">JSONPath equals</option>
                </Select>
                {#if w.test === 'jsonpath'}<TextInput mono label="JSONPath" value={w.expr ?? ''} ontext={(t) => setWhen(i, { expr: t })} />{/if}
                <TextInput mono label="Value" value={w.value ?? ''} disabled={w.test === 'missing' || w.test === 'present'} ontext={(t) => setWhen(i, { value: t })} />
                <IconButton icon="close" label="Remove the condition" onclick={() => change({ when: doc!.when.filter((_, j) => j !== i) })} />
              </div>
            {/each}
            {#if !doc.when.length}<p class="muted-note">Nothing: it is used when no other example decides.</p>{/if}
            <div><Button small onclick={addWhen}>+ Add a condition</Button></div>
          {/if}
        </div>
      {:else if kind.conditions && edit.used}
        <div class="note">Used when the {kind.callNoun}’s <b>{edit.used}</b>. <span class="muted-note">Change this in Advanced.</span></div>
      {/if}

      <div class="card">
        <div class="head">
          <h4>{kind.answerTitle}</h4>
          <span class="spacer"></span>
          {#if app.advanced && !schemaOpen && !noBody}<Button small onclick={() => (schemaOpen = true)}>Schema</Button>{/if}
        </div>
        <div class="tools">
          <Segmented size="xs" label="Answer part" value={shownPart} items={parts} onpick={(id) => (part = id as 'body' | 'headers' | 'more')} />
          <span class="spacer"></span>
          {#if shownPart === 'body' && !noBody}
            {#if app.advanced}
              <Button small aria-haspopup="menu" aria-expanded={menu} onclick={openInsert}>Insert value <Icon name="chevd" size="xs" /></Button>
              {#if menu}<Menu {at} minWidth={240} label="Insert value" items={insertItems} onclose={() => (menu = false)} />{/if}
            {/if}
            <Button small onclick={beautify}>Beautify</Button>
          {/if}
        </div>

        {#if shownPart === 'body' && noBody}
          <div class="note">{outcome?.note || 'Nothing comes back.'}</div>
        {:else if shownPart === 'body'}
          <div class="code"><CodeEditor bind:this={editor} value={doc.body} lang="json" label={kind.bodyTab} holdWhileFocused onchange={(t) => change({ body: t })} keep={`example:${node}:${name}`} /></div>
          <div class="state" role="status">
            {#if schema?.body.kind === 'invalid'}<span class="bad"><Icon name="close" size="xs" /> Not valid JSON: {schema.body.message}</span>
            {:else if schema?.body.kind === 'json'}<span class="ok"><Icon name="check" size="xs" /> Valid JSON</span>
            {:else if schema?.body.kind === 'text'}<span class="muted-note">Plain text</span>
            {:else if schema?.body.kind === 'empty'}<span class="muted-note">Empty: nothing comes back</span>{/if}
            {#if !app.advanced && schema?.body.kind === 'json'}
              {#if schema.available && schema.hasSpec}
                {#if schema.draftProblems}· <span class="bad">{schema.draftProblems} {schema.draftProblems === 1 ? 'problem' : 'problems'} with the schema</span>{:else}· <span class="ok">matches the schema</span>{/if}
              {:else}· <span class="muted-note">the schema follows your examples</span>{/if}
            {/if}
          </div>
          {#if rows}
            <div class="table" role="region" aria-label="Rows as the app shows them">
              <table><thead><tr>{#each columns as c (c)}<th scope="col">{c}</th>{/each}</tr></thead>
                <tbody>{#each rows.slice(0, 4) as r, n (n)}<tr>{#each columns as c (c)}<td>{String(r[c])}</td>{/each}</tr>{/each}</tbody></table>
            </div>
            <p class="muted-note">{rows.length} {rows.length === 1 ? 'row' : 'rows'}, shown as the app will show them.</p>
          {/if}
        {:else if shownPart === 'headers'}
          {#each doc.headers as h, i (i)}
            <div class="kv">
              <TextInput mono label="Header name" value={h.name} ontext={(t) => setHeader(i, { name: t })} />
              <TextInput mono label="Header value" value={h.value} ontext={(t) => setHeader(i, { value: t })} />
              <IconButton icon="close" label="Remove the header" onclick={() => change({ headers: doc!.headers.filter((_, j) => j !== i) })} />
            </div>
          {/each}
          <div><Button small onclick={() => change({ headers: [...doc!.headers, { name: '', value: '' }] })}>+ Add a header</Button></div>
        {:else if kind.more === 'delivery'}
          <div class="row3">
            <Field label="How many messages"><TextInput mono inputmode="numeric" value={String(doc.count || 1)} disabled={noBody} ontext={(t) => change({ count: Number(t) || 1 })} /></Field>
            <Field label="Apart (ms)"><TextInput mono inputmode="numeric" value={String(doc.everyMs)} disabled={noBody} ontext={(t) => change({ everyMs: Number(t) || 0 })} /></Field>
            <Field label="First one after (ms)"><TextInput mono inputmode="numeric" value={String(doc.delayMs)} ontext={(t) => change({ delayMs: Number(t) || 0 })} /></Field>
          </div>
          <p class="muted-note">Each message is the payload above, with its values filled in again.</p>
        {:else}
          <div class="narrow"><Field label="Wait before answering (ms)"><TextInput mono inputmode="numeric" value={String(doc.delayMs)} ontext={(t) => change({ delayMs: Number(t) || 0 })} /></Field></div>
          <p class="muted-note">Useful for trying loading states and time-outs. The replayer’s own latency setting adds to it.</p>
        {/if}
      </div>
    </div>
    {#if app.advanced && schemaOpen && !noBody && schema}
      <ExampleSchema {node} doc={$state.snapshot(doc)} {schema} {kind} {dirty} onchanged={() => schemaTick++} onhide={() => (schemaOpen = false)} />
    {/if}
  </div></div>
{/if}

<style>
  .top { display: flex; align-items: center; gap: var(--sp-2); margin-bottom: var(--sp-3); }
  .pill { padding: 0 var(--sp-2); border-radius: var(--r-pill); font-size: var(--fs-sm); line-height: 20px; background: var(--warn-t); color: var(--warn); }
  .wrap { container-type: inline-size; }
  .ed { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--sp-3); align-items: start; }
  /* Side by side only when the editor is wide enough for both; otherwise the schema goes under the answer. */
  @container (min-width: 820px) {
    .ed.withschema { grid-template-columns: minmax(0, 1fr) 320px; }
  }
  .main { display: flex; flex-direction: column; gap: var(--sp-3); min-width: 0; }
  .card { display: flex; flex-direction: column; gap: var(--sp-2); padding: var(--sp-3); border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--panel); }
  .head { display: flex; align-items: center; gap: var(--sp-2); }
  h4 { margin: 0; font-size: var(--fs-md); }
  .row3 { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: var(--sp-3); }
  .def { display: flex; align-items: flex-start; gap: var(--sp-2); font-size: var(--fs-sm); }
  .def small { display: block; color: var(--muted); font-size: var(--fs-sm); }
  .lb { margin-top: var(--sp-1); }
  .cond { display: grid; grid-template-columns: minmax(0, 1.4fr) 120px minmax(0, 1fr) 24px; gap: var(--sp-2); align-items: center; }
  .kv { display: grid; grid-template-columns: 1fr 1.6fr 24px; gap: var(--sp-2); align-items: center; }
  .tools { display: flex; align-items: center; gap: var(--sp-2); }
  .code { height: 260px; border: 1px solid var(--line); border-radius: var(--r-md); overflow: hidden; background: var(--bg); }
  .state { font-size: var(--fs-sm); display: flex; gap: var(--sp-1-5); }
  .ok { color: var(--ok); }
  .bad { color: var(--fail-text); }
  .note { padding: var(--sp-2) var(--sp-3); border-radius: var(--r-md); background: var(--sunk); font-size: var(--fs-sm); }
  .narrow { max-width: 260px; }
  .table { overflow: auto; border: 1px solid var(--line); border-radius: var(--r-lg); }
  table { border-collapse: collapse; width: 100%; font-size: var(--fs-sm); }
  th, td { text-align: left; padding: var(--sp-1) var(--sp-2); border-bottom: 1px solid color-mix(in srgb, var(--line) 50%, transparent); font-family: var(--mono); font-size: var(--fs-sm); }
  th { color: var(--muted); font-weight: var(--fw-strong); }
</style>
