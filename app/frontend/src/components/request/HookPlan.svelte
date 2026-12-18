<script lang="ts">
  // The Hooks section of a request: what will run when you send, in the order it runs, what each step does, and where it is written.
  // Steps of this request can be added to from here (a hook blueprint, saved at once) or edited in the hooks editor; those of a folder or
  // the collection are shown with the file they live in, because they can only be changed there. The response's Hooks tab is what
  // happened in a send, drawn from the same rows: a step that ran shows how it went here too. The engine's own step after the hooks
  // (schema learning) is here with its switch.
  import { onMount } from 'svelte'
  import { HooksService, RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import type { Choice } from '$lib/app/types'
  import Select from '../ui/Select.svelte'
  import { app } from '$lib/app/app.svelte'
  import type { RequestView } from '$lib/app/types'
  import { hookPlan, levelTip, levelWord, stepCount, type PlanStep } from '$lib/request/hookplan'
  import Icon from '../display/Icon.svelte'
  import Button from '../ui/Button.svelte'
  import IconButton from '../ui/IconButton.svelte'

  let { view }: { view: RequestView } = $props()

  const plan = $derived(hookPlan(view.pipeline))
  const hooks = $derived(stepCount(plan))
  const paused = $derived(plan.builtin?.state === 'not-run')
  // The number a step has in the order it runs: the hooks before the request, then those after it.
  // Hook blueprints the request can take, for "Add from a blueprint…".
  let blueprints = $state<Choice[]>([])
  let pick = $state('')
  onMount(() => {
    HooksService.Blueprints().then((b) => (blueprints = b)).catch(ui.fail)
  })

  async function addBlueprint(dropping = false) {
    const key = pick
    if (!key) return
    const r = (await HooksService.AddBlueprintNow(view.node, key, dropping).catch(ui.fail)) as string | void
    if (r === 'drops-comments') {
      ui.confirm('Save and drop comments', 'Adding it rewrites the request file in Flowi’s own format, which drops its comments.', () => { pick = key; void addBlueprint(true) })
      pick = ''
    } else if (r === 'editor-open') {
      ui.toast('The hooks editor is open for this request: add it there, or save and close it first.', 'info')
      pick = ''
    } else {
      if (r) ui.fail(new Error(r))
      pick = ''
    }
  }

  const startOf = $derived({ before: 0, message: plan.before.length, after: plan.before.length + plan.message.length })
</script>

{#snippet steps(list: PlanStep[], from: number)}
  <ol class="steps">
    {#each list as s, i (i)}
      <li class="step {s.state}" class:inherited={s.inherited}>
        <span class="n" aria-hidden="true">{from + i + 1}</span>
        <div class="what">
          <span class="name">{s.title}</span>{#if s.type}<code class="type">{s.type}</code>{/if}
          {#if s.summary}<code class="sum" title={s.summary}>{s.summary}</code>{/if}
          {#if s.inherited && s.source}<div class="note">From <code>{s.source}</code>: change it there.</div>{/if}
          {#if s.reason}<div class="err">{s.reason}</div>{/if}
        </div>
        {#if s.state === 'passed'}<span class="mark ok" role="img" aria-label="Passed in the last send"><Icon name="tick" size="sm" stroke={2.4} /></span>
        {:else if s.state === 'failed'}<span class="mark bad" role="img" aria-label="Failed in the last send"><Icon name="cross" size="sm" stroke={2.4} /></span>
        {:else if s.state === 'not-run'}<span class="mark" role="img" aria-label="Did not run in the last send"><Icon name="pause" size="xs" /></span>{/if}
        {#if s.level}<span class="lvl {s.level}" title={levelTip(s.level)}>{levelWord(s.level)}</span>{/if}
      </li>
    {/each}
  </ol>
{/snippet}

{#if hooks || blueprints.length}
  <div class="bar">
    {#if blueprints.length}
      <Select size="sm" label="Add a hook from a blueprint" bind:value={pick} onchange={() => void addBlueprint()}>
        <option value="">Add from a blueprint…</option>
        {#each blueprints as b (b.id)}<option value={b.id}>{b.label}</option>{/each}
      </Select>
    {/if}
    {#if hooks}<span class="edit"><Button small onclick={() => app.openHooks(view.node, view.name)}>Edit hooks…</Button></span>{/if}
  </div>
{/if}

<div class="plan">
  {#if plan.before.length}
    <section class="card" aria-label="Before the request">
      <h5>Before the request <span class="count">{plan.before.length}</span></h5>
      {@render steps(plan.before, startOf.before)}
    </section>
  {/if}

  {#if hooks && plan.request}
    <div class="send" title={plan.request.url}>
      <span class="sendmark" aria-hidden="true"><Icon name="send" size="sm" /></span>
      <span class="verb" style:color={`var(--v-${plan.request.method}, var(--accent))`}>{plan.request.method}</span>
      <span class="url">{plan.request.url || 'this request'}</span>
    </div>
  {/if}

  {#if plan.message.length}
    <section class="card" aria-label="On each message">
      <h5>On each message <span class="count">{plan.message.length}</span></h5>
      {@render steps(plan.message, startOf.message)}
    </section>
  {/if}

  {#if plan.after.length}
    <section class="card" aria-label="After the response">
      <h5>After the response <span class="count">{plan.after.length}</span></h5>
      {@render steps(plan.after, startOf.after)}
    </section>
  {/if}

  {#if plan.builtin}
    {@const b = plan.builtin}
    <section class="card" aria-label="Built in">
      <h5>Built in, last</h5>
      <ol class="steps">
        <li class="step {b.state}" class:paused>
          <span class="n" aria-hidden="true"><Icon name="schema" size="xs" /></span>
          <div class="what">
            <span class="name">{b.title}</span><span class="tag">built in</span>{#if paused}<span class="tag off">paused</span>{/if}
            <div class="note">{b.detail}</div>
            {#if b.reason}<div class="err" class:off={paused}>{b.reason}</div>{/if}
          </div>
          <IconButton icon={paused ? 'play' : 'pause'} size="sm" label={paused ? 'Turn on for this request' : 'Turn off for this request'} hint={paused ? 'Turn on for this request' : 'Turn off for this request'} onclick={() => RequestService.SetSchemasInfer(view.node, paused)} />
        </li>
      </ol>
    </section>
  {/if}
</div>

<style>
  .bar { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1-5) var(--sp-2); margin-bottom: var(--sp-2-5); }
  .edit { margin-left: auto; }
  .plan { display: flex; flex-direction: column; gap: var(--sp-2); }
  .card { border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--panel); overflow: hidden; }
  h5 { margin: 0; display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-2-5); font-size: var(--fs-sm); font-weight: var(--fw-strong); color: var(--muted); border-bottom: 1px solid var(--line); }
  .count { font-weight: var(--fw-normal); padding: 0 var(--sp-2); border-radius: var(--r-pill); background: color-mix(in srgb, var(--text) 7%, transparent); }
  .steps { list-style: none; margin: 0; padding: var(--sp-1) 0; }
  .step { display: flex; align-items: flex-start; gap: var(--sp-2-5); padding: var(--sp-1-5) var(--sp-2-5); font-size: var(--fs-sm); }
  .n { flex: none; display: grid; place-items: center; width: 20px; height: 20px; border-radius: 50%; border: 1px solid var(--line-strong); color: var(--muted); font-size: var(--fs-sm); font-variant-numeric: tabular-nums; }
  .what { flex: 1; min-width: 0; display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-1) var(--sp-2); }
  .name { font-weight: var(--fw-strong); overflow-wrap: anywhere; }
  .type { font: var(--fs-sm) var(--mono); color: var(--muted); }
  .note { flex-basis: 100%; color: var(--muted); }
  .err { flex-basis: 100%; color: var(--fail-text); }
  .err.off { color: var(--muted); }
  .mark { flex: none; display: grid; place-items: center; width: 20px; height: 20px; border-radius: 50%; color: var(--muted); }
  .mark.ok { color: var(--on-accent); background: var(--ok); }
  .mark.bad { color: var(--on-accent); background: var(--fail); }
  .lvl { flex: none; align-self: center; font-size: var(--fs-sm); padding: 0 var(--sp-2); border-radius: var(--r-pill); color: var(--muted); background: color-mix(in srgb, var(--muted) 14%, transparent); white-space: nowrap; }
  .lvl.request, .lvl.version { color: var(--accent); background: var(--tint-accent); }
  .tag { font-size: var(--fs-sm); color: var(--muted); border: 1px solid var(--line); border-radius: var(--r-pill); padding: 0 var(--sp-1-5); }
  .tag.off { color: var(--warn); border-color: color-mix(in srgb, var(--warn) 50%, var(--line)); }
  .step.paused .n, .step.inherited .n { border-style: dashed; }
  .sum { flex-basis: 100%; font: var(--fs-sm) var(--mono); color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  /* The request between its two cards: where the send happens. */
  .send { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-2-5); border: 1px dashed var(--line-strong); border-radius: var(--r-lg); font-size: var(--fs-sm); min-width: 0; }
  .sendmark { flex: none; display: grid; place-items: center; color: var(--muted); }
  .verb { flex: none; font: var(--fs-sm) var(--mono); font-weight: var(--fw-bold); }
  .url { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: var(--fs-sm) var(--mono); color: var(--muted); }
</style>
