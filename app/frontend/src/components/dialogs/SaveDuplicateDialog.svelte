<script lang="ts">
  import Modal from '../ui/Modal.svelte'
  import Button from '../ui/Button.svelte'
  import RadioGroup from '../ui/RadioGroup.svelte'
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import { initialChoice, saveDuplicateOptions, saveDuplicateText } from '$lib/request/saveduplicate'

  // Save, when the collection already has a request that does what this one does: keep a second one, or fold this one
  // into that one. Go finds the duplicate and proposes; this asks. Before: Save made a second request without a word.
  const ask = $derived(ui.saveDuplicate)
  let choice = $state('separate')
  $effect(() => {
    if (ask) choice = initialChoice(ask.dup)
  })
  const options = $derived(ask ? saveDuplicateOptions(ask.dup.request) : [])

  function close() {
    ui.saveDuplicate = null
  }
  function save() {
    const a = ask
    if (!a) return
    close()
    if (choice === 'separate') RequestService.SaveTo(a.node, a.row, a.name)
    else RequestService.SaveMerged(a.node, a.row, a.name, choice)
  }
</script>

{#if ask}
  <Modal title="Already in the collection" width={460} onclose={close} onsubmit={save}>
    <p class="text">{saveDuplicateText(ask.dup)}</p>
    <RadioGroup bind:value={choice} {options} legend="What to do with it" />
    {#if choice === 'overwrite' && ask.dup.lines.length}
      <ul class="lines" aria-label="What replacing it changes">{#each ask.dup.lines as l (l)}<li>{l}</li>{/each}</ul>
    {/if}
    {#snippet actions()}
      <Button type="button" onclick={close}>Cancel</Button>
      <Button type="submit" variant="primary">Save</Button>
    {/snippet}
  </Modal>
{/if}

<style>
  .text { margin: 0; line-height: 1.45; }
  .lines { margin: 0; padding-left: var(--sp-4); color: var(--muted); font-size: var(--fs-sm); }
</style>
