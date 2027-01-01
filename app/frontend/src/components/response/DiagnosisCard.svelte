<script lang="ts">
  // "Why it failed": above a failed response, what the response means in plain words, the evidence for it from this
  // response, and the fixes that are safe to offer. Go reads the response (vm.Diagnose) and says what the evidence
  // shows; this card shows it and does the edits. A rejected field is also drawn on its line of the body editor, and
  // pointing at the field here lights that line up. Nothing here is a guess: the words say "looks like" where Go does.
  import Button from '../ui/Button.svelte'
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { setBodyText } from '$lib/response/bodyecho'
  import { requestOfRow } from '$lib/flow/addtoflow'
  import { errorText } from '$lib/app/errors'
  import { buildChain } from '$lib/menu/menus'
  import { ui } from '$lib/app/ui.svelte'
  import type { Diagnosis, DiagnosisField, DiagnosisFix, RequestView } from '$lib/app/types'
  import { credentialVariable, fieldFixedBody, headerRowsWith, markedWords, msUntil, pinLines, secondsLeft, settingRowsWith, whereWords } from '$lib/response/whyfailed'
  import { onMount } from 'svelte'

  let {
    view,
    diagnosis,
    onresend,
    onfield,
    onshowfield,
    onticket,
    onapplied,
  }: {
    view: RequestView
    diagnosis: Diagnosis
    /** Sends the request again (the editor's own Send: it asks first in a protected environment). */
    onresend?: () => void
    /** The card's row under the pointer or the keyboard, by its place in the diagnosis; -1 when it leaves. */
    onfield?: (index: number) => void
    /** The person chose a field: show it in the body. */
    onshowfield?: (index: number) => void
    onticket?: () => void
    /** What was done to the request before it was sent again, for the line that follows a success. */
    onapplied?: (label: string) => void
  } = $props()

  const bodyText = $derived(view.current.Body.JSON || view.current.Body.Text)
  const pins = $derived(pinLines(diagnosis, bodyText))
  // Before: the card said the server rejected a field and the person had to find it; the body editor marks the line, and this says so.
  const marked = $derived(diagnosis.kind === 'validation' ? markedWords(pins) : '')
  const node = $derived(view.node)
  const reach = $derived(requestOfRow(node))
  const credential = $derived(credentialVariable(view.current.Headers, view.auth))
  const asking = $derived(view.sending)
  const history = $derived(view.showingHistory)

  // A fix edits the request, then sends it again. A refusal of the edit says why and sends nothing.
  let busy = $state(false)
  async function edit(label: string, change: () => Promise<unknown> | unknown) {
    if (busy) return
    busy = true
    try {
      await change()
      onapplied?.(label)
      onresend?.()
    } catch (e) {
      ui.toast(errorText(e), 'error')
    } finally {
      busy = false
    }
  }

  async function setHeader(fix: DiagnosisFix) {
    const rows = headerRowsWith(view.current.Headers, fix.name ?? '', fix.value ?? '')
    await edit(fix.label, () => RequestService.SetRows(node, 'headers', rows))
  }

  async function setTimeoutFix(fix: DiagnosisFix) {
    await edit(fix.label, async () => {
      const now = (await RequestService.Settings(node))
      const problems = (await RequestService.SetSettings(node, settingRowsWith(now.rows, 'timeout', fix.value ?? ''))) as string[]
      if (problems.length) throw new Error(problems.join('; '))
    })
  }

  async function setField(f: DiagnosisField) {
    const text = fieldFixedBody(f, bodyText)
    if (text === null || !f.fix) return
    await edit(`${f.field} set to ${f.fix.value}`, () => setBodyText(node, text))
  }
  /** The fix of the field at this place in the diagnosis, as the button beside it does it (the editor's own mark calls this). */
  export async function fixField(index: number) {
    const f = diagnosis.fields[index]
    if (f && !asking && !history) await setField(f)
  }

  // A rate limit: the time left is counted in the card, and a press arms one send for the moment it ends.
  let now = $state(Date.now())
  let total = $state(1)
  let armed = $state(false)
  const left = $derived(msUntil(diagnosis.retryAt, now))
  const waiting = $derived(diagnosis.fixes.some((f) => f.kind === 'retry-at') && left > 0)
  onMount(() => {
    if (!diagnosis.retryAt) return
    total = Math.max(msUntil(diagnosis.retryAt, Date.now()), 1)
    const t = setInterval(() => {
      now = Date.now()
      if (msUntil(diagnosis.retryAt, now) > 0) return
      clearInterval(t)
      if (!armed) return
      armed = false
      onapplied?.('Waited out the rate limit')
      onresend?.()
    }, 250)
    return () => clearInterval(t)
  })
  function retry() {
    if (left <= 0) {
      onapplied?.('Sent again after the rate limit')
      return onresend?.()
    }
    armed = !armed
  }

  function act(fix: DiagnosisFix) {
    if (fix.kind === 'set-header') void setHeader(fix)
    else if (fix.kind === 'set-timeout') void setTimeoutFix(fix)
    else if (fix.kind === 'retry-at') retry()
    else if (fix.kind === 'fresh-credential' && reach) buildChain(reach, view.name || view.path || 'this request')
  }

  // A fix is shown only where the window has what it needs: a credential that comes from a {{variable}} and a request
  // that lives in a collection for the chain builder; every other kind needs nothing more.
  const fixes = $derived(diagnosis.fixes.filter((f) => f.kind !== 'fresh-credential' || (!!credential && !!reach)))
  const labelOf = (f: DiagnosisFix) =>
    f.kind === 'fresh-credential' ? `Build a flow that gets a fresh {{${credential}}}…` : f.kind === 'retry-at' ? (left <= 0 ? 'Send again' : armed ? 'Cancel the automatic retry' : f.label) : f.label
