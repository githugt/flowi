<script lang="ts">
  // The body of a GraphQL request: the query, its variables, and which operation runs when the query has several.
  // Before: a GraphQL request was a JSON body with the query inside a string, with no colour, no variables box and
  // no way to see what kind of operation it was.
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import Button from '../ui/Button.svelte'
  import CodeArea from '../code/CodeArea.svelte'
  import Dropdown from '../ui/Dropdown.svelte'
  import Field from '../ui/Field.svelte'
  import Toggle from '../ui/Toggle.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import TemplateField from '../ui/TemplateField.svelte'
  import { parseReceiveCount, showReceiveCount } from '$lib/format/count'
  import { completeGraphQL } from '$lib/code/graphqlcomplete'
  import { introspect, schemaState, typeCount } from '$lib/code/graphqlschema.svelte'
  import { prettifyGraphQL } from '$lib/code/graphqlfmt'
  import { parseDuration, showDuration } from '$lib/format/duration'
  import { requestVocabulary } from '$lib/code/vocabulary'
  import { sectionTone } from '$lib/request/sectiontones'
  import type { DropOption, RequestView } from '$lib/app/types'

  let { view, node }: { view: RequestView; node: string } = $props()

  const body = $derived(view.current.Body.GraphQL ?? { Query: '', Variables: '', ConnectionParams: '', Operation: '', Receive: null })
  const info = $derived(view.graphql)
  // Naming an operation is only needed when the query has more than one; an operation already named stays pickable.
  const operations = $derived<DropOption[]>(
    (info?.operations ?? []).filter((op) => op.name).map((op) => ({ value: op.name, label: op.name, detail: op.kind })),
  )
  const showOperation = $derived(operations.length > 1 || (!!body.Operation && operations.length > 0))
  const kindWord = $derived(info?.kind ? info.kind[0].toUpperCase() + info.kind.slice(1) : '')
  // A subscription is not sent as an HTTP request (it opens a WebSocket), so its method says nothing and gets no note.
  // Before: it was told "a subscription cannot be sent with GET: use POST", which was wrong.
  const getNote = $derived(view.current.Method.toUpperCase() === 'GET' && info?.kind && info.kind !== 'subscription' && !info.getOK ? `A ${info.kind} cannot be sent with GET: use POST.` : '')
  const set = (field: string, text: string) => RequestService.SetGraphQL(node, field, text)

  // Prettify lays the query out by its braces; a query it cannot read (an open brace or string) is left as it is.
  let prettyError = $state('')
  const prettify = () => {
    const out = prettifyGraphQL(body.Query)
    prettyError = out.error
    if (!out.error && out.text !== body.Query) set('query', out.text)
  }

  // Introspect schema asks the request's server for its types, with the request's own address, headers and
  // authentication in the selected environment. The query box then completes type, field and argument names from them.
  // Before: nothing in the box knew the server's schema.
  const known = $derived(schemaState(node))
  const completer = $derived((text: string, caret: number) => completeGraphQL(text, caret, known.schema))
  const schemaNote = $derived(known.problem ? `Could not read the schema: ${known.problem}` : known.schema ? `Schema read: ${typeCount(known.schema)} types. Names complete as you type (Ctrl+Space asks).` : '')

  // A subscription is a stream: how many events to wait for, for how long, and which ones count.
  const isSubscription = $derived(info?.kind === 'subscription')
  const receive = $derived(body.Receive ?? { Count: 0, Timeout: 0, NoTimeout: false, Match: '' })
  let countError = $state('')
  let timeoutBad = $state(false)
  const putReceive = (change: (r: { Count: number; Timeout: number; NoTimeout: boolean; Match: string }) => void) => {
    const next = { ...$state.snapshot(receive) }
    change(next)
    RequestService.SetGraphQLReceive(node, next)
  }
</script>

