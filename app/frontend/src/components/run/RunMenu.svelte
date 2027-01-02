<script lang="ts">
  import { onMount } from 'svelte'
  import { emit, on } from '$lib/app/bus'
  import Checkbox from '../ui/Checkbox.svelte'
  import Menu, { type MenuItem } from '../ui/Menu.svelte'
  import { anchorAt, type MenuAt } from '$lib/menu/menuanchor'
  import Modal from '../ui/Modal.svelte'
  import Button from '../ui/Button.svelte'
  import { errorText } from '$lib/app/errors'
  import { FlowService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { FlowView } from '$lib/app/types'
  import Icon from '../display/Icon.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { firstFailed } from '$lib/flow/retry'
  import { app } from '$lib/app/app.svelte'
  import { runNeedsConfirm, writesQuestion, writesUnknownQuestion } from '$lib/request/protect'
  import { inputsToSend, lastInputs, missingInputs, rememberedFor, rememberInputs, requiredKeys } from '$lib/run/runinputs'
  import { runCommand } from '$lib/ui/cliline'
  import { copy } from '$lib/ui/clip'
  import { codeEdits } from '$lib/flow/codeedits.svelte'

  /** A part run with variables changed: the step it runs from, and each variable's name with the text it holds for the run. */
  type PartEdit = { step: string; vars: Record<string, string>; /** The saved run the steps left out are read from. */ run?: string }

  // `disabled` is set while a saved run is drawn on the canvas: it is a record, so there is nothing to run until the
  // canvas is back to the live state.
  let { view, disabled = false }: { view: FlowView; disabled?: boolean } = $props()
  const node = $derived(view.node)
  let open = $state(false)
  let menuAt = $state<MenuAt>({ x: 0, y: 0 })
  let asking = $state<null | { scope: string; edits?: PartEdit }>(null)
  let values = $state<Record<string, string>>({})
  // Inputs sent as the empty text on purpose.
  let empty = $state<string[]>([])
  let error = $state('')
  let cancelling = $state(false)
  $effect(() => {
    if (!view.run.running) cancelling = false
  })

  // After a failure, one click runs again from the step that failed.
  const failed = $derived(firstFailed(view.run.statuses, view.diagram.units.flatMap((u) => u.nodes)))
  async function retry() {
    if (view.selected !== failed) await FlowService.Select(node, failed)
    await launch('from', false)
  }

  // Run asked from elsewhere (the Home journal's "Run again"): only the editor that is showing runs, and through the
  // same questions as the button.
  onMount(() =>
    on('run', () => {
      if (app.active === node && !view.run.running && !disabled) void launch('all', false)
    }),
  )

  /** Runs a part of the flow around step (the card's menu): it becomes the selected step first. */
  export async function runPart(step: string, scope: 'only' | 'until' | 'from') {
    if (view.run.running) return
    if (view.selected !== step) await FlowService.Select(node, step)
    await launch(scope, false)
  }

  /**
   * Runs from step with some variables changed (name → the text it holds for this run), as the run inspector's "Edit and
   * re-run" does. It goes through the same questions as any run (a protected environment, missing results, the
   * environment's needs), and the edits are carried with it, so a question that is declined drops them. `from` is a saved
   * run to read the earlier steps and the variables from instead of this window's last run.
   */
  export async function runPartEdited(step: string, vars: Record<string, string>, from?: string) {
    if (view.run.running) return
    if (view.selected !== step) await FlowService.Select(node, step)
    await launch('from', false, { step, vars, run: from })
  }

  const inputs = $derived(view.form.flow.inputs)
  const required = $derived(requiredKeys(inputs))
  // The dialog marks the inputs that must be given, and Run waits until each has a value or is marked empty.
  // Before: a blank required input was dropped, the run was refused, and a small red line appeared beside the button.
  const missing = $derived(missingInputs(required, values, empty))

  // Run asks only when an input has to be given and nothing was given for it before: the values last typed for this
  // flow are used again, and "Run with inputs…" always opens the dialog to change them.
  async function launch(scope: string, force: boolean, edits?: PartEdit) {
    open = false
    error = ''
    // Code typed in the Code view runs only once applied; with problems in it the run does not start on the old flow.
    // Before: Run ran the flow as it was before the typing.
    if (!(await codeEdits.settle(node))) return ui.toast('Fix the problems in the code first: Run would otherwise run the flow as it was before you typed.')
    const kept = lastInputs(node, inputs.map((i) => i.key))
    const again = rememberedFor(required, kept)
    if (inputs.length && (force || missingInputs(required, again.values, again.empty).length)) {
      values = { ...kept.values }
      empty = kept.empty
      asking = { scope, edits }
      return
    }
    await go(scope, inputsToSend(again.values, again.empty), edits)
  }

  // Skipped steps whose values a later step needs are listed before the run starts, not found out halfway.
  async function go(scope: string, given: Record<string, string>, edits?: PartEdit) {
    const env = app.tree?.selected ?? ''
    if (runNeedsConfirm(env, app.tree?.protected ?? [])) {
      // Asks only when the flow changes data, and names the steps; when that cannot be read it asks as before.
      let text = ''
      try {
        const lines = (await FlowService.Writes(node)) ?? []
        if (lines.length) text = writesQuestion(env, lines)
      } catch {
        text = writesUnknownQuestion(env)
      }
      if (text) {
        ui.confirm(`Run in ${env}?`, text, () => go2(scope, given, edits), 'Run')
        return
      }
    }
    await go2(scope, given, edits)
  }
  async function go2(scope: string, given: Record<string, string>, edits?: PartEdit) {
    const broken = view.skips.problems.filter((p) => p.required)
    if (broken.length) {
      ui.confirm('Run with skipped steps?', broken.map((p) => p.text).join('\n\n'), () => start(scope, given, edits), 'Run anyway')
      return
    }
    await partCheck(scope, given, edits)
  }

  // A part run reads the other steps' results from the last run: what it would read that nothing has made is listed
  // first. A failed check never stops the run.
  // Before: a step run alone in a flow that had not run failed halfway with a template error.
  async function partCheck(scope: string, given: Record<string, string>, edits?: PartEdit) {
    // A saved run gives the results itself, so what this window has made says nothing about what the re-run reads.
    if (!edits?.run && (scope === 'only' || scope === 'until' || scope === 'from')) {
      let lines: string[] = []
      try {
        lines = (await FlowService.PartProblems(node, scope)) ?? []
      } catch {
        // the run itself reports what is wrong
      }
      if (lines.length) {
        ui.confirm('Some results are missing', lines.join('\n\n'), () => preflight(scope, given, edits), 'Run anyway')
        return
      }
    }
    await preflight(scope, given, edits)
  }

  // What the environment lacks is listed before the first request goes out, not found out halfway. A failed check
  // never stops the run: it is a warning only.
  async function preflight(scope: string, given: Record<string, string>, edits?: PartEdit) {
    let lines: string[] = []
    try {
      lines = (await FlowService.Preflight(node)) ?? []
    } catch {
      // the run itself reports what is wrong
    }
    if (lines.length) {
      ui.confirm('The environment may be missing something', lines.join('\n'), () => start(scope, given, edits), 'Run anyway')
      return
    }
    await start(scope, given, edits)
  }

  async function start(scope: string, filled: Record<string, string>, edits?: PartEdit) {
    try {
      if (scope === 'all') await FlowService.Run(node, filled)
      else if (scope === 'debug') await FlowService.Debug(node, filled)
      else {
        // Which saved run the steps left out are read from, when this window has no results of its own.
        const note = edits?.run ? '' : await FlowService.PartSeedNote(node, scope).catch(() => '')
        if (edits?.run) await FlowService.RunPartEditedFrom(node, edits.run, edits.step, filled, edits.vars)
        else await (edits ? FlowService.RunPartEdited(node, edits.step, scope, filled, edits.vars) : FlowService.RunPart(node, scope, filled))
        if (note) ui.toast(note)
      }
    } catch (e) {
      error = errorText(e)
    }
  }

  async function submit() {
    if (missing.length) return // Enter in a box must not get past the disabled button
    const { scope, edits } = asking!
    asking = null
    rememberInputs(node, values, empty)
    await go(scope, inputsToSend(values, empty), edits)
  }

  /** Puts the cursor in the first box when the dialog opens. */
  function focusFirst(el: HTMLInputElement, first: boolean) {
    if (first) queueMicrotask(() => el.focus())
  }

  // The command line that does what Run does: the saved flow, the selected environment, the inputs last given and the
  // last run's seed. A command line runs the file as saved, so unsaved edits are said not to be in it.
  function copyCommand() {
    open = false
    const kept = lastInputs(node, inputs.map((i) => i.key))
    const line = runCommand({ path: view.path, collection: view.collection, env: app.tree?.selected ?? '', inputs: inputsToSend(kept.values, kept.empty), seed: view.run.seed ?? '' })
    void copy(line, view.dirty ? 'the flowi command (it runs the saved flow, not your unsaved edits)' : 'the flowi command')
  }

  function runInCi() {
    open = false
    app.onMenu('run-in-ci')
  }

  // The other ways to run this flow. Before: they were behind Analyze or a right-click, and people did not find them.
  // They run the file on disk, so they wait for a save.
  const unsaved = $derived(view.dirty ? 'Save the flow first: this runs the saved file' : '')
  const otherWays = $derived([
    { label: 'Run over data…', title: unsaved || 'One run for each row of inputs', run: () => emit('run-over-data') },
    { label: 'Load test…', title: unsaved || 'Many runs at once, against a target', run: () => void app.openRunner(node, 'load') },
    { label: 'Run on a schedule…', title: unsaved || 'Every hour, day or week', run: () => void app.openRunner(node, 'schedule') },
  ])

  // What the menu offers besides ways to run, below the line.
  const tools = $derived([
    { label: 'Run in CI…', title: 'The command, a JUnit report, a GitHub Actions or GitLab CI job and the secrets it needs', disabled: !view.path, run: runInCi },
    { label: 'Copy as flowi command', title: 'The flowi run command for this flow, environment and inputs', disabled: !view.path, run: copyCommand },
    { label: 'Clear results', title: '', disabled: false, run: () => { open = false; FlowService.ClearResults(node) } },
  ])

  const choices: [string, string, boolean][] = [
    ['Run', 'all', false],
    ['Run with inputs…', 'all', true],
    ['Run only the selected step', 'only', false],
    ['Run until the selected step', 'until', false],
    ['Run from the selected step', 'from', false],
    ['Debug: pause at breakpoints', 'debug', false],
  ]
  const menuItems = $derived<MenuItem[]>([
    ...choices.map(([label, scope, force]) => ({ label, onselect: () => launch(scope, force), disabled: (scope === 'only' || scope === 'until' || scope === 'from') && !view.selected })),
    ...otherWays.map((w, i) => ({ label: w.label, title: w.title, disabled: !!unsaved || !view.path, onselect: () => { open = false; w.run() }, separated: i === 0 })),
    ...tools.map((t, i) => ({ label: t.label, title: t.title, disabled: t.disabled, onselect: t.run, separated: i === 0 })),
  ])
</script>

<div class="run">
  {#if view.run.running}
    <!-- Before: Cancel looked the same until the engine's grace period ended, so the click seemed to do nothing. -->
    <Button variant="primary" disabled={cancelling} onclick={() => { cancelling = true; FlowService.Cancel(node) }}>{cancelling ? 'Cancelling…' : 'Cancel'}</Button>
  {:else}
    {#if failed && !disabled}<button class="retry key" title={`Run again from ${failed}, the step that failed`} onclick={retry}>Retry from {failed}</button>{/if}
    <button class="primary main key key-send" {disabled} title={disabled ? 'A saved run is shown: go back to live to run' : undefined} onclick={() => launch('all', false)}>Run</button>
    <button class="more key key-send" {disabled} aria-label="More ways to run" aria-haspopup="menu" aria-expanded={open} onclick={(e) => { menuAt = anchorAt(e.currentTarget.getBoundingClientRect(), { end: true }); open = !open }}><Icon name="chevd" size="sm" /></button>
  {/if}
  {#if open}<Menu at={menuAt} minWidth={230} label="More ways to run" items={menuItems} onclose={() => (open = false)} />{/if}
</div>
{#if error}<span class="err">{error}</span>{/if}

{#if asking}
  <Modal title="Run flow" width={360} onclose={() => (asking = null)} onsubmit={() => submit()}>
      {#each inputs as i (i.key)}
        <div class="inrow">
          <label for={`in-${i.key}`}>{i.key}{#if required.includes(i.key)}{' '}<span class="req" class:todo={missing.includes(i.key)}>required</span>{/if}</label>
          <input id={`in-${i.key}`} placeholder={i.value} aria-required={required.includes(i.key)} aria-invalid={missing.includes(i.key)} bind:value={values[i.key]} disabled={empty.includes(i.key)} spellcheck="false" use:focusFirst={i.key === inputs[0]?.key} />
          <div class="emptybox" title="Send this input as the empty text, not its default">
            <Checkbox checked={empty.includes(i.key)} onchange={(v) => (empty = v ? [...empty, i.key] : empty.filter((k) => k !== i.key))}>∅ send empty</Checkbox>
          </div>
        </div>
      {/each}
    {#snippet actions()}
      <Button type="button" onclick={() => (asking = null)}>Cancel</Button>
      <Button variant="primary" type="submit" disabled={missing.length > 0} title={missing.length ? `Give ${missing.join(', ')} a value, or send it empty` : ''}>Run</Button>
    {/snippet}
  </Modal>
{/if}

<style>
  .run { position: relative; display: flex; gap: 0; }
  .retry { margin-right: var(--sp-2); border-color: color-mix(in srgb, var(--fail) 55%, var(--line)); }
  button {
    background: transparent;
    color: var(--text);
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    padding: var(--sp-1) var(--sp-3);
    font: inherit;
  }
  button:hover:not(:disabled) { background: var(--raised-3); }
  button:disabled { opacity: var(--op-disabled); }
  /* the same strong blue as a request's Send, not the paler accent */
  .primary { background: var(--send-fill); color: var(--on-send); border: 0; font-weight: var(--fw-strong); box-shadow: var(--send-edge), 0 2px 6px var(--send-glow); }
  /* One joined pair, the same size and glow as a request's Send. */
  .run button { min-height: var(--ctl-h); padding: 0 var(--sp-3); border: 0; }
  .run .primary { border-radius: var(--r-md) 0 0 var(--r-md); }
  .run .primary:only-child { border-radius: var(--r-md); }
  .run .more { display: inline-flex; align-items: center; justify-content: center; padding: 0 var(--sp-2); border-radius: 0 var(--r-md) var(--r-md) 0; background: var(--send-fill); color: var(--on-send); box-shadow: var(--send-edge), 0 2px 6px var(--send-glow); border-left: 1px solid var(--shade); }
  .run .more:hover:not(:disabled) { background: var(--send-fill); }
  .err { color: var(--fail-text); font-size: var(--fs-sm); }
  .inrow { display: flex; flex-direction: column; gap: var(--sp-1); }
  .emptybox { display: flex; align-items: center; gap: var(--sp-1); }
  .inrow label { display: flex; align-items: baseline; gap: var(--sp-1-5); color: var(--muted); font-size: var(--fs-sm); }
  .req { font-size: var(--fs-sm); color: var(--muted); }
  .req.todo { color: var(--fail-text); }
  .inrow input {
    background: var(--bg);
    color: var(--text);
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    padding: var(--sp-1-5) var(--sp-2);
    font: inherit;
    -webkit-user-select: text;
    user-select: text;
  }
</style>
