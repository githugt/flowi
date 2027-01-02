<script lang="ts">
  import Banner from '../display/Banner.svelte'
  import Button from '../ui/Button.svelte'
  import Dropdown from '../ui/Dropdown.svelte'
  import VariableLink from './VariableLink.svelte'
  import { chipStyle } from '$lib/request/sendsto'
  // Says before a send what it would lack: variables the selected environment
  // does not define. A send still goes (the person may mean it); this only warns.
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import { app } from '$lib/app/app.svelte'
  import { buildChain, promptNewEnvironment } from '$lib/menu/menus'
  import { requestOfRow } from '$lib/flow/addtoflow'
  import type { MissingView, RequestView } from '$lib/app/types'

  let { view }: { view: RequestView } = $props()
  let missing = $state<MissingView>({ environment: '', vars: [] })
  // A value set from a name's card (a secret reaches the vault, which no tree event announces): ask again.
  let bump = $state(0)

  // Asked again whenever the request or the environments change. An answer
  // that comes after a newer question, or after the editor closed, is dropped:
  // view may be gone by then.
  $effect(() => {
    void view.current
    void app.tree
    void bump
    let stale = false
    RequestService.Missing(view.node).then((m) => {
      if (!stale) missing = m
    })
    return () => (stale = true)
  })

  // A value another request takes from its response needs no environment, only that request.
  const needsEnv = $derived(missing.vars.some((v) => !v.from?.shared))

  // The chip in the tab strip warns only when this request needs an environment that is not chosen. Cleared when
  // the editor goes, so a flow or a screen never inherits the last request's warning.
  $effect(() => {
    app.envWanted = needsEnv && !missing.environment
    return () => (app.envWanted = false)
  })

  const envNames = $derived(app.tree?.environments ?? [])
  const addable = $derived(missing.vars.filter((v) => v.name))
  const one = $derived(missing.vars.length === 1)
  const label = (v: { expr: string; name: string; secret: boolean }) => (v.name ? v.name : v.expr) + (v.secret ? ' (secret)' : '')
  // A value no environment gives may be one an earlier request returns (an id, a token): the chain builder works out
  // which, and writes a flow that sends them first. Secrets and generators are never that.
  const reach = $derived(requestOfRow(view.node))
  const buildable = $derived(!!reach && missing.vars.some((v) => v.name && !v.secret))

  // A value another request takes from its response is offered from there. Before: the bar said only that it had no
  // value, and keeping it meant finding that request, its Extract tab and a list of scopes.
  const given = $derived(missing.vars.find((v) => v.from && !v.from.shared) ?? missing.vars.find((v) => v.from))
  // Everything missing that the same request gives in the same way: one click keeps them all.
  const names = $derived(missing.vars.filter((v) => v.from && v.from.node === given?.from?.node && v.from.shared === given.from.shared).map((v) => v.name))
  const them = $derived(one ? 'it' : names.length === 1 ? names[0] : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`)
  // A draft is in no collection that request keeps for, so it has to keep the value for all of them.
  const keptFor = $derived(given?.from?.keep === 'global' ? 'every collection' : 'this collection')
  // What "Keep … from …" changed, so that it can be said and undone.
  let kept = $state<{ node: string; from: string; names: { name: string; before: string }[] } | null>(null)
  const justKept = $derived(kept && kept.node === view.node && given?.from?.node === kept.from && kept.names.some((k) => k.name === given.name) ? kept : null)

  async function keep(from: string, wanted: string[], scope: string) {
    const done: { name: string; before: string }[] = []
    try {
      for (const name of wanted) done.push({ name, before: await RequestService.SetProducerKeep(from, name, scope) })
    } catch (e) {
      ui.fail(e)
    }
    if (done.length) kept = { node: view.node, from, names: done }
    bump++
  }
  async function undo(k: { from: string; names: { name: string; before: string }[] }) {
    try {
      for (const n of k.names) await RequestService.SetProducerKeep(k.from, n.name, n.before)
      kept = null
    } catch (e) {
      ui.fail(e)
    }
    bump++
  }
  // A protected environment asks first, as Send does: this sends two requests, and the first is often a POST.
  function sendAfter(from: { node: string; name: string }) {
    const env = app.tree?.selected ?? ''
    const go = () => void RequestService.SendAfter(from.node, view.node).catch(ui.fail)
    if (app.tree?.protected?.includes(env)) ui.confirm(`Send to ${env}?`, `${env} is a protected environment. This sends ${from.name}, then this request.`, go, 'Send')
    else go()
  }
</script>

<!-- One line under the address it is about. Before: a tinted strip the width of the window, with two buttons at its far end. -->
{#if missing.vars.length}
  <Banner tone="warn" quiet>
      {#if needsEnv && !missing.environment && app.tree?.environments.length}
        No environment is selected for
      {/if}
      <!-- A name opens its card: what it is in every environment, a box to set it, and where another request could return it. -->
      {#each missing.vars as v, i}<VariableLink expr={v.expr} node={view.node} label="{label(v)}: no value. Show where it could come from" style={chipStyle('missing')} onchanged={() => bump++}><code class:fn={!v.name}>{label(v)}</code></VariableLink>{i < missing.vars.length - 1 ? ' ' : ''}{/each}{#if !needsEnv}{' '}{one ? 'has' : 'have'} no value yet.{:else if missing.environment}{' '}{one ? 'has' : 'have'} no value in <strong>{missing.environment}</strong>.{:else if !app.tree?.environments.length}{' '}{one ? 'needs' : 'need'} an environment.{:else}.{/if}
      {#if given?.from}
        {#if justKept}{given.from.name} now keeps {one ? 'it' : justKept.names.length === 1 ? justKept.names[0].name : 'them'} for {keptFor} until Flowi closes.
        {:else if given.from.shared}{given.from.name} takes {them} from its response: send that first.
        {:else}{given.from.name} takes {them} from its response, for that send only.{/if}
      {/if}
    {#snippet actions()}
      {#if given?.from}
        {@const from = given.from}
        {#if justKept || from.shared}
          <Button small onclick={() => sendAfter(from)}>Send {from.name}, then this</Button>
          {#if justKept}<Button variant="link" small onclick={() => void undo(justKept)}>Undo</Button>{/if}
        {:else}
          <Button variant="primary" small title="{from.name} keeps {names.join(', ')} for every request of {keptFor}, in memory, until Flowi closes" onclick={() => void keep(from.node, names, from.keep)}>Keep {names.length === 1 ? 'it' : 'them'} from {from.name}</Button>
        {/if}
      {/if}
      {#if missing.environment && addable.length}
        <Button variant="link" small title="Add a row for {one ? 'it' : 'them'} in {missing.environment}" onclick={() => app.addEnvironmentRows(missing.environment, addable)}>{one ? 'Set it' : 'Set them'}</Button>
      {:else if !missing.environment && !app.tree?.environments.length}
        <Button variant="link" small onclick={promptNewEnvironment}>New environment…</Button>
      {:else if !missing.environment && envNames.length <= 2}
        <!-- Before: the banner said an environment was needed and left the person to find where to pick one. -->
        {#each envNames as name (name)}<Button variant="link" small onclick={() => void app.selectEnvironment(name)}>Use {name}</Button>{/each}
      {:else if !missing.environment}
        <Dropdown title="Use an environment" label="Use…" options={envNames.map((n) => ({ value: n, label: n }))} value="" onpick={(n) => void app.selectEnvironment(n)} />
      {/if}
      {#if buildable && reach}
        <Button variant="link" small title="Work out which requests to send first, from the links Flowi infers, and write a flow that does it" onclick={() => buildChain(reach, view.name || view.path || 'this request')}>Build a flow that gets {one ? 'it' : 'them'}…</Button>
      {/if}
    {/snippet}
  </Banner>
{/if}

<style>
  code { font-family: var(--mono); }
  code.fn { color: var(--fail-text); }
</style>
