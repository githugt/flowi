<script lang="ts">
  import { sectionTone } from '$lib/request/sectiontones'
  // The Trace section of an HTTP request: list, add, edit and remove its `trace:` checks (a span name, with * for any run
  // of characters, and what must hold of it). The rules, the problems and the YAML are Go's (vm.TraceRow); this form
  // keeps what is being typed while Go round-trips the edit. The tracing backend is a personal setting: when it is empty
  // the section says where to set it.
  import { onMount } from 'svelte'
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { TraceRow } from '../../../bindings/github.com/githugt/flowi/app/internal/vm'
  import { app } from '$lib/app/app.svelte'
  import { errorText } from '$lib/app/errors'
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import TraceResults from '../response/TraceResults.svelte'
  import type { CheckLine } from '$lib/checks/tracechecks'

  let { node, results }: { node: string; results?: CheckLine[] | null } = $props()

  let rows = $state<TraceRow[]>([])
  let problems = $state<string[]>([])
  let note = $state('')
  let failed = $state('')

  onMount(async () => {
    try {
      const v = await RequestService.TraceChecks(node)
      rows = v.rows.map((r) => ({ ...r, attributes: r.attributes.map((a) => ({ ...a })) }))
      problems = v.rows.map((r) => r.problem)
      note = v.note
    } catch (e) {
      failed = errorText(e)
    }
  })

  // Every edit goes to Go; the answer says what is wrong with each row.
  async function save() {
    try {
      problems = await RequestService.SetTraceChecks(node, rows)
    } catch (e) {
      failed = errorText(e)
    }
  }
  const blank = (): TraceRow => ({ span: '', exists: '', count: '', maxDuration: '', attributes: [], noErrors: false, problem: '' })
  function add() {
    rows.push({ ...blank(), noErrors: false })
    problems.push('')
    void save()
  }
  function remove(i: number) {
    rows.splice(i, 1)
    problems.splice(i, 1)
    void save()
  }
  function addAttr(i: number) {
    rows[i].attributes.push({ name: '', value: '' })
  }
  function removeAttr(i: number, a: number) {
    rows[i].attributes.splice(a, 1)
    void save()
  }
</script>

<div class="trace">
  {#if note}
    <p class="setup" role="note">{note} <Button variant="link" onclick={() => app.onMenu('settings')}>Open Settings</Button></p>
  {/if}
  {#if failed}<p class="problem" role="alert">{failed}</p>{/if}
  <p class="muted-note">Each check looks at the trace the system produced for this request. The span name is exact, or uses <code>*</code> for any run of characters, as in <code>db.*</code>. An entry with no span only checks that nothing in the trace failed.</p>

  {#if !rows.length}
    <EmptyState icon="trace" tone={sectionTone('Trace')} title="No trace checks" hint="Check that a span exists, how many there are, how long they took and what they carried." />
  {/if}
  {#each rows as row, i (i)}
    <div class="card" aria-label="Trace check {i + 1}">
      <div class="top">
        <TextInput bind:value={row.span} mono label="Span name" placeholder="POST /orders, or db.*" invalid={!!problems[i]} onblur={save} onenter={save} style="flex: 1" />
        <IconButton icon="trash" label="Remove trace check {i + 1}" danger onclick={() => remove(i)} />
      </div>
      <div class="grid">
        <label class="f"><span>The span</span>
          <Select bind:value={row.exists} label="The span must" onchange={save}>
            <option value="">must exist</option>
            <option value="yes">must exist (explicit)</option>
            <option value="no">must not exist</option>
          </Select>
        </label>
        <label class="f"><span>Count</span><TextInput bind:value={row.count} mono inputmode="numeric" label="Count" placeholder="any" onblur={save} onenter={save} /></label>
        <label class="f"><span>Longest it may take</span><TextInput bind:value={row.maxDuration} mono label="Maximum duration" placeholder="300ms" onblur={save} onenter={save} /></label>
      </div>
      <div class="attrs">
        <span class="lab">Attributes every such span has</span>
        {#each row.attributes as a, k (k)}
          <div class="attr">
            <TextInput bind:value={a.name} mono label="Attribute name" placeholder="http.status_code" onblur={save} onenter={save} />
            <TextInput bind:value={a.value} mono label="Attribute value" placeholder="201" onblur={save} onenter={save} />
            <IconButton icon="close" label="Remove attribute" danger onclick={() => removeAttr(i, k)} />
          </div>
        {/each}
        <Button small variant="link" onclick={() => addAttr(i)}>+ Add attribute</Button>
      </div>
      <Checkbox bind:checked={row.noErrors} onchange={save}>{row.span.trim() ? 'No such span has error status' : 'No span of the trace has error status'}</Checkbox>
      {#if problems[i]}<p class="problem" role="alert">{problems[i]}</p>{/if}
    </div>
  {/each}
  <Button variant="link" onclick={add}>+ Add trace check</Button>

  <TraceResults {results} />
</div>

<style>
  .trace { display: flex; flex-direction: column; gap: var(--sp-2); }
  .setup { margin: 0; padding: var(--sp-2); border: 1px solid var(--line); border-radius: var(--r-md); background: var(--warn-t); }
  .card { display: flex; flex-direction: column; gap: var(--sp-2); padding: var(--sp-2); border: 1px solid var(--line); border-radius: var(--r-md); }
  .top { display: flex; gap: var(--sp-2); align-items: center; }
  .grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--sp-2); }
  .f { display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--fs-sm); color: var(--muted); }
  .attrs { display: flex; flex-direction: column; gap: var(--sp-1); align-items: flex-start; }
  .attr { display: flex; gap: var(--sp-1); align-items: center; align-self: stretch; }
  .lab { color: var(--muted); font-size: var(--fs-sm); }
  .problem { margin: 0; color: var(--fail-text); font-size: var(--fs-sm); }
</style>
