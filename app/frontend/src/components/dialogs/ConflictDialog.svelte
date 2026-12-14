<script lang="ts">
  // What to do with a file Flowi cannot read, usually because git left conflict markers in it: open it in the editor the
  // system uses for it, keep one side of every conflict, and, for a flow file, switch on the merge driver so the next merge
  // of two flows does not conflict on the lines Flowi derives. Flowi reads the file again as soon as it changes.
  // Before: a click on the row said "Fix the file in a text editor" and offered nothing else.
  import { onMount } from 'svelte'
  import { GitService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { errorText } from '$lib/app/errors'
  import { ui } from '$lib/app/ui.svelte'
  import Button from '../ui/Button.svelte'
  import CopyButton from '../ui/CopyButton.svelte'
  import Modal from '../ui/Modal.svelte'
  import type { ConflictView } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'

  let { node, onclose }: { node: string; onclose: () => void } = $props()

  let view = $state<ConflictView | null>(null)
  let problem = $state('')
  let busy = $state(false)

  const load = () =>
    GitService.Conflict(node)
      .then((v) => (view = v))
      .catch((e) => (problem = errorText(e)))
  onMount(() => void load())

  async function run(what: () => Promise<unknown>, done: string) {
    busy = true
    problem = ''
    try {
      await what()
      ui.toast(done)
      await load()
    } catch (e) {
      problem = errorText(e)
    } finally {
      busy = false
    }
  }

  const keep = (side: 'mine' | 'theirs') =>
    ui.confirm(
      side === 'mine' ? 'Keep mine?' : 'Keep theirs?',
      `Every conflict in ${view?.file} is settled with ${side === 'mine' ? 'the lines of your branch' : 'the lines that came in'}, and the other side is dropped. Nothing is committed.`,
      () => {
        void run(() => GitService.Keep(node, side), `Kept ${side} in ${view?.file}.`).then(() => {
          if (!problem) onclose()
        })
      },
      side === 'mine' ? 'Keep mine' : 'Keep theirs',
    )
</script>

<Modal title="Fix an unreadable file" width={520} {onclose}>
  {#if !view && !problem}
    <p class="muted">Looking at the file…</p>
  {:else if view}
    <p><code>{view.file}</code></p>
    <p class="muted">{view.problem}</p>
    <div class="row">
      <Button disabled={busy} onclick={() => void run(() => GitService.OpenInEditor(node), 'Opened in your editor. Flowi reads it again when you save.')}>Open in editor</Button>
      {#if view.conflicted}
        <Button disabled={busy || !view.canKeep} title={view.canKeep ? 'Settle every conflict with the lines of your branch' : 'The markers are not in the usual shape: use an editor'} onclick={() => keep('mine')}>Keep mine</Button>
        <Button disabled={busy || !view.canKeep} title={view.canKeep ? 'Settle every conflict with the lines that came in' : 'The markers are not in the usual shape: use an editor'} onclick={() => keep('theirs')}>Keep theirs</Button>
      {/if}
    </div>
    {#if view.conflicted && !view.canKeep}<p class="muted small">The conflict markers are not in the usual shape, so Flowi will not guess which lines to keep.</p>{/if}
    {#if view.flow}
      <h4>Merge driver</h4>
      {#if !view.driver.inRepo}
        <p class="muted small">This collection is not in a git repository, so there is nothing to merge.</p>
      {:else if view.driver.installed}
        <p class="muted small">The merge driver is on for this repository: git merges flow files with it.</p>
      {:else}
        <p class="muted small">Two branches that changed different steps of a flow conflict on lines Flowi writes itself. The merge driver merges them without that.</p>
        {#if view.driver.available}
          <Button disabled={busy} onclick={() => void run(() => GitService.InstallMergeDriver(node).then((m) => ui.toast(m)), 'Merge driver installed.')}>Install merge driver</Button>
        {:else}
          <p class="muted small">Git runs the driver through the flowi command-line tool, which is not on this machine's path. Install it first:</p>
          <div class="cmd"><code>{view.driver.install}</code><CopyButton small text={view.driver.install} what="the command" /></div>
        {/if}
      {/if}
    {/if}
  {/if}
  {#if problem}<p class="problem" role="alert">{problem}</p>{/if}
  {#snippet actions()}
    <Button type="button" onclick={onclose}>Close</Button>
  {/snippet}
</Modal>

<style>
  .row { display: flex; gap: var(--sp-2); flex-wrap: wrap; margin: var(--sp-2) 0; }
  h4 { margin: var(--sp-3) 0 var(--sp-1); font-size: var(--fs-sm); }
  .small { font-size: var(--fs-sm); margin: 0 0 var(--sp-1); }
  .cmd { display: flex; align-items: center; gap: var(--sp-2); }
  code { padding: var(--sp-0-5) var(--sp-1-5); border: 1px solid var(--line); border-radius: var(--r-md); background: var(--sunk); font: var(--fs-sm) var(--mono); -webkit-user-select: text; user-select: text; }
  .problem { color: var(--fail-text); }
</style>
