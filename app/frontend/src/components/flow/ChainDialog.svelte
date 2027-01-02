<script lang="ts">
  import { onMount, untrack } from 'svelte'
  import Modal from '../ui/Modal.svelte'
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import Code from '../code/Code.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import Select from '../ui/Select.svelte'
  import Status from '../display/Status.svelte'
  import Tabs from '../ui/Tabs.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Verb from '../display/Verb.svelte'
  // "New flow": the person says what the flow is for (look something up, change something, wait for a message) and which
  // request does it; Flowi lays out the recipe around it: sign in, find or make what it needs, do it, check it. Every
  // value, typed into a request or read by name, has a source to choose. Create writes a normal flow file, changes the
  // requests it says it will, and opens the flow.
  // Go works the recipe out (collection_chain*.go) and answers again with each choice; nothing is decided here.
  import { CollectionService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { errorText } from '$lib/app/errors'
  import { onEvent } from '$lib/app/events'
  import { plural } from '$lib/format/plural'
  import { evidenceLine, type ChainChoices, type ChainGoal, type ChainInput, type ChainLook, type ChainPick, type ChainPlan, type ChainStep, type ChainTry, type ChainTryProgress, type ChainTryStep, type GoalKind, canCleanUp, canCreate, canTry, chainSummary, cleanupText, coverOptions, coverValue, goalKinds, groupGoals, inputChip, millisText, optionLabel, optionValue, pickId, pickOf, progressStep, relatedLede, relatedRole, runOptions, runValue, shapeLabel, sourceGroups, tryKey, tryStatusText, tryTone, trySignature, tryValueText, writesNote } from '$lib/flow/chain'
  import { app } from '$lib/app/app.svelte'
  import { runNeedsConfirm, writesQuestion, writesUnknownQuestion } from '$lib/request/protect'
  import { ui } from '$lib/app/ui.svelte'

  // `request` is "" when the builder is opened without a request in mind (the command palette, a collection's menu): the
  // person picks the request in the dialog, and the recipe follows.
  let { ask }: { ask: { collection: string; request: string; label: string } } = $props()
  let goal = $state(untrack(() => ask.request))
  let goals = $state<ChainGoal[]>([])
  let kind = $state<GoalKind>('look')
  const goalLabel = $derived(goals.find((g) => g.request === goal)?.name ?? (goal === ask.request ? ask.label : ''))
  const shownKinds = $derived(goalKinds.filter((k) => goals.some((g) => g.kind === k.id)))

  let plan = $state<ChainPlan | null>(null)
  let picks = $state<Record<string, ChainPick>>({})
  let cleanups = $state<string[]>([])
  let extras = $state<string[]>([])
  let defaults = $state<Record<string, string>>({})
  let name = $state('')
  let each = $state('')
  let check = $state('')
  let trigger = $state('')
  // The shape of the flow (Go: collection_chain_shapes.go): how it runs ("pages", "poll", or each, above), what goes around
  // it ("child", "lifecycle"), and the settings of the shape chosen. "" leaves each to the builder's pick.
  let shape = $state('')
  let cover = $state('')
  let pageIn = $state('')
  let pageStop = $state('')
  let pollOn = $state('')
  let pollIs = $state('')
  let tab = $state('recipe')
  let failed = $state('')
  let creating = $state(false)
  let latest = 0

  const choices = (): ChainChoices => ({ picks: Object.values($state.snapshot(picks)), cleanups: $state.snapshot(cleanups), extras: $state.snapshot(extras), inputs: $state.snapshot(defaults), name, each, check, trigger, shape, cover, pageIn, pageStop, pollOn, pollIs })

  // Asked again after every choice. An answer that arrives after a newer ask is dropped, so a slow one cannot undo a choice.
  async function refresh() {
    const mine = ++latest
    if (!goal) return
    try {
      const p = (await CollectionService.PlanChain(ask.collection, goal, choices()))
      if (mine !== latest) return
      plan = p
      failed = ''
      if (!name) name = p.name
      for (const fi of p.chain.flowInputs) if (!(fi.name in defaults)) defaults[fi.name] = fi.default
    } catch (e) {
      if (mine === latest) failed = errorText(e)
    }
  }
  async function loadGoals() {
    try {
      goals = ((await CollectionService.ChainGoals(ask.collection)) ?? [])
      kind = goals.find((g) => g.request === goal)?.kind ?? goals[0]?.kind ?? 'look'
    } catch (e) {
      failed = errorText(e)
    }
  }
  onMount(() => {
    void loadGoals()
    void refresh()
  })

  // What shapes the recipe around the request. Running over rows changes where every value can come from, so the
  // choices made for a single run are dropped.
  function setEach(path: string) {
    each = path
    picks = {}
    void refresh()
  }
  function setCheck(path: string) {
    check = path
    void refresh()
  }
  function setTrigger(path: string) {
    trigger = path
    void refresh()
  }
  // How it runs, from the one select: once, a shape (pages, poll) or the rows of a request. Each changes where every value
  // can come from, so what was picked for the other way is dropped, and so are the settings of the shape that left.
  function setRun(value: string) {
    each = value.startsWith('each:') ? value.slice(5) : ''
    shape = each ? '' : value
    pageIn = pageStop = pollOn = pollIs = ''
    picks = {}
    void refresh()
  }
  function setCover(value: string) {
    cover = value
    void refresh()
  }

  // A source that was never sent cannot say which field holds a value: Go sends it (with its sign-in), remembers what
  // came back, and the recipe is worked out again.
  let looking = $state('')
  let lookFailed = $state('')
  async function look(path: string) {
    if (looking || trying) return
    if (runNeedsConfirm(tryEnv, app.tree?.protected ?? [])) {
      let text = ''
      try {
        const lines = (await CollectionService.LookChainWrites(ask.collection, goal, path, choices())) ?? []
        if (lines.length) text = writesQuestion(tryEnv, lines)
      } catch {
        text = writesUnknownQuestion(tryEnv)
      }
      if (text) {
        ui.confirm(`Send on ${tryEnv}?`, text, () => void runLook(path, true), 'Send it')
        return
      }
    }
    await runLook(path, false)
  }
  async function runLook(path: string, confirmed: boolean) {
    looking = path
    lookFailed = ''
    try {
      const found = (await CollectionService.LookChain(ask.collection, goal, path, choices(), tryEnv, confirmed))
      lookFailed = found.problem
      await refresh()
    } catch (e) {
      lookFailed = errorText(e)
    } finally {
      looking = ''
    }
  }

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
    each = ''
    check = ''
    trigger = ''
    shape = cover = pageIn = pageStop = pollOn = pollIs = ''
    lookFailed = ''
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
  const sig = $derived(trySignature({ picks: Object.values($state.snapshot(picks)), cleanups: $state.snapshot(cleanups), extras: $state.snapshot(extras), inputs: $state.snapshot(defaults), name: '', each, check, trigger, shape, cover, pageIn, pageStop, pollOn, pollIs }))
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
      const a = (await CollectionService.TryChain(ask.collection, goal, choices(), tryEnv, confirmed))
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
      const a = (await CollectionService.RunChainCleanup(ask.collection, goal, choices(), env, confirmed))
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
  const goalName = $derived(steps.find((s) => s.goal)?.name ?? goalLabel)
  const stepOf = (id: string) => steps.find((s) => s.id === id)
  const eachOption = $derived(plan?.chain.rows.find((r) => r.chosen))
  const runs = $derived(plan ? runOptions(plan.chain) : [])
  const covers = $derived(plan ? coverOptions(plan.chain) : [])
  const runNow = $derived(runs.find((o) => o.value === (plan ? runValue(plan.chain) : '')))
  const coverNow = $derived(covers.find((o) => o.value === (plan ? coverValue(plan.chain) : '')))
  const firstLoop = $derived(steps.find((s) => s.loop)?.id)
  const headerSet = $derived(steps.some((s) => s.inputs.some((i) => i.token && i.chosen.kind !== 'literal')))
  const picked = (list: { request: string; chosen: boolean }[]) => list.find((o) => o.chosen)?.request ?? 'none'
</script>

<Modal title={goalLabel ? `New flow: ${goalLabel}` : 'New flow'} width="min(1120px, 100%)" height="min(760px, calc(100vh - 80px))" maxHeight="calc(100vh - 80px)" bare frame onclose={() => (ui.chain = null)} onsubmit={() => void create()}>
  <header class="head">
    <h2>New flow</h2>
    {#if plan}<span title={plan.environment ? `Runs only ever go to ${plan.environment}` : 'No environment is selected'}><Status tone={plan.environment ? 'info' : 'warn'}>{plan.environment || 'no environment'}</Status></span>{/if}
    <span class="sp"></span>
    <IconButton icon="close" label="Close" onclick={() => (ui.chain = null)} />
  </header>
  <div class="cols">
    <nav class="left" aria-label="Request to reach">
      <div class="kinds" role="group" aria-label="What the flow is for">
        {#each shownKinds as k (k.id)}
          <Button type="button" pressed={kind === k.id} onclick={() => (kind = k.id)}><span class="kind"><b>{k.title}</b><span>{k.about}</span></span></Button>
        {/each}
      </div>
      <div class="goals">
        {#each groupGoals(goals, kind) as g (g.group)}
          <h3>{g.group}</h3>
          {#each g.goals as r (r.request)}
            <Button type="button" variant="ghost" pressed={goal === r.request} title={r.path} onclick={() => goal !== r.request && pickGoal(r.request)}><span class="pick"><Verb verb={r.method || 'GET'} compact /><span class="gn">{r.name}</span></span></Button>
          {/each}
        {/each}
      </div>
    </nav>

    <div class="right">
      <div class="rtabs"><Tabs bare items={[{ id: 'recipe', label: 'Recipe' }, { id: 'file', label: 'Flow code' }]} active={tab} onpick={(id) => (tab = id)} label="Preview" /></div>
      <div class="rbody">
        {#if failed}<p class="alert fail" role="alert">{failed}</p>{/if}
        {#if !plan}
          {#if !goal}
            <p class="muted" role="status">Say what the flow is for and pick the request. Flowi lays out what to send before it, and after.</p>
          {:else if !failed}
            <p class="muted" role="status">Working out the recipe…</p>
          {/if}
        {:else if tab === 'file'}
          <Code text={plan.source} lang="yaml" />
          <!-- Before: the tab was "Flow file", and the file written looked nothing like it. -->
          <p class="muted fine fileabout">This is the flow as the Code view edits it. It is saved as an Arazzo document to <code>{plan.file}</code> in {plan.collectionName}, which you review in git like the rest. The values a step takes from an earlier one are its <code>with</code> entries.</p>
        {:else}
          {#if plan.chain.checks.length || plan.chain.triggers.length || runs.length > 1 || covers.length > 1}
            <section class="shape" aria-label="Shape of the flow">
              {#if runs.length > 1}
                <label><span>How it runs</span>
                  <Select size="sm" label="How it runs" value={runValue(plan.chain)} onchange={(e) => setRun(e.currentTarget.value)}>
                    {#each runs as o (o.value)}<option value={o.value}>{shapeLabel(o)}</option>{/each}
                  </Select>
                </label>
              {/if}
              {#if covers.length > 1}
                <label><span>What goes around it</span>
                  <Select size="sm" label="What goes around it" value={coverValue(plan.chain)} onchange={(e) => setCover(e.currentTarget.value)}>
                    {#each covers as o (o.value)}<option value={o.value}>{shapeLabel(o)}</option>{/each}
                  </Select>
                </label>
              {/if}
              {#if plan.chain.triggers.length}
                <label><span>What makes it happen</span>
                  <Select size="sm" label="What makes it happen" value={picked(plan.chain.triggers)} onchange={(e) => setTrigger(e.currentTarget.value)}>
                    <option value="none">nothing, it arrives by itself</option>
                    {#each plan.chain.triggers as o (o.request)}<option value={o.request}>{o.name}</option>{/each}
                  </Select>
                </label>
              {/if}
              {#if plan.chain.checks.length}
                <label><span>Check it with</span>
                  <Select size="sm" label="Check it with" value={picked(plan.chain.checks)} onchange={(e) => setCheck(e.currentTarget.value)}>
                    <option value="none">nothing</option>
                    {#each plan.chain.checks as o (o.request)}<option value={o.request}>{o.name}</option>{/each}
                  </Select>
                </label>
              {/if}
              {#if plan.chain.pages}
                {@const pg = plan.chain.pages}
                <div class="settings">
                <label><span>The page is the input</span>
                  <Select size="sm" label="Input that says which page" value={pg.input} onchange={(e) => { pageIn = e.currentTarget.value; void refresh() }}>
                    {#each pg.inputs as i (i)}<option value={i}>{i}</option>{/each}
                  </Select>
                </label>
                <label><span>Stop when</span>
                  <Select size="sm" label="When the last page is reached" value={pg.stop.field || 'none'} onchange={(e) => { pageStop = e.currentTarget.value; void refresh() }}>
                    {#each pg.stops as st (st.field || 'none')}<option value={st.field || 'none'}>{st.text}</option>{/each}
                  </Select>
                </label>
                <span class="muted fine">at most {pg.max} pages</span>
                </div>
              {/if}
              {#if plan.chain.poll}
                {@const pl = plan.chain.poll}
                <div class="settings">
                <label><span>Wait until</span>
                  <Select size="sm" label="Field of the answer to look at" value={pl.field} onchange={(e) => { pollOn = e.currentTarget.value; pollIs = ''; void refresh() }}>
                    {#each pl.fields as f (f)}<option value={f}>{f}</option>{/each}
                  </Select>
                </label>
                <label><span>is</span>
                  {#if pl.values.length}
                    <Select size="sm" label="Value that means ready" value={pl.value} onchange={(e) => { pollIs = e.currentTarget.value; void refresh() }}>
                      {#if !pl.value}<option value="">Choose…</option>{/if}
                      {#each pl.values as v (v)}<option value={v}>{v}</option>{/each}
                    </Select>
                  {:else}
                    <TextInput bind:value={pollIs} label="Value that means ready" placeholder="the value" onblur={() => void refresh()} onenter={() => void refresh()} />
                  {/if}
                </label>
                <span class="muted fine">up to {pl.max} tries, 2 s apart</span>
                </div>
              {/if}
              {#if eachOption && !eachOption.columns.length}
                <Button type="button" small loading={looking === eachOption.request} onclick={() => void look(eachOption.request)}>Send {eachOption.name} and look</Button>
              {/if}
              {#if runNow?.about || coverNow?.about}
                <p class="muted fine shapeabout">{[runNow?.about, coverNow?.about].filter(Boolean).join(' ')}</p>
              {/if}
            </section>
          {/if}
          {#each plan.chain.notes as n (n)}<p class="alert info" role="note">{n}</p>{/each}
          {#if lookFailed}<p class="alert fail" role="alert">{lookFailed}</p>{/if}

          <ol class="recipe">
            {#each steps as s, n (s.id)}
              {@const r = resultOf(s.id)}
              {#if s.id === firstLoop && eachOption}<li class="forEach">For each row of {eachOption.name}</li>{/if}
              <li class="step" class:goal={s.goal} class:loop={s.loop} aria-label={`Step ${n + 1}: ${s.name}`}>
                <header class="sh">
                  <span class="num">{n + 1}</span>
                  {#if s.role}<b class="role">{s.role}</b>{/if}
                  <Verb verb={s.method || 'GET'} compact />
                  <span class="nm" title={s.request}>{s.name}</span>
                  {#if s.undoes}<span class="muted fine">undoes {stepOf(s.undoes)?.name ?? s.undoes}</span>{/if}
                  <span class="sp"></span>
                  {#if s.extra}<Status tone="info">added by name</Status>{/if}
                  {#if s.writes}<span title={`Changes data on the server each time it runs (${s.writes})`}><Status tone="warn">writes data</Status></span>{/if}
                  {#if r}<Status tone={tryTone(r.status)}>{tryStatusText(r)}</Status>{/if}
                </header>
                {#if r?.sent}<p class="sent">{r.sent}</p>{/if}
                {#if r?.problem}<p class="why" role="note">{r.problem}{#if r.code}{' '}<code>{r.code}</code>{/if}</p>{/if}
                {#if !s.listen}
                  {#each s.inputs as i (i.name)}
                    {@const chip = inputChip(i)}
                    {@const id = pickId(s.request, i.name)}
                    {@const v = r?.values.find((x) => x.input === i.name)}
                    <div class="inp" class:none={chip.tone === 'warn'}>
                      <code class="k" title={i.where.join(', ')}>{i.name}</code><span class="arr" aria-hidden="true">←</span>
                      {#if i.chosen.kind === 'literal' && !i.typed && picks[id]}
                        <span class="lit">
                          <TextInput bind:value={picks[id].value} label={`Value of ${i.name}`} placeholder="value" onblur={() => void refresh()} onenter={() => void refresh()} />
                          <Button small variant="ghost" type="button" onclick={() => choose(s, i, i.options[0].key)}>Back</Button>
                        </span>
                      {:else}
                        <Select fill label={`Source of ${i.name} for ${s.name}`} value={optionValue(i)} onchange={(e) => choose(s, i, e.currentTarget.value)}>
                          {#if i.choose && !i.chosen.key}<option value="">Choose a source…</option>{/if}
                          {#each sourceGroups(i.options) as g (g.label)}
                            {#if g.label}
                              <optgroup label={g.label}>{#each g.options as o (o.key)}<option value={o.key}>{optionLabel(o, i)}</option>{/each}</optgroup>
                            {:else}
                              {#each g.options as o (o.key)}<option value={o.key}>{optionLabel(o, i)}</option>{/each}
                            {/if}
                          {/each}
                        </Select>
                      {/if}
                      {#if chip.text}<span title={chip.title}><Status tone={chip.tone}>{chip.text}</Status></span>{/if}
                      {#if i.unseen.length && (i.choose || i.chosen.kind !== 'step')}
                        <span class="looks">
                          {#each i.unseen.slice(0, 2) as u (u.request)}
                            <Button type="button" variant="link" loading={looking === u.request} title="Send it for real, with its sign-in, to see what it returns" onclick={() => void look(u.request)}>Send {u.name} and look</Button>
                          {/each}
                        </span>
                      {/if}
                      {#if v}<span class="val" class:miss={!v.seen} title={`What ${i.name} was in the last try, from ${v.from}`}><span aria-hidden="true">=&nbsp;</span><code>{tryValueText(v)}</code></span>{/if}
                    </div>
                    {#if evidenceLine(i)}<p class="evidence">{evidenceLine(i)}</p>{/if}
                  {/each}
                {/if}
              </li>
            {/each}
          </ol>

          {#if plan.chain.flowInputs.length}
            <section class="box" aria-label="The flow asks for">
              <h4>The flow asks for</h4>
              {#each plan.chain.flowInputs as f (f.name)}
                <div class="ask">
                  <code class="k" title={`Read by ${f.steps.join(', ')}`}>{f.name}</code>
                  <TextInput bind:value={defaults[f.name]} label={`Default for ${f.name}`} placeholder="a value to start with" onblur={() => void refresh()} onenter={() => void refresh()} />
                </div>
              {/each}
            </section>
          {/if}

          {#if plan.edits.length}
            <section class="box" aria-label="Requests Create changes">
              <h4>Create flow also changes {plural(plan.edits.length, 'request')}</h4>
              {#each plan.edits as e (e.request)}
                <div class="edit">
                  <b>{e.name}</b>
                  {#each e.lines as l, n (n)}<pre class="was">- {l.before}</pre><pre class="now">+ {l.after}</pre>{/each}
                </div>
              {/each}
              <p class="muted fine about">Sending these by hand stays as it is.{headerSet ? ' The token is set on the flow’s steps only.' : ''}</p>
            </section>
          {:else if headerSet}
            <p class="muted fine">The token is set on the flow’s steps only: no request is changed.</p>
          {/if}

          {#if plan.chain.related.length}
            <section class="box" aria-label="Requests named like this one">
              <h4>Also send first</h4>
              <p class="muted fine about">{relatedLede(goalName, plan.chain.related.length)}</p>
              {#each plan.chain.related as r (r.request)}
                <div class="rel">
                  <Checkbox checked={r.chosen} onchange={(on) => toggleExtra(r.request, on)}>
                    <Verb verb={r.method || 'GET'} compact /> <b>{r.name}</b>
                    <span class="muted">{r.reason} · {relatedRole(r.role)}{r.writes ? ' · writes data' : ''}</span>
                  </Checkbox>
                </div>
              {/each}
            </section>
          {/if}

          {#if note || plan.chain.cleanups.length}
            <div class="box">
              {#if note}<p class="alt warn" role="note">{note}</p>{/if}
              {#each plan.chain.cleanups as c (c.request)}
                <div class="alt">
                  <Checkbox checked={c.chosen} onchange={(on) => toggleCleanup(c.request, on)}>
                    <b>Clean up after the run.</b> <span class="muted">{cleanupText(c)}</span>
                  </Checkbox>
                </div>
              {/each}
            </div>
          {/if}
        {/if}

        {#if plan}
          {#if tryFailed}<p class="callout fail" role="alert">{tryFailed}</p>{/if}
          {#if trying}
            <p class="callout info" role="status">{cancelling ? 'Cancelling…' : `Trying ${tryEnv ? `on ${tryEnv}` : 'on the default environment'}…`} Each step reports here as it ends.{plan.chain.each ? ' Only the first row is sent.' : ''}</p>
          {:else if answer}
            <p class="callout pop-in" class:ok={answer.status === 'passed'} class:warn={answer.status === 'cancelled'} class:fail={answer.status !== 'passed' && answer.status !== 'cancelled'} role={answer.status === 'passed' ? 'status' : 'alert'}>
              {#if answer.status === 'passed'}<b>Reached {goalName}{answer.environment ? ` on ${answer.environment}` : ''} in {millisText(answer.millis)}.</b>{plan.chain.each ? ' With the first row only.' : ''}{:else}<b>{answer.stopped}</b>{/if}
              {#if answer.note}<span class="muted">{answer.note}</span>{/if}
              {#if canCleanUp(answer)}
                <Button type="button" small loading={cleaning} title="Send only the cleanup steps, with what the steps that went through made, so the data this try wrote is undone" onclick={() => void cleanUp()}>Run cleanup anyway</Button>
              {/if}
            </p>
          {:else if outdated}
            <p class="callout info" role="note">The recipe changed since the last try. Try it again to see the values it gives now.</p>
          {/if}
          {#each plan.problems as p (p)}<p class="alert fail" role="alert">{p}</p>{/each}
        {/if}
      </div>
    </div>
  </div>
  <footer class="foot">
    <label class="nameField"><span>Name</span><TextInput bind:value={name} label="Flow name" mono onblur={() => void refresh()} onenter={() => void refresh()} /></label>
    <span class="muted meta">{plan ? chainSummary(plan.chain) : ''}</span>
    {#if plan?.blocked}<span class="meta blocked" role="status" title={plan.blocked}>{plan.blocked}</span>{/if}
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
  .head, .left, .rbody, .rtabs, .foot, .step, .inp, .box, .callout, .alert, .alt, .recipe, .shape { box-sizing: border-box; }
  .head { display: flex; align-items: center; gap: var(--sp-2-5); padding: var(--sp-3) var(--sp-4); border-bottom: 1px solid var(--line); flex: none; }
  .head h2 { margin: 0; font-size: var(--fs-lg); font-weight: var(--fw-strong); }
  .cols { flex: 1; min-height: 0; display: flex; }
  .left { width: 292px; flex: none; border-right: 1px solid var(--line); background: var(--chrome); display: flex; flex-direction: column; min-height: 0; }
  .kinds { display: flex; flex-direction: column; gap: var(--sp-1-5); padding: var(--sp-3); border-bottom: 1px solid var(--line); flex: none; }
  .kinds :global(button) { padding: var(--sp-2) var(--sp-3); text-align: left; white-space: normal; }
  .kind { display: flex; flex-direction: column; gap: var(--sp-0-5); }
  .kind span { color: var(--muted); font-size: var(--fs-sm); font-weight: var(--fw-normal); }
  .goals { flex: 1; min-height: 0; overflow: auto; padding: var(--sp-1) var(--sp-2) var(--sp-3); display: flex; flex-direction: column; }
  .goals h3 { margin: var(--sp-2-5) var(--sp-1) var(--sp-1); font-size: var(--fs-xs); letter-spacing: var(--ls-caps); text-transform: uppercase; color: var(--muted); }
  .goals :global(button) { flex: none; text-align: left; color: var(--text); }
  .pick { display: flex; align-items: center; gap: var(--sp-2); }
  .gn { overflow: hidden; text-overflow: ellipsis; }
  .right { flex: 1; min-width: 0; display: flex; flex-direction: column; min-height: 0; }
  .rtabs { padding: 0 var(--sp-2); flex: none; display: flex; height: var(--tabbar-h); border-bottom: 1px solid var(--line); }
  .rtabs :global(.tabs) { flex: 1; }
  .rbody { flex: 1; min-height: 0; overflow: auto; padding: calc(var(--sp-3) + var(--sp-0-5)) var(--sp-4); display: flex; flex-direction: column; gap: var(--sp-2-5); }
  .rbody > * { flex: none; max-width: 720px; }
  .foot { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-2-5) var(--sp-4); border-top: 1px solid var(--line); background: var(--chrome); flex: none; }
  .sp { flex: 1; }
  .fine { font-size: var(--fs-sm); margin: 0; }
  .fileabout { margin-top: var(--sp-0-5); max-width: 56ch; }
  .shape { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2) var(--sp-4); }
  .settings { flex-basis: 100%; display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2) var(--sp-4); padding-left: var(--sp-3); border-left: 2px solid var(--line); }
  .shapeabout { flex-basis: 100%; max-width: 62ch; }
  .shape label { display: flex; align-items: center; gap: var(--sp-1-5); color: var(--muted); font-size: var(--fs-sm); }
  .recipe { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .forEach { margin-top: var(--sp-1); color: var(--muted); font-size: var(--fs-sm); font-weight: var(--fw-strong); }
  .step { border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--panel); overflow: hidden; }
  .step.goal { border-color: color-mix(in srgb, var(--accent) 55%, var(--line)); box-shadow: 0 0 0 3px var(--tint-accent); }
  .step.loop { margin-left: calc(var(--sp-5) + var(--sp-0-5)); }
  .step > .sh { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-2) var(--sp-2-5); background: var(--raised); flex-wrap: wrap; }
  .num { display: inline-grid; place-items: center; width: 18px; height: 18px; flex: none; border-radius: 50%; background: var(--sunk); color: var(--muted); font: var(--fw-bold) var(--fs-xs)/1 var(--font, system-ui); }
  .role { font-weight: var(--fw-strong); }
  .nm { color: var(--muted); }
  .inp { display: grid; grid-template-columns: 112px 14px minmax(0, 1fr) auto; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-2-5); border-top: 1px solid var(--line); }
  .inp :global(select) { font-size: var(--fs-sm); }
  .inp.none :global(select) { border-color: color-mix(in srgb, var(--warn) 60%, var(--line)); }
  .k { font-family: var(--mono); font-size: var(--fs-sm); color: var(--text); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .arr { color: var(--muted); text-align: center; }
  .lit { display: flex; gap: var(--sp-1-5); align-items: center; }
  .looks { grid-column: 3 / -1; display: flex; flex-wrap: wrap; gap: var(--sp-3); font-size: var(--fs-sm); }
  .sent { margin: 0; padding: var(--sp-1-5) var(--sp-2-5) 0; color: var(--muted); font: var(--fs-sm)/1.4 var(--mono); overflow-wrap: anywhere; }
  .evidence { margin: 0; padding: 0 var(--sp-2-5) var(--sp-1-5); color: var(--muted); font-size: var(--fs-sm); line-height: 1.4; }
  .why { margin: 0; padding: var(--sp-1-5) var(--sp-2-5) 0; color: var(--fail-text); font-size: var(--fs-sm); line-height: 1.45; }
  .val { grid-column: 3 / -1; color: var(--muted); font: var(--fs-sm)/1.4 var(--mono); overflow-wrap: anywhere; }
  .val.miss { font-style: italic; }
  .box { border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--panel); overflow: hidden; }
  .box h4 { margin: 0; padding: var(--sp-2) var(--sp-3); font-size: var(--fs-xs); letter-spacing: var(--ls-caps); text-transform: uppercase; color: var(--muted); border-bottom: 1px solid var(--line); }
  .ask { display: grid; grid-template-columns: 112px 1fr; gap: var(--sp-2); align-items: center; padding: var(--sp-1-5) var(--sp-3); border-bottom: 1px solid var(--line); font-size: var(--fs-sm); }
  .ask:last-child { border: 0; }
  .edit { padding: var(--sp-1-5) var(--sp-3); font-size: var(--fs-sm); }
  .edit pre { margin: var(--sp-0-5) 0 0; padding: var(--sp-0-5) var(--sp-2); border-radius: var(--r-sm); font: var(--fs-sm)/1.5 var(--mono); white-space: pre-wrap; overflow-wrap: anywhere; }
  .edit .was { background: var(--fail-t); }
  .edit .now { background: var(--ok-t); }
  .about { padding: var(--sp-1-5) var(--sp-3) var(--sp-2); }
  .rel { padding: var(--sp-1) var(--sp-3); font-size: var(--fs-sm); }
  .rel:last-child { padding-bottom: var(--sp-2); }
  .tryBar { display: inline-flex; align-items: center; gap: var(--sp-1-5); color: var(--muted); font-size: var(--fs-sm); }
  .alert { margin: 0; padding: var(--sp-1-5) var(--sp-2-5); border-radius: var(--r-md); border: 1px solid var(--line); font-size: var(--fs-sm); line-height: 1.45; }
  .alert.fail { border-color: color-mix(in srgb, var(--fail) 60%, transparent); background: var(--fail-t); }
  .alert.info { background: var(--info-t); border-color: color-mix(in srgb, var(--info) 45%, transparent); }
  .alt { margin: 0; padding: var(--sp-2) var(--sp-2-5); border-top: 1px dashed var(--line); background: color-mix(in srgb, var(--warn) 7%, transparent); font-size: var(--fs-sm); display: flex; gap: var(--sp-2); align-items: flex-start; line-height: 1.45; }
  .alt:first-child { border-top: 0; }
  .alt.warn { background: var(--warn-t); }
  .callout { margin: 0; border-left: 3px solid var(--warn); background: var(--warn-t); padding: var(--sp-2) var(--sp-3); border-radius: 0 var(--r-md) var(--r-md) 0; font-size: var(--fs-sm); line-height: 1.5; }
  .callout.ok { border-color: var(--ok); background: var(--ok-t); }
  .callout.fail { border-color: var(--fail); background: var(--fail-t); }
  .callout.info { border-color: var(--info); background: var(--info-t); }
  .nameField { display: flex; align-items: center; gap: var(--sp-1-5); color: var(--muted); }
  .nameField :global(input) { width: 190px; font-size: var(--fs-sm); }
  .meta { font-size: var(--fs-sm); white-space: nowrap; }
  .blocked { color: var(--warn); white-space: normal; line-height: 1.35; min-width: 0; }
  @media (max-width: 820px) { .cols { flex-direction: column; overflow: auto; } .left { width: auto; border-right: 0; } .goals { max-height: 200px; } }
</style>
