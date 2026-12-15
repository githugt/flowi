<script lang="ts">
  // The whole reason a connection test failed, in the response pane, in the same red banner a send that did not go
  // through gets. Go words the reason (code, message and hint); this draws it. The toolbar keeps the short "Test failed".
  // Before: the reason was one clipped line in the request toolbar.
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { ConnectionInfo } from '$lib/app/types'
  import Button from '../ui/Button.svelte'
  import Problem from '../display/Problem.svelte'

  let { node, info }: { node: string; info: ConnectionInfo } = $props()
</script>

<!-- Not an alert: the toolbar's verdict is the live region, so a screen reader hears the failure once. -->
<section class="failed" aria-label="Connection test failed">
  <p class="err"><strong>The connection test failed.</strong> {#if info.detail}<Problem text={info.detail} />{:else}No reason was given.{/if}</p>
  {#if info.target}<p class="muted">Tried {info.target}</p>{/if}
  <span class="again"><Button small variant="ghost" onclick={() => RequestService.TestConnection(node)}>Test again</Button></span>
</section>

<style>
  .failed { flex: none; display: flex; flex-direction: column; gap: var(--sp-0-5); max-height: 40%; overflow: auto; padding: var(--sp-2) var(--sp-3); border-radius: var(--r-md); background: var(--fail-t); border: 1px solid color-mix(in srgb, var(--fail) 45%, var(--line)); -webkit-user-select: text; user-select: text; }
  p { margin: 0; }
  .err { color: var(--fail-text); white-space: pre-wrap; overflow-wrap: anywhere; }
  .muted { color: var(--muted); font-size: var(--fs-sm); overflow-wrap: anywhere; }
  .again { align-self: flex-start; }
</style>
