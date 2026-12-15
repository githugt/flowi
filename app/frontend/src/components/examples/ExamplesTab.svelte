<script lang="ts">
  // The Examples tab of a request: the list of its examples, and the editor of one. Which one is open (and what was
  // typed in it and not saved) is kept by node, so a switch to another tab and back finds it as it was.
  import { untrack } from 'svelte'
  import ExampleList from './ExampleList.svelte'
  import ExampleEditor from './ExampleEditor.svelte'
  import { nodeUi, setNodeUi } from '$lib/app/nodeui'
  import type { ExampleDoc, RequestView } from '$lib/app/types'

  let { view }: { view: RequestView } = $props()
  const node = $derived(view.node)

  // Read when the tab opens; each change is written back by the handlers below, not by an effect.
  let open = $state<{ name: string; draft: ExampleDoc | null } | null>(untrack(() => nodeUi(view.node).example ?? null))

  function show(name: string | null, draft: ExampleDoc | null = null) {
    open = name === null ? null : { name, draft }
    setNodeUi(node, { example: open ?? undefined })
  }
  function keepDraft(draft: ExampleDoc | null) {
    if (!open) return
    open = { name: open.name, draft }
    setNodeUi(node, { example: open })
  }
</script>

{#if open}
  {#key open.name}
    <ExampleEditor {view} name={open.name} draft={open.draft} ondraft={keepDraft} onclose={() => show(null)} />
  {/key}
{:else}
  <ExampleList {view} onopen={(name) => show(name)} />
{/if}
