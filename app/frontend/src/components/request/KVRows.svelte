<script lang="ts">
  import { leaveThen } from '$lib/ui/motion'
  import Checkbox from '../ui/Checkbox.svelte'
  import Tip from '../display/Tip.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import Button from '../ui/Button.svelte'
  // Rows of model.KeyValue (Key, Value, Description, Disabled). Rows keep their
  // description when the key or value is edited; blank rows stay in the form
  // until they get a key. With `toggle`, each row has a checkbox that switches it off: it stays in the file but is not sent.
  import { clamp } from '$lib/format/clamp'
  import type { KV } from '$lib/app/types'

  /** What the form hands on: every row says whether it is switched off, as Go's model.KeyValue wants. */
  type Row = KV & { Disabled: boolean }
  const settled = (rows: KV[]): Row[] => rows.map((r) => ({ ...r, Disabled: !!r.Disabled }))
  import HiddenChars from '../ui/HiddenChars.svelte'
  import TemplateField from '../ui/TemplateField.svelte'
  import SecretNote from '../ui/SecretNote.svelte'
  import { sensitiveValue } from '$lib/settings/sensitive'
  import EmptyState from '../display/EmptyState.svelte'
  import { tick } from 'svelte'
  import { rowsToText, textToRows } from '$lib/request/bulk'
  import { bindingValues, bulkSuggestions, completeBulk, type BulkSuggestion } from '$lib/request/binding'

  let {
    rows,
    onchange,
    keyLabel = 'name',
    valueLabel = 'value',
    describe = false,
    toggle = false,
    empty,
    marks = {},
    suggestKeys = [],
    valuesOf = bindingValues,
    spans,
    suggest,
    cardNode = '',
    plainIn,
    credentialContext = '',
  }: {
    rows: KV[] | null
    onchange: (rows: Row[]) => void
    keyLabel?: string
    valueLabel?: string
    describe?: boolean
    /** A checkbox on each row: unticked rows are kept but not sent. */
    toggle?: boolean
    /** With no rows, an EmptyState in place of the bare Add, its button labelled `add`. `tone` colours its icon; `starters` are names to add in one click (a header's name), each a new row with that name. */
    empty?: { icon: string; title: string; hint: string; add: string; tone?: string; starters?: string[] }
    /** Rows a spec overlay sets, by key: the tooltip naming the overlay. */
    marks?: Record<string, string>
    /** Names to suggest while typing a key, and (for names with a fixed set of values) the values: in the form's key box and in bulk edit. */
    suggestKeys?: string[]
    /** The values suggested for a name: the transport options' fixed sets by default. */
    valuesOf?: (key: string) => string[]
    /** With these, values are drawn and completed as templates: {{…}} is coloured, an unknown name is marked, and typing {{ offers names. */
    spans?: (text: string) => Promise<any>
    suggest?: (text: string, caret: number) => Promise<any>
    /** The request being edited: with it, a {{variable}} in a value opens its card (Ctrl- or Cmd-click, or Alt+Enter with the caret in it). */
    cardNode?: string
    /** Where these rows are saved ("the request's file"): a row that holds a credential then says whether it is plain text or a secret. */
    plainIn?: string
    /** The name of the thing edited, for the secret name to suggest. */
    credentialContext?: string
  } = $props()
  const uid = $props.id()

  let local = $state<KV[]>([])
  let within = $state(false)
  $effect(() => {
    if (!within) local = (rows ?? []).map((r) => ({ ...r }))
  })

  let box = $state<HTMLDivElement>()
  // Focus moving between this form's own controls is not leaving it. On Linux (WebKitGTK) the Add button
  // takes the focus when clicked, so the move from it to the new row would otherwise reset the form
  // and drop the blank row before the click on it lands.
  function leave(e: FocusEvent) {
    if (!box?.contains(e.relatedTarget as Node | null)) within = false
  }
  // A row added takes the focus, so typing can start at once: the new row is the last key box.
  async function addRow() {
    local.push({ Key: '', Value: '', Description: '', Disabled: false })
    await tick()
    const keys = box?.querySelectorAll<HTMLInputElement>('.k')
    keys?.[keys.length - 1]?.focus()
  }

  function commit() {
    onchange(settled(local.filter((r) => r.Key.trim() !== '')))
  }

  // A name picked from the empty state: its row is added with the name in, and the focus goes to the value.
  async function addStarter(key: string) {
    local.push({ Key: key, Value: '', Description: '', Disabled: false })
    commit()
    await tick()
    const values = box?.querySelectorAll<HTMLInputElement>('.v')
    values?.[values.length - 1]?.focus()
  }

  // Bulk edit: the rows as "name: value" lines, for pasting or editing a list in one go. The text is
  // taken once on entry and then owned by the box; each edit is read back into rows.
  let bulk = $state(false)
  let bulkText = $state('')
  let bulkBase: KV[] = []
  async function startBulk() {
    bulkBase = local.filter((r) => r.Key.trim() !== '')
    bulkText = rowsToText(bulkBase, toggle)
    bulk = true
    await tick()
    box?.querySelector<HTMLTextAreaElement>('textarea')?.focus()
  }
  function bulkInput(text: string) {
    bulkText = text
    onchange(settled(textToRows(text, bulkBase, toggle)))
    showSuggestions()
  }

  // Suggestions under the bulk box: what fits at the caret. A pick goes in without the box losing its focus.
  let suggestion = $state<BulkSuggestion | null>(null)
  function showSuggestions() {
    const ta = box?.querySelector<HTMLTextAreaElement>('textarea')
    suggestion = ta && suggestKeys.length ? bulkSuggestions(ta.value, ta.selectionStart, suggestKeys) : null
  }
  async function pickSuggestion(item: string) {
    const ta = box?.querySelector<HTMLTextAreaElement>('textarea')
    if (!ta || !suggestion) return
    const done = completeBulk(ta.value, ta.selectionStart, suggestion.kind, item)
    bulkInput(done.text)
    await tick()
    ta.focus()
    ta.setSelectionRange(done.caret, done.caret)
    showSuggestions()
  }
