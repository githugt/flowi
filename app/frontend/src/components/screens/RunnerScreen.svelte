<script lang="ts">
  import { onDestroy } from 'svelte'
  import Button from '../ui/Button.svelte'
  import Status from '../display/Status.svelte'
  import RunnerList from '../run/RunnerList.svelte'
  import RunnerSettings from '../run/RunnerSettings.svelte'
  import RunnerDryRun from '../run/RunnerDryRun.svelte'
  import RunnerK6 from '../run/RunnerK6.svelte'
  // The Run tab: "Run…" on a collection, a folder, a request or a flow. The person ticks and orders the steps, says where
  // the run goes (here, on a schedule, on a command line), what happens when a step fails, and starts it. Nothing about a
  // run is remembered after the tab closes: a flow keeps the order and the settings, and "Save as flow" keeps them.
  // Go holds the session and works everything out (internal/bridge/runner_*.go, internal/vm/runner*.go); each action
  // answers with the whole window, and a run sends it again as it goes, as the "runner" event. lib/runnerstate holds it
  // here, so other tabs can be worked in while a run goes.
  import { RunnerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { commandFor, footerLine } from '$lib/run/runner'
  import { runner } from '$lib/run/runnerstate.svelte'
  import { fuzzRun } from '$lib/run/fuzzrunstate.svelte'
  import { load } from '$lib/run/loadstate.svelte'
  import { runnerScreen } from '$lib/app/screens'
  import { copy } from '$lib/ui/clip'
  import { writesQuestion, writesUnknownQuestion } from '$lib/request/protect'
  import { ui } from '$lib/app/ui.svelte'
  import { errorText } from '$lib/app/errors'

  const view = $derived(runner.view)
  const running = $derived(view?.phase === 'running')
  const finished = $derived(view?.phase === 'finished')
  const main = $derived(view?.action)
  const act = runner.call
  // A load test is not a run of the window: its button turns into Stop while it goes and into New test when it ends.
  const loadRunning = $derived(main?.kind === 'load' && load.running)
  const loadLabel = $derived(main?.kind !== 'load' ? null : load.running ? 'Stop load test' : load.view?.phase === 'finished' ? 'New load test' : null)
  // The same for the fuzz of the list.
  const fuzzRunning = $derived(main?.kind === 'fuzz' && fuzzRun.running)
  const fuzzLabel = $derived(main?.kind !== 'fuzz' ? null : fuzzRun.running ? 'Stop sending' : fuzzRun.view?.phase === 'finished' ? 'New fuzz' : null)

  // One clock for the times that count up, ticking only while a run goes and this tab is shown.
  let now = $state(Date.now())
  let clock: ReturnType<typeof setInterval> | undefined
  $effect(() => {
    if (!running) return
    now = Date.now()
    clock = setInterval(() => (now = Date.now()), 1000)
    return () => clearInterval(clock)
  })
  onDestroy(() => clearInterval(clock))

  // What a dry run found, while its dialog is open.
  let dry = $state.raw<Awaited<ReturnType<typeof RunnerService.DryRun>> | null>(null)
  async function dryRun() {
    try {
      dry = await RunnerService.DryRun()
    } catch (e) {
      runner.failed = errorText(e)
    }
  }

  // The list as a k6 script, while its dialog is open.
  let k6 = $state.raw<Awaited<ReturnType<typeof RunnerService.K6>> | null>(null)
  async function exportK6() {
    runner.failed = ''
    try {
      k6 = await RunnerService.K6()
    } catch (e) {
      runner.failed = errorText(e)
    }
  }
  // Only the steps that did not pass, standing on what the others read. Against saved answers if the run used them.
  async function rerunFailed() {
    const v = view
    if (!v || runner.starting) return
    const go = (confirmed: boolean) => runner.start(() => RunnerService.RerunFailed(confirmed))
    if (v.protected && v.writes > 0) {
      ui.confirm(`Run on ${v.env}?`, writesQuestion(v.env, ['The steps that did not pass are sent again, and some steps of this list change data.']), () => void go(true), 'Run them')
      return
    }
    await go(false)
  }

  // A run in an environment that asks first lists the steps that change data before it goes; Go refuses it without the yes.
  // Stepped, it stops before each step.
  async function start(stepped = false) {
    const v = view
    if (!v || runner.starting) return
    if (v.protected) {
      let text = ''
      try {
        const lines = (await RunnerService.Writes()) ?? []
        if (lines.length) text = writesQuestion(v.env, lines)
      } catch {
        text = writesUnknownQuestion(v.env)
      }
      if (text) {
        ui.confirm(`Run on ${v.env}?`, text, () => void go([], true, stepped), 'Run it')
        return
      }
    }
    await go([], false, stepped)
  }
  // Against saved answers: the servers are answered by the replayer, so the same question is asked.
  async function startSaved(hosts: string[]) {
    const v = view
    if (!v || runner.starting) return
    if (v.protected && v.writes > 0) {
      ui.confirm(`Run on ${v.env}?`, writesQuestion(v.env, [`Steps that change data are answered by the replayer for ${hosts.join(', ')}; the rest go to their servers.`]), () => void go(hosts, true), 'Run it')
      return
    }
    await go(hosts, false)
  }
  const go = (hosts: string[], confirmed: boolean, stepped = false) =>
    runner.start(() => (hosts.length ? RunnerService.StartAgainstSaved(hosts, confirmed) : stepped ? RunnerService.StartStepped(confirmed) : RunnerService.Start(confirmed)))

  // The same list and settings again; a run that used saved answers uses them again.
  const rerun = () => (view?.result?.saved.length ? startSaved(view.result.saved) : start())
  async function keepGoing() {
    await act(RunnerService.SetFail('go'))
    await rerun()
  }

  function press() {
    switch (main?.kind) {
      case 'start':
        void start()
        break
      case 'rerun':
        void rerun()
        break
      case 'stop':
        void RunnerService.Cancel()
        break
      case 'next':
        void act(RunnerService.Next())
        break
      case 'schedule':
        void act(RunnerService.ScheduleIt())
        break
      case 'copy':
        if (view) copy(commandFor(view), 'the command')
        break
      case 'fuzz':
        if (fuzzRun.running) fuzzRun.cancel()
        else if (fuzzRun.view?.phase === 'finished') void fuzzRun.clear()
        else void fuzzRun.start()
        break
      case 'load':
        if (load.running) load.cancel()
        else if (load.view?.phase === 'finished') void load.clear()
        else void load.start()
        break
    }
  }

  const close = () => void app.requestClose(runnerScreen.id)
</script>

<div class="runner">
  <header class="head">
    <h2>Run</h2>
    {#if view}<span class="crumb" title={view.title}>{view.title}</span>{/if}
    <span class="sp"></span>
    {#if view?.protected}<span title={`${view.env} asks before steps that change data`}><Status tone="warn">{view.env} is protected</Status></span>{/if}
  </header>
  {#if view}
    <div class="cols">
      <RunnerList {view} {act} {now} />
      <RunnerSettings {view} {act} {now} startSaved={(host: string) => startSaved([host])} {keepGoing} />
    </div>
  {:else}
    <div class="cols"><p class="muted wait" role="status">{runner.failed ? '' : 'Opening…'}</p></div>
  {/if}
  <!-- Why the last thing asked was refused (a name to give, requests of several collections that cannot be kept as a flow). -->
  {#if runner.failed}<p class="alert fail" role="alert">{runner.failed}</p>{:else if view?.notice}<p class="alert fail" role="alert">{view.notice}</p>
  {:else if view?.info}
    <!-- Before: Go said what a button had done and nothing drew it, so a saved schedule looked like a dead click. -->
    <p class="alert ok" role="status">{view.info}{#if view.method === 'schedule'}{' '}<Button type="button" variant="link" onclick={() => app.openScreen('screen:schedules', 'Schedules')}>Open Schedules</Button>{/if}</p>
  {/if}
  <footer class="foot">
    {#if view}<span class="muted meta" role="status">{view.heldText || footerLine(view)}</span>{/if}
    <span class="sp"></span>
    {#if !running}<Button type="button" onclick={close}>Close</Button>{/if}
    {#if finished}<Button type="button" onclick={() => act(RunnerService.Back())} title="Back to the list and its settings, to change them before running">New run</Button>{/if}
    {#if finished && view?.result?.failed}<Button type="button" onclick={() => void rerunFailed()} disabled={runner.starting} title="Send only the steps that did not pass">Run failed again</Button>{/if}
    {#if main?.kind === 'start'}
      <Button type="button" variant="ghost" onclick={exportK6} disabled={!main.enabled} title="The ticked steps as a k6 load-test script">k6 script</Button>
      <Button type="button" onclick={dryRun} disabled={!main.enabled} title="See what each step would send, without sending anything">Dry run</Button>
      <Button type="button" onclick={() => void start(true)} disabled={!main.enabled || runner.starting} title="Send one step at a time">Step through</Button>
    {/if}
    {#if view?.held}
      <Button type="button" variant="danger" onclick={() => void RunnerService.Cancel()}>Stop</Button>
      <Button type="button" onclick={() => act(RunnerService.RunRest())} title="Send this step and the rest without stopping">Run the rest</Button>
    {/if}
    {#if main}
      <Button variant={main.kind === 'stop' || loadRunning || fuzzRunning ? 'danger' : 'primary'} type="button" onclick={press} loading={runner.starting && main.kind !== 'stop'} disabled={!main.enabled && !loadRunning && !fuzzRunning} title={main.reason}>{loadLabel ?? fuzzLabel ?? main.label}</Button>
    {/if}
  </footer>
</div>
{#if dry}<RunnerDryRun {dry} onclose={() => (dry = null)} />{/if}
{#if k6}<RunnerK6 {k6} onclose={() => (k6 = null)} />{/if}

<style>
  /* A tab is as wide as the window leaves it (the sidebar takes its share), so the two columns follow the tab's own width. */
  .runner { display: flex; flex-direction: column; height: 100%; min-height: 0; min-width: 0; container: runner / inline-size; }
  .head, .foot, .alert { box-sizing: border-box; }
  .head { display: flex; align-items: center; gap: var(--sp-2-5); padding: var(--sp-3) var(--sp-4); border-bottom: 1px solid var(--line); flex: none; }
  .head h2 { margin: 0; font-size: var(--fs-lg); font-weight: var(--fw-strong); }
  .crumb { color: var(--muted); min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .cols { flex: 1; min-height: 0; display: flex; }
  .wait { padding: var(--sp-4); }
  .foot { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-2-5) var(--sp-4); border-top: 1px solid var(--line); background: var(--chrome); flex: none; }
  .sp { flex: 1; }
  .meta { font-size: var(--fs-sm); min-width: 0; line-height: 1.35; }
  .alert { margin: 0; padding: var(--sp-1-5) var(--sp-4); font-size: var(--fs-sm); line-height: 1.45; flex: none; }
  .alert.ok { border-top: 1px solid color-mix(in srgb, var(--ok) 60%, transparent); background: var(--ok-t); }
  .alert.fail { border-top: 1px solid color-mix(in srgb, var(--fail) 60%, transparent); background: var(--fail-t); }
  @container runner (max-width: 760px) { .cols { flex-direction: column; overflow: auto; } }
</style>
