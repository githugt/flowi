<script lang="ts">
  // The keyboard shortcuts as a sheet you can search: the window's keys, then the canvas gestures. Type to narrow it.
  // Before: a plain confirm dialog with a long block of text and a Close button, and no way to find a key in it.
  import { isMac } from '$lib/menu/commands'
  import { filterShortcuts, shortcutGroups } from '$lib/keys/shortcuts'
  import Button from '../ui/Button.svelte'
  import Modal from '../ui/Modal.svelte'
  import SearchField from '../ui/SearchField.svelte'

  let { onclose }: { onclose: () => void } = $props()

  let query = $state('')
  const groups = $derived(filterShortcuts(shortcutGroups(isMac()), query))
</script>

<Modal title="Keyboard shortcuts" width={620} maxHeight="86vh" scroll {onclose}>
  <SearchField bind:value={query} label="Search the shortcuts" placeholder="Search: save, tab, group, zoom…" />
  {#each groups as g (g.title)}
    <h4>{g.title}</h4>
    <ul>{#each g.lines as l (l)}<li>{l}</li>{/each}</ul>
  {:else}
    <p class="muted">No shortcut matches “{query}”.</p>
  {/each}
  {#snippet actions()}
    <Button type="button" variant="primary" onclick={onclose}>Close</Button>
  {/snippet}
</Modal>

<style>
  h4 { margin: var(--sp-3) 0 var(--sp-1); font-size: var(--fs-sm); }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--fs-sm); }
  li { white-space: pre-wrap; }
</style>
