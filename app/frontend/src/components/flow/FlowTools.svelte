<script lang="ts">
  import Status from '../display/Status.svelte'
  import { onMount } from 'svelte'
  import { on } from '$lib/app/bus'
  import Mark from '../display/Mark.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import Menu, { type MenuItem } from '../ui/Menu.svelte'
  import { anchorAt, type MenuAt } from '$lib/menu/menuanchor'
  import Modal from '../ui/Modal.svelte'
  // The tools of the open flow beyond Run: a matrix of runs, the access check, the drift check, and the sequence diagram
  // of the last run. Each opens a dialog; the checks run the saved flow, so they are off (with the reason) while the flow is unsaved.
  import Button from '../ui/Button.svelte'
  import Hint from '../display/Hint.svelte'
  import { copy as copyText } from '$lib/ui/clip'
  import { acceptLabel, canAccept, pending, settledNote } from '$lib/flow/driftaccept'
  import { glossary } from '$lib/home/glossary'
  import { verdictText } from '$lib/flow/accessverdict'
  import { checkedText, choicesOf, isStale } from '$lib/flow/accessage'
  import { errorText } from '$lib/app/errors'
  import { matrixCells, matrixNote } from '$lib/flow/matrixlimit'
  import CheckHeader from '../run/CheckHeader.svelte'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { checkEnvs, checkUnknownQuestion, checkWritesQuestion, protectedAmong } from '$lib/flow/checkgate'
  import { inputsToSend, lastInputs, missingInputs, rememberInputs, requiredKeys } from '$lib/run/runinputs'
  import { FlowService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import MatrixResult from '../run/MatrixResult.svelte'
  import RowsResult from '../run/RowsResult.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import { openRunInInspector } from '$lib/home/needsyou'
  import { dataColumns, dataRows } from '$lib/run/datarows'
  import MatrixRunning from '../run/MatrixRunning.svelte'
  import Select from '../ui/Select.svelte'
  import SequenceDiagram from '../run/SequenceDiagram.svelte'
  import Toggle from '../ui/Toggle.svelte'
  import Icon from '../display/Icon.svelte'
  import type { AccessView, ChecksChoices, DriftView, FlowView, MatrixView, SequenceView } from '$lib/app/types'

  let { view }: { view: FlowView } = $props()
  const node = $derived(view.node)

  type Tool = '' | 'matrix' | 'access' | 'drift' | 'sequence'
  let menu = $state(false)
  let menuAt = $state<MenuAt>({ x: 0, y: 0 })
  // The checks run the file on disk, so they wait for a save; the sequence diagram is drawn from the last run and does
  // not. Before: all four opened a dialog that then said "save the flow first".
  const SAVE_FIRST = 'Save the flow first: this runs the saved file'
  const menuItems = $derived<MenuItem[]>([
    { label: 'Run a matrix…', onselect: () => open('matrix'), disabled: view.dirty, title: view.dirty ? SAVE_FIRST : undefined },
    { label: 'Check access…', onselect: () => open('access'), disabled: view.dirty, title: view.dirty ? SAVE_FIRST : undefined },
    { label: 'Check drift…', onselect: () => open('drift'), disabled: view.dirty, title: view.dirty ? SAVE_FIRST : undefined },
    { label: 'Sequence diagram of the last run…', onselect: () => open('sequence'), separated: true },
  ])
  let tool = $state<Tool>('')
  const TITLES: Record<string, string> = { matrix: 'Run a matrix', access: 'Check access', drift: 'Check drift', sequence: 'Sequence diagram of the last run' }
  const toolTitle = $derived(TITLES[tool ?? ''] ?? 'Analyze the flow')
  let choices = $state<ChecksChoices>({ envs: [], overlays: [], inputs: [], steps: [] })
  let busy = $state(false)
  let error = $state('')

  // The values the checks run the flow with, kept for the flow (the Run dialog's are the same): a check is a run.
  let values = $state<Record<string, string>>({})
  let empty = $state<string[]>([])
  const flowInputs = $derived(view.form.flow.inputs)
  const selectedEnv = $derived(app.tree?.selected ?? '')
  const protectedEnvs = $derived(app.tree?.protected ?? [])

  // matrix
  let byEnv = $state<string[]>([])
  let byOverlay = $state<string[]>([])
  let inputName = $state('')
  let inputValues = $state('')
  let matrix = $state<MatrixView | null>(null)
  // One input that takes a list of values, or rows of data that each fill several inputs.
  let vary = $state<'input' | 'rows'>('input')
  let data = $state('')
  // Rows were asked for and the flow has no inputs for them to fill.
  let noRows = $state(false)
  const columns = $derived(vary === 'rows' ? dataColumns(data) : [])
  const rowCount = $derived(dataRows(data))

  // access
  let owner = $state('')
  let others = $state<string[]>([])
  let stepsChosen = $state<string[]>([])
  let access = $state<AccessView | null>(null)

  // drift
  let failNew = $state(false)
  let drift = $state<DriftView | null>(null)

  // sequence
  let sequence = $state<SequenceView | null>(null)
  let quiet = $state(false) // also draw the steps that call nothing: delays, sets, assertions
  let copied = $state(false)

  // The last check of this flow comes back with its form, so closing the dialog or restarting the app does not lose it.
  async function restoreAccess() {
    const kept = (await FlowService.LastAccess(node))
    if (!kept.owner) return
    access = kept
    const c = choicesOf(kept)
    owner = c.owner
    others = c.others
  }

  async function open(t: Tool, how: 'input' | 'rows' = 'input') {
    noRows = how === 'rows' && !flowInputs.length
    vary = noRows ? 'input' : how
    menu = false
    error = ''
    tool = t
    matrix = access = sequence = null // a drift check stays, so closing the dialog does not lose it
    const kept = lastInputs(node, flowInputs.map((i) => i.key))
    values = { ...kept.values }
    empty = kept.empty
    try {
      if (t !== 'sequence') choices = (await FlowService.CheckChoices(node))
      // The first line is the inputs' names, so what to type below it is plain.
      if (t === 'matrix' && !data.trim() && choices.inputs.length) data = choices.inputs.join(',') + '\n'
      if (t === 'access') await restoreAccess()
      if (t === 'sequence') await draw()
    } catch (e) {
      error = errorText(e)
    }
  }

  const close = () => (tool = '')

  // "Run over data…" of the Run menu and the palette: only the editor that is showing answers.
  onMount(() =>
    on('run-over-data', () => {
      if (app.active === node && !view.dirty) void open('matrix', 'rows')
    }),
  )

  async function run<T>(f: () => Promise<T>, set: (v: T) => void) {
    busy = true
    error = ''
    try {
      set(await f())
    } catch (e) {
      error = errorText(e)
    } finally {
      busy = false
    }
  }

  function toggle(list: string[], v: string): string[] {
    return list.includes(v) ? list.filter((x) => x !== v) : [...list, v]
  }

  const dims = $derived.by(() => {
    const out: { name: string; values: string[] }[] = []
    if (byEnv.length) out.push({ name: 'env', values: byEnv })
    if (byOverlay.length) out.push({ name: 'overlay', values: byOverlay })
    const vals = inputValues.split(',').map((v) => v.trim()).filter(Boolean)
    if (vary === 'input' && inputName && vals.length) out.push({ name: `input.${inputName}`, values: vals })
    return out
  })
  // Rows count like one more dimension, whose values are the rows.
  const counted = $derived(vary === 'rows' && rowCount ? [...dims, { name: 'row', values: Array.from({ length: rowCount }, (_, i) => String(i + 1)) }] : dims)
  const note = $derived(matrixNote(counted, 'run'))
  // What the rows fill, and the number of runs when environments or scenarios multiply it.
  const rowsNote = $derived(
    `${rowCount} ${rowCount === 1 ? 'row' : 'rows'}${columns.length ? ` · fills ${columns.join(', ')}` : ''}${dims.length && rowCount ? ` · ${note.text}` : ''}`,
  )

  // A required input must have a value (or be sent empty) before a check runs, as for Run; the one a matrix varies
  // is given by the matrix itself.
  const required = $derived(requiredKeys(flowInputs.filter((i) => tool !== 'matrix' || (vary === 'rows' ? !columns.includes(i.key) : i.key !== inputName))))
  const needsValues = $derived(missingInputs(required, values, empty).length > 0)
  const given = () => {
    rememberInputs(node, values, empty)
    return inputsToSend(values, empty)
  }

  // A check is a run of the flow, so a protected environment asks first: the steps that change data, and how many times
  // the check runs them. Before: the three checks went out with no question, up to 100 runs of a write in a matrix.
  async function guarded(envs: string[], times: string, go: () => void) {
    const protectedHere = protectedAmong(envs, protectedEnvs)
    if (!protectedHere.length) return go()
    let text = ''
    try {
      const lines = (await FlowService.Writes(node)) ?? []
      if (lines.length) text = checkWritesQuestion(protectedHere, lines, times)
    } catch {
      text = checkUnknownQuestion(protectedHere)
    }
    if (text) ui.confirm(`Run in ${protectedHere.join(', ')}?`, text, go, 'Run')
    else go()
  }

  const runMatrix = (only: number[] = []) => {
    const times = vary === 'rows' && only.length ? only.length * matrixCells(dims) : matrixCells(counted)
    return guarded(checkEnvs(byEnv, selectedEnv), `${times} ${times === 1 ? 'time' : 'times'}`, () =>
      run(() => (vary === 'rows' ? FlowService.RunRows(node, dims, data, only, given()) : FlowService.RunMatrix(node, dims, given())), (v) => (matrix = v)),
    )
  }
  async function openRun(id: string) {
    close()
    await openRunInInspector(node, id)
  }
  async function openCSV() {
    error = ''
    try {
      const text = await FlowService.OpenData()
      if (text) data = text
    } catch (e) {
      error = errorText(e)
    }
  }
  const runAccess = () =>
    guarded([selectedEnv], 'once as the owner, then again for each step tried as each other identity', () =>
      run(() => FlowService.CheckAccess(node, owner, others, stepsChosen, given()), (v) => (access = v)),
    )
  const runDrift = () =>
    guarded([selectedEnv], 'once', () =>
      run(() => FlowService.CheckDrift(node, '', failNew ? ['new', 'missing', 'changed'] : ['missing', 'changed'], given()), (v) => (drift = v)),
    )
  const accept = (requests: string[]) => run(() => FlowService.AcceptDrift(node, requests), (v) => (drift = v))
  const draw = () => run(() => FlowService.Sequence(node, quiet), (v) => (sequence = v))

  async function copy() {
    if (!sequence) return
    try {
      await navigator.clipboard.writeText(sequence.mermaid)
      copied = true
      setTimeout(() => (copied = false), 1500)
    } catch {
      error = 'The browser did not allow copying: select the text and copy it.'
    }
  }

</script>

<div class="tools">
  <button class="more" aria-haspopup="menu" aria-expanded={menu} onclick={(e) => { menuAt = anchorAt(e.currentTarget.getBoundingClientRect(), { end: true }); menu = !menu }}>Analyze <Icon name="chevd" size="xs" /></button>
  {#if menu}<Menu at={menuAt} minWidth={250} label="Analyze" items={menuItems} onclose={() => (menu = false)} />{/if}
</div>

{#if tool}
  <Modal title={toolTitle} width="min(760px, 94vw)" maxHeight="88vh" scroll onclose={close}>
    {#snippet badge()}{#if tool === 'drift'}<Hint>{glossary.drift}</Hint>{/if}{/snippet}
    {#if tool === 'matrix'}
      <p class="note">Runs the saved flow once for every combination you pick, one after the other, and shows a grid of passes and failures. Pick at least one thing to vary.</p>
      <CheckHeader envs={checkEnvs(byEnv, selectedEnv)} selected={selectedEnv} picked={byEnv.length > 0} {protectedEnvs} inputs={flowInputs} skip={vary === 'rows' ? columns : inputName ? [inputName] : []} bind:values bind:empty />
      <div class="group"><strong>Environments</strong>
        {#each choices.envs as e}<span class="opt"><Checkbox checked={byEnv.includes(e)} onchange={() => (byEnv = toggle(byEnv, e))}>{e}</Checkbox></span>{/each}
        {#if !choices.envs.length}<span class="muted">none yet</span>{/if}
      </div>
      <div class="group"><strong>Scenarios</strong> <span class="muted">laid over every step that names none</span>
        {#each choices.overlays as o}<span class="opt"><Checkbox checked={byOverlay.includes(o)} onchange={() => (byOverlay = toggle(byOverlay, o))}>{o}</Checkbox></span>{/each}
        {#if !choices.overlays.length}<span class="muted">this collection has none</span>{/if}
      </div>
      <!-- Before: "Run over data…" on a flow with no inputs opened this with no rows and no word about why. -->
      {#if noRows}<p class="note" role="note">Rows of data fill a flow’s inputs, and this flow has none. Turn on Edit, add one under Inputs in the flow’s settings, use it in a step as <code>{'{{inputs.name}}'}</code>, and save.</p>{/if}
      {#if choices.inputs.length}
        <div class="group"><strong>Vary</strong>
          <Segmented label="What varies" size="sm" items={[{ id: 'input', label: 'One input' }, { id: 'rows', label: 'Rows of inputs' }]} value={vary} onpick={(id) => { vary = id as 'input' | 'rows'; matrix = null }} />
          {#if vary === 'input'}
            <Select label="The input that varies" bind:value={inputName}><option value="">none</option>{#each choices.inputs as i}<option value={i}>{i}</option>{/each}</Select>
            {#if inputName}<input placeholder="values, separated by commas" bind:value={inputValues} spellcheck="false" />{/if}
          {/if}
        </div>
        {#if vary === 'rows'}
          <textarea class="rows" aria-label="Rows of data: the first line names the inputs" bind:value={data} rows="5" spellcheck="false"></textarea>
        {/if}
      {/if}
      <div class="actions">
        {#if busy}
          <MatrixRunning {node} oncancel={() => FlowService.CancelMatrix(node)} />
        {:else}
          <span class={note.over ? 'bad' : 'muted'} role={note.over ? 'alert' : undefined}>{vary === 'rows' && choices.inputs.length && !note.over ? rowsNote : note.text}</span>
        {/if}
        {#if vary === 'rows' && choices.inputs.length}<Button onclick={() => void openCSV()}>Open CSV…</Button>{/if}
        <Button variant="go" disabled={busy || (vary === 'rows' ? !rowCount : !dims.length) || note.over || needsValues} title={needsValues ? 'Give the required inputs a value, or send them empty' : ''} onclick={() => runMatrix()}>{busy ? 'Running…' : vary === 'rows' ? `Run ${rowCount} ${rowCount === 1 ? 'row' : 'rows'}` : 'Run'}</Button>
        <Button onclick={close}>Close</Button>
      </div>
      {#if matrix?.rows}<RowsResult {matrix} onopen={(id) => void openRun(id)} onrerun={(rows) => void runMatrix(rows)} />
      {:else if matrix}<MatrixResult {matrix} />
      {/if}

    {:else if tool === 'access'}
      <p class="note">Runs the flow as the <strong>owner</strong>, then tries its steps as every other identity, standing on what the owner made. A step another identity can reach is a broken access rule. An identity is a scenario that makes the request that user's (it sets the Authorization header, a cookie or an API key).</p>
      <CheckHeader envs={[selectedEnv]} selected={selectedEnv} {protectedEnvs} inputs={flowInputs} bind:values bind:empty />
      <div class="group"><strong>Owner</strong>
        <Select bind:value={owner}><option value="">choose…</option>{#each choices.overlays as o}<option value={o}>{o}</option>{/each}</Select>
      </div>
      <div class="group"><strong>Try as</strong>
        {#each choices.overlays.filter((o) => o !== owner) as o}<span class="opt"><Checkbox checked={others.includes(o)} onchange={() => (others = toggle(others, o))}>{o}</Checkbox></span>{/each}
        {#if !choices.overlays.length}<span class="muted">this collection has no scenarios: save a request edit as a scenario first</span>{/if}
      </div>
      <div class="group"><strong>Steps</strong> <span class="muted">none chosen: the ones that read what an earlier step made</span>
        {#each choices.steps as s}<span class="opt"><Checkbox checked={stepsChosen.includes(s)} onchange={() => (stepsChosen = toggle(stepsChosen, s))}>{s}</Checkbox></span>{/each}
      </div>
      <div class="actions">
        <Button variant="primary" disabled={busy || !owner || !others.length || needsValues} title={needsValues ? 'Give the required inputs a value, or send them empty' : ''} onclick={runAccess}>{busy ? 'Running…' : 'Check'}</Button>
        <Button onclick={close}>Close</Button>
      </div>
      {#if access}
        <table class="grid">
          <caption class="sr-only">Whether each step could be reached by another identity</caption>
          <thead><tr><th scope="col">step</th><th scope="col">{access.owner} (owner)</th>{#each access.steps[0]?.attempts ?? [] as a}<th scope="col">{a.identity}</th>{/each}</tr></thead>
          <tbody>
            {#each access.steps as s}
              <tr><th scope="row">{s.id}</th><td>{s.owner}</td>{#each s.attempts as a}{@const v = verdictText(a.verdict, a.status)}<td class={a.verdict} title={v.title}><Mark g="{v.mark} {v.text}" /></td>{/each}</tr>
            {/each}
          </tbody>
        </table>
        {#if access.checked}<p class="muted" role="status">{checkedText(access.checked, new Date())}{#if isStale(access.checked, new Date())}. This is old: the server or the flow may have changed since. Check again.{/if}</p>{/if}
        <p class={access.exposed ? 'bad' : 'ok'}><Status tone={access.exposed ? 'bad' : 'ok'} plain>{access.exposed ? 'Another identity reached what the owner made: the access rule is broken for the steps marked with a cross.' : 'No other identity reached what the owner made.'}</Status></p>
      {/if}

    {:else if tool === 'drift'}
      <p class="note">Runs the flow without learning and compares every response with the schema stored for it: fields the schema does not know (<strong>new</strong>), required fields that are gone (<strong>missing</strong>) and fields of another type (<strong>changed</strong>). The stored schemas are not touched until you press Accept on a request, so the next check measures against the same baseline.</p>
      <CheckHeader envs={[selectedEnv]} selected={selectedEnv} {protectedEnvs} inputs={flowInputs} bind:values bind:empty />
      <span class="opt"><Checkbox bind:checked={failNew}>A new field also fails the check (missing and changed always do)</Checkbox></span>
      <div class="actions">
        <Button variant="primary" disabled={busy || needsValues} title={needsValues ? 'Give the required inputs a value, or send them empty' : ''} onclick={runDrift}>{busy ? 'Running…' : 'Run and compare'}</Button>
        <Button onclick={close}>Close</Button>
      </div>
      {#if drift}
        <p class="muted">The run {drift.runStatus}.</p>
        {#each drift.requests as q}
          <div class="drift"><strong>{q.request}</strong> <span class="muted">version {q.version} · {q.status}</span>
            {#if q.accepted}<div class="ok"><Status tone="ok" plain>accepted: the stored schema matches this response now</Status></div>
            {:else if q.noSchema}<div class="muted">No schema is stored for this response yet: learn one from this response.</div>
            {:else if !q.differences.length}<div class="ok"><Status tone="ok" plain>no drift</Status></div>{/if}
            {#each q.differences as d}<div class="diff" class:fails={d.fails}><Status tone={d.fails ? 'bad' : 'warn'} plain><strong>{d.kind}</strong></Status> <code>{d.path}</code> <span class="muted">{d.detail ?? ''}</span></div>{/each}
            {#if canAccept(q)}<div class="rowact"><Button small disabled={busy} title="Bring the stored schema up to date with this response; nothing is run again" onclick={() => accept([q.request])}>{acceptLabel(q)}</Button></div>{/if}
          </div>
        {/each}
        {#if drift.failing}
          <p class="bad"><Status tone="bad" plain>This check fails.</Status></p>
        {:else if drift.incomplete}
          <p class="bad"><Status tone="warn" plain>This check is incomplete: the run did not pass, so not every response was compared.</Status></p>
        {:else}
          <p class="ok"><Status tone="ok" plain>This check passes.</Status></p>
        {/if}
        {#if settledNote(drift)}<p class="muted" role="status">{settledNote(drift)}</p>{/if}
        {#if drift.note}<p class="muted" role="status">{drift.note}</p>{/if}
        <div class="actions">
          {#if pending(drift).length > 1}<Button disabled={busy} title="Accept what the check saw for every request listed" onclick={() => accept([])}>Accept all ({pending(drift).length})</Button>{/if}
          <Button title="The command that runs this check from a script or CI" onclick={() => copyText(drift?.ci ?? '', 'the command')}>Copy the CI command</Button>
        </div>
        <code class="ci">{drift.ci}</code>
      {/if}

    {:else if tool === 'sequence'}
      {#if sequence}
        <p class="note">Flowi and one lifeline for each host it called, an arrow out and one back for each attempt with its status and time; a crossed or red arrow is a refusal or an error. Only host and path are drawn, never the query.</p>
        <Toggle checked={quiet} onchange={(on) => { quiet = on; draw() }}>Show steps that call nothing (delays, sets, assertions)</Toggle>
        <div class="diagram"><SequenceDiagram seq={sequence} /></div>
        <div class="actions">
          <Button onclick={copy}>{copied ? 'Copied' : 'Copy as Mermaid'}</Button>
          <Button onclick={close}>Close</Button>
        </div>
      {:else}
        <div class="actions"><Button onclick={close}>Close</Button></div>
      {/if}
    {/if}
    {#if error}<p class="bad">{error}</p>{/if}
  </Modal>
{/if}

<style>
  .tools { position: relative; }
  button { background: var(--raised); color: var(--text); border: 0; box-shadow: inset 0 0 0 1px var(--line); border-radius: var(--r-md); padding: 0 var(--sp-3); min-height: var(--ctl-h); font: inherit; font-weight: var(--fw-strong); }
  button:hover:not(:disabled) { background: var(--raised-3); }
  button:disabled { opacity: var(--op-disabled); }
  .primary { background: var(--send-fill); color: var(--on-send); border: 0; font-weight: var(--fw-strong); box-shadow: var(--send-edge), 0 4px 14px var(--send-glow); }
  .note, .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0; }
  .group { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) calc(var(--sp-3) + var(--sp-0-5)); font-size: var(--fs-sm); }
  .group > strong { min-width: 90px; }
  .opt { display: flex; align-items: center; gap: var(--sp-1); font-size: var(--fs-sm); }
  input:not([type]) { padding: var(--sp-1) var(--sp-2); }
  .actions { display: flex; align-items: center; justify-content: flex-end; gap: var(--sp-2); margin-top: var(--sp-1); }
  .actions .muted { margin-right: auto; }
  table.grid { border-collapse: collapse; font-size: var(--fs-sm); margin: var(--sp-1) 0; }
  table.grid th, table.grid td { border: 1px solid var(--line); padding: var(--sp-1) var(--sp-3); text-align: center; }
  table.grid th { color: var(--muted); font-weight: var(--fw-strong); }
  .passed, .denied { color: var(--ok); }
  .failed, .allowed, .bad { color: var(--fail-text); }
  .error, .unclear { color: var(--warn); }
  .cancelled { color: var(--muted); }
  .ok { color: var(--ok); margin: var(--sp-0-5) 0; }
  .rowact { margin-top: var(--sp-1); }
  .ci { display: block; margin-top: var(--sp-1); font: var(--fs-sm) var(--mono); color: var(--muted); overflow-wrap: anywhere; }
  .drift { border-bottom: 1px solid var(--line); padding: var(--sp-1) 0; font-size: var(--fs-sm); }
  .diff.fails { color: var(--fail-text); }
  .diff { padding-left: calc(var(--sp-3) + var(--sp-0-5)); }
  code { font: var(--fs-sm) var(--mono); }
  .diagram { overflow: auto; border: 1px solid var(--line); border-radius: var(--r-md); padding: var(--sp-1-5); background: var(--bg); }
  textarea.rows { box-sizing: border-box; width: 100%; font: var(--fs-sm) var(--mono); resize: vertical; }
</style>
