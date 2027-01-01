<script lang="ts">
  import SecretNote from '../ui/SecretNote.svelte'
  import Field from '../ui/Field.svelte'
  import Button from '../ui/Button.svelte'
  import Select from '../ui/Select.svelte'
  import Toggle from '../ui/Toggle.svelte'
  // The sections only message (async) and gRPC requests have.
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import type { AsyncBlock, GRPCBlock, KV, RequestView } from '$lib/app/types'
  import AreaField from '../ui/AreaField.svelte'
  import CodeArea from '../code/CodeArea.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import TemplateField from '../ui/TemplateField.svelte'
  import { requestVocabulary } from '$lib/code/vocabulary'
  import KVRows from './KVRows.svelte'
  import KafkaSchemaFields from './KafkaSchemaFields.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import { parseDuration, showDuration } from '$lib/format/duration'
  import { mergeBinding, optionNames } from '$lib/request/binding'
  import { streamNote } from '$lib/request/streamkind'
  import { parseCount, parseReceiveCount, showReceiveCount } from '$lib/format/count'
  import { sensitiveName } from '$lib/settings/sensitive'
  import { sectionTone } from '$lib/request/sectiontones'

  let { view, section }: { view: RequestView; section: string } = $props()
  const node = $derived(view.node)
  const a = $derived(view.async)
  const g = $derived(view.grpc)

  let timeoutBad = $state(false)
  let countError = $state('')

  type Receive = { Count: number; Timeout: number; NoTimeout: boolean; Match: string }
  const receive = $derived<Receive | null>(a ? a.block.Receive : (g?.block.Receive ?? null))
  // What the chosen gRPC method does with its messages; undefined for a message request or an unknown method.
  const method = $derived(g?.methods.find((m) => m.full === g.block.Method))
  const note = $derived(streamNote(g ? method : undefined))

  // ---- writes: the block comes from the latest view, with one change
  function putAsync(change: (b: AsyncBlock) => void) {
    const b = structuredClone($state.snapshot(a!.block)) as AsyncBlock
    change(b)
    RequestService.SetAsync(node, b)
  }
  function putGRPC(change: (b: GRPCBlock) => void) {
    const b = structuredClone($state.snapshot(g!.block)) as GRPCBlock
    change(b)
    RequestService.SetGRPC(node, b)
  }
  const putReceive = (change: (r: Receive) => void) => {
    const edit = (b: { Receive: Receive | null }) => {
      b.Receive ??= { Count: 0, Timeout: 0, NoTimeout: false, Match: '' }
      change(b.Receive)
    }
    if (a) putAsync(edit)
    else putGRPC(edit)
  }
  function setReceiveOn(on: boolean) {
    const edit = (b: { Receive: Receive | null }) => (b.Receive = on ? (b.Receive ?? { Count: 0, Timeout: 0, NoTimeout: false, Match: '' }) : null)
    if (a) putAsync(edit)
    else putGRPC(edit)
  }

  // ---- the message
  const msg = $derived(a ? (a.block.Send?.Body ?? { JSON: '', Text: '' }) : (g?.block.Body ?? { JSON: '', Text: '' }))
  const isJSON = $derived(a ? !(msg.Text && !msg.JSON) : true)
  const msgText = $derived(msg.JSON || msg.Text)
  function setMessage(text: string, json = isJSON) {
    const body = json ? { JSON: text, Text: '' } : { JSON: '', Text: text }
    if (a) putAsync((b) => ((b.Send ??= { Body: { JSON: '', Text: '', File: '', Form: [], Multipart: [], GraphQL: null }, Headers: [] }), (b.Send.Body = { ...b.Send.Body, ...body })))
    else putGRPC((b) => (b.Body = { ...b.Body, ...body }))
  }
  async function prettify() {
    const [pretty, ok] = (await RequestService.PrettyJSON(msgText))
    if (ok) setMessage(pretty)
    else ui.toast('The message is not valid JSON, so it cannot be formatted. A template must be inside a string to count as JSON.', 'error')
  }

  // ---- credentials and binding share the binding list
  const AUTH = 'auth'
  const binding = $derived(a?.block.Binding ?? [])
  const credentialNames = $derived(a?.credentials ?? [])
  const allOptions = $derived(binding.filter((kv) => kv.Key !== AUTH && !credentialNames.includes(kv.Key)))
  // A Kafka request's Schema Registry bindings have a form of their own, so the generic option table leaves them out.
  const isKafka = $derived(a?.block.Protocol === 'kafka')
  const registryKeys = ['value.format', 'value.subject', 'value.schema_id', 'value.message', 'registry.url', 'registry.username', 'registry.password']
  const managed = $derived(isKafka ? allOptions.filter((kv) => registryKeys.includes(kv.Key)) : [])
  const options = $derived(allOptions.filter((kv) => !managed.includes(kv)))
  const registryFormat = $derived(binding.find((kv) => kv.Key === 'value.format')?.Value || 'none')
  const registryValue = (key: string) => binding.find((kv) => kv.Key === key)?.Value ?? ''
  function setRegistry(key: string, value: string) {
    if (key === 'registry.password') return setCredential(key, value)
    const rest = allOptions.filter((kv) => kv.Key !== key)
    putBinding(value === '' ? rest : [...rest, { Key: key, Value: value, Description: '', Disabled: false }], authMode, credentials)
  }
  // The credentials the Credentials tab lists: a Kafka request's registry password is in the Schema Registry form.
  const shownCredentialNames = $derived(isKafka ? credentialNames.filter((n) => n !== 'registry.password') : credentialNames)
  const credentials = $derived(binding.filter((kv) => credentialNames.includes(kv.Key)))
  const authMode = $derived(binding.find((kv) => kv.Key === AUTH)?.Value || 'default')
  // Azure Service Bus: look at the queue, or receive and remove what is kept.
  const readMode = $derived(options.find((kv) => kv.Key === 'read')?.Value || 'lock')
  function setReadMode(mode: string) {
    putBinding([...options.filter((kv) => kv.Key !== 'read'), { Key: 'read', Value: mode, Description: '', Disabled: false }], authMode, credentials)
  }
  // Each key is written once, and an option named like a sign-in value goes to Credentials (and says so),
  // so the two tabs never drop or double each other's rows.
  function putBinding(opts: KV[], mode: string, creds: KV[]) {
    const { list, moved } = mergeBinding(opts, a?.cloud ? mode : 'default', creds, credentialNames)
    // Said once, when the row first moves: typing its value goes on updating the credential, without a toast for each key.
    const fresh = moved.filter((k) => !creds.some((c) => c.Key === k))
    if (fresh.length) ui.toast(`${fresh.join(', ')} ${fresh.length > 1 ? 'are sign-in values' : 'is a sign-in value'}, so ${fresh.length > 1 ? 'they are' : 'it is'} in the Credentials tab.`)
    putAsync((b) => (b.Binding = list))
  }
  // The names the Binding table suggests: the protocol's, without its sign-in values.
  const suggestedNames = $derived(optionNames(a?.bindings ?? [], credentialNames))
  const setCredential = (name: string, value: string) => {
    const others = credentials.filter((c) => c.Key !== name)
    putBinding(options, authMode, value ? [...others, { Key: name, Value: value, Description: '', Disabled: false }] : others)
  }

  // ---- gRPC schema files
  const lines = (list: string[] | null) => (list ?? []).join('\n')
  const splitLines = (t: string) => t.split('\n').map((l) => l.trim()).filter(Boolean)
