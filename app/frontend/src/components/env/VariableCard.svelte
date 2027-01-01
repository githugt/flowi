<script lang="ts">
  import { onMount } from 'svelte'
  import Popover from '../ui/Popover.svelte'
  import Button from '../ui/Button.svelte'
  import CopyButton from '../ui/CopyButton.svelte'
  import Status from '../display/Status.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import { CollectionService, RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { buildChain } from '$lib/menu/menus'
  import { requestOfRow } from '$lib/flow/addtoflow'
  import { noChoices, type ChainPlan } from '$lib/flow/chain'
  import { errorText } from '$lib/app/errors'
  import { candidatesFor, kindWords, rowNote, rowText, type Candidate, type VarCard } from '$lib/request/sendsto'
  import { ui } from '$lib/app/ui.svelte'
  import { askSecret } from '$lib/secrets/ask.svelte'

  // The popover on a variable: what it is, its value in the selected environment and in every other one, a box to set
  // it here, and, for a value nothing gives, the requests that return something like it with a way into the chain
  // builder. Go says all of it (the environments' own values, the links the Schemas tab shows); a secret's value is
  // never in it, only whether the vault holds one. `node` is the request being edited; without one there is no chain to offer.
  // onchanged tells the caller a value was set, so what it shows is asked again.
  let { expr, node = '', at, onclose, onchanged }: { expr: string; node?: string; at: { x: number; y: number }; onclose: () => void; onchanged?: () => void } = $props()

  let card = $state<VarCard | null>(null)
  let failed = $state('')
  let candidates = $state<Candidate[] | null>(null)
  let typed = $state('')
  let problem = $state('')
  let saving = $state(false)
  let input = $state<HTMLInputElement>()

  const secret = $derived(!!card?.secret)
  const missing = $derived(!!card && (card.kind === 'env' || card.kind === 'secret') && !card.set)
  const reach = $derived(node ? requestOfRow(node) : null)

  onMount(async () => {
    try {
      card = (await RequestService.VariableCard(expr))
    } catch (e) {
      failed = errorText(e)
      return
    }
    queueMicrotask(() => input?.focus())
    // Only a plain variable can come from another request: a secret or a generator never does.
    if (reach && card.kind === 'env' && !card.set && card.name) void askCandidates(reach, card.name)
  })

  async function askCandidates(r: { collection: string; id: string }, name: string) {
    try {
      candidates = candidatesFor((await CollectionService.PlanChain(r.collection, r.id, noChoices())), name)
    } catch {
      candidates = [] // the offer is a help; the card still works without it
    }
  }

  async function set() {
    if (!card || !card.canSet || !typed || saving) return
    if (secret) return keepSecret()
    saving = true
    problem = ''
    try {
      const said = await RequestService.SetVariable(card.environment, card.name, typed)
      if (said) {
        problem = said
        return
      }
      ui.toast(`${card.name} is set for ${card.environment}.`)
      onchanged?.()
      onclose()
    } catch (e) {
      problem = errorText(e)
    } finally {
      saving = false
    }
  }

  // A secret's value goes through the picker, which says which environments get it. The card closes first: the
  // question is not answered under it.
  async function keepSecret() {
    const { expr, name, environment } = card!
    const value = typed
    const changed = onchanged
    onclose()
    const choice = await askSecret({ use: expr, name, fixedName: true, value, forEnv: environment, needsValue: true })
    if (choice?.kind !== 'secret') return
    ui.toast(`${name} is set for ${(choice.stored ?? []).join(', ')}.`)
    changed?.()
  }

  function build() {
    if (!reach || !candidates?.length) return
    onclose()
    buildChain(reach, app.find(node)?.label ?? 'this request')
  }
</script>

