<script lang="ts">
  // "Check connection" for any request: a message or database connects, signs in and disconnects; an HTTP request goes out as a
  // HEAD; a gRPC call connects and sends its metadata; a data file is opened and read for its tables. Nothing is
  // sent, read or changed. The verdict stays beside the address until the address or the credentials change.
  // Before: only a message or a database request had it.
  // The verdict is short. A failure says "Test failed" here and gives the whole reason in the response pane
  // (ConnectionFailed) and, in full, in the tooltip and to a screen reader.
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { ConnectionInfo } from '$lib/app/types'
  import { connectionVerdict, type ConnectionKind } from '$lib/request/connectionverdict'
  import Button from '../ui/Button.svelte'

  let { node, info, kind = 'connect' }: { node: string; info: ConnectionInfo; kind?: ConnectionKind } = $props()

  const tips = {
    connect: "Check the connection: connect and sign in with this request's credentials, without sending or reading anything",
    http: 'Check the connection (nothing is sent): ask the address with a HEAD request, using the headers and authentication but no body: it shows whether the server is there and accepts the sign-in',
    grpc: 'Check the connection: connect to the server and sign in with the metadata, without calling a method',
    file: 'Check the connection: the file or folder exists and reads as its format, without running the query',
  }

  const verdict = $derived(connectionVerdict(info, kind))
</script>

<span class="conn">
  <Button variant="ghost" small loading={info.busy} title={tips[kind]} aria-label="Check connection" onclick={() => RequestService.TestConnection(node)}>Check connection</Button>
  {#if verdict.words}
    <!-- The live region holds the whole text for a screen reader; the eye gets the short words and the pane. -->
    <span class="verdict" class:compact={kind !== 'connect'} class:ok={verdict.tone === 'ok'} class:bad={verdict.tone === 'bad'} role="status" title={verdict.full}>
      <span aria-hidden="true">{verdict.words}</span><span class="sr-only">{verdict.full}</span>
    </span>
  {/if}
</span>

<style>
  .conn { flex: none; display: flex; align-items: center; gap: var(--sp-1-5); padding-right: var(--sp-1-5); min-width: 0; }
  .verdict { font-size: var(--fs-sm); color: var(--muted); max-width: 22em; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  /* An HTTP, gRPC or file address is the part of the row that matters most, so its verdict stays short; the tooltip has the rest. */
  .verdict.compact { max-width: 11em; }
  .verdict.ok { color: var(--ok); }
  .verdict.bad { color: var(--fail-text); }
</style>
