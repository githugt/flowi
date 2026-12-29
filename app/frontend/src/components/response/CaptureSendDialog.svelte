<script lang="ts">
  // Send recorded messages on with another message request, in the order they were recorded and one at a time. The
  // messages are those of a recording of a live feed, or of a capture file of the collection (yesterday's recording):
  // the dialog is the same, and `sender` says where its three calls go. A dry run lists what would be sent and sends
  // nothing, and it is on until the person turns it off. Go does the sending, says what happened to each message and how
  // far it has come; this asks and shows the answer.
  // Before: a recorded stream could only be copied out as text, so playing it into a test environment meant a script.
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import Field from '../ui/Field.svelte'
  import Modal from '../ui/Modal.svelte'
  import RadioGroup from '../ui/RadioGroup.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { plural } from '$lib/format/plural'
  import { oneLine, progressPercent, progressText, recordingSummary, reportText, resultText, resultTone, wholeNumber } from '$lib/response/capture'
  import type { Sender } from '$lib/response/capture.svelte'
  import type { CaptureView } from '$lib/app/types'

  // onedit is for a recording, whose messages can be changed first; a file is sent as it is.
  let { capture, sender, onclose, onedit }: { capture: CaptureView; sender: Sender; onclose: () => void; onedit?: () => void } = $props()

  let to = $state('')
  let which = $state('all')
  let first = $state('20')
  let dry = $state(true)
  const target = $derived(capture.targets.find((t) => t.path === to) ?? capture.targets[0])
  const count = $derived(which === 'first' ? Math.min(wholeNumber(first, 20), capture.ticked) : capture.ticked)
  const report = $derived(capture.report)
  const working = $derived(capture.busy === 'sending' || capture.busy === 'checking')
  const reading = $derived(capture.busy === 'reading')
  // After a real send the dialog has said its piece: the one button left is Done.
  const finished = $derived(!!report && !report.dry)
  const progress = $derived(progressText(capture))

  async function go() {
    if (!target) return
    try {
      await sender.send(target.path, which === 'first' ? wholeNumber(first, 20) : 0, dry)
    } catch (e) {
      ui.fail(e)
    }
  }
  async function done() {
    await sender.dismiss().catch(ui.fail)
    onclose()
  }
</script>

