<script lang="ts">
  import Button from '../ui/Button.svelte'
  import Modal from '../ui/Modal.svelte'
  import Verb from '../display/Verb.svelte'
  // What the ticked steps would send in the environment chosen, with nothing sent: Go renders each the way a send
  // would (RunnerService.DryRun). A value an earlier step sets cannot be known yet, so it stays as written and is named.
  import type { RunnerDryRun } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models'

  let { dry, onclose }: { dry: RunnerDryRun; onclose: () => void } = $props()
  const rows = $derived(dry.rows ?? [])
</script>

<Modal title="Dry run" width={720} scroll {onclose}>
  {#snippet badge()}<span class="where">{dry.env || 'no environment'} · nothing was sent</span>{/snippet}
  <ol>
    {#each rows as r (r.id)}
      <li>
        <div class="head">
          <Verb verb={r.verb || 'GET'} compact />
          <b>{r.name}</b>
          {#if r.writes}<span class="pill" title="This step changes data">changes data</span>{/if}
        </div>
        {#if r.url}<code class="url">{r.method} {r.url}</code>{/if}
        {#if r.headers?.length || r.body}
          <details>
            <summary>Headers and body</summary>
            <pre>{[...(r.headers ?? []), ...(r.body ? ['', r.body] : [])].join('\n')}</pre>
          </details>
        {/if}
        {#each r.notes ?? [] as n (n)}<p class="muted">{n}</p>{/each}
        {#if r.problem}<p class="bad" role="alert">{r.problem}</p>{/if}
      </li>
    {/each}
  </ol>
  {#snippet actions()}<Button type="button" variant="primary" onclick={onclose}>Close</Button>{/snippet}
</Modal>

<style>
  ol { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-3); }
  li { display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  .head { display: flex; align-items: center; gap: var(--sp-2); }
  .url, pre { font: var(--fs-sm) var(--mono); overflow-wrap: anywhere; }
  pre { margin: var(--sp-1) 0 0; padding: var(--sp-2); background: var(--panel); border-radius: var(--r-md); white-space: pre-wrap; }
  summary { font-size: var(--fs-sm); color: var(--muted); cursor: pointer; }
  p { margin: 0; font-size: var(--fs-sm); }
  .bad { color: var(--fail-text); }
  .where { margin-left: var(--sp-2); color: var(--muted); font-size: var(--fs-sm); font-weight: normal; }
  .pill { padding: 0 var(--sp-1-5); border-radius: var(--r-pill); background: var(--warn-t); font-size: var(--fs-sm); }
</style>
