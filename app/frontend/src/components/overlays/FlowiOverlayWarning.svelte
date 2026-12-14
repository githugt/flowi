<script lang="ts">
  import Modal from '../ui/Modal.svelte'
  import Button from '../ui/Button.svelte'
  // The chosen flowi overlay does not fit this version (or its base has changed since it was saved):
  // each part that was left out, with the reason. The rest of the overlay is applied.
  let { overlay, notes, version, onclose }: { overlay: string; notes: string[]; version: string; onclose: () => void } = $props()
</script>

<Modal title={`“${overlay}” does not fit variant ${version} in full`} label="The scenario does not fit" width={480} scroll alert layer="top" {onclose}>
    <p class="muted">What fits is applied. These parts were left out, or applied although the variant has changed since the scenario was saved:</p>
    <ul>{#each notes as n}<li>{n}</li>{/each}</ul>
  {#snippet actions()}<Button variant="primary" onclick={onclose}>OK</Button>{/snippet}
</Modal>

<style>
  p { margin: 0; }
  .muted { color: var(--muted); font-size: var(--fs-sm); }
  ul { margin: 0; padding-left: calc(var(--sp-4) + var(--sp-0-5)); display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--fs-sm); }
</style>
