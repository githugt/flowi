<script lang="ts">
  import Button from '../ui/Button.svelte'
  import CliLine from '../code/CliLine.svelte'
  import Field from '../ui/Field.svelte'
  import Icon from '../display/Icon.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import RunnerSequence from './RunnerSequence.svelte'
  // The right side of the Run window: where the run goes, which environment, how many times, what a failure does, and
  // what to keep it as. After a start it is the progress, then the result. Simple shows what most runs need; Advanced adds
  // retries, a time limit, a wait between steps and the steps that change data. Every sentence comes from Go.
  import { RunnerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { runner } from '$lib/run/runnerstate.svelte'
  import { plural } from '$lib/format/plural'
  import FuzzRunPanel from './FuzzRunPanel.svelte'
  import LoadPanel from './LoadPanel.svelte'
  import { commandFor, dayNames, everyChoices, failChoices, failed as didFail, firstToShow, headline, runMethods, wholeNumber, elapsedText, type RunWindow } from '$lib/run/runner'
  import { millisText } from '$lib/flow/chain'

  let { view, act, now, startSaved, keepGoing }: { view: RunWindow; act: (p: Promise<unknown>) => Promise<void>; now: number; startSaved: (host: string) => Promise<void>; keepGoing: () => Promise<void> } = $props()

  // What is typed stays until Go sends back another value (a new list opens, or the answer changes it).
  let name = $derived(view.kept.name)
  // A menu that asked for "Save as a flow…" lands here with the name field ready to type in, once the form is drawn.
  let nameBox = $state<HTMLInputElement>()
  $effect(() => {
    if (runner.keepFocus && nameBox) {
      nameBox.focus()
      nameBox.select()
      runner.keepFocus = false
    }
  })
  let sName = $derived(view.schedule.name)
  let sAt = $derived(view.schedule.at)
  let iterations = $derived(String(view.iterations))
  let wait = $derived(String(view.wait))
  let timeout = $derived(String(view.timeout))

  const setup = $derived(view.phase === 'setup')
  const hasGroups = $derived(view.groups.some((g) => g.name))
  const fails = $derived(failChoices.filter((c) => c.id !== 'folder' || (app.advanced && hasGroups) || view.fail === 'folder'))
  const result = $derived(view.result)
  const command = $derived(commandFor(view))
  const sched = $derived(view.schedule)

  // Once a run has ended the step worth looking at is open, so the answer to "what failed" is on screen without a click.
  // Once for each run: a request the person shut is not opened again by the next update.
  let openedFor = 0
  $effect(() => {
    if (view.phase !== 'finished' || openedFor === view.runNo) return
    openedFor = view.runNo
    if (!runner.picked) runner.picked = firstToShow(view)
  })

  const pushSchedule = (every = sched.every, days = sched.days) => act(RunnerService.SetSchedule(sName, every, sAt, days))
  const toggleDay = (d: number) => pushSchedule(sched.every, sched.days.includes(d) ? sched.days.filter((x) => x !== d) : [...sched.days, d].sort())
  const done = $derived(result ? result.done : 0)
  const pct = (n: number) => (result && result.total ? `${(n / result.total) * 100}%` : '0%')
  // A load test and a fuzz run the ticked requests as they stand, with their own settings: iterations, what a failure does and the waits are for a run of the list.
  // Before: they were shown, and did nothing.
  const standing = $derived(view.method === 'load' || view.method === 'fuzz')
</script>

<section class="right" aria-label="How to run">
  <div class="rbody">
    {#if setup}
      <div class="sec">
        <h4>Where it runs</h4>
        <Segmented label="Where it runs" size="sm" items={runMethods} value={view.method} onpick={(id) => act(RunnerService.SetMethod(id))} />
      </div>

      <div class="grid">
        <Field label="Environment">
          <Select fill label="Environment" value={view.env} onchange={(e) => act(RunnerService.SetEnv(e.currentTarget.value))}>
            {#if !view.envs.includes(view.env)}<option value={view.env}>{view.env || 'No environment'}</option>{/if}
            {#each view.envs as e (e)}<option value={e}>{e}</option>{/each}
          </Select>
        </Field>
        {#if !standing}
        <Field label="Iterations">
          <div class="step">
            <Button type="button" small aria-label="Fewer iterations" disabled={view.iterations <= 1} onclick={() => act(RunnerService.SetIterations(view.iterations - 1))}>−</Button>
            <TextInput bind:value={iterations} label="Iterations" inputmode="numeric" onblur={() => act(RunnerService.SetIterations(wholeNumber(iterations, 1, 999, view.iterations)))} onenter={() => act(RunnerService.SetIterations(wholeNumber(iterations, 1, 999, view.iterations)))} />
            <Button type="button" small aria-label="More iterations" disabled={view.iterations >= 999} onclick={() => act(RunnerService.SetIterations(view.iterations + 1))}>+</Button>
          </div>
        </Field>
        {/if}
      </div>

      {#if view.protected && view.writes > 0 && !standing}
        <div class="note warn" role="note"><Icon name="alert" size="sm" /><div><b>{view.env}.</b> {plural(view.writes, 'step changes', 'steps change')} data. You will be asked to confirm before it starts.</div></div>
      {/if}

      {#if view.inputs.length}
        <div class="sec">
          <h4>The flow asks for</h4>
          {#each view.inputs as i (i.name)}
            <div class="ask">
              <code title={i.required ? 'No default: give it a value' : 'Has a default'}>{i.name}</code>
              <TextInput value={i.value} label={`Value of ${i.name}`} placeholder={i.required ? 'required' : 'the default'} onblur={(e) => (e.currentTarget as HTMLInputElement).value !== i.value && act(RunnerService.SetInput(i.name, (e.currentTarget as HTMLInputElement).value))} />
            </div>
          {/each}
        </div>
      {/if}

      {#if !standing}
      <div class="sec">
        <h4>If a step fails</h4>
        <Segmented label="If a step fails" size="sm" items={fails} value={view.fail} onpick={(id) => act(RunnerService.SetFail(id))} />
        {#if app.advanced}
          <div class="grid adv">
            <Field label="Try a failed step again">
              <Select fill label="Retries" value={view.retries} onchange={(e) => act(RunnerService.SetRetries(Number(e.currentTarget.value)))}>
                <option value={0}>Don’t retry</option>
                <option value={1}>Once</option>
                {#each [2, 3, 4, 5] as n (n)}<option value={n}>{n} times</option>{/each}
              </Select>
            </Field>
            <Field label="Wait between steps (ms)">
              <TextInput bind:value={wait} label="Wait between steps in milliseconds" inputmode="numeric" onblur={() => act(RunnerService.SetWait(wholeNumber(wait, 0, 60000, view.wait)))} onenter={() => act(RunnerService.SetWait(wholeNumber(wait, 0, 60000, view.wait)))} />
            </Field>
            <Field label="Time out a request after (s)">
              <TextInput bind:value={timeout} label="Time limit of a request in seconds, 0 for the requests' own" inputmode="numeric" placeholder="0 = as the request says" onblur={() => act(RunnerService.SetTimeout(wholeNumber(timeout, 0, 3600, view.timeout)))} onenter={() => act(RunnerService.SetTimeout(wholeNumber(timeout, 0, 3600, view.timeout)))} />
            </Field>
          </div>
        {/if}
      </div>
      {/if}

      {#if view.method === 'load'}
        <div class="sec">
          <h4>Load test</h4>
          <LoadPanel {view} />
        </div>
      {/if}

      {#if view.method === 'fuzz'}
        <div class="sec">
          <h4>Bad bodies</h4>
          <FuzzRunPanel {view} />
        </div>
      {/if}

      {#if view.method === 'schedule'}
        <div class="sec">
          <h4>Schedule</h4>
          <Field label="Name"><TextInput bind:value={sName} label="Schedule name" onblur={() => pushSchedule()} onenter={() => pushSchedule()} /></Field>
          <div class="grid">
            <Field label="Runs">
              <Select fill label="How often" value={sched.every} onchange={(e) => pushSchedule(e.currentTarget.value)}>
                {#each everyChoices as c (c.id)}<option value={c.id}>{c.label}</option>{/each}
              </Select>
            </Field>
            <Field label="At">
              <TextInput bind:value={sAt} label="Time of day, hours and minutes" placeholder="09:00" disabled={sched.every === 'hourly'} onblur={() => pushSchedule()} onenter={() => pushSchedule()} />
            </Field>
          </div>
          {#if sched.every === 'weekly'}
            <div class="days" role="group" aria-label="Days">
              {#each dayNames as d, n (d)}
                <Button type="button" small pressed={sched.days.includes(n)} onclick={() => toggleDay(n)}>{d}</Button>
              {/each}
            </div>
          {/if}
          {#if sched.error}
            <p class="hint bad" role="alert">{sched.error}</p>
          {:else if sched.words}
            <p class="hint">{sched.words} · as cron <code>{sched.cron}</code></p>
          {/if}
          <p class="hint">A schedule runs only while Flowi is open or <code>flowi serve</code> runs.</p>
        </div>
      {/if}

      <div class="sec">
        <h4>{view.method === 'schedule' || view.method === 'cli' ? 'The flow it runs' : 'Keep this as a flow'}</h4>
        {#if view.kept.saved}
          <div class="note ok" role="note">
            <div>
              {#if view.kept.own}This is the flow <b>{view.kept.name}</b>. Its order and settings are loaded. Changes here are for this run unless you update the flow.
              {:else}Kept as the flow <b>{view.kept.path}</b>, with its order and settings.{/if}
              {#if view.kept.dirty}<div class="acts"><Button type="button" small onclick={() => act(RunnerService.UpdateFlow())}>Update the flow with these</Button></div>{/if}
            </div>
          </div>
        {:else}
          <p class="hint">{view.method === 'schedule' || view.method === 'cli' ? 'A schedule and a command run a saved flow, so this list is saved as one first.' : 'Optional. Then a schedule, the command line and the app can all run it again.'}</p>
          <div class="keep">
            <TextInput bind:el={nameBox} bind:value={name} label="Flow name" placeholder="Name of the flow" />
            <Button type="button" onclick={() => act(RunnerService.SaveAsFlow(name))}>Save as flow</Button>
          </div>
        {/if}
      </div>

      {#if view.method === 'cli'}
        <div class="sec">
          <h4>Command line</h4>
          {#if command}
            <CliLine {command} />
            <p class="hint">The flow carries the order and the settings, so the command stays short. A CI job runs this same command.</p>
          {:else}
            <p class="hint">Save the list as a flow above and the command shows here.</p>
          {/if}
        </div>
      {/if}
    {:else if view.phase === 'running' && result}
      <div class="sec">
        <h4>Running</h4>
        <div class="big">{done} of {result.total}</div>
        <div class="bar" role="progressbar" aria-label="Steps that have ended" aria-valuemin="0" aria-valuemax={result.total} aria-valuenow={done}>
          <i class="ok" style:width={pct(result.passed)}></i><i class="fail" style:width={pct(result.failed)}></i>
        </div>
        <div class="stat"><div><small>Passed</small><b class="okc">{result.passed}</b></div><div><small>Failed</small><b>{result.failed}</b></div><div><small>Time</small><b>{elapsedText(result.since, now) || '0 s'}</b></div></div>
      </div>
      <div class="note" role="note"><div><b>{view.env || 'No environment'}</b>, {view.fail === 'go' ? 'keeps going on a failure' : view.fail === 'folder' ? 'skips the rest of a folder on a failure' : 'stops on the first failure'}.</div></div>
      <RunnerSequence {view} />
    {:else if result}
      <div class="sec">
        <h4>Result</h4>
        <div class="big" class:bad={didFail(result)} class:okc={!didFail(result)} role="status">{headline(result)}</div>
        <div class="bar"><i class="ok" style:width={pct(result.passed)}></i><i class="fail" style:width={pct(result.failed)}></i></div>
        <div class="stat"><div><small>Passed</small><b class="okc">{result.passed}</b></div><div><small>Failed</small><b>{result.failed}</b></div><div><small>Not run</small><b>{result.skipped}</b></div><div><small>Time</small><b>{millisText(result.millis)}</b></div></div>
      </div>
      {#if result.compared}<p class="hint" role="status">{result.compared}</p>{/if}
      {#if result.problem && !result.failed}<p class="note warn" role="alert">{result.problem}</p>{/if}
      {#if result.stopped}<div class="note warn" role="note"><Icon name="alert" size="sm" /><div>{result.stopped} <Button type="button" variant="link" onclick={() => void keepGoing()}>Run again and keep going</Button> to see the rest.</div></div>{/if}
      {#if result.saved.length}<div class="note" role="note"><div>This run used saved answers for <b>{result.saved.join(', ')}</b>.</div></div>{/if}
      {#if view.offer}
        <div class="note warn" role="note">
          <Icon name="alert" size="sm" />
          <div>
            <b>{view.offer.reason}</b> Run it again with that server answered from saved responses, to check the rest.
            <div class="acts"><Button type="button" small onclick={() => void startSaved(view.offer?.host ?? '')}>Run again, using saved answers</Button></div>
          </div>
        </div>
      {/if}
      <RunnerSequence {view} />
    {/if}
  </div>
</section>

<style>
  .right { flex: 1; min-width: 0; display: flex; flex-direction: column; min-height: 0; }
  .rbody { flex: 1; min-height: 0; overflow: auto; padding: calc(var(--sp-3) + var(--sp-0-5)) var(--sp-5); display: flex; flex-direction: column; gap: var(--sp-4); }
  .rbody > * { flex: none; max-width: 640px; }
  .rbody > :global(.seq) { max-width: none; }
  .sec { display: flex; flex-direction: column; gap: var(--sp-2); }
  .sec h4 { margin: 0; font-size: var(--fs-xs); letter-spacing: var(--ls-caps); text-transform: uppercase; color: var(--muted); }
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: var(--sp-3); }
  .grid.adv { margin-top: var(--sp-1-5); }
  .step { display: flex; gap: var(--sp-1-5); align-items: center; }
  .step :global(input) { width: 64px; text-align: center; }
  .ask { display: grid; grid-template-columns: 140px 1fr; gap: var(--sp-2); align-items: center; font-size: var(--fs-sm); }
  .keep { display: flex; gap: var(--sp-2); align-items: center; }
  .keep :global(input) { flex: 1; min-width: 0; }
  .days { display: flex; gap: var(--sp-1); }
  .hint { margin: 0; color: var(--muted); font-size: var(--fs-sm); line-height: 1.45; }
  .hint.bad { color: var(--fail-text); }
  .note { margin: 0; padding: var(--sp-2-5) var(--sp-3); display: flex; gap: var(--sp-2); border: 1px solid var(--line); border-radius: var(--r-lg); font-size: var(--fs-sm); line-height: 1.45; }
  .note.warn { border-color: color-mix(in srgb, var(--warn) 55%, transparent); background: var(--warn-t); }
  .note.ok { border-color: color-mix(in srgb, var(--ok) 55%, transparent); background: var(--ok-t); }
  .note :global(svg) { flex: none; margin-top: var(--sp-0-5); color: var(--warn); }
  .acts { display: flex; gap: var(--sp-2); margin-top: var(--sp-2); }
  .big { font-size: var(--fs-xl, 22px); font-weight: var(--fw-strong); }
  .big.bad { color: var(--fail-text); }
  .okc { color: var(--ok); }
  .bar { display: flex; height: 6px; border-radius: var(--r-pill); background: var(--sunk); overflow: hidden; }
  .bar i { display: block; height: 100%; }
  .bar .ok { background: var(--ok); }
  .bar .fail { background: var(--fail); }
  .stat { display: flex; gap: var(--sp-6); }
  .stat div { display: flex; flex-direction: column; }
  .stat small { color: var(--muted); font-size: var(--fs-sm); }
  .stat b { font-size: var(--fs-lg); }
  code { font-family: var(--mono); font-size: 0.92em; }
</style>
