<script lang="ts">
  import Button from './Button.svelte'
  import { isEnter } from '$lib/keys/enterkey'
  // A path typed in, or chosen with the system's dialog when there is one.
  import { SystemService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'

  let {
    value = $bindable(''),
    label = '',
    title = 'Choose',
    kind = 'folder',
    onenter,
  }: { value?: string; label?: string; title?: string; kind?: 'folder' | 'file'; onenter?: () => void } = $props()

  async function browse() {
    try {
      const picked = kind === 'folder' ? await SystemService.PickFolder(title) : await SystemService.PickFile(title)
      if (picked) value = picked
    } catch {
      // no dialogs in this build: the path is typed
    }
  }
</script>

<label class="f">
  {#if label}<span>{label}</span>{/if}
  <div>
    <!-- Named by the heading alone. Before: the name took in the button beside it, and a box with no heading of its own was
         read as "Browse…". -->
    <input bind:value aria-label={label || title} onkeydown={(e) => { if (onenter && value && isEnter(e)) onenter() }} spellcheck="false" placeholder={kind === 'folder' ? '/path/to/folder' : '/path/to/file'} />
    <Button type="button" onclick={browse}>Browse…</Button>
  </div>
</label>

<style>
  .f { display: flex; flex-direction: column; gap: var(--sp-1); color: var(--muted); font-size: var(--fs-sm); }
  div { display: flex; gap: var(--sp-1-5); }
  input { flex: 1; min-width: 0; font: var(--fs-sm) var(--mono); }
  input:focus { border-color: var(--accent); }
</style>
