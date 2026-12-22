<script lang="ts">
  import ScreenPage from '../display/ScreenPage.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Button from '../ui/Button.svelte'
  import Toggle from '../ui/Toggle.svelte'
  import { onMount, untrack } from 'svelte'
  import Peek from '../display/Peek.svelte'
  import PeekList from '../display/PeekList.svelte'
  import { agoText } from '$lib/format/ago'
  import { live } from '$lib/app/live'
  import { SchedulesService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import { axisClock } from '$lib/format/until'
  import { resultRest, resultWord, runnerLabel as labelFor, SCHEDULES_OFF_NOTICE, SCHEDULES_OFF_ROW, scheduleStatus } from '$lib/run/schedulerow'
  import { openRunInInspector, runScheduleNow } from '$lib/home/needsyou'
  import Icon from '../display/Icon.svelte'
  import Skeleton from '../display/Skeleton.svelte'
  import RunStrip from '../run/RunStrip.svelte'
  import Verb from '../display/Verb.svelte'
  import { arrived as washed, changed, row, folding } from '$lib/ui/motion'
  import { copy } from '$lib/ui/clip'
  import { plural } from '$lib/format/plural'
  import { triggerCurl } from '$lib/run/triggercurl'
  import type { CronPreview, ScheduleView, SchedulesView } from '$lib/app/types'
  import { cronPreviewLine } from '$lib/run/cronpreview'
  import { debounced } from '$lib/app/debounce'

  let view = $state<SchedulesView>({ runner: { state: 'stopped', notes: [], upcoming: [], triggerAddr: '', error: '' }, schedules: [], recent: [], flows: [], environments: [], triggerAddr: '', hasToken: false })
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
  // One line is open at a time, in either list.
  let open = $state('')
  const toggle = (key: string) => (open = open === key ? '' : key)
  const tone = (status: string): 'ok' | 'bad' | 'warn' => (status === 'passed' ? 'ok' : status === 'running' || status === 'cancelled' ? 'warn' : 'bad')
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
  let token = $state('')

  // The firing offsets are minutes from when a view was made, so the strip needs to know how long ago that was.
  let viewAt = $state(Date.now())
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
  const SPAN_MINUTES = 24 * 60
  const hues = ['var(--accent)', 'var(--ok)', 'var(--warn)', 'var(--info)', 'var(--data)', 'var(--literal)']

  onMount(() => {
    const tick = setInterval(() => (now = Date.now()), 30_000)
    const stop = live<SchedulesView>('schedules', () => SchedulesService.State(), (v) => ((view = v), (arrived = true), (viewAt = Date.now()), (now = viewAt)))
    return () => (clearInterval(tick), stop())
  })

  // Where on the 24-hour strip each firing sits, as a percentage; those that have passed since the view was made drop off.
  function ticks(fires: number[]): number[] {
    const elapsed = (now - viewAt) / 60_000
    return fires.map((m) => ((m - elapsed) / SPAN_MINUTES) * 100).filter((p) => p >= 0 && p <= 100)
  }

  const blank = (): ScheduleView => ({ name: '', flow: '', collection: '', cron: '@daily', env: '', inputs: '', tz: '', disabled: false, onFailure: '', onSuccess: '', flowLabel: '', skips: 0, when: '', nextAt: '', fires: [], node: '', last: null, needs: [], needsEnv: '', needsNote: '', history: [], running: false })
  const edit = (s: ScheduleView) => ((editing = { old: s.name, s: { ...s } }), (problem = ''))

  // Picking a flow stores its id and the collection that makes it unambiguous.
  function pickFlow(value: string) {
    const f = view.flows.find((x) => x.collection + '/' + x.flow === value)
    if (f && editing) {
      editing.s.flow = f.flow
      editing.s.collection = f.collection
    }
  }

  async function save() {
    problem = (await SchedulesService.Save(editing!.old, $state.snapshot(editing!.s))) as string
    if (!problem) editing = null
  }

  const busiestFirst = $derived([...view.schedules].sort((a, b) => b.fires.length - a.fires.length))
  const running = $derived(view.runner.state === 'running' || view.runner.state === 'stopping')
  const busy = $derived(view.runner.state === 'starting' || view.runner.state === 'stopping')
  const runnerLabel = $derived(labelFor(view.runner.state))

  // A new token ends the old one at once: whatever calls the trigger with it starts failing. The user is asked first.
  function askToken() {
    if (!view.hasToken) return void makeToken()
    ui.confirm('Make a new token?', 'The current token stops working at once. Anything that calls the trigger with it must be given the new one.', makeToken, 'Make a new token')
  }
  const firstFlow = $derived(view.flows[0]?.flow ?? '')
  const curlLine = $derived(token ? triggerCurl(view.triggerAddr, firstFlow, token) : '')

  async function makeToken() {
    try {
      token = (await SchedulesService.NewToken()) as string
    } catch (e) {
      ui.fail(e)
    }
  }
</script>

<ScreenPage width={1020}>
  <header class="head">
    <div class="who">
      <h2>Schedules</h2>
      <p class="muted">Run flows on a timer while this window is open, or from <code>flowi serve</code>. They are kept in workspace.yaml.</p>
    </div>
    <div class="runner" class:on={running}>
      <Toggle framed tone="ok" checked={running} disabled={busy || (!running && !view.schedules.length)} aria-label={runnerLabel}
        title={running ? 'Turn schedules off' : view.schedules.length ? 'Turn schedules on: they run while this window is open' : 'Add a schedule first'}
        onchange={(on) => (on ? SchedulesService.StartRunner() : SchedulesService.StopRunner())}>{runnerLabel}</Toggle>
      <Button variant="primary" onclick={() => edit(blank())}>+ Add schedule</Button>
    </div>
  </header>
  {#if view.error}<p class="err">{view.error}</p>{/if}
  {#if !running && !busy && view.schedules.length}<p class="muted" role="status">{SCHEDULES_OFF_NOTICE}</p>{/if}
  {#if view.runner.error}<p class="err">{view.runner.error}</p>{/if}
  {#each view.runner.notes as n}<p class="muted">{n}</p>{/each}

  <div class="list">
    {#if view.schedules.length}
      <PeekList label="Schedules">
        {#each view.schedules as s (s.name)}
          {@const status = scheduleStatus(s, running, now)}
          {@const key = 's:' + s.name}
          <div class="row" class:off={s.disabled} in:row={{ quiet: !settled }} out:row use:washed={{ quiet: !settled }} use:changed={s.running ? 'running' : (s.last?.status ?? '')}>
            <Peek open={open === key} tone={s.disabled || !s.last ? (s.needs.length && !s.disabled ? 'warn' : '') : s.last.bad ? 'bad' : 'ok'} ontoggle={() => toggle(key)}>
              {#snippet head()}
                <span class="line">
                  <span class="what">
                    <strong>{s.name}</strong>
                    <span class="flow"><Verb verb="FLOW" compact /><span class="path" title={s.flowLabel || s.flow}>{s.flowLabel || s.flow}</span>{#if s.env}<b class="env">· {s.env}</b>{/if}</span>
                  </span>
                  <span class="flags">
                    {#if s.running}<span class="chip running blink">running now</span>
                    {:else if s.last}<span class="chip {s.last.bad ? 'bad' : 'good'}">{resultWord(s.last.status)}</span>{/if}
                    {#if s.needs.length && !s.disabled}<span class="chip warn">will fail</span>{/if}
                    {#if !s.disabled && !s.onFailure}<span class="chip warn" title="A failed run of this schedule is reported to nobody: set a webhook in Edit">tells nobody</span>{/if}
                  </span>
                  <span class="when">{s.when || s.cron}</span>
                  <!-- The last 14 runs, oldest to newest: a flaky schedule shows as a pattern where the newest result alone looks like a one-off. -->
                  <span class="c-strip">{#if s.history.length}<RunStrip marks={s.history} />{/if}</span>
                  <span class="next" class:dim={!status.firing}>
                    <!-- The line above the list already says schedules are off: a row says only "Off", with the words on hover. -->
                    <i style:background={status.firing ? hues[view.schedules.indexOf(s) % hues.length] : undefined}></i><span title={status.text}>{status.text === SCHEDULES_OFF_ROW ? 'Off' : status.text}</span>
                  </span>
                </span>
              {/snippet}
              <!-- What happened: the newest run of the flow in this environment. -->
              {#if s.last}
                <div class="result" class:bad={s.last.bad} title={`Started ${s.last.at}${s.last.env ? ' in ' + s.last.env : ''}`}><span><strong>{resultWord(s.last.status)}</strong> {resultRest(s.last, clock)}</span></div>
              {:else if s.node && !s.disabled}
                <div class="result none">No run yet in this environment</div>
              {/if}
              {#if s.running}
                <div class="result running" role="status"><i class="dot" aria-hidden="true"></i><span><strong>Running now</strong> in this window; the row reads its result when it ends</span></div>
              {/if}
              {#if s.needs.length && !s.disabled}<div class="result warn" role="status"><i class="ring" aria-hidden="true"></i><span>Will fail in {s.needsEnv || s.env}{s.env ? '' : ' (the default environment)'}: {s.needs.join(' · ')}</span></div>{/if}
              {#if s.needsNote && !s.disabled}<div class="result none" title="The values the flow reads are checked against an environment. This schedule names none.">{s.needsNote}</div>{/if}
              <p class="muted tell">
                <code>{s.cron}</code>{#if s.tz}{' '}<code>{s.tz}</code>{/if}
                {#if s.skips}{' · '}<span class="skips" title="These steps are marked Skip in the flow, so every run of it leaves them out: schedules, the CLI and CI">skips {plural(s.skips, 'step')}</span>{/if}
                {#if s.disabled}{' · '}off{:else if s.onFailure}{' · tells '}<code title="Where a failed run is reported when it runs from flowi serve">{s.onFailure.startsWith('env:') ? s.onFailure : 'a webhook'}</code>{/if}
              </p>
              <div class="acts">
                {#if s.last && s.node}<Button small variant={s.last.bad ? 'primary' : 'secondary'} title="Open the run in the run inspector, read against the last run that passed" onclick={() => void openRunInInspector(s.node, s.last!.run)}>Open the run</Button>{/if}
                <Button small loading={starting === s.name || s.running} disabled={!s.node} title={s.node ? 'Run this flow once, now, in this schedule\'s environment and with its inputs' : 'Its flow was not found, so it cannot run'} onclick={() => void runNow(s)}>Run now</Button>
                <Button small onclick={() => edit(s)}>Edit</Button>
                <Button small variant="danger" onclick={() => ui.confirm('Remove schedule', `Remove the schedule ${s.name}?`, () => SchedulesService.Remove(s.name))}>Remove</Button>
              </div>
            </Peek>
          </div>
        {/each}
      </PeekList>
    {:else}
      {#if arrived}
      <EmptyState icon="clock" title="No schedules yet" hint="A schedule runs a flow on a timer, for example a health check every five minutes. Choose + Add schedule, pick a flow and how often." compact />
      {:else}
        <Skeleton rows={3} label="Reading the schedules" />
      {/if}
    {/if}
  </div>

  {#if view.recent?.length}
    <h3>Recent runs</h3>
    <div class="list">
      <PeekList label="Recent runs of scheduled flows">
        {#each view.recent as r (r.schedule + r.run)}
          {@const key = 'r:' + r.schedule + r.run}
          <Peek open={open === key} tone={tone(r.status)} fresh={!!known && !known.has(r.run)} ontoggle={() => toggle(key)}>
            {#snippet head()}
              <span class="ago" title={r.at}>{agoText(r.at, clock)}</span>
              <span class="state"><span class="chip {tone(r.status) === 'ok' ? 'good' : tone(r.status)}">{resultWord(r.status)}</span></span>
              <strong class="name" title={r.schedule}>{r.schedule}</strong>
              <span class="flow">{r.flow}</span>
            {/snippet}
            <p class="muted">Started {r.at}. Runs of a scheduled flow are listed whoever started them.</p>
            {#if r.node}<div class="acts"><Button small variant="primary" onclick={() => void openRunInInspector(r.node, r.run)}>Open run</Button></div>{/if}
          </Peek>
        {/each}
      </PeekList>
    </div>
  {/if}

  {#if view.schedules.some((s) => s.fires.length)}
    <h3>Next 24 hours</h3>
    <div class="strip-card">
      <div class="strip" role="img" aria-label="When each schedule fires in the next 24 hours">
        <!-- The busiest schedule is drawn first so the rare ones stay visible on top of it. -->
        {#each busiestFirst as s (s.name)}
          {#each ticks(s.fires) as p}<i class="tick" class:rare={s.fires.length < 12} style:left={`${p}%`} style:background={hues[view.schedules.indexOf(s) % hues.length]}></i>{/each}
        {/each}
      </div>
      <div class="axis" title="Clock time on this machine">{#each axisClock(now, [0, 6, 12, 18, 24]) as t, i}<span>{i === 0 ? `now ${t}` : t}</span>{/each}</div>
      <div class="legend">{#each view.schedules.filter((s) => s.fires.length) as s (s.name)}<span><i style:background={hues[view.schedules.indexOf(s) % hues.length]}></i>{s.name}{#if s.tz}{' '}<small title="Fires by the clock of this zone">{s.tz}</small>{/if}</span>{/each}</div>
    </div>
  {/if}
  {#if running && view.runner.upcoming.length}
    <p class="muted">Next: {#each view.runner.upcoming as u, i}{i ? ' · ' : ''}<strong>{u.name}</strong> {u.at}{/each}</p>
  {/if}

  {#if editing}
    <form class="edit" onsubmit={(e) => { e.preventDefault(); save() }}>
      <h4>{editing.old ? 'Edit schedule' : 'New schedule'}</h4>
      <label><span>Name</span><TextInput bind:value={editing.s.name} invalid={nameBad} error={nameBad ? 'A name is letters, digits, dot, underscore and dash: use a dash where you would put a space.' : ''} /></label>
      <label><span>Flow</span>
        <Select value={editing.s.collection + '/' + editing.s.flow} onchange={(e) => pickFlow(e.currentTarget.value)}>
          <option value="/" disabled>Choose a flow…</option>
          {#each view.flows as f}<option value={f.collection + '/' + f.flow}>{f.label}</option>{/each}
        </Select>
      </label>
      <label><span>Cron (five fields, or @hourly, @daily …)</span><TextInput bind:value={editing.s.cron} mono /></label>
      {#if preview}{@const line = cronPreviewLine(preview)}{#if line.text}<p class={line.error ? 'err' : 'muted'} role={line.error ? 'alert' : 'status'}>{line.text}</p>{/if}{/if}
      <label><span>Environment (empty: the default)</span>
        <Select bind:value={editing.s.env}><option value="">default</option>{#each view.environments as e}<option value={e}>{e}</option>{/each}</Select>
      </label>
      <label><span>Time zone (IANA name; empty: this machine's)</span><TextInput bind:value={editing.s.tz} placeholder="Europe/Berlin" /></label>
      <label><span>Inputs (name=value, one per line)</span><textarea bind:value={editing.s.inputs} spellcheck="false"></textarea></label>
      <label><span>Tell when a run fails (webhook address, or env:NAME; empty: nobody)</span><TextInput bind:value={editing.s.onFailure} mono placeholder="env:SLACK_HOOK" /></label>
      <label><span>Tell when a run passes (same; empty: nobody)</span><TextInput bind:value={editing.s.onSuccess} mono placeholder="env:SLACK_HOOK" /></label>
      <p class="muted">A webhook address is a credential: env:NAME reads it from an environment variable of the machine that runs <code>flowi serve</code>.</p>
      <Toggle checked={editing.s.disabled} onchange={(on) => (editing!.s.disabled = on)}>Disabled</Toggle>
      {#if problem}<p class="err">{problem}</p>{/if}
      <div class="actions">
        <Button type="button" onclick={() => (editing = null)}>Cancel</Button>
        <Button variant="primary" type="submit">Save</Button>
      </div>
    </form>
  {/if}

  <details use:folding class="cli">
    <summary>Run them without the window</summary>
    <p class="muted">Closing this window stops the schedules above. To keep them running (on a server, or at login), start the same thing from a terminal:</p>
    <pre>flowi serve --no-replay</pre>
    <p class="muted">With a trigger token it also listens for <code>POST /flows/&lt;flow&gt;/run</code>. <code>flowi schedule ls</code> lists the schedules and when each fires next; <code>flowi schedule add</code> and <code>rm</code> change them. Restart <code>flowi serve</code> after changing the schedules.</p>
  </details>

  <h3>HTTP trigger</h3>
  <p class="muted">`flowi serve` listens on <code>{view.triggerAddr || '—'}</code>. Triggers stay off until a token exists.</p>
  <Button onclick={askToken}>{view.hasToken ? 'Make a new token' : 'Make a token'}</Button>
  {#if token}
    <p class="muted">Copy it now; it is shown once:</p>
    <pre>{token}</pre>
    <div class="tokenacts"><Button small onclick={() => void copy(token, 'the token')}>Copy token</Button><Button small onclick={() => void copy(curlLine, 'the curl line')}>Copy as curl</Button></div>
    <pre>{curlLine}</pre>
  {/if}
</ScreenPage>

<style>
  .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0 0 var(--sp-1-5); }
  /* The Remove button's text: --fail gave 3.2:1 on the red hover tint of the dark theme; --fail-text keeps 4.5:1. */
  .acts :global(button.danger) { color: var(--fail-text); }
  h3 { margin: calc(var(--sp-5) + var(--sp-0-5)) 0 var(--sp-2); font-size: var(--fs-lg); font-weight: var(--fw-strong); display: flex; justify-content: space-between; align-items: center; }
  h4 { margin: 0; }
  .head { display: flex; align-items: center; gap: calc(var(--sp-3) + var(--sp-0-5)); margin-bottom: var(--sp-3); flex-wrap: wrap; }
  .who { flex: 1; min-width: 260px; }
  .who h2 { margin: 0; font-size: var(--fs-xl); font-weight: var(--fw-strong); }
  .who .muted { margin: var(--sp-1) 0 0; max-width: 74ch; line-height: 1.5; }
  /* A list of schedules on a rail: a line for each, opened in place for what it did and what can be done with it. */
  .list { border-radius: var(--r-lg); background: var(--panel); box-shadow: inset 0 0 0 1px var(--line); padding: var(--sp-1-5) var(--sp-1-5) var(--sp-1-5) 0; container-type: inline-size; }
  .line { flex: 1; min-width: 0; display: grid; grid-template-columns: minmax(150px, 1.4fr) minmax(0, 1fr) minmax(100px, 1fr) 96px minmax(100px, 0.8fr); gap: var(--sp-2-5); align-items: center; }
  .flags { display: flex; flex-wrap: wrap; gap: var(--sp-1); }
  .ago { flex: none; width: 92px; color: var(--muted); font-size: var(--fs-sm); }
  /* Fixed widths, so the recent runs read as columns. */
  .state { flex: none; width: 108px; }
  .name { flex: none; width: 17ch; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .chip.bad { background: var(--fail-t); color: var(--fail-text); }
  .chip.good { background: var(--ok-t); color: var(--ok); }
  .chip.running { background: var(--tint-accent); color: var(--pending); }
  .flow { display: flex; align-items: center; gap: var(--sp-1-5); flex-wrap: wrap; margin: 0; font-size: var(--fs-sm); }
  .c-strip { min-height: 18px; }
  .what .flow { flex-wrap: nowrap; min-width: 0; }
  /* The kind and the environment are kept whole: only the flow's path gives way. */
  .what .flow > :global(*) { flex: none; }
  .what .flow > .path { flex: 0 1 auto; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .tell code { font-size: var(--fs-sm); overflow-wrap: anywhere; }
  .tell { margin: var(--sp-1) 0 var(--sp-2); }
  .chip { display: inline-flex; align-items: center; padding: 0 var(--sp-2); border-radius: var(--r-pill); font-size: var(--fs-sm); line-height: 18px; white-space: nowrap; }
  .chip.warn { background: var(--warn-t); color: var(--warn); }
  .tokenacts { display: flex; gap: var(--sp-2); }
  .row.off { opacity: 0.6; }
  .acts { display: flex; align-items: center; gap: var(--sp-1-5); }
  .what { min-width: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .what strong { font-size: var(--fs-md); }
  .result { display: flex; align-items: center; gap: var(--sp-1-5); font-size: var(--fs-sm); color: var(--muted); }
  .result strong { color: var(--muted); font-weight: var(--fw-strong); transition: color var(--t-base) var(--ease-out); }
  .result.bad strong { color: var(--fail-text); }
  .result.warn { color: var(--warn); }
  .result.running strong { color: var(--pending); }
  .result.running .dot { background: var(--pending); }
  .result .dot { flex: none; width: 7px; height: 7px; border-radius: 50%; background: var(--ok); transition: background-color var(--t-base) var(--ease-out); }
  /* A warning is a ring and a failure a filled dot, so the two differ by shape and not only by colour. */
  .result .ring { flex: none; width: 7px; height: 7px; box-sizing: border-box; border-radius: 50%; border: 2px solid var(--warn); }
  .when { font-size: var(--fs-sm); color: var(--muted); }
  .next { display: flex; align-items: center; gap: var(--sp-2); font-size: var(--fs-sm); color: var(--muted); }
  .next i { width: 7px; height: 7px; border-radius: 50%; background: var(--muted); }
  /* A row with no next run is told by its grey dot, not by fading its words: faded muted text fell under 4.5:1. */
  .strip-card { padding: calc(var(--sp-3) + var(--sp-0-5)) var(--sp-4); border-radius: var(--r-xl); background: var(--panel); box-shadow: inset 0 0 0 1px var(--line); }
  .strip { position: relative; height: 34px; border-radius: var(--r-md); background: var(--sunk); overflow: hidden; }
  .tick { position: absolute; top: 9px; width: 2px; height: 16px; border-radius: 1px; opacity: 0.8; }
  .tick.rare { top: 3px; width: 3px; height: 28px; opacity: 1; box-shadow: 0 0 0 1px var(--sunk); }
  .axis { display: flex; justify-content: space-between; margin-top: var(--sp-2); color: var(--muted); font: var(--fs-sm) var(--mono); }
  .legend { display: flex; gap: calc(var(--sp-3) + var(--sp-0-5)); margin-top: var(--sp-2-5); font-size: var(--fs-sm); color: var(--muted); }
  .legend span { display: flex; align-items: center; gap: var(--sp-1-5); }
  .legend small { font: var(--fs-sm) var(--mono); }
  .legend i { width: 8px; height: 8px; border-radius: 2px; }
  code, pre { font: var(--fs-sm) var(--mono); }
  pre { background: var(--bg); border: 1px solid var(--line); border-radius: var(--r-md); padding: var(--sp-2); -webkit-user-select: text; user-select: text; }
  .edit { border: 1px solid var(--accent); border-radius: var(--r-lg); padding: var(--sp-3); margin: var(--sp-2-5) 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  label { display: flex; flex-direction: column; gap: var(--sp-1); color: var(--muted); font-size: var(--fs-sm); }
  textarea { min-height: 70px; font: var(--fs-sm) var(--mono); }
  .actions { display: flex; gap: var(--sp-2); justify-content: flex-end; }
  .runner { display: flex; align-items: center; gap: var(--sp-2-5); flex: none; }
  .cli { margin: var(--sp-2) 0; font-size: var(--fs-sm); }
  .cli summary { cursor: default; color: var(--accent); }
  /* Last, so it wins over the rules above it: a narrow window keeps the name, the result and how often. */
  @container (max-width: 760px) {
    .line { grid-template-columns: minmax(0, 1fr) 110px 112px; }
    .c-strip, .next { display: none; }
  }
</style>
