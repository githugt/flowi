<script lang="ts">
  import Mark from '../display/Mark.svelte'
  // "Try a call": a sample call, and which example the replayer would answer it with, and why. The choosing is done by
  // the replayer's own code (Go), so what is shown here is never a second, different opinion.
  import AreaField from '../ui/AreaField.svelte'
  import Field from '../ui/Field.svelte'
  import Select from '../ui/Select.svelte'
  import Status from '../display/Status.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Toggle from '../ui/Toggle.svelte'
  import { errorText } from '$lib/app/errors'
  import { ExamplesService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { ExampleKind, ExampleTry, ExamplesList } from '$lib/app/types'

  // `listed` is the list of examples this answers from: a new one (an example added, deleted, starred or changed) asks again.
  // Before: only a change of the sample asked, so "Answers: 200" went on naming an example that was deleted, and a new one never answered.
  let { node, kind, listed }: { node: string; kind: ExampleKind; listed: ExamplesList } = $props()

  let body = $state('')
  let steer = $state<'none' | 'example' | 'status'>('none')
  let value = $state('')
  let sequence = $state(false)
  let answer = $state.raw<ExampleTry | null>(null)
  let problem = $state('')

  // The sample is sent to Go a moment after the last change; a late answer to an older call is dropped.
  let latest = 0
  $effect(() => {
    void listed
    const call = { body, example: steer === 'example' ? value : '', status: steer === 'status' ? Number(value) || 0 : 0, sequence }
    const mine = ++latest
    const timer = setTimeout(async () => {
      try {
        const got = (await ExamplesService.Try(node, call.body, '', call.example, call.status, call.sequence))
        if (mine === latest) [answer, problem] = [got, '']
      } catch (e) {
        if (mine === latest) problem = errorText(e)
      }
    }, 250)
    return () => clearTimeout(timer)
  })

  const mark: Record<string, string> = { yes: '✓', no: '✗', none: '–' } as const
</script>

<section class="try" aria-label={kind.tryTitle}>
  <header>
    <h3>{kind.tryTitle}</h3>
    <span class="muted">The same picking the replayer does.</span>
    <span class="spacer"></span>
    <Toggle checked={sequence} onchange={(on) => (sequence = on)} title="Answer repeated calls with the responses in turn">Sequence mode</Toggle>
  </header>
  <div class="grid">
    <Field label={kind.tryIn}><AreaField mono rows={4} value={body} oninput={(t) => (body = t)} /></Field>
    <div class="steer">
      <Field label="Steer with a header">
        <Select bind:value={steer} label="Steer with a header">
          <option value="none">None</option>
          <option value="example">X-Flowi-Example</option>
          <option value="status">X-Flowi-Status</option>
        </Select>
      </Field>
      <Field label="Header value"><TextInput mono bind:value disabled={steer === 'none'} placeholder={steer === 'status' ? 'e.g. 503' : steer === 'example' ? 'e.g. conflict' : ''} /></Field>
    </div>
  </div>
  {#if problem}<p class="err">{problem}</p>{/if}
  {#if answer}
    <h4>How it picked</h4>
    <ul class="steps">
      {#each answer.steps as s, i (i)}<li class={s.mark}><span class="mk" aria-hidden="true"><Mark g={mark[s.mark]} /></span><span>{s.text}</span></li>{/each}
    </ul>
    {#if answer.found}
      <p class="result" role="status">
        <b>Answers: “{answer.title}”</b> <Status tone={answer.tone}>{answer.label}</Status> because {answer.why}.{#if answer.delayMs} After {answer.delayMs} ms.{/if}
      </p>
      {#if answer.body}<pre class="body">{answer.body}</pre>{/if}
    {:else}
      <p class="result warn" role="status">Nothing answers this call: the replayer would say that no response matches.</p>
    {/if}
  {/if}
</section>

<style>
  .try { margin-top: var(--sp-4); padding: var(--sp-3); border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--panel); display: flex; flex-direction: column; gap: var(--sp-2); }
  header { display: flex; align-items: center; gap: var(--sp-2); }
  h3, h4 { margin: 0; font-size: var(--fs-md); }
  h4 { font-size: var(--fs-sm); color: var(--muted); font-weight: var(--fw-strong); }
  .muted { color: var(--muted); font-size: var(--fs-sm); }
  .grid { display: grid; grid-template-columns: 1fr 260px; gap: var(--sp-3); align-items: start; }
  .steer { display: flex; flex-direction: column; gap: var(--sp-2); }
  .err { color: var(--fail-text); margin: 0; }
  .steps { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--fs-sm); }
  .steps li { display: flex; gap: var(--sp-2); }
  .steps .yes .mk { color: var(--ok); }
  .steps .no .mk { color: var(--fail-text); }
  .steps .none { color: var(--muted); }
  .result { margin: 0; padding: var(--sp-2) var(--sp-3); border-radius: var(--r-md); background: var(--ok-t); font-size: var(--fs-sm); }
  .result.warn { background: var(--warn-t); }
  .body { margin: 0; padding: var(--sp-2); border: 1px solid var(--line); border-radius: var(--r-md); background: var(--bg); font: var(--fs-sm)/1.45 var(--mono); white-space: pre-wrap; word-break: break-word; max-height: 220px; overflow: auto; }
</style>
