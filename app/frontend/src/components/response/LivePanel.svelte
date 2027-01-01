<script lang="ts">
  // The connection a message request keeps open: what it is connected to, every message sent and received as it
  // happens, a box to type the next message in, and Disconnect. It stands in place of the response while there is a
  // connection or messages to read; "Back to the response" gives the place back once it is closed.
  // Before: a WebSocket or SSE request sent one message, waited for a count and closed, so nothing could be typed to a
  // socket that was open, and a stream could only be read until a fixed number of events.
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import AreaField from '../ui/AreaField.svelte'
  import Button from '../ui/Button.svelte'
  import MessageFeed from './MessageFeed.svelte'
  import CaptureBar from './CaptureBar.svelte'
  import CaptureEditDialog from './CaptureEditDialog.svelte'
  import CaptureSendDialog from './CaptureSendDialog.svelte'
  import CaptureUseDialog from './CaptureUseDialog.svelte'
  import Icon from '../display/Icon.svelte'
  import { onMount } from 'svelte'
  import { captures, recordingSender } from '$lib/response/capture.svelte'
  import { liveStatus } from '$lib/request/keptopen'
  import { ui } from '$lib/app/ui.svelte'
  import { plural } from '$lib/format/plural'
  import type { LiveView } from '$lib/app/types'

  let { live, node, onback }: { live: LiveView; node: string; onback: () => void } = $props()

  // The recording of this connection (Go keeps it): the bar over the feed, and the two dialogs that work on what it kept.
  onMount(() => void captures.load(node).catch(ui.fail))
  const capture = $derived(captures.byNode[node])
  const sender = $derived(recordingSender(node))
  let setup = $state(false)
  let dialog = $state<'edit' | 'send' | null>(null)
  const recordTitle = $derived(!capture ? '' : capture.canRecord ? 'Keep the messages that arrive, to edit and send on' : capture.phase === 'idle' ? 'Connect to record what arrives' : 'Discard the recording you have first')

  let draft = $state('')
  // The request's own message starts the box, once for each connection, when the box is still empty.
  let filledFor = ''
  $effect(() => {
    const key = `${live.state}|${live.prefill}`
    if (live.state === 'open' && filledFor !== key) {
      filledFor = key
      if (!draft && live.prefill) draft = live.prefill
    }
  })

  const open = $derived(live.state === 'open')
  const messages = $derived(live.messages.map((m) => ({ direction: m.direction, at: m.at, body: m.body, type: m.type, size: m.size })))
  async function send() {
    if (!open || !live.canSend || !draft) return
    try {
      await RequestService.LiveSend(node, draft)
    } catch (e) {
      ui.fail(e)
    }
  }
  const sendKey = (e: KeyboardEvent) => {
    if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
      e.preventDefault()
      void send()
    }
  }
</script>

<section class="live" aria-label="Connection kept open">
  <header>
    <span class="dot {live.state}" aria-hidden="true"></span>
    <span class="status" role="status">{liveStatus(live)}</span>
    <span class="spacer"></span>
    {#if live.messages.length}<Button small variant="ghost" title="Empty the list; the connection stays" onclick={() => RequestService.LiveClear(node)}>Clear</Button>{/if}
    {#if capture}<Button small disabled={!capture.canRecord || setup} title={recordTitle} onclick={() => (setup = true)}><span class="rec"><Icon name="record" size="sm" /></span> Record…</Button>{/if}
    {#if open || live.state === 'connecting'}
      <Button small onclick={() => RequestService.LiveDisconnect(node)}>Disconnect</Button>
    {:else}
      <Button small variant="primary" onclick={() => RequestService.LiveConnect(node)}>{live.state === 'ended' ? 'Connect again' : 'Connect'}</Button>
      <Button small variant="ghost" onclick={onback}>Back to the response</Button>
    {/if}
  </header>
  {#if capture}
    <CaptureBar {node} {capture} bind:setup onedit={() => (dialog = 'edit')} onsend={() => (dialog = 'send')} />
    {#if capture.phase === 'recorded' && dialog === 'edit'}<CaptureEditDialog {node} {capture} onclose={() => (dialog = null)} onsend={() => (dialog = 'send')} />{/if}
    {#if capture.phase === 'recorded' && dialog === 'send'}<CaptureSendDialog {capture} {sender} onclose={() => (dialog = null)} onedit={() => (dialog = 'edit')} />{/if}
    {#if capture.phase === 'recorded' && capture.data}<CaptureUseDialog {node} data={capture.data} />{/if}
  {/if}
  <div class="feed">
    {#if live.dropped}<p class="muted">{plural(live.dropped, 'older message')} no longer held.</p>{/if}
    {#if messages.length}
      <MessageFeed {messages} live={open} />
    {:else}
      <p class="muted pad">{open ? 'Connected. Messages appear here as they arrive.' : live.state === 'connecting' ? 'Connecting…' : 'No messages.'}</p>
    {/if}
  </div>
  {#if open && live.canSend}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="composer" onkeydown={sendKey}>
      <AreaField label="Message to send" rows={3} value={draft} oninput={(t) => (draft = t)} placeholder="Type a message. It is sent as written." />
      <div class="actions">
        <span class="muted">Ctrl+Enter sends</span>
        <Button variant="primary" disabled={!draft} onclick={send}>Send</Button>
      </div>
    </div>
  {:else if open}
    <p class="muted pad">This connection only receives.</p>
  {/if}
</section>

<style>
  .live { display: flex; flex-direction: column; height: 100%; min-height: 0; }
  header { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-2-5); border-bottom: 1px solid var(--line); }
  .status { min-width: 0; overflow-wrap: anywhere; font-size: var(--fs-sm); }
  .dot { flex: none; width: 8px; height: 8px; border-radius: 50%; background: var(--muted); }
  .dot.open { background: var(--ok); }
  .dot.connecting { background: var(--warn); }
  .dot.ended { background: var(--fail); }
  .rec { color: var(--fail); }
  .feed { flex: 1; min-height: 0; overflow: auto; display: flex; flex-direction: column; }
  .pad { padding: var(--sp-2-5); margin: 0; }
  .composer { border-top: 1px solid var(--line); padding: var(--sp-2) var(--sp-2-5); display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .actions { display: flex; align-items: center; justify-content: space-between; }
</style>
