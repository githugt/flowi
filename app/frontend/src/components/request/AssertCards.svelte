<script lang="ts">
  import Mark from '../display/Mark.svelte'
  import IconButton from '../ui/IconButton.svelte'
  // A request's checks as cards, one per check, each ticked or crossed by the latest send, with a bulk
  // edit for pasting a list. Like KVRows, it keeps what is being typed while Go round-trips the edit.
  import { clamp } from '$lib/format/clamp'
  import { tick } from 'svelte'
  import Button from '../ui/Button.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import TemplateField from '../ui/TemplateField.svelte'
  import type { Item } from '$lib/code/exprcomplete'
  import { checkNotes, checkStates, triedStates, type CheckOutcome, type CheckTry } from '$lib/checks/checks'
  import { debounced } from '$lib/app/debounce'
  import { sectionTone } from '$lib/request/sectiontones'
  import type { Starter } from '$lib/checks/assertstarters'

  let {
    checks,
    outcome,
    onchange,
    example,
    vocabulary,
    starters = [],
    evaluate,
    rows = false,
  }: {
    checks: string[]
    outcome?: CheckOutcome
    onchange: (checks: string[]) => void
    /** A sample check shown as the placeholder. */
    example: string
    /** What a check can name, for completing the word being typed. */
    vocabulary?: () => Promise<Item[]>
    /** Checks the latest response suggests; a click adds one. */
    starters?: Starter[]
    /** Tries checks on the response on screen, with no send; without it a new check stays untried until the next send. */
    evaluate?: (lines: string[]) => Promise<{ at: string; checks: CheckTry[] }>
    /** The result lane's look: a ruled row per check (tick, the check, what it got), a field for the next one, and the suggestions below. */
    rows?: boolean
  } = $props()

  let local = $state<string[]>([])
  let within = $state(false)
  $effect(() => {
    if (!within) local = [...checks]
  })

  let box = $state<HTMLDivElement>()
  // Focus moving between this form's own controls is not leaving it (see KVRows).
  function leave(e: FocusEvent) {
    if (!box?.contains(e.relatedTarget as Node | null)) within = false
  }

  const sentStates = $derived(checkStates(local, outcome))
  // The checks the send did not judge (added or edited since) are tried on the response on screen as they are typed.
  let tried = $state<CheckTry[]>([])
  let triedAt = $state('')
  let ask = 0
  const tryThem = debounced(async (lines: string[]) => {
    const mine = ++ask
    try {
      const r = await evaluate!(lines)
      if (mine === ask) [tried, triedAt] = [r.checks, r.at]
    } catch {
      if (mine === ask) [tried, triedAt] = [[], '']
    }
  }, 250)
  $effect(() => {
    if (!evaluate) return
    const untried = local.filter((c, i) => c.trim() !== '' && sentStates[i] === 'idle')
    if (untried.length) tryThem(untried)
    else {
      tryThem.cancel()
      ask++
      ;[tried, triedAt] = [[], '']
    }
  })
  const shown = $derived(triedStates(local, sentStates, tried))
  const states = $derived(shown.map((x) => x.state))
  const mark = { idle: '○', passed: '✓', failed: '✗', error: '!' }
  const hint = { idle: 'Not run yet', passed: 'Passed', failed: 'Failed', error: 'Could not be evaluated: see the notes on the response' }

  // What a row says on its right: the reason when there is one, else how the check stands.
  const gotWord = { idle: 'not run yet', passed: 'passed', failed: 'failed', error: 'cannot be read' }
  const got = (i: number) => shown[i].note || gotWord[states[i]]
  let draft = $state('')
  let addField = $state<ReturnType<typeof TemplateField>>()
  function addDraft(text: string) {
    if (!text.trim()) return
    local = [...local.filter((c) => c.trim() !== ''), text.trim()]
    draft = ''
    // The field keeps its own text while focused, so emptying the draft is not enough.
    // Before: Enter added the check and left its text in the field, and a second Enter added it again.
    addField?.clear()
    commit()
  }

  function commit() {
    onchange(local.filter((c) => c.trim() !== ''))
  }

  async function add() {
    local.push('')
    await tick()
    const inputs = box?.querySelectorAll<HTMLInputElement>('.c input')
    inputs?.[inputs.length - 1]?.focus()
  }

  // The suggestions not already among the checks.
  const offered = $derived(starters.filter((s) => !local.includes(s.line)))
  function addStarter(line: string) {
    local = [...local.filter((c) => c.trim() !== ''), line]
    commit()
  }

  let bulk = $state(false)
  let bulkText = $state('')
  async function startBulk() {
    bulkText = local.filter((c) => c.trim() !== '').join('\n')
    bulk = true
    await tick()
    box?.querySelector<HTMLTextAreaElement>('textarea')?.focus()
  }
  function bulkInput(text: string) {
    bulkText = text
    onchange(text.split('\n').filter((l) => l.trim() !== ''))
  }
