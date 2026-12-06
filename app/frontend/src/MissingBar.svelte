<script lang="ts">
  import Banner from './Banner.svelte'
  import Button from './Button.svelte'
  import Dropdown from './Dropdown.svelte'
  import VariableLink from './VariableLink.svelte'
  import { chipStyle } from './lib/sendsto'
  // Says before a send what it would lack: variables the selected environment
  // does not define. A send still goes (the person may mean it); this only warns.
  import { RequestService } from '../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from './lib/app.svelte'
  import { buildChain, promptNewEnvironment } from './lib/menus'
  import { requestOfRow } from './lib/addtoflow'
  import type { MissingView, RequestView } from './lib/types'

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
      if (!stale) missing = m as unknown as MissingView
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
  const label = (v: { expr: string; name: string; secret: boolean }) => (v.name ? v.name : v.expr) + (v.secret ? ' (secret)' : '')
  // A value no environment gives may be one an earlier request returns (an id, a token): the chain builder works out
  // which, and writes a flow that sends them first. Secrets and generators are never that.
  const reach = $derived(requestOfRow(view.node))
  const buildable = $derived(!!reach && missing.vars.some((v) => v.name && !v.secret))
</script>

{#if missing.vars.length}
  <Banner tone="warn" icon="⚠">
      {#if missing.environment}
        Not set in <strong>{missing.environment}</strong>:
      {:else if app.tree?.environments.length}
        No environment is selected. This request needs:
      {:else}
        This request needs an environment for:
      {/if}
      <!-- A name opens its card: what it is in every environment, a box to set it, and where another request could return it. -->
      {#each missing.vars as v, i}<VariableLink expr={v.expr} node={view.node} label="{label(v)}: no value. Show where it could come from" style={chipStyle('missing')} onchanged={() => bump++}><code class:fn={!v.name}>{label(v)}</code></VariableLink>{i < missing.vars.length - 1 ? ' ' : ''}{/each}
      <span class="hint">Click one to see where it could come from.</span>
    {#snippet actions()}
      {#if buildable && reach}
        <Button small title="Work out which requests to send first, from the links Flowi infers, and write a flow that does it" onclick={() => buildChain(reach, view.name || view.path || 'this request')}>Build a flow that reaches this request…</Button>
      {/if}
      {#if missing.environment && addable.length}
        <Button small onclick={() => app.addEnvironmentRows(missing.environment, addable)}>Set in {missing.environment}…</Button>
      {:else if !missing.environment && !app.tree?.environments.length}
        <Button small onclick={promptNewEnvironment}>New environment…</Button>
      {:else if !missing.environment && envNames.length <= 2}
        <!-- Before: the banner said an environment was needed and left the person to find where to pick one. -->
        {#each envNames as name (name)}<Button small onclick={() => void app.selectEnvironment(name)}>Use {name}</Button>{/each}
      {:else if !missing.environment}
        <Dropdown title="Use an environment" label="Use…" options={envNames.map((n) => ({ value: n, label: n }))} value="" onpick={(n) => void app.selectEnvironment(n)} />
      {/if}
    {/snippet}
  </Banner>
{/if}

<style>
  code { font-family: var(--mono); }
  code.fn { color: var(--fail); }
  .hint { color: var(--muted); }
</style>