<div class="gql">
  <div class="bar">
    {#if kindWord}<span class="kind" title="The kind of operation that runs">{kindWord}</span>{/if}
    {#if showOperation}
      <Dropdown title="Operation to run" options={operations} value={body.Operation} onpick={(name) => set('operation', name)} />
    {/if}
    <Button small disabled={!body.Query.trim()} title="Lay the query out by its braces" onclick={prettify}>Prettify</Button>
    <Button small disabled={known.asking} title="Ask the server for its schema, so field and argument names complete in the query" onclick={() => introspect(node)}>{known.asking ? 'Asking…' : known.schema ? 'Read schema again' : 'Introspect schema'}</Button>
    <span class="muted hint">Sent as written. Put values in the variables and use <code>$name</code> in the query.</span>
  </div>
  <div class="pane query">
    <CodeArea label="Query" lang="graphql" minHeight={140} {completer} value={body.Query} oninput={(t) => set('query', t)}
      empty={{ tone: sectionTone('Body'), icon: 'body', title: 'Empty query', hint: 'Click to write a query, a mutation or a subscription.' }} />
  </div>
  <!-- One status region that is always there: a region that appears with its text already in it is not announced. -->
  <div class="notes" role="status">
    {#if prettyError}<p class="note bad">{prettyError}</p>{/if}
    {#if info?.problem && body.Query.trim()}<p class="note bad">{info.problem}</p>{/if}
    {#if getNote}<p class="note bad">{getNote}</p>{/if}
    {#if schemaNote}<p class="note" class:bad={!!known.problem}>{schemaNote}</p>{/if}
  </div>
  <div class="pane vars">
    <CodeArea label="Variables" lang="json" minHeight={90} value={body.Variables} oninput={(t) => set('variables', t)}
      empty={{ tone: sectionTone('Params'), icon: 'body', title: 'No variables', hint: 'Click to write a JSON object, such as {"id": "{{env.user_id}}"}.' }} />
  </div>
  <div class="notes" role="status">{#if info?.variablesProblem}<p class="note bad">{info.variablesProblem}</p>{/if}</div>
  {#if isSubscription}
    <div class="pane params">
      <CodeArea label="Connection params" lang="json" minHeight={64} value={body.ConnectionParams ?? ''} oninput={(t) => set('connection_params', t)}
        empty={{ tone: sectionTone('Params'), icon: 'body', title: 'No connection params', hint: 'Click to write the JSON object sent when the connection opens, such as {"authToken": "{{secret.token}}"}.' }} />
    </div>
    <div class="stream">
      <div class="row">
        <Field label="Events (empty: 1, all or -1: listen until the timeout)"><TextInput error={countError} value={showReceiveCount(receive.Count)} ontext={(t) => {
            const n = parseReceiveCount(t)
            countError = n.error
            if (!n.error) putReceive((r) => ((r.Count = n.value), n.value >= 0 && (r.NoTimeout = false)))
          }} /></Field>
        {#if receive.NoTimeout}
          <div></div>
        {:else}
          <Field label="Timeout (empty: 30s)"><TextInput error={timeoutBad ? 'Write the timeout as a duration like 500ms, 30s or 2m.' : ''} value={showDuration(receive.Timeout)} placeholder="30s" ontext={(t) => {
              const ns = parseDuration(t)
              timeoutBad = ns === null
              if (ns !== null) putReceive((r) => (r.Timeout = ns))
            }} /></Field>
        {/if}
        <TemplateField label="Only if" help="message.filter" placeholder={'body.data.tick > 1'} value={receive.Match} oninput={(t) => putReceive((r) => (r.Match = t))} vocabulary={requestVocabulary('message.filter', node, view.response, view.kind)} />
      </div>
      {#if receive.Count < 0}
        <Toggle checked={receive.NoTimeout} onchange={(on) => putReceive((r) => ((r.NoTimeout = on), on && (r.Timeout = 0)))} title="Listen until you press Stop, then keep every event that arrived.">Don't time out (listen until stopped)</Toggle>
      {/if}
      <p class="note">Opens a WebSocket (graphql-transport-ws) on the URL, subscribes, and stops after this many events, when the server completes, or fails at the timeout. The headers and the authentication sign in with the handshake; the connection params go in connection_init.</p>
    </div>
  {/if}
</div>

<style>
  .gql { position: relative; display: flex; flex: 1; min-height: 0; flex-direction: column; gap: var(--sp-2); }
  /* The query gets the room; each box keeps a height it can be used at, so neither collapses into the other. */
  .pane { display: flex; flex-direction: column; min-height: 0; }
  .query { flex: 3 1 0; min-height: 160px; }
  .vars { flex: 1 1 0; min-height: 110px; }
  .params { flex: 0 0 auto; min-height: 84px; }
  .bar { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1-5) var(--sp-2-5); }
  .kind { padding: 1px var(--sp-2); border-radius: var(--r-sm); border: 1px solid var(--line); color: var(--v-GQL); font-size: var(--fs-xs); font-weight: var(--fw-strong); letter-spacing: var(--ls-wide); }
  .hint { font-size: var(--fs-sm); }
  .stream { display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .row { display: grid; grid-template-columns: 120px 120px minmax(0, 1fr); gap: var(--sp-2); align-items: end; }
  /* Empty, the region stays in the page (so it can announce) but takes no room. */
  .notes:not(:has(.note)) { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  .note { margin: 0; font-size: var(--fs-sm); color: var(--muted); }
  .note.bad { color: var(--warn); }
</style>
