<script lang="ts">
  import Modal from '../ui/Modal.svelte'
  import Button from '../ui/Button.svelte'
  import Field from '../ui/Field.svelte'
  import Select from '../ui/Select.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import Tip from '../display/Tip.svelte'
  import TextInput from '../ui/TextInput.svelte'
  // The shared Menu takes a separator as a rule above the next item.
  const menuItems = $derived.by((): MenuItem[] => {
    const out: MenuItem[] = []
    let rule = false
    for (const i of ui.menu?.items ?? []) {
      if (i.separator) rule = true
      else {
        out.push({ label: i.label, onselect: i.run, disabled: i.disabled, checked: i.checked, danger: isDangerLabel(i.label), separated: rule && out.length > 0, tiles: i.tiles })
        rule = false
      }
    }
    return out
  })
  import Menu, { type MenuItem } from '../ui/Menu.svelte'
  import { isDangerLabel } from '$lib/menu/menudanger'
  import Toasts from '../display/Toasts.svelte'
  import ApprovalDialog from '../run/ApprovalDialog.svelte'
  import CommandPalette from '../shell/CommandPalette.svelte'
  import BlueprintDialog from '../dialogs/BlueprintDialog.svelte'
  import ShortcutsDialog from '../shell/ShortcutsDialog.svelte'
  import MoveDialog from '../dialogs/MoveDialog.svelte'
  import NewCollectionDialog from '../dialogs/NewCollectionDialog.svelte'
  import NewNotebookDialog from '../notebooks/NewNotebookDialog.svelte'
  import PublishDocsDialog from '../dialogs/PublishDocsDialog.svelte'
  import WorkspacesDialog from '../dialogs/WorkspacesDialog.svelte'
  import PersonaPicker from '../dialogs/PersonaPicker.svelte'
  import LabelsDialog from '../dialogs/LabelsDialog.svelte'
  import LabelsManyDialog from '../dialogs/LabelsManyDialog.svelte'
  import PlaceDialog from '../dialogs/PlaceDialog.svelte'
  import SaveDuplicateDialog from '../dialogs/SaveDuplicateDialog.svelte'
  import SignInDialog from '../dialogs/SignInDialog.svelte'
  import SecretPicker from '../dialogs/SecretPicker.svelte'
  import Dropdown from '../ui/Dropdown.svelte'
  import { protocolVerb } from '$lib/ui/verbs'
  import { ui } from '$lib/app/ui.svelte'

  let text = $state('')
  let protocol = $state('')
  let chosen = $state('')
  let input = $state<HTMLInputElement>()

  // A new prompt starts from its initial text and takes focus.
  $effect(() => {
    const d = ui.dialog
    if (d?.kind === 'prompt') {
      text = d.initial
      protocol = d.protocols?.[0]?.id ?? ''
      chosen = d.select?.options[0]?.id ?? ''
      queueMicrotask(() => input?.select())
    }
  })

  // A confirm whose action destroys something (Delete, Remove, Discard …) is drawn in the danger colour and starts
  // with the focus on Cancel, so a stray Enter does not delete. Before: it looked like every other confirm, with the
  // focus on nothing and Enter running the action.
  let cancelButton = $state<HTMLButtonElement>()
  const destructive = $derived(ui.dialog?.kind === 'confirm' && (!!ui.dialog.danger || isDangerLabel(ui.dialog.action)))
  $effect(() => {
    if (destructive) queueMicrotask(() => cancelButton?.focus())
  })

  function accept() {
    const d = ui.take()
    if (d?.kind === 'prompt') ui.answer(d, text, () => d.done(text, protocol, chosen))
    else if (d?.kind === 'confirm') ui.answer(d, '', () => d.done())
    else if (d?.kind === 'unsaved') d.save()
  }
</script>

