<script lang="ts">
  import Banner from '../display/Banner.svelte'
  import Button from '../ui/Button.svelte'
  import Dropdown from '../ui/Dropdown.svelte'
  import VariableLink from './VariableLink.svelte'
  import { chipStyle } from '$lib/request/sendsto'
  // Says before a send what it would lack: variables the selected environment
  // does not define. A send still goes (the person may mean it); this only warns.
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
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

  // The chip in the tab strip warns only when this request needs an environment that is not chosen. Cleared when
  // the editor goes, so a flow or a screen never inherits the last request's warning.
  $effect(() => {
    app.envWanted = missing.vars.length > 0 && !missing.environment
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
</script>

<!-- One line under the address it is about. Before: a tinted strip the width of the window, with two buttons at its far end. -->
{#if missing.vars.length}
  <Banner tone="warn" quiet>
      {#if !missing.environment && app.tree?.environments.length}
        No environment is selected for
      {/if}
      <!-- A name opens its card: what it is in every environment, a box to set it, and where another request could return it. -->
      {#each missing.vars as v, i}<VariableLink expr={v.expr} node={view.node} label="{label(v)}: no value. Show where it could come from" style={chipStyle('missing')} onchanged={() => bump++}><code class:fn={!v.name}>{label(v)}</code></VariableLink>{i < missing.vars.length - 1 ? ' ' : ''}{/each}{#if missing.environment}{' '}{one ? 'has' : 'have'} no value in <strong>{missing.environment}</strong>.{:else if !app.tree?.environments.length}{' '}{one ? 'needs' : 'need'} an environment.{:else}.{/if}
    {#snippet actions()}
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
