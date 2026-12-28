<script lang="ts">
  // An approve step of a running flow is waiting for a person: what will happen next, and Continue or Stop. There is no
  // Escape and no press outside: the run is held until it is answered (or its own timeout counts as a no).
  import { FlowService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { approvalBacklog, approvalTitle, approvalWait, firstApproval } from '$lib/run/approvals'
  import Button from '../ui/Button.svelte'
  import Modal from '../ui/Modal.svelte'

  const asking = $derived(firstApproval(app.approvals))
  const answer = (id: string, yes: boolean) => void FlowService.AnswerApproval(id, yes)
</script>

{#if asking}
  <Modal title={approvalTitle(asking)} width={460} layer="top" alert describedby="approval-text">
    <p id="approval-text">{asking.message}</p>
    {#if approvalWait(asking)}<p class="muted">{approvalWait(asking)}</p>{/if}
    {#if approvalBacklog(app.approvals)}<p class="muted">{approvalBacklog(app.approvals)}</p>{/if}
    {#snippet actions()}
      <Button onclick={() => answer(asking.id, false)}>Stop the run</Button>
      <Button variant="primary" onclick={() => answer(asking.id, true)}>Continue</Button>
    {/snippet}
  </Modal>
{/if}

<style>
  p { margin: 0 0 var(--sp-2); }
  .muted { color: var(--muted); font-size: var(--fs-sm); }
</style>
