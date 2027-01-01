<script lang="ts">
  // The sidebar's Tools section: the tools of each area under its name, Runner first. Settings is the gear at the foot of the sidebar. One row opens one
  // screen as a tab; the row of the screen in front is marked like the open request in the tree.
  // Before: five of them were icons in a row at the foot of the sidebar and the rest were under ⋯.
  import { app } from '$lib/app/app.svelte'
  import { changesNode } from '$lib/collection/changes'
  import { areaTitle, CHANGES_TONE, toolGroups, toolTone } from '$lib/tree/railtools'
  import Icon from '../display/Icon.svelte'

  const groups = $derived(toolGroups(app.advanced))
  // Changes are of one collection: the one in front, else the first that is a folder. Before: the only way in was a
  // chip in the footer that most tabs did not show.
  const collection = $derived.by(() => {
    const roots = app.tree?.roots ?? []
    const found = roots.find((r) => r.id === 'c:' + app.activeCollection) ?? roots.find((r) => r.kind === 'collection' && !r.scratch)
    return found && { node: changesNode(found.id.slice(2)), label: found.label }
  })
</script>

{#snippet row(id: string, label: string, icon: string, tone: string | undefined, tip: string | undefined, tab = label)}
  <button class="tool" class:on={app.active === id} title={tip} style:--tone={tone} aria-current={app.active === id ? 'page' : undefined} onclick={() => app.openScreen(id, tab)}>
    <Icon name={icon} size="sm" /><span class="label">{label}</span>
  </button>
{/snippet}

{#each groups as g (g.area)}
  <div class="group" role="group" aria-label={g.area}>
    {#if g.area}<div class="name">{g.area}</div>{/if}
    {#each g.tools as t (t.id)}
      {@render row(t.id, t.title, t.icon, toolTone(t.id), areaTitle(t))}
    {/each}
    {#if g.area === 'Quality' && collection}
      {@render row(collection.node, 'Review changes', 'compare', CHANGES_TONE, `Review changes of ${collection.label} before you commit`, `Changes · ${collection.label}`)}
    {/if}
  </div>
{/each}

<style>
  .group { display: flex; flex-direction: column; }
  /* An area's name, as small as the section headings and as quiet. */
  .name { padding: var(--sp-2) var(--sp-2) var(--sp-0-5); font-size: var(--fs-xs); font-weight: var(--fw-strong); text-transform: uppercase; letter-spacing: var(--ls-caps); color: var(--muted); }
  .tool { display: flex; align-items: center; gap: var(--sp-2); width: 100%; height: var(--row-h); padding: 0 var(--sp-2); background: none; border: 0; border-radius: var(--r-lg); color: var(--text); font: inherit; font-size: calc(var(--fs-md) - 0.5px); text-align: left; cursor: default; }
  .tool :global(svg) { color: var(--tone, var(--muted)); flex: none; }
  .tool:hover { background: var(--tint-hover); }
  /* The open one: a tint and a ring in the accent, as the tree draws it. */
  .tool.on { background: var(--tint-sel); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--accent) 30%, transparent); }
  .tool:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .label { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