<Popover x={at.x} y={at.y} width={340} height={300} label={`Variable ${expr}`} tone={secret ? 'data' : ''} flush {onclose}>
  <div class="card">
  {#if failed}
    <p class="sub err">{failed}</p>
  {:else if card}
    <div class="head">
      <code>{card.expr}</code>
      <Status tone={missing ? 'bad' : card.kind === 'env' ? 'info' : ''}>{kindWords(card.kind, card.set, card.secret)}</Status>
    </div>
    <p class="sub">{card.text}</p>
    {#if card.set && !secret && card.kind === 'env'}
      <div class="big"><code>{card.value === '' ? '(empty)' : card.value}</code><CopyButton small variant="ghost" text={card.value} what="the value" /></div>
    {:else if card.set && secret}
      <div class="big"><code>{card.value}</code></div>
    {/if}
    {#if card.rows.length}
      <table aria-label="Value in each environment">
        <tbody>
          {#each card.rows as r (r.environment)}
            <tr class:cur={r.current}>
              <th scope="row">{r.environment}</th>
              <td class:none={r.state === 'missing' || r.state === 'secret-unset'}><code>{rowText(r)}</code>{#if rowNote(r)}{' '}<span class="note">{rowNote(r)}</span>{/if}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
    {#if card.error}<p class="sub">{card.error}</p>{/if}
    {#if missing && reach && card.kind === 'env'}
      {#if candidates?.length}
        <p class="sub">Another request returns this:</p>
        {#each candidates as c (c.from + c.field)}
          <div class="cand"><span><strong>{c.from}</strong> <code>{c.field}</code></span><Status tone={c.confidence === 'suggested' ? 'warn' : 'ok'}>{c.confidence}</Status></div>
        {/each}
        <Button variant="link" onclick={build}>Build a flow that sends {candidates[0].from} first…</Button>
      {:else if candidates}
        <p class="sub">No request returns anything like this. It needs a value.</p>
      {/if}
    {/if}
    {#if card.canSet}
      <div class="set">
        <TextInput bind:value={typed} bind:el={input} secret={secret} mono label={`Value for ${card.environment}`} placeholder={card.set ? `Change for ${card.environment}` : `Value for ${card.environment}`} error={problem} onenter={set} />
        <Button variant="primary" small loading={saving} disabled={!typed} onclick={set}>Set</Button>
      </div>
    {/if}
  {:else}
    <p class="sub">Looking…</p>
  {/if}
  </div>
</Popover>

<style>
  .card { display: flex; flex-direction: column; gap: var(--sp-2); padding: var(--sp-3) calc(var(--sp-3) + var(--sp-0-5)); font-size: var(--fs-md); }
  .head { display: flex; align-items: center; gap: var(--sp-2); }
  .head code { font: var(--fw-strong) var(--fs-md) var(--mono); word-break: break-all; }
  code { font-family: var(--mono); font-size: var(--fs-sm); }
  .sub { margin: 0; color: var(--muted); font-size: var(--fs-sm); line-height: 1.45; }
  .sub.err { color: var(--fail-text); }
  .big { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-2-5); background: var(--sunk); border-radius: var(--r-md); word-break: break-all; }
  .big code { font-size: var(--fs-md); }
  table { width: 100%; border-collapse: collapse; font-size: var(--fs-sm); margin: var(--sp-1) 0; }
  th, td { padding: var(--sp-1) 0; border-bottom: 1px solid var(--line); text-align: left; font-weight: var(--fw-normal); vertical-align: top; }
  th { width: 88px; white-space: nowrap; color: var(--muted); padding-right: var(--sp-2); }
  tr.cur th, tr.cur td { color: var(--text); font-weight: var(--fw-strong); }
  td.none { color: var(--fail-text); font-style: italic; }
  td.none code { font-family: inherit; }
  .note { color: var(--muted); font-size: var(--fs-sm); font-weight: var(--fw-normal); }
  .cand { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-2); background: var(--raised); border-radius: var(--r-md); font-size: var(--fs-sm); }
  .cand code { font-size: var(--fs-sm); }
  .cand > span:first-child { flex: 1; min-width: 0; }
  .set { display: flex; align-items: flex-start; gap: var(--sp-1-5); margin-top: var(--sp-1-5); }
  .set :global(.field) { flex: 1; }
</style>
