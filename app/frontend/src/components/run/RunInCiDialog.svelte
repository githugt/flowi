<script lang="ts">
  // "Run in CI…": what to put in a pipeline to run what is open, as a person would type it. The command for the flow, the
  // collection or the marked rows, the same with a JUnit report, a job for GitHub Actions and one for GitLab CI, and the
  // environment variables that give the job the environment's secrets. It shows names only: a secret's value never
  // reaches this dialog. The commands use only flags `flowi run` and `flowi test` have (cli/internal/cli/).
  import { onMount } from 'svelte'
  import { CIService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { CIPlan, CITestOptions, CITestPlan } from '../../../bindings/github.com/githugt/flowi/app/internal/vm'
  import { errorText } from '$lib/app/errors'
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import Field from '../ui/Field.svelte'
  import CopyButton from '../ui/CopyButton.svelte'
  import Modal from '../ui/Modal.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Select from '../ui/Select.svelte'

  let { nodes, env, onclose }: { nodes: string[]; env: string; onclose: () => void } = $props()

  let plan = $state<CIPlan | null>(null)
  let problem = $state('')
  let job = $state<'github' | 'gitlab'>('github')
  // `flowi test` is the one command a CI job needs; `flowi run` is for one flow or a custom job.
  let mode = $state<'test' | 'run'>('test')
  let testPlan = $state<CITestPlan | null>(null)
  let jobsText = $state('1')
  let tags = $state('')
  let skipTags = $state('')
  let validate = $state<'' | 'warn' | 'error'>('')
  let failUnderText = $state('0')
  let failUndocumented = $state(false)
  let drift = $state(false)
  let failFast = $state(false)

  const words = (s: string) => s.split(/[\s,]+/).filter(Boolean)
  const options = $derived<CITestOptions>({
    jobs: Math.max(1, Math.floor(Number(jobsText)) || 1),
    tags: words(tags),
    skipTags: words(skipTags),
    validateResponses: validate,
    failUnder: Math.min(100, Math.max(0, Math.floor(Number(failUnderText)) || 0)),
    failUndocumented,
    drift,
    failFast,
  })

  onMount(async () => {
    try {
      plan = (await CIService.Plan(nodes, env)) as CIPlan
    } catch (e) {
      problem = errorText(e)
    }
  })

  // The plan is worked out in Go: ask again when an option changes.
  $effect(() => {
    const o = options
    let stale = false
    CIService.PlanTest(env, o).then(
      (p) => { if (!stale) testPlan = p as CITestPlan },
      (e) => { if (!stale) problem = errorText(e) },
    )
    return () => { stale = true }
  })
</script>

<Modal title="Run in CI" width={640} maxHeight="86vh" scroll {onclose}>
  {#if problem}
    <p class="problem" role="alert">{problem}</p>
  {:else if !plan}
    <p class="muted">Working out the command…</p>
  {:else}
    <p class="muted lead">Runs {plan.scope}{env ? ` in ${env}` : ''}. The job reads the collection from your repository, so commit it first.</p>
    {#if plan.empty}<p class="warn" role="alert">{plan.empty}</p>{/if}
    {#if plan.unshipped}<p class="warn" role="alert">{plan.unshipped}</p>{/if}

    <Segmented label="Command" value={mode} onpick={(id) => (mode = id as 'test' | 'run')} items={[{ id: 'test', label: 'flowi test (whole collection)' }, { id: 'run', label: 'flowi run (what is open)' }]} />
    {#if mode === 'test' && testPlan}
      <p class="muted small">`flowi test` validates, runs every flow, checks coverage and writes one report. It runs the whole collection, not only what is open.</p>
      <div class="opts">
        <Field label="Flows at once (--jobs)"><TextInput bind:value={jobsText} inputmode="numeric" label="Flows at once" /></Field>
        <Field label="Only tags (--tag)"><TextInput bind:value={tags} label="Only tags" placeholder="smoke, api" /></Field>
        <Field label="Skip tags (--skip-tag)"><TextInput bind:value={skipTags} label="Skip tags" placeholder="slow" /></Field>
        <Field label="Check responses (--validate-responses)">
          <Select bind:value={validate} label="Check responses"><option value="">off</option><option value="warn">warn</option><option value="error">error</option></Select>
        </Field>
        <Field label="Least coverage in percent (--fail-under)"><TextInput bind:value={failUnderText} inputmode="numeric" label="Least coverage" placeholder="0 (off)" /></Field>
      </div>
      <div class="checks">
        <Checkbox bind:checked={failUndocumented}>Fail on a status the API description does not document</Checkbox>
        <Checkbox bind:checked={drift}>Also check for drift (sends each flow twice)</Checkbox>
        <Checkbox bind:checked={failFast}>Stop after the first failure</Checkbox>
      </div>

      <h4>Command</h4>
      <div class="row"><code>{testPlan.command}</code><CopyButton small text={testPlan.command} what="the command" /></div>

      <h4>With the merged reports</h4>
      <p class="muted small">One JUnit file for CI's test report and one HTML page to share, for the whole command.</p>
      <div class="row"><code>{testPlan.reports}</code><CopyButton small text={testPlan.reports} what="the command with reports" /></div>

      <h4>Job file</h4>
      <p class="muted small">GitHub Actions installs flowi with the setup-flowi action (<code>githugt/flowi/.github/actions/setup-flowi@master</code>).</p>
      <Segmented label="CI system" value={job} onpick={(id) => (job = id as 'github' | 'gitlab')} items={[{ id: 'github', label: 'GitHub Actions' }, { id: 'gitlab', label: 'GitLab CI' }]} />
      <div class="snippet">
        <pre aria-label={job === 'github' ? 'GitHub Actions job' : 'GitLab CI job'}>{job === 'github' ? testPlan.github : testPlan.gitlab}</pre>
        <CopyButton small text={job === 'github' ? testPlan.github : testPlan.gitlab} what={job === 'github' ? 'the GitHub Actions job' : 'the GitLab CI job'} />
      </div>

      <h4>Exit codes</h4>
      <p class="muted small">The job fails on any code but 0. The first stage that failed decides the code.</p>
      <ul class="exits">
        {#each testPlan.exits as x (x.code)}<li><code>{x.code}</code> {x.meaning}</li>{/each}
      </ul>
    {:else if mode === 'run'}
    <h4>Command</h4>
    {#each plan.commands as c (c)}
      <div class="row"><code>{c}</code><CopyButton small text={c} what="the command" /></div>
    {/each}

    <h4>With a JUnit report</h4>
    <p class="muted small">CI shows a JUnit file as a test report. The file is written next to where the command runs.</p>
    {#each plan.junit as c (c)}
      <div class="row"><code>{c}</code><CopyButton small text={c} what="the command with a JUnit report" /></div>
    {/each}

    <h4>Job file</h4>
    <Segmented label="CI system" value={job} onpick={(id) => (job = id as 'github' | 'gitlab')} items={[{ id: 'github', label: 'GitHub Actions' }, { id: 'gitlab', label: 'GitLab CI' }]} />
    <div class="snippet">
      <pre aria-label={job === 'github' ? 'GitHub Actions job' : 'GitLab CI job'}>{job === 'github' ? plan.github : plan.gitlab}</pre>
      <CopyButton small text={job === 'github' ? plan.github : plan.gitlab} what={job === 'github' ? 'the GitHub Actions job' : 'the GitLab CI job'} />
    </div>
    {/if}

    <h4>Secrets the job needs</h4>
    {#if plan.secrets.length}
      <p class="muted small">Give the job each of these as a secret variable of your CI. Flowi shows the names only, never the values.</p>
      <ul class="secrets">
        {#each plan.secrets as s (s)}<li><code>{s}</code><CopyButton small text={s} what="the variable name" /></li>{/each}
      </ul>
    {:else if env}
      <p class="muted small">The environment {env} declares no secret, so the job needs none.</p>
    {:else}
      <p class="muted small">No environment is selected. Choose one to see the secrets it needs, named <code>FLOWI_SECRET_&lt;ENV&gt;_&lt;NAME&gt;</code>.</p>
    {/if}
  {/if}
  {#snippet actions()}
    <Button type="button" variant="primary" onclick={onclose}>Close</Button>
  {/snippet}
</Modal>

<style>
  h4 { margin: var(--sp-3) 0 var(--sp-1); font-size: var(--fs-sm); }
  .lead { margin: 0; }
  .small { font-size: var(--fs-sm); margin: 0 0 var(--sp-1); }
  .row { display: flex; align-items: center; gap: var(--sp-2); margin-bottom: var(--sp-1); }
  code { padding: var(--sp-1) var(--sp-2); border: 1px solid var(--line); border-radius: var(--r-md); background: var(--sunk); font: var(--fs-sm) var(--mono); -webkit-user-select: text; user-select: text; }
  .row code { flex: 1; min-width: 0; overflow-x: auto; white-space: nowrap; }
  .snippet { position: relative; margin-top: var(--sp-2); }
  .snippet :global(button) { position: absolute; top: var(--sp-1); right: var(--sp-1); }
  pre { margin: 0; padding: var(--sp-2); border: 1px solid var(--line); border-radius: var(--r-md); background: var(--sunk); font: var(--fs-sm) var(--mono); overflow: auto; max-height: 260px; -webkit-user-select: text; user-select: text; }
  .secrets { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .secrets li { display: flex; align-items: center; gap: var(--sp-2); }
  .opts { display: grid; grid-template-columns: 1fr 1fr; gap: var(--sp-2); margin: var(--sp-2) 0; }
  .checks { display: flex; flex-direction: column; gap: var(--sp-1); }
  .exits { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--fs-sm); }
  .problem { color: var(--fail-text); }
  .warn { margin: var(--sp-2) 0; color: var(--warn); }
</style>
