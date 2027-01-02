<script lang="ts">
  import { errorText } from '$lib/app/errors'
  import ToolPage from '../display/ToolPage.svelte'
  import Tile from '../display/Tile.svelte'
  import Pill from '../display/Pill.svelte'
  import Explainer from '../display/Explainer.svelte'
  import Stat from '../display/Stat.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Button from '../ui/Button.svelte'
  import Toggle from '../ui/Toggle.svelte'
  import { onMount, untrack, tick } from 'svelte'
  import { agoText } from '$lib/format/ago'
  import { live } from '$lib/app/live'
  import { SchedulesService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import { app } from '$lib/app/app.svelte'
  import { markLook, resultRest, resultWord, runnerLabel as labelFor, SCHEDULES_OFF_NOTICE, scheduleStatus, type MarkLook } from '$lib/run/schedulerow'
  import { openRunInInspector, runScheduleNow } from '$lib/home/needsyou'
  import Icon from '../display/Icon.svelte'
  import Skeleton from '../display/Skeleton.svelte'
  import { arrived as washed, changed, row } from '$lib/ui/motion'
  import { copy } from '$lib/ui/clip'
  import { plural } from '$lib/format/plural'
  import { triggerCurl } from '$lib/run/triggercurl'
  import type { CronPreview, ScheduleView, SchedulesView } from '$lib/app/types'
  import { cronPreviewLine } from '$lib/run/cronpreview'
  import { debounced } from '$lib/app/debounce'

  let view = $state<SchedulesView>({ runner: { state: 'stopped', notes: [], upcoming: [], triggerAddr: '', error: '' }, schedules: [], recent: [], flows: [], notebooks: [], destinations: [], tokens: [], calls: [], environments: [], defaultEnv: '', triggerAddr: '', hasToken: false, hours: [], nowAt: 0, passRate: -1, attention: 0, nextName: '', nextIn: '' })
  // The first answer is not an empty list, and the schedules that come with it are not "added": they are not eased in.
  // `settled` is set after that first answer was drawn, so a schedule added after it is.
  let arrived = $state(false)
  let settled = $state(false)
  // The runs that were listed when the screen opened: one that is not among them has just happened, and says so.
  let known = $state.raw<Set<string> | null>(null)
  $effect(() => {
    if (!arrived) return
    settled = true
    known ??= untrack(() => new Set((view.recent ?? []).map((r) => r.run)))
  })
  // One schedule's details are open at a time.
  let open = $state('')
  const toggle = (name: string) => (open = open === name ? '' : name)
  let editing = $state<{ old: string; s: ScheduleView } | null>(null)
  // The line under the cron field: what it means and when it fires next, or why it cannot be used. The answer of an
  // older line never replaces the answer of a newer one.
  let preview = $state<CronPreview | null>(null)
  let previewSeq = 0
  const askPreview = debounced(async (cron: string, tz: string) => {
    const mine = ++previewSeq
    const p = (await SchedulesService.PreviewCron(cron, tz))
    if (mine === previewSeq) preview = p
  }, 250)
  $effect(() => {
    if (editing) askPreview(editing.s.cron, editing.s.tz)
    else preview = null
  })
  let problem = $state('')
  // The name is a file name and a word in the trigger's address, so it cannot hold a space; say so while it is typed.
  const nameBad = $derived(!!editing && /[^\p{L}\p{N}._-]/u.test(editing.s.name))
  // A trigger token's value is shown once, with its name, right after it is made. `naming` is the little form that
  // makes one.
  let token = $state('')
  let made = $state('')
  let naming = $state(false)
  let tokenName = $state('')
  let tokenProblem = $state('')

  let now = $state(Date.now())
  const clock = $derived(new Date(now))
  // The schedule whose "Run now" was pressed and has not started yet: its button waits, and cannot be pressed twice.
  let starting = $state('')
  async function runNow(s: ScheduleView) {
    starting = s.name
    try {
      await runScheduleNow(s)
    } finally {
      starting = ''
    }
  }
  // The colour a run or a schedule is drawn in; it is said in words beside it too.
  const HUES: Record<MarkLook, string> = { ok: 'var(--c-green)', bad: 'var(--fail)', warn: 'var(--c-amber)', muted: 'var(--muted)' }
  const hueOf = (status: string) => HUES[markLook(status)]

  // How a schedule stands, in one pill: off, running, what its last run did, or that its next one will fail.
  function standing(s: ScheduleView): { word: string; tone: string } {
    if (s.disabled) return { word: 'Off', tone: 'var(--muted)' }
    if (s.running) return { word: 'Running now', tone: 'var(--accent)' }
    if (s.last?.bad) return { word: resultWord(s.last.status), tone: 'var(--fail)' }
    if (s.needs.length) return { word: s.needs.some((n) => n.includes('(no value)')) ? 'Will fail: no secret' : 'Will fail: not defined', tone: 'var(--c-amber)' }
    if (s.last) return { word: resultWord(s.last.status), tone: hueOf(s.last.status) }
    return { word: 'Not run yet', tone: 'var(--muted)' }
  }
  // Who is told of a failure: a destination by its name. A schedule saved before destinations may name an address, which
  // is a credential and is not shown.
  const isAddress = (told: string) => /^https?:/.test(told)
  const heard = (s: ScheduleView) => (isAddress(s.onFailure) ? 'a webhook' : s.onFailure)
  const destinationsOf = (collection: string) => (view.destinations ?? []).filter((d) => d.collection === collection)
  // What a picker shows for a value that is none of the collection's destinations, so that saving keeps it.
  const otherTold = (told: string, collection: string) =>
    !told || destinationsOf(collection).some((d) => d.name === told) ? ''
    : isAddress(told) ? 'A webhook address (kept)'
    : told.startsWith('env:') ? `${told} (kept)`
    : `${told} (not found)`
  const percent = (at: number) => `${at * 100}%`

  onMount(() => {
    // A call over HTTP raises no event, so with tokens to call with, the list of calls is read again on the tick.
    const tick = setInterval(() => {
      now = Date.now()
      if (view.tokens?.length) void SchedulesService.State()
    }, 30_000)
    const stop = live<SchedulesView>('schedules', () => SchedulesService.State(), (v) => ((view = v), (arrived = true), (now = Date.now())))
    return () => (clearInterval(tick), stop())
  })

  const blank = (): ScheduleView => ({ name: '', flow: '', notebook: '', collection: '', cron: '@daily', env: '', inputs: '', tz: '', disabled: false, onFailure: '', onSuccess: '', flowLabel: '', skips: 0, when: '', nextAt: '', fires: [], node: '', last: null, needs: [], needsEnv: '', needsNote: '', history: [], running: false, past: [], ahead: [], laneNote: '' })
  // A schedule may name its flow and collection by name (one added from the command line does). The form works with
  // ids, so it starts from the flow Go matched: before, the Flow box was empty and no destination was offered.
  let nameEl = $state<HTMLInputElement>()
  // Why Save is off. Before: an empty schedule could be saved, and only the error that came back said what it lacked.
  const missing = $derived(!editing ? '' : !editing.s.name.trim() ? 'Give it a name' : !editing.s.notebook && !editing.s.flow ? 'Choose what it runs' : '')
  const CRON_PRESETS = [{ label: 'Every 5 minutes', cron: '*/5 * * * *' }, { label: 'Hourly', cron: '@hourly' }, { label: 'Daily', cron: '@daily' }, { label: 'Weekly', cron: '@weekly' }]
  // A tile says how the schedule stands. Before: it was a play triangle, which looked like a button that runs it.
  function mark(s: ScheduleView): string {
    if (s.disabled) return 'pause'
    if (s.running) return 'refresh'
    if (s.last?.bad) return 'cross'
    if (s.needs.length) return 'alert'
    return s.last ? 'check' : 'clock'
  }
  async function edit(s: ScheduleView) {
    const f = s.notebook ? undefined : view.flows.find((x) => x.label === s.flowLabel)
    const n = s.notebook ? view.notebooks?.find((x) => x.label === s.flowLabel) : undefined
    editing = { old: s.name, s: { ...s, ...(f && { flow: f.flow, collection: f.collection }), ...(n && { notebook: n.notebook, collection: n.collection }) } }
    problem = ''
    await tick()
    nameEl?.focus()
  }

  // The picker's value for what a schedule runs: a flow, a notebook, or nothing yet.
  const targetOf = (s: ScheduleView) => (s.notebook ? `notebook:${s.collection}/${s.notebook}` : s.flow ? `${s.collection}/${s.flow}` : '')

  // Picking a flow or notebook stores it and the collection that makes it unambiguous. A schedule runs one of the two,
  // and only a flow takes inputs.
  function pickTarget(value: string) {
    const f = view.flows.find((x) => x.collection + '/' + x.flow === value)
    const n = view.notebooks?.find((x) => `notebook:${x.collection}/${x.notebook}` === value)
    if (f && editing) Object.assign(editing.s, { flow: f.flow, notebook: '', collection: f.collection })
    if (n && editing) Object.assign(editing.s, { flow: '', notebook: n.notebook, collection: n.collection, inputs: '' })
  }

  const notebookTitle = (s: ScheduleView) => s.notebook.split('/').pop() ?? s.notebook

  async function save() {
    problem = (await SchedulesService.Save(editing!.old, $state.snapshot(editing!.s))) as string
    if (!problem) editing = null
  }

  const running = $derived(view.runner.state === 'running' || view.runner.state === 'stopping')
  const busy = $derived(view.runner.state === 'starting' || view.runner.state === 'stopping')
  const runnerLabel = $derived(labelFor(view.runner.state))

  // What the curl line can call: any flow or notebook.
  type Callable = { kind: 'flows' | 'notebooks'; name: string; collection: string; label: string }
  const notebooks = $derived<Callable[]>((view.notebooks ?? []).map((n) => ({ kind: 'notebooks' as const, name: n.notebook, collection: n.collection, label: n.label })))
  let called = $state(0)
  const callable = $derived<Callable[]>([...view.flows.map((f) => ({ kind: 'flows' as const, name: f.flow, collection: f.collection, label: f.label })), ...notebooks])
  const curlLine = $derived.by(() => {
    if (!token) return ''
    const t = callable[called]
    const shared = !!t && callable.some((o) => o !== t && o.kind === t.kind && o.name === t.name)
    return triggerCurl(view.triggerAddr, t?.name ?? '', token, t?.kind, shared ? t.collection : '')
  })
  async function makeToken() {
    const name = tokenName.trim()
    if (!name) return
    tokenProblem = ''
    try {
      token = (await SchedulesService.NewToken(name)) as string
      made = name
      naming = false
      tokenName = ''
    } catch (e) {
      tokenProblem = errorText(e)
    }
  }

  async function switchToken(name: string, disabled: boolean) {
    tokenProblem = (await SchedulesService.SetTokenDisabled(name, disabled)) as string
  }

  function removeToken(name: string) {
    ui.confirm('Remove token', `Remove the token ${name}? Anything that calls with it stops working.`, async () => {
      tokenProblem = (await SchedulesService.RemoveToken(name)) as string
      if (name === made) token = ''
    }, 'Remove')
  }
</script>

{#snippet told(value: string, collection: string)}
  <option value="">Nobody</option>
  {#each destinationsOf(collection) as d}<option value={d.name}>{d.name} · {d.kind}</option>{/each}
  {#if otherTold(value, collection)}<option {value}>{otherTold(value, collection)}</option>{/if}
{/snippet}

<ToolPage title="Schedules" sub="Flows and notebooks that run by themselves" tone="var(--c-sky)">
  {#snippet actions()}
    <Toggle checked={running} disabled={busy || (!running && !view.schedules.length)} aria-label={runnerLabel}
      title={running ? 'Turn schedules off' : view.schedules.length ? 'Turn schedules on: they run while this window is open' : 'Add a schedule first'}
      onchange={(on) => (on ? SchedulesService.StartRunner() : SchedulesService.StopRunner())}>{runnerLabel}</Toggle>
    <Button variant="primary" onclick={() => edit({ ...blank(), env: app.tree?.selected ?? '' })}><Icon name="plus" size="sm" />New schedule</Button>
  {/snippet}

  {#if view.error}<p class="banner bad" role="alert">{view.error}</p>{/if}
  {#if view.runner.error}<p class="banner bad" role="alert">{view.runner.error}</p>{/if}
  {#if !running && !busy && view.schedules.length}
    <div class="banner warn" role="status">
      <Icon name="alert" size="sm" /><span class="grow">{SCHEDULES_OFF_NOTICE}</span>
      <Button small onclick={() => SchedulesService.StartRunner()}>Turn on</Button>
    </div>
  {/if}
  {#each view.runner.notes as n}<p class="muted small">{n}</p>{/each}

  {#if editing}
    <form class="card" style:--edge="var(--c-sky)" onsubmit={(e) => { e.preventDefault(); save() }}>
      <h3>{editing.old ? `Edit ${editing.old}` : 'New schedule'}</h3>
      <div class="grid2">
        <label>Name<TextInput bind:el={nameEl} bind:value={editing.s.name} invalid={nameBad} error={nameBad ? 'A name is letters, digits, dot, underscore and dash: use a dash where you would put a space.' : ''} /></label>
        <label>Flow or notebook
          <Select value={targetOf(editing.s)} onchange={(e) => pickTarget(e.currentTarget.value)}>
            <option value="" disabled>Choose what to run…</option>
            {#if view.flows.length}<optgroup label="Flows">{#each view.flows as f}<option value={f.collection + '/' + f.flow}>{f.label}</option>{/each}</optgroup>{/if}
            {#if view.notebooks?.length}<optgroup label="Notebooks">{#each view.notebooks as n}<option value={`notebook:${n.collection}/${n.notebook}`}>{n.label}</option>{/each}</optgroup>{/if}
          </Select>
        </label>
        <div>
          <label>Cron (five fields, or @hourly, @daily …)<TextInput bind:value={editing.s.cron} mono /></label>
          <div class="row wrap presets" role="group" aria-label="How often">
            {#each CRON_PRESETS as c (c.cron)}<Button type="button" small variant="ghost" aria-pressed={editing.s.cron === c.cron} onclick={() => (editing!.s.cron = c.cron)}>{c.label}</Button>{/each}
          </div>
        </div>
        <label>Environment
          <!-- A new schedule starts on the environment in use. Before: it started on "default", which often was none. -->
          <Select bind:value={editing.s.env}><option value="">{view.defaultEnv ? `The default (${view.defaultEnv})` : 'No environment'}</option>{#each view.environments as e}<option value={e}>{e}</option>{/each}</Select>
        </label>
        <label>Time zone (IANA name; empty: this machine's)<TextInput bind:value={editing.s.tz} placeholder="Europe/Berlin" /></label>
        {#if !editing.s.notebook}<label>Inputs (name=value, one per line)<textarea bind:value={editing.s.inputs} spellcheck="false" rows="2"></textarea></label>{/if}
        <label>Tell when a run fails
          <Select bind:value={editing.s.onFailure}>{@render told(editing.s.onFailure, editing.s.collection)}</Select>
        </label>
        <label>Tell when a run passes
          <Select bind:value={editing.s.onSuccess}>{@render told(editing.s.onSuccess, editing.s.collection)}</Select>
        </label>
      </div>
      {#if preview}{@const line = cronPreviewLine(preview)}{#if line.text}<p class="small" class:err={line.error} class:muted={!line.error} role={line.error ? 'alert' : 'status'}>{line.text}</p>{/if}{/if}
      <p class="muted small">
        {#if editing.s.collection && !destinationsOf(editing.s.collection).length}This collection has no destinations yet.{:else}Set up Slack, Teams, PagerDuty or a webhook once, and pick it here.{/if}
        <Button type="button" variant="link" onclick={() => app.openScreen('screen:destinations', 'Destinations')}>Open Destinations</Button>
      </p>
      {#if problem}<p class="banner bad" role="alert">{problem}</p>{/if}
      <div class="row between">
        <!-- Named for what "on" means. Before: a switch called Disabled, off to enable. -->
        <Toggle checked={!editing.s.disabled} onchange={(on) => (editing!.s.disabled = !on)}>Enabled</Toggle>
        <div class="row">
          <Button type="button" variant="ghost" onclick={() => (editing = null)}>Cancel</Button>
          <Button variant="primary" type="submit" disabled={!!missing || nameBad} title={missing || undefined}>Save</Button>
        </div>
      </div>
    </form>
  {/if}

  {#if view.schedules.length}
    <Explainer name="schedules-stats" title="Summary" summary={`${view.schedules.length} ${view.schedules.length === 1 ? 'schedule' : 'schedules'} · ${view.attention} ${view.attention === 1 ? 'needs' : 'need'} attention · ${running ? `next in ${view.nextIn || '—'}` : 'off'}`}>
      <div class="stats">
        <Stat value={view.schedules.length} label={view.schedules.length === 1 ? 'schedule' : 'schedules'} />
        <Stat value={view.passRate < 0 ? '—' : `${view.passRate}%`} label="passed, last 7 days" tone={view.passRate < 0 ? undefined : view.passRate >= 90 ? 'var(--c-green)' : 'var(--c-amber)'} />
        <Stat value={view.attention} label={view.attention === 1 ? 'needs attention' : 'need attention'} tone={view.attention ? 'var(--fail)' : undefined} />
        {#if running}<Stat value={view.nextIn || '—'} label="until next run" sub={view.nextName} tone="var(--c-sky)" />
        {:else}<Stat value="Off" label="nothing will run" tone="var(--warn)" />{/if}
      </div>
    </Explainer>

    <div class="card flush">
      <div class="tl-hours" aria-hidden="true"><span></span><div>{#each view.hours as h}<span>{h}</span>{/each}</div></div>
      {#each view.schedules as s (s.name)}
        {@const st = standing(s)}
        {@const status = scheduleStatus(s, running, now)}
        <div class="sched" class:off={s.disabled} in:row={{ quiet: !settled }} out:row use:washed={{ quiet: !settled }} use:changed={s.running ? 'running' : (s.last?.status ?? '')}>
          <div class="tl-row">
            <button type="button" class="who" aria-expanded={open === s.name} title={status.text} onclick={() => toggle(s.name)}>
              <Tile icon={mark(s)} tone={st.tone} size={30} />
              <span class="names"><b>{s.name}</b><small>{s.notebook ? 'Notebook · ' : ''}{s.flowLabel || s.flow || s.notebook}{s.env ? ` · ${s.env}` : ''}</small></span>
            </button>
            <div class="lane" role="img" aria-label={`${s.name}: ${s.past.length} run${s.past.length === 1 ? '' : 's'} lately, ${running ? `${s.ahead.length} ahead` : 'schedules are off'}`}>
              <span class="now" style:left={percent(view.nowAt)}></span>
              {#each s.past as m}<i class="past" style:--c={hueOf(m.status)} style:left={percent(m.at)} title={resultWord(m.status)}></i>{/each}
              {#each running ? s.ahead : [] as m}<i class="next" style:--c="var(--c-sky)" style:left={percent(m.at)}></i>{/each}
              {#if s.laneNote}<span class="note muted small">{s.laneNote}</span>{/if}
            </div>
            <div class="tl-end">
              <Pill tone={st.tone}>{st.word}</Pill>
              {#if !s.disabled}
                {#if s.onFailure}<Pill tone="var(--c-purple)" icon="bell" title="A failed run is reported here">{heard(s)}</Pill>
                {:else}<span class="nobody"><Button variant="link" title="A failed run of this schedule is reported to nobody: choose a destination" onclick={() => edit(s)}><Icon name="bell" size="xs" />tells nobody · add</Button></span>{/if}
              {/if}
            </div>
          </div>
          {#if open === s.name}
            <div class="more">
              {#if s.last}
                <p class="result" class:bad={s.last.bad} title={`Started ${s.last.at}${s.last.env ? ' in ' + s.last.env : ''}`}><strong>{resultWord(s.last.status)}</strong> {resultRest(s.last, clock)}</p>
              {:else if s.node && !s.disabled}
                <p class="result muted">No run yet in this environment</p>
              {/if}
              {#if s.last?.note && s.last.bad}<p class="result muted">{s.last.note}</p>{/if}
              {#if s.running}<p class="result running" role="status"><strong>Running now</strong> in this window; the row reads its result when it ends</p>{/if}
              {#if s.needs.length && !s.disabled}<p class="result warn" role="status">Will fail in {s.needsEnv || s.env}{s.env ? '' : ' (the default environment)'}: {s.needs.join(' · ')}</p>{/if}
              {#if s.needsNote && !s.disabled}<p class="result muted" title="The values the flow reads are checked against an environment. This schedule names none.">{s.needsNote}</p>{/if}
              <p class="muted small">
                {s.when || s.cron} · <code>{s.cron}</code>{#if s.tz}{' '}<code>{s.tz}</code>{/if} · {status.text}
                {#if s.skips}{' · '}<span title="These steps are marked Skip in the flow, so every run of it leaves them out: schedules, the CLI and CI">skips {plural(s.skips, 'step')}</span>{/if}
                {#if s.onFailure && !s.disabled}{' · tells '}<code>{heard(s)}</code>{/if}
              </p>
              <div class="row wrap">
                {#if s.notebook}
                  {#if s.node}<Button title="Open the notebook this schedule runs. A scheduled run does not change its file." onclick={() => app.openScreen(s.node, notebookTitle(s))}><Icon name="docs" size="sm" />Open the notebook</Button>{/if}
                  <Button loading={starting === s.name || s.running} disabled={!s.node} title={s.node ? "Run this notebook once, now, in this schedule's environment. Its file is not changed." : 'Its notebook was not found, so it cannot run'} onclick={() => void runNow(s)}><Icon name="play" size="sm" />Run now</Button>
                {:else}
                  {#if s.last && s.node}<Button variant={s.last.bad ? 'primary' : 'secondary'} title="Open the run in the run inspector, read against the last run that passed" onclick={() => void openRunInInspector(s.node, s.last!.run)}>Open the run</Button>{/if}
                  <Button loading={starting === s.name || s.running} disabled={!s.node} title={s.node ? "Run this flow once, now, in this schedule's environment and with its inputs" : 'Its flow was not found, so it cannot run'} onclick={() => void runNow(s)}><Icon name="play" size="sm" />Run now</Button>
                {/if}
                <Button onclick={() => edit(s)}>Edit</Button>
                <Button variant="danger" onclick={() => ui.confirm('Remove schedule', `Remove the schedule ${s.name}?`, () => SchedulesService.Remove(s.name), 'Remove')}><Icon name="trash" size="sm" />Remove</Button>
              </div>
              {#if view.recent?.some((r) => r.schedule === s.name)}
                <div class="runs" role="group" aria-label={`Recent runs of ${s.name}`}>
                  {#each view.recent.filter((r) => r.schedule === s.name) as r (r.run)}
                    <div class="row" class:arrived={!!known && !known.has(r.run)}>
                      <Pill tone={hueOf(r.status)}>{resultWord(r.status)}</Pill>
                      <span class="grow small" title={r.at}>{agoText(r.at, clock)}</span>
                      {#if r.node && !r.notebook}<Button variant="ghost" onclick={() => void openRunInInspector(r.node, r.run)}>Open run</Button>{/if}
                    </div>
                  {/each}
                </div>
              {/if}
            </div>
          {/if}
        </div>
      {/each}
    </div>
    {#if running && view.runner.upcoming.length}
      <p class="muted small">Next: {#each view.runner.upcoming as u, i}{i ? ' · ' : ''}<b>{u.name}</b> {u.at}{/each}</p>
    {/if}
  {:else}
    {#if arrived}
      <EmptyState icon="clock" title="No schedules yet" hint="A schedule runs a flow or a notebook on a timer, for example a health check every five minutes. Choose New schedule, pick what to run and how often." compact />
    {:else}
      <Skeleton rows={3} label="Reading the schedules" />
    {/if}
  {/if}

  <div class="card row">
    <Tile icon="clock" tone="var(--c-sky)" size={32} />
    <div>
      <b>Command line</b>
      <small><code>flowi serve</code> runs your schedules when the app is closed. No token needed.</small>
    </div>
  </div>

  <div class="card triggers">
    <div class="row between">
      <div class="row">
        <Tile icon="hooks" tone="var(--c-blue)" size={32} />
        <div>
          <b>External triggers</b>
          <small>Other programs, such as a CI job, run a flow or notebook by calling <code>{view.triggerAddr || '—'}</code> with a token, while Schedules is on or <code>flowi serve</code> runs.</small>
        </div>
      </div>
      <div class="row">
        <Pill title="Calls over HTTP are refused until a token is on">{view.hasToken ? 'HTTP trigger on' : 'HTTP trigger off'}</Pill>
        <Button onclick={() => ((naming = true), (tokenProblem = ''))}><Icon name="key" size="sm" />New token</Button>
      </div>
    </div>
    {#if naming}
      <form class="row wrap" onsubmit={(e) => { e.preventDefault(); void makeToken() }}>
        <TextInput bind:value={tokenName} label="Token name" placeholder="ci" mono />
        <Button variant="primary" type="submit" disabled={!tokenName.trim()}>Make</Button>
        <Button type="button" variant="ghost" onclick={() => (naming = false)}>Cancel</Button>
        <span class="muted small">One for each system that calls, so one can be turned off without the others.</span>
      </form>
    {/if}
    {#if tokenProblem}<p class="banner bad" role="alert">{tokenProblem}</p>{/if}
    {#if view.tokens?.length}
      <ul class="tokens" aria-label="Tokens">
        {#each view.tokens as t (t.name)}
          <li class="row between" class:off={t.disabled}>
            <div>
              <b class="mono">{t.name}</b>
              <small>{[t.lastUsed ? `last called ${t.lastUsed}` : 'no calls yet', t.note].filter(Boolean).join(' · ')}</small>
            </div>
            <div class="row">
              <Toggle checked={!t.disabled} aria-label={`${t.name} enabled`} onchange={(on) => void switchToken(t.name, !on)}>{t.disabled ? 'Disabled' : 'Enabled'}</Toggle>
              <Button variant="ghost" danger aria-label={`Remove ${t.name}`} title="Remove this token" onclick={() => removeToken(t.name)}><Icon name="trash" size="sm" /></Button>
            </div>
          </li>
        {/each}
      </ul>
    {/if}
    {#if view.calls?.length}
      <div class="calls" role="group" aria-label="Recent calls">
        <small>Recent calls</small>
        {#each view.calls as c}
          <div class="row wrap">
            <span class="muted small when">{c.ago}</span>
            <Pill tone={c.refused ? 'var(--c-amber)' : 'var(--c-blue)'}>{c.token}</Pill>
            <span class="small">{c.target}</span>
            {#if c.refused}<span class="small refused">refused: {c.refused}</span>{/if}
          </div>
        {/each}
      </div>
    {/if}
  </div>
  {#if token}
    <div class="card">
      <p class="muted small">Token <b>{made}</b>. Copy it now; it is shown once:</p>
      <pre class="code mono">{token}</pre>
      {#if callable.length}
        <label>The curl line runs
          <Select value={String(called)} onchange={(e) => (called = Number(e.currentTarget.value))}>
            {#if view.flows.length}<optgroup label="Flows">{#each callable as c, i}{#if c.kind === 'flows'}<option value={String(i)}>{c.label}</option>{/if}{/each}</optgroup>{/if}
            {#if notebooks.length}<optgroup label="Notebooks">{#each callable as c, i}{#if c.kind === 'notebooks'}<option value={String(i)}>{c.label}</option>{/if}{/each}</optgroup>{/if}
          </Select>
        </label>
      {/if}
      <div class="row">
        <Button onclick={() => void copy(token, 'the token')}>Copy token</Button>
        <Button onclick={() => void copy(curlLine, 'the curl line')}>Copy as curl</Button>
      </div>
      <pre class="code mono">{curlLine}</pre>
    </div>
  {/if}
</ToolPage>

<style>
  .presets { margin-top: var(--sp-1); }
  .sched.off { opacity: 0.6; }
  .who { display: flex; align-items: center; gap: var(--sp-2-5); min-width: 0; background: none; border: 0; padding: 0; font: inherit; color: var(--text); text-align: left; cursor: pointer; }
  .names { display: block; min-width: 0; overflow-wrap: anywhere; }
  .names b { display: block; }
  .lane .note { padding-left: var(--sp-3); }
  .nobody :global(button) { min-height: 24px; display: inline-flex; align-items: center; gap: var(--sp-1); color: var(--c-amber); font-size: var(--fs-sm); }
  .more { display: flex; flex-direction: column; gap: var(--sp-2); padding: var(--sp-1) var(--sp-4) var(--sp-3) calc(var(--sp-8) + var(--sp-6)); }
  .result.bad strong { color: var(--fail-text); }
  .result.warn { color: var(--c-amber); }
  .result.running strong { color: var(--pending); }
  .runs { display: flex; flex-direction: column; gap: var(--sp-1); border-top: 1px solid var(--line); padding-top: var(--sp-2); }
  .err { color: var(--fail-text); }
  code { font: var(--fs-sm) var(--mono); }
  .triggers { display: flex; flex-direction: column; gap: var(--sp-3); }
  .tokens { list-style: none; margin: 0; padding: 0; }
  .tokens li { border-top: 1px solid var(--line); padding: var(--sp-2) 0; }
  .tokens li.off b { color: var(--muted); }
  .calls { display: flex; flex-direction: column; gap: var(--sp-1); border-top: 1px solid var(--line); padding-top: var(--sp-2); }
  .when { min-width: 7em; }
  .refused { color: var(--c-amber); }
  pre { -webkit-user-select: text; user-select: text; overflow-x: auto; }
</style>