</script>

{#if empty && !local.length && !bulk}
  <EmptyState icon={empty.icon} title={empty.title} hint={empty.hint} tone={empty.tone} compact>
    {#if empty.starters?.length}
      <div class="starters" role="group" aria-label="Common names">
        {#each empty.starters as name (name)}<Button small title={`Add ${name}`} onclick={() => addStarter(name)}>+ {name}</Button>{/each}
      </div>
    {/if}
    <Button onclick={addRow}>{empty.add}</Button><Button onclick={startBulk}>Bulk edit</Button>
  </EmptyState>
{/if}
<div class="rows" bind:this={box} hidden={!!empty && !local.length && !bulk} onfocusin={() => (within = true)} onfocusout={leave}>
  {#if bulk}
    <textarea
      class="bulk"
      rows={clamp(bulkText.split('\n').length + 1, 6, 24)}
      value={bulkText}
      placeholder={`${keyLabel}: ${valueLabel}`}
      spellcheck="false"
      aria-label="Rows, one per line"
      oninput={(e) => bulkInput(e.currentTarget.value)}
      onkeyup={showSuggestions}
      onclick={showSuggestions}
    ></textarea>
    {#if suggestion}
      <div class="suggest" role="listbox" aria-label={suggestion.kind === 'key' ? 'Names' : 'Values'}>
        {#each suggestion.items as item}
          <button type="button" role="option" aria-selected="false" onpointerdown={(e) => e.preventDefault()} onclick={() => pickSuggestion(item)}>{item}</button>
        {/each}
      </div>
    {/if}
    <div class="tools">
      <span class="hint">One per line: {keyLabel}: {valueLabel}{toggle ? ' · start a line with # to switch it off' : ''}{describe ? ' · descriptions stay with their name' : ''}</span>
      <Button variant="link" onclick={() => (bulk = false)}>Key-value edit</Button>
    </div>
  {:else}
  {#each local as row, i}
    <div class="row" class:off={row.Disabled}>
      {#if toggle}
        <Checkbox checked={!row.Disabled} label={`Send ${row.Key || 'this row'}`} title={row.Disabled ? 'Switched off: kept, not sent' : 'Sent'} onchange={(v) => { row.Disabled = !v; commit() }} />
      {/if}
      <input class="k" placeholder={keyLabel} bind:value={row.Key} oninput={commit} spellcheck="false" list={suggestKeys.length ? `${uid}-k` : undefined} />
      {#if spans && suggest}
        <span class="cell" class:sensitive={sensitiveValue(row.Key, row.Value)}><TemplateField {cardNode} aria={`${valueLabel} of ${row.Key || 'this row'}`} value={row.Value} placeholder={valueLabel} {spans} {suggest} oninput={(t) => { row.Value = t; commit() }} /></span>
      {:else}
      <span class="cell" class:sensitive={sensitiveValue(row.Key, row.Value)}><input class="v" placeholder={valueLabel} bind:value={row.Value} oninput={commit} spellcheck="false" list={suggestKeys.length && valuesOf(row.Key).length ? `${uid}-v${i}` : undefined} />
        {#if suggestKeys.length && valuesOf(row.Key).length}<datalist id={`${uid}-v${i}`}>{#each valuesOf(row.Key) as v}<option value={v}></option>{/each}</datalist>{/if}<HiddenChars value={row.Value} onclean={(t) => { row.Value = t; commit() }} /></span>
      {/if}
      {#if describe}
        <input class="d" placeholder="description" bind:value={row.Description} oninput={commit} />
      {/if}
      {#if marks[row.Key]}<Tip text={marks[row.Key]}><!-- svelte-ignore a11y_no_noninteractive_tabindex --><span class="mark" tabindex="0">overlay</span></Tip>{/if}
      <IconButton icon="close" size="xs" danger label="Remove row" onclick={(e: MouseEvent) => leaveThen((e.currentTarget as Element).closest('.row') as HTMLElement | null, () => { local.splice(i, 1); commit() })} />
    </div>
    {#if plainIn && row.Key && row.Value && !row.Disabled}
      <SecretNote value={row.Value} field={row.Key} named context={credentialContext} use="{keyLabel} {row.Key}" {plainIn} onchange={(v) => { row.Value = v; commit() }} />
    {/if}
  {/each}
  {#if suggestKeys.length}<datalist id={`${uid}-k`}>{#each suggestKeys as n}<option value={n}></option>{/each}</datalist>{/if}
  <!-- A ghost row where the next one goes: one click and the cursor is in its key box. -->
  <button class="ghost" onclick={addRow}>+ {empty?.add ?? 'Add row'}</button>
  <div class="tools end"><Button variant="link" onclick={startBulk}>Bulk edit</Button></div>
  {/if}
</div>

<style>
  .rows[hidden] { display: none; }
  .rows { display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .row { display: flex; gap: var(--sp-1-5); align-items: center; }
  .row.off .k, .row.off .cell, .row.off .d { opacity: 0.55; }
  .row.off .k, .row.off .v { text-decoration: line-through; text-decoration-color: var(--muted); }
  input {
    flex: 1;
    min-width: 0;
    background: var(--bg);
    color: var(--text);
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    padding: var(--sp-1-5) var(--sp-2);
    min-height: var(--row-h-lg);
    box-sizing: border-box;
    font: var(--fs-sm) var(--mono);
    -webkit-user-select: text;
    user-select: text;
  }
  .d { font-family: inherit; flex: 0.8; }
  .cell { position: relative; flex: 1; display: flex; min-width: 0; }
  input:focus { border-color: var(--accent); }
  .k { flex: 0 0 30%; }
  button { background: none; border: 0; color: var(--muted); font: inherit; }
  /* A row of its own above the buttons of the empty state. */
  .starters { flex-basis: 100%; display: flex; flex-wrap: wrap; justify-content: center; gap: var(--sp-1-5); }
  .ghost { min-height: var(--row-h-lg); padding: var(--sp-1) var(--sp-2-5); border: 1px dashed var(--line); border-radius: var(--r-md); text-align: left; color: var(--muted); }
  .ghost:hover, .ghost:focus-visible { border-color: var(--accent); color: var(--accent); background: var(--tint-hover); }
  .tools { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-2); }
  .tools.end { justify-content: flex-end; }
  .hint { color: var(--muted); font-size: var(--fs-sm); }
  .bulk {
    resize: vertical; background: var(--bg); color: var(--text); border: 1px solid var(--line); border-radius: var(--r-md);
    padding: var(--sp-1-5) var(--sp-2); font: var(--fs-sm)/1.5 var(--mono); -webkit-user-select: text; user-select: text;
  }
  .bulk:focus { border-color: var(--accent); }
  .suggest { display: flex; flex-wrap: wrap; gap: var(--sp-1); }
  .suggest button { border: 1px solid var(--line); border-radius: var(--r-pill); padding: 1px var(--sp-2-5); color: var(--text); font: var(--fs-sm) var(--mono); }
  .suggest button:hover { border-color: var(--accent); color: var(--accent); }
  .mark {
    align-self: center; flex: none; padding: 1px var(--sp-1-5); border-radius: var(--r-sm); font-size: var(--fs-sm);
    color: var(--accent); background: color-mix(in srgb, var(--accent) 14%, transparent); cursor: help;
  }
</style>