<Modal title="Send recorded messages" width={700} scroll onclose={onclose}>
  <p class="muted sub">{recordingSummary(capture)}</p>
  {#if reading}
    <p class="muted" role="status">Reading the file…</p>
  {:else if capture.problem && !capture.ticked}
    <p class="bad" role="alert">{capture.problem}</p>
  {:else if !capture.targets.length}
    <p class="muted" role="status">This collection has no {onedit ? 'other ' : ''}message request that sends a message. Add one whose message reads <code>{'{{payload}}'}</code>, then come back.</p>
  {:else}
    <div class="to">
      <Field label="Send each message with">
        <Select fill value={target?.path ?? ''} onchange={(e) => (to = e.currentTarget.value)} disabled={working}>
          {#each capture.targets as t (t.path)}<option value={t.path}>{t.name} ({t.protocol})</option>{/each}
        </Select>
      </Field>
      <span class="muted hint">The request reads <code>{'{{payload}}'}</code>, <code>{'{{key}}'}</code>, <code>{'{{type}}'}</code> and <code>{'{{seq}}'}</code> for each message. Sent in the recorded order, one at a time.</span>
      {#if target?.needs}<span class="hint" role="note">{target.needs}</span>{/if}
      {#if target?.note}<span class="warn" role="note">{target.note}</span>{/if}
    </div>
    <div class="opts">
      <RadioGroup row legend="Messages" value={which} onchange={(v) => (which = v)} disabled={working} options={[{ value: 'all', label: onedit ? `All ${capture.ticked} ticked` : `All ${capture.ticked}` }, { value: 'first', label: 'Only the first' }]} />
      {#if which === 'first'}<span class="num"><TextInput mono label="How many messages" inputmode="numeric" bind:value={first} disabled={working} /></span>{/if}
      <Checkbox bind:checked={dry} disabled={working}><strong>Dry run</strong> <span class="muted">(list, send nothing)</span></Checkbox>
      {#if onedit}<Button small disabled={working} onclick={onedit}>Edit messages…</Button>{/if}
    </div>
  {/if}
  {#if working}
    <p class="status" role="status">{capture.busy === 'checking' ? 'Listing what would be sent…' : 'Sending…'}</p>
    <div class="progress">
      <span class="count">{progress}</span>
      <div class="track" role="progressbar" aria-label="How far the send has come" aria-valuetext={progress} aria-valuemin={0} aria-valuemax={100} aria-valuenow={progressPercent(capture)}><div class="fill" style:width="{progressPercent(capture)}%"></div></div>
      <Button small onclick={() => sender.cancel().catch(ui.fail)}>Stop</Button>
    </div>
  {/if}
  {#if report}
    <section aria-label={report.dry ? 'What would be sent' : 'What was sent'}>
      <h4>{report.dry ? 'What would be sent' : 'What was sent'}</h4>
      <div class="scroll">
        <table>
          <thead><tr><th scope="col">#</th><th scope="col">Message</th><th scope="col">Result</th></tr></thead>
          <tbody>
            {#each report.lines as l (l.number)}
              <tr><td class="n">{l.number}</td><td class="body">{oneLine(l.body)}</td><td class={resultTone(l)}>{resultText(l)}</td></tr>
            {/each}
            {#if report.more}<tr><td colspan="3" class="muted">… {report.more} more</td></tr>{/if}
          </tbody>
        </table>
      </div>
      {#if report.problem}<p class="bad" role="alert">{report.problem}</p>{/if}
      <p class={['callout', report.failed || report.problem ? 'bad' : 'good']} role="status">{reportText(report)}</p>
    </section>
  {/if}
  {#snippet actions()}
    {#if !finished}<span class="muted untick">{dry ? 'Untick Dry run to send for real.' : 'Nothing can take a sent message back.'}</span>{/if}
    <span class="grow"></span>
    {#if finished}
      <Button variant="primary" onclick={done}>Done</Button>
    {:else}
      <Button variant="ghost" onclick={onclose}>Close</Button>
      <Button variant="primary" loading={working} disabled={!target || !count} onclick={go}>{dry ? 'List what would be sent' : `Send ${plural(count, 'message')}`}</Button>
    {/if}
  {/snippet}
</Modal>

<style>
  .muted { color: var(--muted); }
  .sub { margin: 0; font-size: var(--fs-sm); }
  .to { display: flex; flex-direction: column; gap: var(--sp-1); }
  .hint, .warn { font-size: var(--fs-sm); }
  .warn { color: var(--warn); }
  .opts { display: flex; align-items: center; flex-wrap: wrap; gap: var(--sp-4); }
  .num { width: 72px; }
  .status { margin: 0; }
  .progress { display: flex; align-items: center; gap: var(--sp-3); font-size: var(--fs-sm); }
  .count { font-variant-numeric: tabular-nums; }
  .track { flex: 1; min-width: 80px; height: 6px; border-radius: var(--r-sm); background: var(--tint-hover); overflow: hidden; }
  .fill { height: 100%; background: var(--ok); }
  h4 { margin: 0 0 var(--sp-1-5); }
  .scroll { max-height: 260px; overflow: auto; border: 1px solid var(--line); border-radius: var(--r-md); }
  table { width: 100%; border-collapse: collapse; font-size: var(--fs-sm); }
  th { text-align: left; color: var(--muted); font-weight: var(--fw-strong); padding: var(--sp-1) var(--sp-2); border-bottom: 1px solid var(--line); }
  td { padding: var(--sp-1) var(--sp-2); border-bottom: 1px solid var(--line); }
  .n { color: var(--muted); width: 40px; font-variant-numeric: tabular-nums; }
  .body { max-width: 360px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: var(--fs-sm) var(--mono); }
  td.fail { color: var(--fail-text); }
  td.warn { color: var(--warn); }
  td.plain { color: var(--muted); }
  .callout { margin: var(--sp-2) 0 0; padding: var(--sp-2) var(--sp-3); border-radius: var(--r-md); font-size: var(--fs-sm); }
  .callout.good { background: var(--ok-t); }
  .callout.bad { background: var(--fail-t); color: var(--fail-text); }
  .bad { margin: var(--sp-1-5) 0 0; color: var(--fail-text); font-size: var(--fs-sm); }
  .untick { font-size: var(--fs-sm); }
  .grow { flex: 1; }
  code { font-family: var(--mono); }
</style>
