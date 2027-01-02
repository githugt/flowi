<script lang="ts">
  // What a fuzz found: the headline, how the server answered, and each bad body that broke it. A failure opens to what
  // was sent and what came back, to copy as a report or (in a request's Fuzz tab) to send again. The Fuzz tab of a
  // request and the Fuzz way of running in the Run window both show it.
  import Button from '../ui/Button.svelte'
  import CopyButton from '../ui/CopyButton.svelte'
  import Icon from '../display/Icon.svelte'
  import { againText, fuzzHeadline, fuzzTone, statusCount } from '$lib/request/fuzz'
  import type { FuzzResult } from '$lib/app/types'

  let { result, quiet = false, onagain }: {
    result: FuzzResult
    quiet?: boolean
    /** Sends one bad body again; done is called with what that found, which may be after a question to the person. */
    onagain?: (name: string, done: (r: FuzzResult) => void) => Promise<void>
  } = $props()
  const tone = $derived(fuzzTone(result))
  let open = $state('')
  let busy = $state('')
  let said = $state<Record<string, string>>({})

  // The row is folded from here, so one is open at a time.
  function toggle(e: MouseEvent, name: string) {
    e.preventDefault()
    open = open === name ? '' : name
  }

  async function again(name: string) {
    if (!onagain) return
    busy = name
    try {
      await onagain(name, (r) => (said[name] = againText(r)))
    } catch (e) {
      said[name] = e instanceof Error ? e.message : String(e)
    } finally {
      busy = ''
    }
  }
</script>

{#if !quiet}<p class="headline {tone}">{fuzzHeadline(result)}</p>{/if}
{#if result.statuses.length}
  <p class="muted">The server answered: {result.statuses.map(statusCount).join(' · ')}</p>
{/if}
{#if result.failures.length}
  <ul class="failures" aria-label="Bad bodies that broke it">
    {#each result.failures as f (f.case)}
      <li>
        <details open={open === f.case}>
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <summary onclick={(e) => toggle(e, f.case)}><Icon name={open === f.case ? 'chevd' : 'chevr'} size="xs" /><code>{f.case}</code><span class="why">{f.why}</span></summary>
        {#if open === f.case}
          <div class="detail">
            {#if f.body}<h4>Sent</h4><pre>{f.body}</pre>{/if}
            {#if f.response}<h4>Answer</h4><pre>{f.response}</pre>{/if}
            {#if !f.body && !f.response}<p class="muted">Only the first failures keep what was sent and answered.</p>{/if}
            <div class="actions">
              <CopyButton small text={f.report} what="the report" label="Copy report" />
              {#if onagain}<Button small disabled={busy !== ''} onclick={() => void again(f.case)}>{busy === f.case ? 'Sending…' : 'Send again'}</Button>{/if}
              <span class="muted" aria-live="polite">{said[f.case] ?? ''}</span>
            </div>
          </div>
        {/if}
        </details>
      </li>
    {/each}
  </ul>
{/if}

<style>
  .muted { margin: 0; color: var(--muted); font-size: var(--fs-sm); }
  .headline { margin: var(--sp-2) 0 0; font-weight: var(--fw-strong); font-size: var(--fs-lg); }
  .headline.ok { color: var(--ok-text); }
  .headline.fail { color: var(--fail-text); }
  .failures { list-style: none; margin: var(--sp-2) 0 0; padding: 0; border: 1px solid var(--line); border-radius: var(--r-md); }
  .failures li { border-bottom: 1px solid var(--line); }
  .failures li:last-child { border-bottom: 0; }
  summary { display: flex; gap: var(--sp-2); align-items: center; padding: var(--sp-1-5) var(--sp-3); list-style: none; cursor: pointer; }
  summary::-webkit-details-marker { display: none; }
  summary:hover { background: var(--tint-hover); }
  .why { margin-left: auto; color: var(--fail-text); font-size: var(--fs-sm); }
  .detail { display: flex; flex-direction: column; gap: var(--sp-2); padding: 0 var(--sp-3) var(--sp-3); }
  h4 { margin: 0; font-size: var(--fs-sm); font-weight: var(--fw-strong); color: var(--muted); }
  pre { margin: 0; padding: var(--sp-1-5) var(--sp-2); max-height: 12rem; overflow: auto; background: var(--bg); border: 1px solid var(--line); border-radius: var(--r-md); font: var(--fs-sm) var(--mono); white-space: pre-wrap; overflow-wrap: anywhere; -webkit-user-select: text; user-select: text; }
  .actions { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); }
</style>