{#if ui.menu}
  <Menu at={{ x: ui.menu.x, y: ui.menu.y }} minWidth={190} items={menuItems} onclose={() => ui.closeMenu()} />
{/if}

{#snippet info()}
  {#if ui.dialog?.kind === 'prompt' && ui.dialog.info}
    {@const i = ui.dialog.info}
    <span class="info">
      <Tip width={320}>
        {#snippet content()}{#each i.paragraphs as p, n (n)}<span style:display="block" style:margin-top={n ? 'var(--sp-2)' : '0'}>{p}</span>{/each}{/snippet}
        <IconButton icon="info" size="xs" label={i.label} hint="" />
      </Tip>
    </span>
  {/if}
{/snippet}

{#if ui.dialog}
  <Modal title={ui.dialog.title} width={400} layer="above" badge={ui.dialog.kind === 'prompt' && ui.dialog.info ? info : undefined} alert={destructive} describedby={ui.dialog.kind === 'prompt' ? undefined : 'dialog-text'} onclose={() => ui.dismiss()} onsubmit={() => accept()}>
    {#if ui.dialog.kind === 'prompt'}
      <Field label={ui.dialog.label}>
        <TextInput bind:el={input} bind:value={text} type={ui.dialog.secret ? 'password' : 'text'} />
      </Field>
      {#if ui.dialog.warning}<p class="warning" role="alert">{ui.dialog.warning}</p>{/if}
      {#if ui.dialog.error}<p class="failed" role="alert">{ui.dialog.error}</p>{/if}
      {#if ui.dialog.select}
        <Field label={ui.dialog.select.label}>
          <Select bind:value={chosen}>
            {#each ui.dialog.select.options as o}<option value={o.id}>{o.label}</option>{/each}
          </Select>
        </Field>
      {/if}
      {#if ui.dialog.protocols}
        <Field label={ui.dialog.protocolsLabel ?? 'Protocol'}>
          <Dropdown pill title="Protocol" options={ui.dialog.protocols.map((p) => ({ value: p.id, label: p.label, tone: protocolVerb(p.id) }))} value={protocol} onpick={(p) => (protocol = p)} />
        </Field>
      {/if}
    {:else}
      <p class="dtext" id="dialog-text">{ui.dialog.text}</p>
      {#if ui.dialog.kind === 'confirm' && ui.dialog.error}<p class="failed" role="alert">{ui.dialog.error}</p>{/if}
    {/if}
    {#snippet actions()}
      <Button type="button" bind:el={cancelButton} onclick={() => ui.dismiss()}>Cancel</Button>
      {#if ui.dialog?.kind === 'unsaved'}
        <Button type="button" onclick={() => { const d = ui.take(); if (d?.kind === 'unsaved') d.discard() }}>{ui.dialog.discardLabel ?? "Don't save"}</Button>
        <Button type="button" variant="primary" onclick={() => { const d = ui.take(); if (d?.kind === 'unsaved') d.save() }}>{ui.dialog.saveLabel ?? 'Save'}</Button>
      {:else if ui.dialog}
        <Button type="submit" variant={destructive ? 'danger' : 'primary'}>{ui.dialog.kind === 'confirm' ? ui.dialog.action : 'OK'}</Button>
      {/if}
    {/snippet}
  </Modal>
{/if}

<BlueprintDialog />
<!-- The three below open on a click and are large: each is a chunk of its own, fetched when it first opens. -->
{#if ui.chain}{#await import('../flow/ChainDialog.svelte') then m}<m.default ask={ui.chain} />{/await}{/if}
{#if ui.shortcuts}<ShortcutsDialog onclose={() => (ui.shortcuts = false)} />{/if}
{#if ui.copied !== null}
  <Modal title="What was copied" width={640} scroll onclose={() => (ui.copied = null)}>
    <pre class="copied">{ui.copied}</pre>
    {#snippet actions()}<Button variant="primary" onclick={() => (ui.copied = null)}>Close</Button>{/snippet}
  </Modal>
{/if}
{#if ui.conflict}{#await import('../dialogs/ConflictDialog.svelte') then m}<m.default node={ui.conflict} onclose={() => (ui.conflict = null)} />{/await}{/if}
{#if ui.runInCi}{#await import('../run/RunInCiDialog.svelte') then m}<m.default nodes={ui.runInCi.nodes} env={ui.runInCi.env} onclose={() => (ui.runInCi = null)} />{/await}{/if}
<MoveDialog />
<NewCollectionDialog />
<NewNotebookDialog />
{#if ui.publishDocs}<PublishDocsDialog ask={ui.publishDocs} onclose={() => (ui.publishDocs = null)} />{/if}
<WorkspacesDialog />
<PersonaPicker />
<LabelsDialog />
<LabelsManyDialog />
<PlaceDialog />
<SaveDuplicateDialog />
<SignInDialog />
<SecretPicker />

<ApprovalDialog />
<CommandPalette />
<Toasts />

<style>
  .copied { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; font-family: var(--mono); font-size: var(--fs-sm); user-select: text; }
  /* Positioned by the code above so the menu stays inside the window; Menu draws it. */
  .failed { margin: 0; padding: var(--sp-1-5) var(--sp-2); border: 1px solid color-mix(in srgb, var(--fail) 60%, transparent); border-radius: var(--r-md); background: color-mix(in srgb, var(--fail) 10%, transparent); font-size: var(--fs-sm); line-height: 1.45; }
  .warning { margin: 0; padding: var(--sp-1-5) var(--sp-2); border: 1px solid color-mix(in srgb, var(--warn) 60%, transparent); border-radius: var(--r-md); background: color-mix(in srgb, var(--warn) 12%, transparent); font-size: var(--fs-sm); line-height: 1.45; }
  .info { display: inline-flex; vertical-align: middle; margin-left: var(--sp-1); font-weight: var(--fw-normal); text-transform: none; letter-spacing: 0; }
  .dtext { margin: 0; line-height: 1.45; white-space: pre-line; max-height: 45vh; overflow-y: auto; overflow-wrap: anywhere; }
</style>