</script>

{#if offered.length && !bulk && !rows}
  <div class="starters" role="group" aria-label="Assertions from the last response">
    <span class="muted">From the last response:</span>
    {#each offered as s (s.line)}<Button small title={`Add ${s.line}`} onclick={() => addStarter(s.line)}>+ {s.label}</Button>{/each}
  </div>
{/if}
{#if !local.length && !bulk && !rows}
  <EmptyState icon="assert" tone={sectionTone('Assert')} title="No assertions" hint="A failing assertion fails the send." compact>
    <Button onclick={add}>Add assertion</Button><Button onclick={startBulk}>Bulk edit</Button>
  </EmptyState>
{/if}
<div class="cards" class:rows bind:this={box} hidden={!local.length && !bulk && !rows} onfocusin={() => (within = true)} onfocusout={leave}>
  {#if bulk}
    <textarea
      rows={clamp(bulkText.split('\n').length + 1, 6, 24)}
      value={bulkText}
      placeholder={example}
      spellcheck="false"
      aria-label="Assertions, one per line"
      oninput={(e) => bulkInput(e.currentTarget.value)}
    ></textarea>
    <div class="tools">
      <span class="hint">One assertion per line</span>
      <Button variant="link" onclick={() => (bulk = false)}>Card edit</Button>
    </div>
  {:else}
    {#each local as check, i}
      {@const why = shown[i].tried ? `${hint[states[i]]} on the response from ${triedAt} (not sent again)` : hint[states[i]]}
      <div class="card {states[i]}" class:lr={rows}>
        <span class="tick" title={why} aria-label={why}><Mark g={mark[states[i]]} /></span>
        <div class="c"><TemplateField plain {vocabulary} placeholder={example} aria="Assertion {i + 1}" value={local[i]} oninput={(t) => { local[i] = t; commit() }} /></div>
        {#if rows}<span class="got" title={got(i)}>{got(i)}</span>{/if}
        <IconButton icon="close" size={rows ? 10 : 12} danger label="Remove assertion" onclick={() => { local.splice(i, 1); commit() }} />
      </div>
      {#if shown[i].tried && shown[i].note}
        <p class="reason" role="note">Saw {shown[i].note}</p>
      {:else if states[i] === 'failed' || states[i] === 'error'}
        {#each checkNotes(check, outcome) as note}<p class="reason" role="note">{note}</p>{/each}
      {/if}
      {#if shown[i].note && !shown[i].tried}
        <p class="reason soft" role="note">Needs a send: {shown[i].note}</p>
      {/if}
    {/each}
    {#if rows}
      <div class="card lr fresh">
        <span></span>
        <div class="c"><TemplateField bind:this={addField} plain {vocabulary} placeholder="Add an assertion, e.g. {example}" aria="New assertion" value={draft} oninput={(t) => (draft = t)} onenter={addDraft} /></div>
        <span class="got">Enter adds</span>
        <span></span>
      </div>
      <div class="sugg">
        {#if offered.length}
          <span>From this response:</span>
          {#each offered as s (s.line)}<Button small title={`Add ${s.line}`} onclick={() => addStarter(s.line)}>+ {s.label}</Button>{/each}
        {/if}
        <span class="flex"></span>
        <Button variant="link" onclick={startBulk}>Bulk edit</Button>
      </div>
    {:else}
      <div class="tools">
        <Button variant="link" onclick={add}>+ Add</Button>
        <Button variant="link" onclick={startBulk}>Bulk edit</Button>
      </div>
    {/if}
  {/if}
</div>

<style>
  .starters { display: flex; flex-wrap: wrap; gap: var(--sp-1-5); align-items: center; margin: 0 0 var(--sp-2); }
  .cards[hidden] { display: none; }
  .cards { display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .card {
    display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-2);
    background: var(--bg); border: 1px solid var(--line); border-left-width: 3px; border-radius: var(--r-md);
  }
  .reason { margin: calc(var(--sp-0-5) * -1) 0 var(--sp-0-5) calc(var(--sp-6) + var(--sp-1)); font-size: var(--fs-sm); color: var(--fail-text); overflow-wrap: anywhere; -webkit-user-select: text; user-select: text; }
  .reason.soft { color: var(--muted); }
  .card.passed { border-left-color: var(--ok); }
  .card.failed, .card.error { border-left-color: var(--fail); }
  .tick { flex: none; width: 16px; text-align: center; color: var(--muted); }
  .passed .tick { color: var(--ok); }
  .failed .tick, .error .tick { color: var(--fail-text); }
  .c { flex: 1; min-width: 0; }
  .c :global(input) { outline: 0; font: var(--fs-sm) var(--mono); }
  .card:focus-within { border-color: var(--accent); }
  .x:hover { color: var(--fail-text); }
  .tools { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-2); }
  .hint { color: var(--muted); font-size: var(--fs-sm); }
  textarea {
    resize: vertical; background: var(--bg); color: var(--text); border: 1px solid var(--line); border-radius: var(--r-md);
    padding: var(--sp-1-5) var(--sp-2); font: var(--fs-sm)/1.5 var(--mono); -webkit-user-select: text; user-select: text;
  }
  textarea:focus { border-color: var(--accent); }

  /* The result lane's rows, as the mockup draws them: ruled, no frame per check, the check as bare text until it is hovered. */
  .cards.rows { gap: 0; }
  .card.lr { display: grid; grid-template-columns: 22px minmax(0, 1fr) minmax(90px, auto) 22px; gap: var(--sp-2); align-items: center; padding: var(--sp-1) var(--sp-3); background: none; border: 0; border-bottom: 1px solid var(--line); border-radius: 0; }
  .card.lr:hover { background: var(--tint-hover); }
  .card.lr:focus-within { border-color: var(--line); }
  .lr .tick { width: auto; font-weight: var(--fw-bold); }
  .lr .c :global(input.plain) { padding: var(--sp-0-5) var(--sp-1-5); border: 1px solid transparent; border-radius: var(--r-md); }
  .lr .c :global(input.plain:hover) { border-color: var(--line); }
  .lr .c :global(input.plain:focus) { background: var(--panel); border-color: var(--accent); }
  .got { color: var(--muted); font-size: var(--fs-sm); text-align: right; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 220px; }
  .rows .reason { margin: calc(var(--sp-0-5) * -1) var(--sp-3) var(--sp-1) calc(var(--sp-8) + var(--sp-2-5)); }
  .rows textarea { margin: var(--sp-2) var(--sp-3) 0; }
  .rows .tools { padding: 0 var(--sp-3); }
  .sugg { display: flex; flex-wrap: wrap; gap: var(--sp-1-5); align-items: center; padding: var(--sp-2) var(--sp-3); color: var(--muted); font-size: var(--fs-sm); }
  .sugg .flex { flex: 1; }
  .sugg :global(button.secondary) { background: var(--panel); border: 1px dashed var(--line-strong); box-shadow: none; border-radius: var(--r-pill); min-height: 0; padding: 1px var(--sp-2-5); font: var(--fs-sm) var(--mono); }
  .sugg :global(button.secondary:hover:not(:disabled)) { border-style: solid; border-color: var(--accent); background: var(--tint-accent); }
</style>
