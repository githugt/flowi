<script module lang="ts">
  // What was being sent and how, kept while the app runs.
  const kept = {
    mode: 'send', style: 'stripe', address: '', secret: '', header: 'X-Signature', event: '', port: '8530', onto: '',
    body: '{\n  "id": "evt_test_1",\n  "type": "invoice.paid",\n  "data": { "amount": 4200 }\n}',
    off: {} as Record<string, boolean>,
  }
</script>

<script lang="ts">
  // Webhooks both ways: send signed events (and the forged ones a receiver should refuse), and listen for the ones a
  // service sends. Go signs and checks; the secret never reaches this page.
  import { onMount } from 'svelte'
  import { WebhookService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import ToolPage from '../display/ToolPage.svelte'
  import Pill from '../display/Pill.svelte'
  import Tile from '../display/Tile.svelte'
  import Icon from '../display/Icon.svelte'
  import Verb from '../display/Verb.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Button from '../ui/Button.svelte'
  import CopyButton from '../ui/CopyButton.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import Toggle from '../ui/Toggle.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import AreaField from '../ui/AreaField.svelte'
  import Dropdown from '../ui/Dropdown.svelte'
  import Modal from '../ui/Modal.svelte'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { errorText } from '$lib/app/errors'
  import { onEvent } from '$lib/app/events'
  import { statusColour } from '$lib/response/statustone'

  interface Copy { kind: string; label: string; expect: string; on: boolean }
  interface Sent { label: string; status: number; verdict: string; bad: boolean; detail: string }
  interface Item { id: number; title: string; at: string; state: string; tone: string }
  interface Message { id: number; method: string; path: string; why: string; tone: string; text: string }

  const STYLES = [
    { id: 'github', label: 'GitHub', icon: 'code', tone: 'var(--muted)' },
    { id: 'stripe', label: 'Stripe', icon: 'bolt', tone: 'var(--c-purple)' },
    { id: 'standard', label: 'Standard Webhooks', icon: 'link', tone: 'var(--c-teal)' },
    { id: 'own', label: 'Your own HMAC', icon: 'key', tone: 'var(--c-amber)' },
  ]
  const tint = (tone: string) => (tone === 'grey' ? 'var(--muted)' : `var(--c-${tone})`)

  let mode = $state(kept.mode)
  let style = $state(kept.style)
  let address = $state(kept.address)
  let secret = $state(kept.secret)
  let header = $state(kept.header)
  let event = $state(kept.event)
  let body = $state(kept.body)
  let off = $state<Record<string, boolean>>(kept.off)
  let port = $state(kept.port)

  let secrets = $state<string[]>([])
  let copies = $state<Copy[]>([])
  let sent = $state<Sent[]>([])
  let sentTo = $state('')
  let sending = $state(false)
  let failed = $state('')

  let listening = $state({ on: false, url: '' })
  let inbox = $state<Item[]>([])
  let picked = $state(0)
  let message = $state<Message | null>(null)
  let inboxFailed = $state('')
  let forwarding = $state(false)
  let onto = $state(kept.onto)
  let asked = 0

  const env = $derived(app.tree?.selected ?? '')
  const ticked = $derived(copies.filter((c) => off[c.kind] === undefined ? c.on : !off[c.kind]))
  const form = $derived({ env, address, style, secret, header, event })
  // What still has to be filled in before anything can be sent: the address field's grey text is only an example.
  const missing = $derived(!address.trim() ? 'Type the address under To.' : !secrets.includes(secret) ? 'Choose the signing secret.' : '')
  const sub = $derived(mode === 'send' ? `Send to your service${env ? ` · ${env}` : ''}` : listening.on ? `Listening on ${listening.url}` : 'Receive what your service sends')

  $effect(() => {
    Object.assign(kept, { mode, style, address, secret, header, event, body, off: $state.snapshot(off), port, onto })
  })

  $effect(() => {
    const wanted = env
    secrets = []
    if (wanted) void WebhookService.Secrets(wanted).then((names) => wanted === env && (secrets = names ?? []), (e) => (failed = errorText(e)))
  })

  $effect(() => {
    void WebhookService.Copies(style).then((c) => (copies = (c ?? []) as unknown as Copy[]))
  })

  // The inbox follows what the signature is checked with.
  $effect(() => {
    void [env, secret, header]
    if (listening.on) void refresh()
  })

  async function send() {
    sending = true
    failed = ''
    sent = []
    try {
      const r = (await WebhookService.Send($state.snapshot(form), body, ticked.map((c) => c.kind))) as unknown as { address: string; rows: Sent[] }
      sent = r.rows
      sentTo = r.address
    } catch (e) {
      failed = errorText(e)
    } finally {
      sending = false
    }
  }

  async function refresh() {
    const n = ++asked
    inboxFailed = ''
    try {
      const items = ((await WebhookService.Inbox($state.snapshot(form))) ?? []) as unknown as Item[]
      if (n !== asked) return
      inbox = items
      const next = items.some((i) => i.id === picked) ? picked : (items.at(-1)?.id ?? 0)
      await open(next)
    } catch (e) {
      if (n === asked) inboxFailed = errorText(e)
    }
  }

  async function open(id: number) {
    picked = id
    if (!id) {
      message = null
      return
    }
    const m = (await WebhookService.Message($state.snapshot(form), id)) as unknown as Message
    if (picked === id) message = m
  }

  async function listen() {
    failed = ''
    try {
      listening = await WebhookService.Listen(Number(port) || 0)
      await refresh()
    } catch (e) {
      failed = errorText(e)
    }
  }

  async function stop() {
    await WebhookService.Stop()
    listening = { on: false, url: '' }
    inbox = []
    message = null
    picked = 0
  }

  async function forward() {
    if (!message) return
    try {
      const status = await WebhookService.Forward(message.id, onto)
      forwarding = false
      ui.toast(`Sent on: answered ${status}`)
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }

  async function save() {
    if (!message) return
    try {
      await WebhookService.Save(message.id)
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }

  onMount(() => {
    void WebhookService.Listening().then((l) => {
      listening = l
      if (l.on) void refresh()
    })
    return onEvent('webhooks', () => void refresh())
  })
</script>

{#snippet secretPick()}
  <div class="secretbox">
    <Icon name="key" size="sm" />
    {#if secrets.length}
      <Dropdown title="Signing secret" label="Choose…" options={secrets.map((s) => ({ value: s, label: s }))} value={secret} onpick={(v) => (secret = v)} />
      {#if secrets.includes(secret)}<span class="muted" aria-hidden="true">••••••••</span>{/if}
    {:else if env}
      <span class="muted grow">{env} has no secrets yet.</span>
      <Button variant="link" onclick={() => app.openScreen('screen:secrets', 'Secrets')}>Add one</Button>
    {:else}
      <span class="muted grow">Choose an environment first: a signing secret belongs to one.</span>
    {/if}
  </div>
{/snippet}

<ToolPage title="Webhooks" {sub} tone="var(--c-purple)">
  {#snippet actions()}
    <Segmented label="Direction" items={[{ id: 'send', label: 'Send' }, { id: 'receive', label: 'Receive' }]} value={mode} onpick={(m) => { mode = m; failed = '' }} />
    {#if mode === 'receive' && listening.on}
      <Button variant="danger" onclick={stop}><Icon name="close" size="sm" /> Stop listening</Button>
    {/if}
  {/snippet}

  {#if failed}<div class="banner bad" role="alert"><Icon name="alert" size="sm" />{failed}</div>{/if}

  {#if mode === 'send'}
    <div class="row wrap" role="group" aria-label="Signing style">
      {#each STYLES as s (s.id)}
        <button type="button" class="kind row" class:sel={style === s.id} style:--c={s.tone} aria-pressed={style === s.id} onclick={() => { style = s.id; sent = [] }}>
          <Tile icon={s.icon} tone={s.tone} size={28} />{s.label}
        </button>
      {/each}
    </div>
    <div class="split s12">
      <div class="card">
        <label>To<TextInput bind:value={address} mono label="To" placeholder={`{{env.base_url}}/hooks/${style}`} /></label>
        {#if style === 'github'}
          <label>Event name<TextInput bind:value={event} mono label="Event name" placeholder="push, pull_request… (ping when empty)" /></label>
        {/if}
        {#if style === 'own'}
          <label>Signature header<TextInput bind:value={header} mono label="Signature header" placeholder="X-Signature" /></label>
        {/if}
        <div class="field"><span class="muted small">Signing secret</span>{@render secretPick()}</div>
        <AreaField value={body} oninput={(t) => (body = t)} label="Event" rows={8} />
      </div>
      <div class="col">
        <div class="card">
          <h4>Also send these, which your service should refuse</h4>
          {#each copies as c (c.kind)}
            <div class="row">
              <Toggle checked={off[c.kind] === undefined ? c.on : !off[c.kind]} aria-label={c.label} onchange={(on) => (off = { ...off, [c.kind]: !on })} />
              <span class="grow">{c.label}</span>
              <small>{c.expect}</small>
            </div>
          {/each}
          <div class="row foot end">
            {#if missing}<small class="muted">{missing}</small>{/if}
            <Button variant="primary" loading={sending} disabled={!!missing} onclick={send}>
              <Icon name="send" size="sm" /> Send {ticked.length + 1}
            </Button>
          </div>
        </div>
        {#if sent.length}
          <div class="card flush">
            <table class="matrix" aria-label={`What was sent to ${sentTo}`}>
              <thead><tr><th scope="col">What was sent</th><th scope="col">Answer</th><th scope="col">Verdict</th></tr></thead>
              <tbody>
                {#each sent as r (r.label)}
                  <tr class:bad={r.bad}>
                    <td>{r.label}{#if r.detail}<small>{r.detail}</small>{/if}</td>
                    <td>{#if r.status}<Pill tone={statusColour(r.status)}>{r.status}</Pill>{:else}<span class="muted">none</span>{/if}</td>
                    <td><Pill tone={r.bad ? 'var(--fail)' : 'var(--c-green)'} icon={r.bad ? 'close' : 'check'}>{r.verdict}</Pill></td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>
    </div>
  {:else if !listening.on}
    <div class="card">
      <p>Flowi listens on this machine only. A sender outside it needs your own tunnel.</p>
      <div class="row">
        <label>Port<TextInput bind:value={port} mono label="Port" inputmode="numeric" onenter={listen} /></label>
        <Button variant="primary" onclick={listen}>Start listening</Button>
      </div>
    </div>
  {:else}
    <div class="row wrap">
      <span class="muted small">Check signatures with</span>
      {@render secretPick()}
      <span class="grow"></span>
      <CopyButton text={listening.url} what="the address" label="Copy address" variant="ghost" />
    </div>
    {#if inboxFailed}<div class="banner bad" role="alert">{inboxFailed}</div>{/if}
    {#if !inbox.length}
      <EmptyState icon="bolt" title="Nothing has arrived yet" hint={`Give your sender this address: ${listening.url}`} />
    {:else}
      <div class="split s13">
        <div class="col list scroller">
          {#each inbox as i (i.id)}
            <button type="button" class="pickrow" class:sel={i.id === picked} aria-pressed={i.id === picked} onclick={() => open(i.id)}>
              <span class="dot" style:background={tint(i.tone)} aria-hidden="true"></span>
              <span class="name"><b>{i.title}</b><small>{i.at} · {i.state}</small></span>
            </button>
          {/each}
        </div>
        {#if message}
          <div class="col">
            <div class="banner" class:ok={message.tone === 'green'} class:bad={message.tone === 'red'} class:warn={message.tone === 'amber'} class:info={message.tone === 'grey'}>
              <Icon name={message.tone === 'green' ? 'check' : 'alert'} size="sm" />{message.why}
            </div>
            <div class="card">
              <div class="row wrap">
                <Verb verb={message.method} /><span class="mono">{message.path}</span>
                <span class="grow"></span>
                <Button onclick={save}><Icon name="plus" size="sm" /> Save as request</Button>
                <Button onclick={() => (forwarding = true)}><Icon name="send" size="sm" /> Send it on…</Button>
              </div>
              <pre class="code mono">{message.text}</pre>
            </div>
          </div>
        {/if}
      </div>
    {/if}
  {/if}
</ToolPage>

{#if forwarding}
  <Modal title="Send it on" onclose={() => (forwarding = false)} onsubmit={forward}>
    <p class="muted">The request goes as it arrived: the same method, headers (its signature and any credentials with them) and body.</p>
    <TextInput bind:value={onto} mono label="Address" placeholder="http://localhost:3000/hooks" />
    {#snippet actions()}
      <Button variant="ghost" onclick={() => (forwarding = false)}>Cancel</Button>
      <Button variant="primary" disabled={!onto.trim()} onclick={forward}>Send</Button>
    {/snippet}
  </Modal>
{/if}

<style>
  .field { display: flex; flex-direction: column; gap: var(--sp-1); }
  .secretbox { display: flex; align-items: center; gap: var(--sp-2); min-height: var(--ctl-h); padding: var(--sp-1) var(--sp-3); background: var(--bg); border: 1px solid var(--line); border-radius: var(--r-md); }
  .list { max-height: 68vh; overflow: auto; }
  .pickrow { display: flex; flex: none; align-items: center; gap: var(--sp-2-5); width: 100%; padding: var(--sp-2) var(--sp-3); text-align: left; font: inherit; color: var(--text); background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-lg); cursor: pointer; }
  .pickrow:hover { background: var(--tint-hover); }
  .pickrow.sel { border-color: var(--accent); background: var(--tint-sel); }
  .name { flex: 1; min-width: 0; }
  .name b { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  table { width: 100%; border-collapse: collapse; }
  tr.bad { background: color-mix(in srgb, var(--fail) 12%, transparent); }
  pre.code { overflow: auto; max-height: 55vh; overflow-wrap: anywhere; }
</style>
