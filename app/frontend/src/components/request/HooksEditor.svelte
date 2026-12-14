<script lang="ts">
  import { plural } from '$lib/format/plural'
  import { isLetter } from '$lib/keys/keymatch'
  import Button from '../ui/Button.svelte'
  // A request's own hooks: pre and post steps, and for message requests a step run for each message, each a small flow canvas.
  import { HooksService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import type { HooksView } from '$lib/app/types'
  import FlowEditor from '../flow/FlowEditor.svelte'
  import Select from '../ui/Select.svelte'

  let { view }: { view: HooksView } = $props()
  let problem = $state('')
  let blueprint = $state('')

  async function save(dropping = false) {
    problem = ''
    const r = (dropping ? await HooksService.SaveDroppingComments(view.request) : await HooksService.Save(view.request)) as string
    if (r === 'drops-comments') {
      ui.confirm('Save and drop comments', 'Saving rewrites the request file in Flowi’s own format, which drops its comments.', () => save(true))
    } else {
      problem = r
    }
  }

  async function exit() {
    if (view.dirty) {
      ui.confirm('Discard hook edits', 'Close the hook editor and lose the edits you have not saved?', () => app.close('hooks:' + view.request))
    } else {
      app.close('hooks:' + view.request)
    }
  }

  function onkeydown(e: KeyboardEvent) {
    if ((e.metaKey || e.ctrlKey) && isLetter(e, 's')) {
      e.preventDefault()
      save()
    }
  }
</script>

<svelte:window {onkeydown} />

<div class="hooks">
  <header>
    <strong>Hooks</strong>
    {#if view.dirty}<span class="dirty">unsaved</span>{/if}
    <span class="spacer"></span>
    {#if view.blueprints.length}
      <Select tone="raised" bind:value={blueprint} onchange={() => { if (blueprint) HooksService.AddBlueprint(view.request, blueprint); blueprint = '' }}>
        <option value="">Add from a blueprint…</option>
        {#each view.blueprints as b}<option value={b.id}>{b.label}</option>{/each}
      </Select>
    {/if}
    <Button onclick={exit}>Back to request</Button>
    <Button variant="primary" disabled={!view.dirty} onclick={() => save()}>Save</Button>
  </header>
  {#if problem}<p class="err">{problem}</p>{/if}
  <div class="phases">
    {#each [[view.pre, 'Before sending', view.othersPre], [view.post, 'After the response', view.othersPost], ...(view.showMessage ? [[view.message, 'For each message received', view.othersMessage]] : [])] as [row, title, others]}
      <section>
        <h4>{title}{#if others}<span class="muted"> · {plural(Number(others), 'more step')} from the folder and collection run too</span>{/if}</h4>
        <div class="canvas">{#if app.flows[row as string]}<FlowEditor view={app.flows[row as string]} embedded />{/if}</div>
      </section>
    {/each}
  </div>
</div>

<style>
  .hooks { position: absolute; inset: 0; display: flex; flex-direction: column; }
  header { height: var(--head-h); flex: none; display: flex; align-items: center; gap: var(--sp-2); padding: 0 var(--sp-3); border-bottom: 1px solid var(--line); }
  .dirty { color: var(--accent); font-size: var(--fs-sm); }
  .err { margin: 0; padding: var(--sp-1-5) var(--sp-3); color: var(--fail-text); }
  .phases { flex: 1; min-height: 0; display: grid; grid-auto-rows: 1fr; }
  section { display: flex; flex-direction: column; min-height: 0; border-bottom: 1px solid var(--line); }
  h4 { margin: 0; padding: var(--sp-1-5) var(--sp-3); font-size: var(--fs-sm); }
  .muted { color: var(--muted); font-weight: var(--fw-normal); }
  .canvas { flex: 1; min-height: 0; position: relative; }
</style>
