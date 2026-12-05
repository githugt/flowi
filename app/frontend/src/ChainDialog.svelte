<script lang="ts">
  import { onMount, untrack } from 'svelte'
  import Modal from './Modal.svelte'
  import Button from './Button.svelte'
  import Checkbox from './Checkbox.svelte'
  import Code from './Code.svelte'
  import IconButton from './IconButton.svelte'
  import Select from './Select.svelte'
  import Status from './Status.svelte'
  import Tabs from './Tabs.svelte'
  import TextInput from './TextInput.svelte'
  import Verb from './Verb.svelte'
  // "Build a flow that reaches this request": Flowi walks back the links it already infers (the Schemas tab: which earlier
  // response can supply each value the request needs), shows the chain with a source to choose for every value, the flow
  // as it would be written, and what the steps do to the server. Create writes a normal flow file and opens it.
  // Go works the chain out (collection_chain.go) and answers again with each choice; nothing is decided here.
  import { CollectionService } from '../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { errorText } from './lib/errors'
  import { onEvent } from './lib/events'
  import { plural } from './lib/plural'
  import { type ChainChoices, type ChainInput, type ChainPick, type ChainPlan, type ChainStep, type ChainTry, type ChainTryProgress, type ChainTryStep, canCleanUp, canCreate, canTry, chainSummary, cleanupText, goalChoices, inputChip, millisText, optionLabel, optionValue, pickId, pickOf, progressStep, relatedLede, relatedRole, tryKey, tryStatusText, tryTone, trySignature, tryValueText, wireParts, writesNote } from './lib/chain'
  import { app } from './lib/app.svelte'
  import { runNeedsConfirm, writesQuestion, writesUnknownQuestion } from './lib/protect'
  import { ui } from './lib/ui.svelte'

  // `request` is "" when the builder is opened without a request in mind (the command palette, a collection's menu): the
  // person picks the request to reach in the dialog, and the chain, and what is named like it, follow.
  let { ask }: { ask: { collection: string; request: string; label: string } } = $props()
  let goal = $state(untrack(() => ask.request))
  const goalLabel = $derived(goalChoices(app.tree?.roots ?? [], ask.collection).find((g) => g.id === goal)?.label ?? (goal === ask.request ? ask.label : ''))

  let plan = $state<ChainPlan | null>(null)
  let picks = $state<Record<string, ChainPick>>({})
  let cleanups = $state<string[]>([])
  let extras = $state<string[]>([])
  let defaults = $state<Record<string, string>>({})
  let name = $state('')
  let tab = $state('flow')
  let failed = $state('')
  let creating = $state(false)
  let latest = 0

  const choices = (): ChainChoices => ({ picks: Object.values($state.snapshot(picks)), cleanups: $state.snapshot(cleanups), extras: $state.snapshot(extras), inputs: $state.snapshot(defaults), name })

  // Asked again after every choice. An answer that arrives after a newer ask is dropped, so a slow one cannot undo a choice.
  async function refresh() {
    const mine = ++latest
    if (!goal) return
    try {
      const p = (await CollectionService.PlanChain(ask.collection, goal, choices())) as unknown as ChainPlan
      if (mine !== latest) return
      plan = p
      failed = ''
      if (!name) name = p.name
      for (const fi of p.chain.flowInputs) if (!(fi.name in defaults)) defaults[fi.name] = fi.default
    } catch (e) {
      if (mine === latest) failed = errorText(e)
    }
  }
  onMount(() => void refresh())

  function choose(step: ChainStep, input: ChainInput, key: string) {
    const id = pickId(step.request, input.name)
    const pick = key ? pickOf(step.request, input, key, picks[id]?.value ?? '') : null
    if (pick) picks[id] = pick
    else delete picks[id]
    void refresh()
  }
  // A new goal starts over: what was chosen was chosen for another request.
  function pickGoal(id: string) {
    goal = id
    picks = {}
    cleanups = []
    extras = []
    defaults = {}
    name = ''
    plan = null
    tried = null
    void refresh()
  }
  function toggleExtra(request: string, on: boolean) {
    extras = on ? [...extras, request] : extras.filter((r) => r !== request)
    void refresh()
  }
  function toggleCleanup(request: string, on: boolean) {
    cleanups = on ? [...cleanups, request] : cleanups.filter((r) => r !== request)
    void refresh()
  }
  async function create() {
    if (!canCreate(plan) || creating) return
    creating = true
    try {
      await CollectionService.CreateChain(ask.collection, goal, choices())
      ui.chain = null
    } catch (e) {
      failed = errorText(e)
    } finally {
      creating = false
    }
  }

  // Try on an environment: the draft chain is sent for real before anything is written (Go: TryChain). The answer is for
  // the choices it was asked with; a change to any of them makes it stale, and it is dropped rather than shown against a
  // chain it did not run. Values are only in the answer, never in the progress events.
  let tryEnv = $state(app.tree?.selected ?? '')
  let trying = $state(false)
  let cancelling = $state(false)
  let tryFailed = $state('')
  let tried = $state<{ answer: ChainTry; sig: string } | null>(null)
  let live = $state<Record<string, ChainTryProgress>>({})
  const key = $derived(tryKey(ask.collection, goal))
  // The signature of the choices as they stand (the flow's name is not one: it does not change what runs).
  const sig = $derived(trySignature({ picks: Object.values($state.snapshot(picks)), cleanups: $state.snapshot(cleanups), extras: $state.snapshot(extras), inputs: $state.snapshot(defaults), name: '' }))
  const answer = $derived(tried && tried.sig === sig ? tried.answer : null)
  const outdated = $derived(!!tried && !answer && !trying)

  onMount(() => {
    const stop = onEvent('chaintry', (d: ChainTryProgress) => {
      if (d?.key === key) live[d.id] = d
    })
    return () => {
      stop()
      if (trying) void CollectionService.CancelTryChain(ask.collection, goal) // closing the dialog stops a try in flight
    }
  })

  // Asks first in a protected environment when a step changes data, with the lines the run question lists.
  async function tryIt() {
    if (!canTry(plan) || trying) return
    if (runNeedsConfirm(tryEnv, app.tree?.protected ?? [])) {
      let text = ''
      try {
        const lines = (await CollectionService.TryChainWrites(ask.collection, goal, choices())) ?? []
        if (lines.length) text = writesQuestion(tryEnv, lines)
      } catch {
        text = writesUnknownQuestion(tryEnv)
      }
      if (text) {
        ui.confirm(`Try on ${tryEnv}?`, text, () => void runTry(true), 'Try it')
        return
      }
    }
    await runTry(false)
  }
  async function runTry(confirmed: boolean) {
    trying = true
    cancelling = false
    tryFailed = ''
    tried = null
    live = {}
    const asked = sig
    try {
      const a = (await CollectionService.TryChain(ask.collection, goal, choices(), tryEnv, confirmed)) as unknown as ChainTry
      tried = { answer: a, sig: asked }
    } catch (e) {
      tryFailed = errorText(e)
    } finally {
      trying = false
      live = {}
    }
  }
  // The run stopped before its cleanup step, with data written: runs only the cleanup steps, with what the steps that went
  // through made (Go keeps that; nothing of it comes here). Asks first in a protected environment, naming the cleanup's writes.
  let cleaning = $state(false)
  async function cleanUp() {
    if (!answer || cleaning || trying) return
    const env = answer.environment || tryEnv
    if (runNeedsConfirm(env, app.tree?.protected ?? [])) {
      let text = ''
      try {
        const lines = (await CollectionService.TryChainCleanupWrites(ask.collection, goal, choices())) ?? []
        if (lines.length) text = writesQuestion(env, lines)
      } catch {
        text = writesUnknownQuestion(env)
      }
      if (text) {
        ui.confirm(`Run the cleanup on ${env}?`, text, () => void runCleanUp(env, true), 'Run cleanup')
        return
      }
    }
    await runCleanUp(env, false)
  }
  async function runCleanUp(env: string, confirmed: boolean) {
    cleaning = true
    tryFailed = ''
    const asked = sig
    try {
      const a = (await CollectionService.RunChainCleanup(ask.collection, goal, choices(), env, confirmed)) as unknown as ChainTry
      tried = { answer: a, sig: asked }
    } catch (e) {
      tryFailed = errorText(e)
    } finally {
      cleaning = false
    }
  }
  function cancelTry() {
    cancelling = true
    void CollectionService.CancelTryChain(ask.collection, goal)
  }
  // What a step shows of the try: the answer once it is in, the progress events while it runs.
  const resultOf = (id: string): ChainTryStep | undefined => answer?.steps.find((s) => s.id === id) ?? (trying && live[id] ? progressStep(live[id]) : undefined)

  const steps = $derived(plan?.chain.steps ?? [])
  const note = $derived(plan ? writesNote(plan.chain, plan.environment) : '')
  const stepOf = (id: string) => steps.find((s) => s.id === id)
  const goalName = $derived(steps.find((s) => s.goal)?.name ?? goalLabel)
  const goals = $derived(goalChoices(app.tree?.roots ?? [], ask.collection))
  const wires = (s: ChainStep) => s.inputs.filter((i) => i.chosen.kind === 'step')