</script>

{#snippet fieldText(f: DiagnosisField, i: number, fixed: boolean)}
  <code class="fp">{f.field}</code>
  <span class="fm">
    {f.message}
    {#if pins[i] !== null}<span class="where">· line {pins[i]} of the body</span>
    {:else if f.where !== 'body'}<span class="where">· {whereWords(f)}</span>
    {:else}<span class="where">· not found in the body as it is now</span>{/if}
    {#if fixed && f.fix?.note}<i class="note">· {f.fix.note}</i>{/if}
  </span>
{/snippet}

<section class="diag {diagnosis.tone}" aria-label="Why it failed">
  <div class="head">
    <span class="ico" aria-hidden="true">!</span>
    <div>
      <h3>{diagnosis.title}</h3>
      {#if diagnosis.sub}<p class="sub">{diagnosis.sub}</p>{/if}
      {#if marked}<p class="sub marked">{marked}</p>{/if}
    </div>
  </div>
  {#if diagnosis.evidence.length}
    <ul class="ev">{#each diagnosis.evidence as e, n (e)}<li style:--i={n}>{e}</li>{/each}</ul>
  {/if}
  {#if diagnosis.fields.length}
    <ul class="fields" aria-label="Fields the server rejected">
      {#each diagnosis.fields as f, i (i)}
        {@const fixed = fieldFixedBody(f, bodyText) !== null}
        <li class="fld" style:--i={i}>
          {#if pins[i] !== null}
            <Button variant="link" title="Show this line of the body" onmouseenter={() => onfield?.(i)} onmouseleave={() => onfield?.(-1)} onfocus={() => onfield?.(i)} onblur={() => onfield?.(-1)} onclick={() => onshowfield?.(i)}>
              <span class="pick">{@render fieldText(f, i, fixed)}</span>
            </Button>
          {:else}
            <div class="pick">{@render fieldText(f, i, fixed)}</div>
          {/if}
          {#if fixed && f.fix}<Button small variant="primary" disabled={asking || busy || history} onclick={() => void setField(f)}>{f.fix.label}</Button>{/if}
        </li>
      {/each}
    </ul>
  {/if}
  {#if waiting}
    <div class="wait" role="timer" aria-label="Time until you can send again">
      <span class="ring" style:--p={Math.min(100, (1 - left / total) * 100)}><i>{secondsLeft(left)}</i></span>
      <span class="muted">{armed ? 'Sending again when this ends.' : 'seconds until you can send again'}</span>
    </div>
  {/if}
  {#if !history && (fixes.length || onticket)}
    <div class="acts">
      {#each fixes as f, n (f.kind + n)}
        <Button small variant={n === 0 ? 'primary' : 'secondary'} title={f.note} disabled={asking || busy} onclick={() => act(f)}>{labelOf(f)}</Button>
      {/each}
      {#if onticket}<Button small title="The request, this response, the reason and a cURL line as Markdown, with credentials masked" onclick={onticket}>Copy as ticket</Button>{/if}
    </div>
  {/if}
</section>

<style>
  /* Motion is the mockup's: the card slides down into place, then its evidence and fields follow one after another, 70 ms
     apart, after a short wait. Reduced motion runs each once and at once (app.css). */
  .diag { flex: none; border: 1px solid color-mix(in srgb, var(--fail) 45%, var(--line)); background: var(--panel); border-radius: var(--r-xl); box-shadow: 0 6px 24px color-mix(in srgb, var(--fail) 10%, transparent); overflow: hidden; -webkit-user-select: text; user-select: text; animation: diagin var(--t-slow) var(--ease-out); }
  .diag.warn { border-color: color-mix(in srgb, var(--warn) 50%, var(--line)); }
  .head { display: flex; gap: var(--sp-2-5); align-items: flex-start; padding: var(--sp-3) calc(var(--sp-3) + var(--sp-0-5)) var(--sp-2); }
  .ico { width: 26px; height: 26px; border-radius: 50%; display: grid; place-items: center; flex: none; background: var(--fail-t); color: var(--fail-text); font-weight: var(--fw-bold); }
  .warn .ico { background: var(--warn-t); color: var(--warn); }
  h3 { margin: 0; font-size: var(--fs-lg); font-weight: var(--fw-strong); line-height: 1.35; }
  .sub { margin: var(--sp-0-5) 0 0; color: var(--muted); font-size: var(--fs-sm); }
  .ev { margin: 0; padding: 0 calc(var(--sp-3) + var(--sp-0-5)) var(--sp-1-5) calc(var(--sp-8) + var(--sp-4) + var(--sp-0-5)); list-style: none; font-size: var(--fs-md); }
  .ev li { padding: var(--sp-1) 0; line-height: 1.5; overflow-wrap: anywhere; animation: evin var(--t-slow) var(--ease-out) both; animation-delay: calc(var(--i, 0) * 70ms + 120ms); }
  .fields { margin: 0; padding: 0; list-style: none; }
  .fld { display: grid; grid-template-columns: 1fr auto; gap: var(--sp-2-5); align-items: center; margin: var(--sp-1) calc(var(--sp-3) + var(--sp-0-5)) var(--sp-1) calc(var(--sp-8) + var(--sp-4) + var(--sp-0-5)); padding: var(--sp-2) var(--sp-2-5); border-radius: var(--r-md); background: var(--raised); border: 1px solid transparent; animation: evin var(--t-slow) var(--ease-out) both; animation-delay: calc(var(--i, 0) * 70ms + 120ms); transition: border-color var(--t-fast) var(--ease-out), background-color var(--t-fast) var(--ease-out); }
  .fld:hover, .fld:focus-within { border-color: var(--fail); background: var(--fail-t); }
  .pick { display: grid; grid-template-columns: auto 1fr; gap: var(--sp-2); align-items: baseline; min-width: 0; padding: var(--sp-0-5) 0; color: var(--text); white-space: normal; font: inherit; text-align: left; }
  .fp { font: var(--fw-strong) var(--fs-sm) var(--mono); overflow-wrap: anywhere; }
  .fm { color: var(--muted); font-size: var(--fs-sm); overflow-wrap: anywhere; }
  .where, .note { color: var(--muted); }
  .acts, .wait { display: flex; gap: var(--sp-2); flex-wrap: wrap; align-items: center; padding: var(--sp-2-5) calc(var(--sp-3) + var(--sp-0-5)) var(--sp-3) calc(var(--sp-8) + var(--sp-4) + var(--sp-0-5)); }
  .wait { padding-bottom: 0; }
  .muted { color: var(--muted); font-size: var(--fs-sm); }
  .ring { --p: 0; width: 34px; height: 34px; border-radius: 50%; background: conic-gradient(var(--warn) calc(var(--p) * 1%), var(--sunk) 0); display: grid; place-items: center; flex: none; }
  .ring i { width: 26px; height: 26px; border-radius: 50%; background: var(--panel); display: grid; place-items: center; font: var(--fw-bold) var(--fs-xs) var(--mono); font-style: normal; font-variant-numeric: tabular-nums; }
  @keyframes diagin { from { opacity: 0; transform: translateY(-8px); } }
  @keyframes evin { from { opacity: 0; transform: translateX(-6px); } }
</style>
