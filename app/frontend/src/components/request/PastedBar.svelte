<script lang="ts">
  import Banner from '../display/Banner.svelte'
  import Button from '../ui/Button.svelte'
  import Field from '../ui/Field.svelte'
  import Modal from '../ui/Modal.svelte'
  import TextInput from '../ui/TextInput.svelte'
  // A password or token pasted with a command is not written to the request: this offers to save it as a secret, and
  // asks first when a send is made before that. The words and the state are Go's (bridge/request_pasted.go).
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import type { RequestView } from '$lib/app/types'

  let { view }: { view: RequestView } = $props()
  const pasted = $derived(view.pasted)
  const one = $derived((pasted?.names.length ?? 0) === 1)
  // The values, only after "Show": they are asked for then, never part of the view.
  let shown = $state<Record<string, string> | null>(null)
  // The environment to make, when none is selected: a secret belongs to one.
  let naming = $state(false)
  let environment = $state('local')

  function save() {
    if (!pasted?.env) naming = true
    else RequestService.SavePasted(view.node, '', false).catch(ui.fail)
  }
  function createAndSave() {
    naming = false
    RequestService.SavePasted(view.node, environment, false).catch(ui.fail)
  }
  function answer(call: Promise<unknown>) {
    shown = null
    call.catch(ui.fail)
  }
  async function show() {
    try {
      shown = (await RequestService.RevealPasted(view.node)) as Record<string, string>
    } catch (e) {
      ui.fail(e)
    }
  }
</script>

{#if pasted?.offer}
  <Banner tone="warn" quiet>
    <span data-testid="pasted-offer">{pasted.offer}</span>
    {#snippet actions()}
      <Button small variant="primary" onclick={save}>{pasted.save}</Button>
      {#if pasted.other}<Button small onclick={() => RequestService.UseSavedSecret(view.node).catch(ui.fail)}>Use the saved {pasted.other}</Button>{/if}
      <Button small variant="link" onclick={() => RequestService.DismissPasted(view.node).catch(ui.fail)}>Not now</Button>
    {/snippet}
  </Banner>
{:else if pasted?.held}
  <Banner quiet>
    <span data-testid="pasted-held">{pasted.held}</span>
    {#snippet actions()}
      <Button small variant="link" onclick={save}>{pasted.save}</Button>
    {/snippet}
  </Banner>
{/if}

{#if naming && pasted}
  <Modal title={`Save ${one ? pasted.names[0] : 'secrets'}`} onclose={() => (naming = false)} onsubmit={(e) => { e.preventDefault(); createAndSave() }}>
    <p>A secret belongs to an environment. Name one to make it.</p>
    <Field label="Environment"><TextInput mono bind:value={environment} /></Field>
    {#snippet actions()}
      <Button type="button" onclick={() => (naming = false)}>Cancel</Button>
      <Button type="submit" variant="primary" disabled={!environment.trim()}>Create and save</Button>
    {/snippet}
  </Modal>
{/if}

{#if pasted?.ask}
  <Modal title={pasted.ask} onclose={() => answer(RequestService.CancelPastedSend(view.node))}>
    <p>Flowi still has the value you pasted.</p>
    {#each pasted.names as name, i (name)}
      <div class="value">
        {#if pasted.names.length > 1}<code>{name}</code>{/if}
        <span class="box">{shown?.[name] ?? '••••••••••••'}</span>
        {#if !shown && i === 0}<Button variant="link" small onclick={show}>Show</Button>{/if}
      </div>
    {/each}
    {#if !pasted.env}<Field label="Environment to save it in"><TextInput mono bind:value={environment} /></Field>{/if}
    {#snippet actions()}
      <span class="left"><Button variant="link" onclick={() => answer(RequestService.CancelPastedSend(view.node))}>Cancel</Button></span>
      <Button onclick={() => answer(RequestService.SendWithoutSaving(view.node))}>Send without saving</Button>
      <Button variant="primary" disabled={!pasted.env && !environment.trim()} onclick={() => answer(RequestService.SavePasted(view.node, environment, true))}>Save and send</Button>
    {/snippet}
  </Modal>
{/if}

<style>
  p { margin: 0; }
  .value { display: flex; gap: var(--sp-2); align-items: center; font-family: var(--mono); font-size: var(--fs-sm); }
  .box { flex: 1; min-width: 0; padding: var(--sp-1-5) var(--sp-2-5); border-radius: var(--r-md); box-shadow: inset 0 0 0 1px var(--line); background: var(--raised); overflow-wrap: anywhere; -webkit-user-select: text; user-select: text; }
  .left { margin-right: auto; }
</style>