</script>

<Modal title={goalLabel ? `Build a flow that reaches ${goalLabel}` : 'Build a flow that reaches a request'} width="min(1180px, 100%)" height="min(720px, calc(100vh - 80px))" maxHeight="calc(100vh - 80px)" bare frame onclose={() => (ui.chain = null)} onsubmit={() => void create()}>
  <header class="head">
    <h2>Build a flow to reach</h2>
    <label class="goalpick">
      <Select label="Request to reach" value={goal} onchange={(e) => pickGoal(e.currentTarget.value)}>
        {#if !goal}<option value="">Choose a request…</option>{/if}
        {#each goals as g (g.id)}<option value={g.id}>{g.method ? `${g.method} ` : ''}{g.label}{g.where ? ` · ${g.where}` : ''}</option>{/each}
      </Select>
    </label>
    {#if plan}<span title={plan.environment ? `Runs only ever go to ${plan.environment}` : 'No environment is selected'}><Status tone={plan.environment ? 'info' : 'warn'}>{plan.environment || 'no environment'}</Status></span>{/if}
    <span class="sp"></span>
    <IconButton icon="close" label="Close" onclick={() => (ui.chain = null)} />
  </header>
  <div class="cols">
    <div class="left">
      <p class="lede">Flowi follows each value the request needs back to the request that returns it, using the links on the Schemas tab, and suggests requests named like it that may need to run first. Change a choice and the chain is worked out again.</p>
      {#if failed}<p class="alert fail" role="alert">{failed}</p>{/if}
      {#if plan}
        {#each plan.chain.notes as n (n)}<p class="alert info" role="note">{n}</p>{/each}
        {#each steps as s, n (s.request)}
          {@const r = resultOf(s.id)}
          <section class="step" class:goal={s.goal} aria-label={`Step ${n + 1}: ${s.name}`}>
            <header class="sh">
              <span class="num">{n + 1}</span><Verb verb={s.method || 'GET'} compact />
              <b class="nm">{s.name}</b><span class="path">{s.request}</span>
              <span class="sp"></span>
              {#if s.goal}<Status tone="info">goal</Status>{/if}
              {#if s.cleanup}<Status>cleanup</Status>{/if}
              {#if s.extra}<Status tone="info">added by name</Status>{/if}
              {#if s.writes}<span title={`Changes data on the server each time it runs (${s.writes})`}><Status tone="warn">writes data</Status></span>{:else}<Status>read only</Status>{/if}
              {#if r}<Status tone={tryTone(r.status)}>{tryStatusText(r)}</Status>{/if}
            </header>
            {#if r?.sent}<p class="sent">{r.sent}</p>{/if}
            {#if r?.problem}<p class="why" role="note">{r.problem}{#if r.code} <code>{r.code}</code>{/if}</p>{/if}
            {#each s.inputs as i (i.name)}
              {@const chip = inputChip(i)}
              {@const id = pickId(s.request, i.name)}
              {@const v = r?.values.find((x) => x.input === i.name)}
              <div class="inp" class:none={chip.tone === 'warn'}>
                <code class="k" title={i.where.join(', ')}>{i.name}</code><span class="arr" aria-hidden="true">←</span>
                {#if i.chosen.kind === 'literal'}
                  <span class="lit">
                    <TextInput bind:value={picks[id].value} label={`Value of ${i.name}`} placeholder="value" onblur={() => void refresh()} onenter={() => void refresh()} />
                    <Button small variant="ghost" type="button" onclick={() => choose(s, i, i.options[0].key)}>Back</Button>
                  </span>
                {:else}
                  <Select fill label={`Source of ${i.name} for ${s.name}`} value={optionValue(i)} onchange={(e) => choose(s, i, e.currentTarget.value)}>
                    {#if i.choose}<option value="">Choose a source…</option>{/if}
                    {#each i.options as o (o.key)}<option value={o.key}>{optionLabel(o)}</option>{/each}
                  </Select>
                {/if}
                {#if chip.text}<span title={chip.title}><Status tone={chip.tone}>{chip.text}</Status></span>{/if}
                {#if v}<span class="val" class:miss={!v.seen} title={`What ${i.name} was in the last try, from ${v.from}`}><span aria-hidden="true">=&nbsp;</span><code>{tryValueText(v)}</code></span>{/if}
              </div>
            {:else}
              <p class="muted noin">Nothing to fill in.</p>
            {/each}
          </section>
        {/each}

        <!-- Requests named like the goal: for the case where no value links them, so nothing else would offer them. -->
        <section class="step related" aria-label="Requests named like this one">
          <header class="sh"><b class="nm">Related requests</b></header>
          <p class="muted fine">{relatedLede(goalName, plan.chain.related.length)}</p>
          {#each plan.chain.related as r (r.request)}
            <div class="rel">
              <Checkbox checked={r.chosen} onchange={(on) => toggleExtra(r.request, on)}>
                <Verb verb={r.method || 'GET'} compact /> <b>{r.name}</b>
                <span class="muted">{r.reason} · {relatedRole(r.role)}{r.method && r.method !== 'GET' ? ' · writes data' : ''}</span>
              </Checkbox>
            </div>
          {/each}
        </section>

        {#if note || steps.length || plan.chain.cleanups.length}
          <div class="step">
            {#if note}
              <p class="alt warn" role="note">{note}</p>
            {:else if steps.length}
              <p class="alt ok" role="note"><span><b>Nothing here changes data.</b> <span class="muted">Every step is a read, so the flow can run as often as you like.</span></span></p>
            {/if}
            {#each plan.chain.cleanups as c (c.request)}
              <div class="alt">
                <Checkbox checked={c.chosen} onchange={(on) => toggleCleanup(c.request, on)}>
                  <b>Clean up after the run.</b> <span class="muted">{cleanupText(c)}</span>
                </Checkbox>
              </div>
            {/each}
          </div>
        {/if}
      {:else if !goal}
        <p class="muted" role="status">Choose the request you want to reach. Flowi proposes the requests to send first: the ones that return the values it needs, and the ones named like it.</p>
      {:else if !failed}
        <p class="muted" role="status">Working out the chain…</p>
      {/if}
    </div>

    <div class="right">
      <div class="rtabs"><Tabs bare items={[{ id: 'flow', label: 'Draft flow' }, { id: 'file', label: 'Flow file' }]} active={tab} onpick={(id) => (tab = id)} label="Preview" /></div>
      <div class="rbody">
        {#if plan}
          {#if tab === 'file'}
            <Code text={plan.source} lang="yaml" />
            <p class="muted fine fileabout">Written to <code>{plan.file}</code> in {plan.collectionName}, a plain file you review in git like the rest. The values a step takes from an earlier one are its <code>with</code> entries.</p>
          {:else}
            <div class="chain">
              {#each steps as s, n (s.request)}
                {@const r = resultOf(s.id)}
                {#if n > 0}
                  <div class="wire">{#each wires(s) as i (i.name)}{@const w = wireParts(i)}<span class="m" title={`${i.name} is sent ${w.step ? `${w.step}.` : ''}${w.path}`}><em>{w.name}</em> ← {#if w.step}<i>{w.step}</i>.{/if}{w.path}</span>{:else}<span class="m s">no values passed</span>{/each}</div>
                {/if}
                <div class="node" class:goal={s.goal} class:extra={s.cleanup}>
                  <Verb verb={s.method || 'GET'} compact />
                  <div><div class="nm">{s.name}</div><div class="sub">{s.request}{#if s.undoes} · undoes {stepOf(s.undoes)?.name ?? s.undoes}{/if}{s.writes ? ' · writes data' : ''}</div></div>
                  <span class="st">{#if r && r.status}<span class="dot {tryTone(r.status)}" class:blink={r.status === 'running'}></span>{tryStatusText(r)}{:else}not tried{/if}</span>
                </div>
              {/each}
            </div>
            <div class="fin">
              <h4>The flow asks for</h4>
              {#each plan.chain.flowInputs as f (f.name)}
                <div class="r">
                  <code class="k" title={`Read by ${f.steps.join(', ')}`}>{f.name}</code>
                  <TextInput bind:value={defaults[f.name]} label={`Default for ${f.name}`} placeholder="a value to start with" onblur={() => void refresh()} onenter={() => void refresh()} />
                  <Status tone="warn">no source</Status>
                </div>
              {:else}
                <p class="muted none">Nothing. Every value comes from an earlier step or the environment.</p>
              {/each}
            </div>
            {#if plan.chain.guesses}
              <p class="callout" role="note"><b>{plural(plan.chain.guesses, 'value')} {plan.chain.guesses === 1 ? 'comes' : 'come'} from a guess.</b> It is written into the flow as a <code>with</code> entry, which makes it a link a flow feeds: the Schemas tab stops asking about it.</p>
            {/if}
          {/if}
          {#if tryFailed}<p class="callout fail" role="alert">{tryFailed}</p>{/if}
          {#if trying}
            <p class="callout info" role="status">{cancelling ? 'Cancelling…' : `Trying ${tryEnv ? `on ${tryEnv}` : 'on the default environment'}…`} Each step reports here as it ends.</p>
          {:else if answer}
            <p class="callout pop-in" class:ok={answer.status === 'passed'} class:warn={answer.status === 'cancelled'} class:fail={answer.status !== 'passed' && answer.status !== 'cancelled'} role={answer.status === 'passed' ? 'status' : 'alert'}>
              {#if answer.status === 'passed'}<b>Reached {goalName}{answer.environment ? ` on ${answer.environment}` : ''} in {millisText(answer.millis)}.</b>{:else}<b>{answer.stopped}</b>{/if}
              {#if answer.note}<span class="muted">{answer.note}</span>{/if}
              {#if canCleanUp(answer)}
                <Button type="button" small loading={cleaning} title="Send only the cleanup steps, with what the steps that went through made, so the data this try wrote is undone" onclick={() => void cleanUp()}>Run cleanup anyway</Button>
              {/if}
            </p>
          {:else if outdated}
            <p class="callout info" role="note">The chain changed since the last try. Try it again to see the values it gives now.</p>
          {/if}
          {#each plan.problems as p (p)}<p class="alert fail" role="alert">{p}</p>{/each}
        {/if}
      </div>
    </div>
  </div>
  <footer class="foot">
    <label class="nameField"><span>Name</span><TextInput bind:value={name} label="Flow name" mono onblur={() => void refresh()} onenter={() => void refresh()} /></label>
    <span class="muted meta">{plan ? chainSummary(plan.chain) : ''}</span>
    {#if plan?.blocked}<span class="meta blocked" role="status">{plan.blocked}</span>{/if}
    <span class="sp"></span>
    <Button type="button" onclick={() => (ui.chain = null)}>Cancel</Button>
    <span class="tryBar">
      {#if trying}
        <Button type="button" onclick={cancelTry} disabled={cancelling} title="Stop the try; the step in flight is aborted and nothing after it is sent">{cancelling ? 'Cancelling…' : 'Cancel try'}</Button>
      {:else}
        <Button type="button" onclick={() => void tryIt()} disabled={!canTry(plan)} title={canTry(plan) ? 'Send these steps for real, before anything is written' : 'Choose where each value comes from first'}>Try it</Button>
      {/if}
      <span>on</span>
      <Select size="sm" label="Environment to try on" value={tryEnv} disabled={trying} onchange={(e) => (tryEnv = e.currentTarget.value)}>
        {#if !(app.tree?.environments ?? []).includes(tryEnv)}<option value={tryEnv}>{tryEnv || 'the default environment'}</option>{/if}
        {#each app.tree?.environments ?? [] as e (e)}<option value={e}>{e}</option>{/each}
      </Select>
    </span>
    <Button variant="primary" type="submit" loading={creating} disabled={!canCreate(plan) || trying} title={plan?.blocked ?? ''}>Create flow</Button>
  </footer>
</Modal>

<style>
  .head, .left, .rbody, .rtabs, .foot, .step, .inp, .node, .fin, .callout, .alert, .alt, .wire, .chain { box-sizing: border-box; }
  .head { display: flex; align-items: center; gap: 10px; padding: 12px 16px; border-bottom: 1px solid var(--line); flex: none; }
  .head h2 { margin: 0; font-size: var(--fs-lg); font-weight: 650; }
  .goalpick { display: inline-flex; align-items: center; font-weight: 600; }
  .cols { flex: 1; min-height: 0; display: flex; }
  .left { width: 52%; min-width: 420px; border-right: 1px solid var(--line); overflow: auto; padding: 12px 14px 16px; display: flex; flex-direction: column; gap: 10px; }
  .right { flex: 1; min-width: 0; display: flex; flex-direction: column; min-height: 0; }
  .rtabs { padding: 0 8px; flex: none; display: flex; height: var(--tabbar-h); border-bottom: 1px solid var(--line); }
  .rtabs :global(.tabs) { flex: 1; }
  .rbody { flex: 1; min-height: 0; overflow: auto; padding: 14px 16px; }
  .foot { display: flex; align-items: center; gap: 8px; padding: 10px 16px; border-top: 1px solid var(--line); background: var(--chrome); flex: none; }
  .sp { flex: 1; }
  .lede { margin: 0 2px 2px; color: var(--muted); font-size: var(--fs-md); line-height: 1.5; }
  .muted { color: var(--muted); }
  .fine { font-size: var(--fs-sm); margin: 0; }
  .fileabout { margin-top: 12px; max-width: 56ch; }
  .step { border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--panel); overflow: hidden; flex: none; }
  .step.goal { border-color: color-mix(in srgb, var(--accent) 55%, var(--line)); box-shadow: 0 0 0 3px var(--tint-accent); }
  .step > .sh { display: flex; align-items: center; gap: 8px; padding: 7px 10px; background: var(--raised); flex-wrap: wrap; }
  .num { display: inline-grid; place-items: center; width: 18px; height: 18px; flex: none; border-radius: 50%; background: var(--sunk); color: var(--muted); font: 700 var(--fs-xs)/1 var(--font, system-ui); }
  .nm { font-weight: 600; }
  .path { color: var(--muted); font-size: var(--fs-sm); }
  .inp { display: grid; grid-template-columns: 112px 14px minmax(0, 1fr) auto; align-items: center; gap: 8px; padding: 6px 10px; border-top: 1px solid var(--line); }
  .inp :global(select) { font-size: var(--fs-sm); }
  .inp.none :global(select) { border-color: color-mix(in srgb, var(--warn) 60%, var(--line)); }
  .k { font-family: var(--mono); font-size: var(--fs-sm); color: var(--text); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .arr { color: var(--muted); text-align: center; }
  .lit { display: flex; gap: 6px; align-items: center; }
  .noin { margin: 0; padding: 6px 10px; border-top: 1px solid var(--line); font-size: var(--fs-sm); }
  .sent { margin: 0; padding: 6px 10px 0; color: var(--muted); font: var(--fs-xs)/1.4 var(--mono); overflow-wrap: anywhere; }
  .why { margin: 0; padding: 6px 10px 0; color: var(--fail); font-size: var(--fs-sm); line-height: 1.45; }
  .val { grid-column: 3 / -1; color: var(--muted); font: var(--fs-xs)/1.4 var(--mono); overflow-wrap: anywhere; }
  .val.miss { font-style: italic; }
  .tryBar { display: inline-flex; align-items: center; gap: 6px; color: var(--muted); font-size: var(--fs-sm); }
  .alert { margin: 0; padding: 6px 10px; border-radius: var(--r-md); border: 1px solid var(--line); font-size: var(--fs-sm); line-height: 1.45; flex: none; }
  .alert.warn { border-color: color-mix(in srgb, var(--warn) 60%, transparent); background: var(--warn-t); }
  .alert.fail { border-color: color-mix(in srgb, var(--fail) 60%, transparent); background: var(--fail-t); }
  .alert.ok { border-color: color-mix(in srgb, var(--ok) 50%, transparent); background: var(--ok-t); }
  .alert.info { background: var(--info-t); border-color: color-mix(in srgb, var(--info) 45%, transparent); }
  .alt { margin: 0; padding: 8px 10px; border-top: 1px dashed var(--line); background: color-mix(in srgb, var(--warn) 7%, transparent); font-size: var(--fs-sm); display: flex; gap: 8px; align-items: flex-start; line-height: 1.45; }
  .alt:first-child { border-top: 0; }
  .alt.ok { background: var(--ok-t); }
  .alt.warn { background: var(--warn-t); }
  .related > .fine { padding: 6px 10px 2px; }
  .rel { padding: 4px 10px; font-size: var(--fs-sm); }
  .rel:last-child { padding-bottom: 8px; }
  .chain { display: flex; flex-direction: column; align-items: stretch; max-width: 460px; }
  .node { display: grid; grid-template-columns: auto 1fr auto; gap: 10px; align-items: center; border: 1px solid var(--line-strong); border-radius: var(--r-lg); padding: 8px 12px; background: var(--request); position: relative; }
  .node.goal { border-color: var(--accent); box-shadow: 0 0 0 3px var(--tint-accent); }
  .node.extra { background: var(--action); border-style: dashed; }
  .node .sub { color: var(--muted); font-size: var(--fs-xs); }
  .node .st { display: inline-flex; align-items: center; gap: 6px; font-size: var(--fs-sm); font-variant-numeric: tabular-nums; color: var(--muted); }
  .dot { display: inline-block; width: 8px; height: 8px; border-radius: 50%; background: var(--muted); flex: none; }
  .dot.ok { background: var(--ok); }
  .dot.bad { background: var(--fail); }
  .dot.info { background: var(--info); }
  .wire { margin: 0 0 0 34px; padding: 6px 0 6px 18px; border-left: 2px solid color-mix(in srgb, var(--accent) 60%, transparent); display: flex; flex-direction: column; gap: 3px; font: var(--fs-xs)/1.4 var(--mono); color: var(--muted); min-height: 26px; position: relative; }
  .wire::after { content: ''; position: absolute; left: -6px; bottom: -2px; border: 5px solid transparent; border-top: 7px solid color-mix(in srgb, var(--accent) 60%, transparent); border-bottom: 0; }
  .wire .m { color: var(--text); overflow-wrap: anywhere; }
  .wire .m i { color: var(--syn-string); font-style: normal; }
  .wire .m em { color: var(--accent); font-style: normal; }
  .wire .s { color: var(--muted); }
  .fin { margin-top: 16px; border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--panel); max-width: 460px; }
  .fin h4 { margin: 0; padding: 8px 12px; font-size: var(--fs-xs); letter-spacing: .06em; text-transform: uppercase; color: var(--muted); border-bottom: 1px solid var(--line); }
  .fin .r { display: grid; grid-template-columns: 112px 1fr auto; gap: 8px; align-items: center; padding: 6px 12px; border-bottom: 1px solid var(--line); font-size: var(--fs-sm); }
  .fin .r:last-child { border: 0; }
  .fin .none { margin: 0; padding: 8px 12px; font-size: var(--fs-sm); }
  .callout { margin: 14px 0 0; max-width: 460px; border-left: 3px solid var(--warn); background: var(--warn-t); padding: 8px 12px; border-radius: 0 var(--r-md) var(--r-md) 0; font-size: var(--fs-sm); line-height: 1.5; }
  .callout.ok { border-color: var(--ok); background: var(--ok-t); }
  .callout.fail { border-color: var(--fail); background: var(--fail-t); }
  .callout.info { border-color: var(--info); background: var(--info-t); }
  .rbody > .alert { margin-top: 10px; }
  .nameField { display: flex; align-items: center; gap: 6px; color: var(--muted); }
  .nameField :global(input) { width: 190px; font-size: var(--fs-sm); }
  .meta { font-size: var(--fs-sm); }
  .blocked { color: var(--warn); }
  @media (max-width: 820px) { .cols { flex-direction: column; overflow: auto; } .left { width: auto; min-width: 0; border-right: 0; overflow: visible; } }
</style>
