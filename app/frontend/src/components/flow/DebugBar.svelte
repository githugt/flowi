<script lang="ts">
  import Button from '../ui/Button.svelte'
  import Icon from '../display/Icon.svelte'
  import { isEnter } from '$lib/keys/enterkey'
  import { ui } from '$lib/app/ui.svelte'
  // The open flow's breakpoints, and while a debug session is paused, a bar to continue, step or stop it and to change
  // a variable the next part starts with. Breakpoints belong to the open flow, not to the file.
  import { FlowService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { FlowView } from '$lib/app/types'

  let { view }: { view: FlowView } = $props()
  const node = $derived(view.node)
  const debug = $derived(view.debug)
  let name = $state('')
  let text = $state('')
  let editing = $state<Record<string, string>>({})
  let editingOut = $state<Record<string, string>>({})
  let conds = $state<Record<string, string>>({})

  // A breakpoint pauses only when its condition is true; an empty one pauses every time. A condition that cannot be read
  // is refused with the reason.
  function setCondition(step: string, expr: string) {
    FlowService.SetBreakCondition(node, step, expr).then(() => delete conds[step], ui.fail)
  }

  // A finished step's output is read by the steps after the pause; a change here is what they read.
  function setOutput(step: string, key: string, value: string) {
    FlowService.SetDebugOutput(node, step, key, value)
    delete editingOut[`${step}.${key}`]
  }

  function setVar(n: string, value: string) {
    if (!n) return
    FlowService.SetDebugVar(node, n, value)
    delete editing[n]
    if (n === name) {
      name = ''
      text = ''
    }
  }
</script>

{#if debug.paused}
  <div class="bar" role="region" aria-label="Debugger">
    <div class="line">
      <strong>{debug.failed ? `Failed at ${debug.paused}` : `Paused before ${debug.paused}`}</strong>
      <!-- Inside a loop or a branch the step runs more than once, so the bar says which turn or lane this is. -->
      {#if debug.pausedAt}<code class="at" title="Which turn or lane of the step is waiting">{debug.pausedAt}</code>{/if}
      <Button
        small
        variant="go"
        onclick={() => FlowService.Continue(node)}
        title={debug.failed ? 'Run this step again, then on to the next breakpoint or the end' : 'Run to the next breakpoint, or to the end'}
      >{debug.failed ? 'Retry' : 'Continue'}</Button>
      <Button small onclick={() => FlowService.Step(node)} title={debug.failed ? 'Run this step again, then pause before the next' : 'Run this step, then pause before the next'}>{debug.failed ? 'Retry step' : 'Step'}</Button>
      <Button small onclick={() => FlowService.StopDebugging(node)}>Stop</Button>
      <span class="hint">
        {debug.failed ? 'Change a variable or a step\'s output to fix it, then retry.' : 'Change a variable or a step\'s output, then continue: the next steps start with it.'}
      </span>
    </div>
    {#if debug.note}
      <p class="note" role="status">{debug.note}</p>
    {/if}
    <div class="vars">
      {#each debug.vars as v (v.name)}
        <label class="var">
          <code>{v.name}</code>
          <input
            value={editing[v.name] ?? v.value}
            spellcheck="false"
            oninput={(e) => (editing[v.name] = e.currentTarget.value)}
            onkeydown={(e) => isEnter(e) && setVar(v.name, editing[v.name] ?? v.value)}
            onblur={() => editing[v.name] !== undefined && editing[v.name] !== v.value && setVar(v.name, editing[v.name])}
          />
        </label>
      {/each}
      <span class="var new">
        <input placeholder="new variable" bind:value={name} spellcheck="false" aria-label="Name of a new variable" />
        <input placeholder="value (7, true, text)" bind:value={text} spellcheck="false" aria-label="Its value" onkeydown={(e) => isEnter(e) && setVar(name, text)} />
        <Button small disabled={!name} onclick={() => setVar(name, text)}>Set</Button>
      </span>
    </div>
    {#if debug.outputs.length}
      <div class="vars" aria-label="Outputs of the finished steps">
        {#each debug.outputs as o (o.step)}
          {#each o.values as v (v.name)}
            {@const k = `${o.step}.${v.name}`}
            <label class="var">
              <code>{k}</code>
              <input
                value={editingOut[k] ?? v.value}
                spellcheck="false"
                aria-label={`Output ${v.name} of ${o.step}`}
                oninput={(e) => (editingOut[k] = e.currentTarget.value)}
                onkeydown={(e) => isEnter(e) && setOutput(o.step, v.name, editingOut[k] ?? v.value)}
                onblur={() => editingOut[k] !== undefined && editingOut[k] !== v.value && setOutput(o.step, v.name, editingOut[k])}
              />
            </label>
          {/each}
        {/each}
      </div>
    {/if}
  </div>
{:else if debug.breaks.length}
  <div class="strip" role="region" aria-label="Breakpoints">
    <span>{debug.breaks.length} breakpoint{debug.breaks.length > 1 ? 's' : ''}:</span>
    {#each debug.breaks as id (id)}
      <span class="stop">
        <button class="chip" title="Remove this breakpoint" onclick={() => FlowService.ToggleBreak(node, id).catch(ui.fail)}>{id} <Icon name="close" size="xs" /></button>
        <input
          class="cond"
          placeholder="only when… (vars.n > 2)"
          spellcheck="false"
          aria-label={`Pause before ${id} only when`}
          value={conds[id] ?? debug.conditions[id] ?? ''}
          oninput={(e) => (conds[id] = e.currentTarget.value)}
          onkeydown={(e) => isEnter(e) && setCondition(id, conds[id] ?? debug.conditions[id] ?? '')}
          onblur={() => conds[id] !== undefined && conds[id] !== (debug.conditions[id] ?? '') && setCondition(id, conds[id])}
        />
      </span>
    {/each}
    <span class="hint">Choose Debug in the Run menu to pause before each.</span>
  </div>
{/if}

<style>
  .bar { flex: none; display: flex; flex-direction: column; gap: var(--sp-1-5); padding: var(--sp-2) var(--sp-3); border-bottom: 1px solid var(--line); background: color-mix(in srgb, var(--warn) 9%, var(--panel)); }
  .line { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; }
  .vars { display: flex; flex-wrap: wrap; gap: var(--sp-1-5) var(--sp-3); align-items: center; }
  .var { display: flex; align-items: center; gap: var(--sp-1); font-size: var(--fs-sm); }
  .var input { width: 150px; padding: var(--sp-0-5) var(--sp-1-5); font: var(--fs-sm) var(--mono); }
  .var.new input { width: 130px; }
  .hint { color: var(--muted); font-size: var(--fs-sm); }
  .at { font: var(--fs-sm) var(--mono); color: var(--muted); }
  .note { margin: 0; color: var(--warn-text); font-size: var(--fs-sm); }
  .stop { display: inline-flex; align-items: center; gap: var(--sp-1); }
  .cond { width: 190px; padding: var(--sp-0-5) var(--sp-1-5); font: var(--fs-sm) var(--mono); }
  button { background: var(--raised); color: var(--text); border: 0; box-shadow: inset 0 0 0 1px var(--line); border-radius: var(--r-md); padding: 0 var(--sp-3); min-height: var(--ctl-h-sm); font: inherit; font-weight: var(--fw-strong); }
  button:disabled { opacity: var(--op-disabled); }
  button:hover:not(:disabled) { background: var(--raised-3); }
  .strip { flex: none; display: flex; align-items: center; gap: var(--sp-1-5); flex-wrap: wrap; padding: var(--sp-1) var(--sp-3); border-bottom: 1px solid var(--line); font-size: var(--fs-sm); color: var(--muted); }
  .chip { border-radius: var(--r-pill); padding: 0 var(--sp-2-5); font-size: var(--fs-sm); color: var(--fail-text); border-color: var(--fail); }
</style>