</script>

{#if section === 'Message'}
  <div class="line">
    {#if a}
      <label class="radio">Format
        <Select value={isJSON ? 'json' : 'text'} onchange={(e) => setMessage(msgText, e.currentTarget.value === 'json')}>
          <option value="json">JSON</option><option value="text">Text</option>
        </Select>
      </label>
    {/if}
    <Button disabled={a ? !isJSON : false} onclick={prettify}>Prettify</Button>
  </div>
  <CodeArea name="Message" value={msgText} lang={isJSON ? 'json' : 'text'} oninput={(t) => setMessage(t)} empty={{ tone: sectionTone('Message'), icon: 'body', title: 'No message', hint: 'Click to write the message to send.' }} />
{:else if section === 'Receive' && !receive}
  <EmptyState icon="stream" tone={sectionTone('Receive')} title={note.title} hint={note.hint} compact>
    {#if note.reads}<Button onclick={() => setReceiveOn(true)}>Wait for messages</Button>{/if}
  </EmptyState>
{:else if section === 'Receive'}
  <Toggle checked={receive !== null} onchange={setReceiveOn}>Wait for messages</Toggle>
  {#if receive}
    <Field label={a ? 'Messages (empty: 1, all or -1: listen until the timeout)' : 'Messages (empty: 1)'}><TextInput value={showReceiveCount(receive.Count)} ontext={(t) => {
        const n = a ? parseReceiveCount(t) : parseCount(t) // a gRPC call has no "all"
        countError = n.error
        if (!n.error) putReceive((r) => ((r.Count = n.value), n.value >= 0 && (r.NoTimeout = false)))
      }} /></Field>
    {#if countError}<p class="err">{countError}</p>{/if}
    {#if a && receive.Count < 0}
      <Toggle checked={receive.NoTimeout} onchange={(on) => putReceive((r) => ((r.NoTimeout = on), on && (r.Timeout = 0)))} title="Listen until you press Stop, then keep every message that arrived.">Don't time out (listen until stopped)</Toggle>
    {/if}
    {#if !receive.NoTimeout}
      <Field label="Timeout (empty: 30s)"><TextInput value={showDuration(receive.Timeout)} placeholder="30s" ontext={(t) => {
          const ns = parseDuration(t)
          timeoutBad = ns === null
          if (ns !== null) putReceive((r) => (r.Timeout = ns))
        }} /></Field>
      {#if timeoutBad}<p class="err">Write the timeout as a duration like 500ms, 30s or 2m.</p>{/if}
    {/if}
    <TemplateField label="Only if" help="message.filter" placeholder={'body.type == "order"'} value={receive.Match} oninput={(t) => putReceive((r) => (r.Match = t))} vocabulary={requestVocabulary('message.filter', node, view.response, view.kind)} />
    <p class="muted-note">{receive.Count < 0 ? (receive.NoTimeout ? 'Keeps every message that arrives until you press Stop, then ends with them.' : 'Keeps every message that arrives until the timeout passes, then ends. Raise the timeout to listen for longer.') : 'Stops after this many messages, or fails when the timeout passes.'} Only messages the filter accepts count.</p>
  {/if}
{:else if section === 'Credentials' && a}
  {#if a.cloud}
    <Field label="Sign in">
      <Select value={authMode} onchange={(e) => putBinding(options, e.currentTarget.value, credentials)}>
        <option value="default">The provider's own credential lookup</option>
        <option value="explicit">Credentials written here</option>
      </Select>
    </Field>
  {/if}
  {#if a.cloud && authMode !== 'explicit'}
    <EmptyState icon="auth" tone={sectionTone('Credentials')} title="The provider's own credentials" hint="Found the provider's usual way (its environment variables, profile or signed-in session). Pick “Credentials written here” above to set them for this request." compact />
  {:else}
    {#each shownCredentialNames as name}
      {@const value = credentials.find((c) => c.Key === name)?.Value ?? ''}
      <div>
        <Field label={name}><TextInput mono secret={sensitiveName(name)} placeholder={'{{secret.' + name + '}}'} {value} ontext={(t) => setCredential(name, t)} /></Field>
        <SecretNote {value} field={name} named use="Credential {name}" plainIn="the request's file" onchange={(t) => setCredential(name, t)} />
      </div>
    {/each}
    <p class="muted-note">Keep credentials out of the file: use <code>{'{{secret.name}}'}</code>.</p>
  {/if}
{:else if section === 'Binding' && a}
  {#if a.block.Protocol === 'servicebus'}
    <Field label="Reading the queue">
      <Select value={readMode} onchange={(e) => setReadMode(e.currentTarget.value)}>
        <option value="peek">Only look: leave every message where it is (recommended for testing)</option>
        <option value="lock">Receive: remove the messages it keeps, give the others back</option>
      </Select>
    </Field>
    {#if readMode === 'lock'}
      <p class="muted-note">Receiving removes the kept messages from the queue. Every other message it sees counts as a delivery, and a message delivered too often goes to the dead-letter queue.</p>
    {:else}
      <p class="muted-note">Nothing is locked, removed or counted as delivered. A later run sees the same messages again.</p>
    {/if}
  {/if}
  {#if isKafka}<KafkaSchemaFields format={registryFormat} valueOf={registryValue} onset={setRegistry} />{/if}
  {#if options.length}<p class="muted-note">The protocol's own options. Known names: {suggestedNames.join(', ') || 'none'}.{credentialNames.length ? ' Sign-in values are in the Credentials tab.' : ''}</p>{/if}
  <KVRows rows={options} keyLabel="option" suggestKeys={suggestedNames} onchange={(rows) => putBinding([...managed, ...rows], authMode, credentials)}
    empty={{ tone: sectionTone('Binding'), icon: 'binding', title: 'No protocol options', hint: suggestedNames.length ? `The protocol's own options, such as ${suggestedNames.join(', ')}.` : 'This protocol takes no options of its own.', add: 'Add option' }} />
{:else if section === 'Proto' && g}
  <p class="muted-note">Schema: {g.source === 'files' ? 'the .proto files below' : 'the server’s reflection (no files listed)'}.</p>
  <AreaField label=".proto files, relative to the collection (one per line)" rows={4} value={lines(g.block.Proto)} oninput={(t) => putGRPC((b) => (b.Proto = splitLines(t)))}
    empty={{ tone: sectionTone('Proto'), icon: 'proto', title: 'Using reflection', hint: 'Click to list .proto files instead of asking the server.' }} />
  <AreaField label="Import roots (one per line)" rows={3} value={lines(g.block.Import)} oninput={(t) => putGRPC((b) => (b.Import = splitLines(t)))} />
  <Toggle checked={g.block.Web ?? false} onchange={(on) => putGRPC((b) => (b.Web = on))} title="Send the call as an HTTP POST to a gRPC-Web proxy (Envoy, a gateway) at the http(s) address of the server. Needs the .proto files; a method that streams from the client cannot be called.">Call through gRPC-Web (an http:// or https:// server)</Toggle>
{/if}

<style>
  .line { display: flex; gap: var(--sp-3); align-items: center; }
  .radio { display: flex; gap: var(--sp-1-5); align-items: center; }
  .err { color: var(--fail-text); font-size: var(--fs-sm); margin: 0; }
  code { font-family: var(--mono); }
</style>
