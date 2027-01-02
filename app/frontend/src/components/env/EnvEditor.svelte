<script lang="ts">
  import { leaveThen, slideRows } from '$lib/ui/motion'
  import Icon from '../display/Icon.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import { anchorAt, type MenuAt } from '$lib/menu/menuanchor'
  import IconButton from '../ui/IconButton.svelte'
  import ColourPicker from '../ui/ColourPicker.svelte'
  import { isLetter } from '$lib/keys/keymatch'
  import Button from '../ui/Button.svelte'
  import HiddenChars from '../ui/HiddenChars.svelte'
  import { EnvironmentService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { EnvRow, EnvView, MissingVar } from '$lib/app/types'
  import FileBanner from '../shell/FileBanner.svelte'
  import Hint from '../display/Hint.svelte'
  import EnvSecretSource from './EnvSecretSource.svelte'
  import { envSwatch } from '$lib/env/envcolours'
  import { settleEnvironmentSecrets } from '$lib/secrets/settle'
  import { secretLike } from '$lib/settings/secretname'
  import { envRowMatches, FILTER_FROM } from '$lib/env/envfilter'
  import SearchField from '../ui/SearchField.svelte'
  import Menu, { type MenuItem } from '../ui/Menu.svelte'
  import Select from '../ui/Select.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { app } from '$lib/app/app.svelte'
  import { errorText } from '$lib/app/errors'
  import { replaceShareText, sharedNotice } from '$lib/env/envshare'
  import { moved } from '$lib/ui/reorder'
  import { tick } from 'svelte'

  let { view }: { view: EnvView } = $props()
  const node = $derived(view.node)

  let rows = $state<EnvRow[]>([])
  let within = $state(false)
  let filter = $state('')
  $effect(() => {
    if (!within) rows = view.rows.map((r) => ({ ...r }))
  })

  // Focus moving between the form's own controls is not leaving it: on Linux a clicked button takes the focus,
  // and the form would reset from the saved rows and drop a blank row before a click on it landed.
  function leave(e: FocusEvent & { currentTarget: HTMLElement }) {
    if (!e.currentTarget.contains(e.relatedTarget as Node | null)) within = false
  }

  const push = () => EnvironmentService.SetRows(node, $state.snapshot(rows))

  // A typed secret, or a value that looks like one, is asked about before it is saved.
  async function save() {
    if (!(await settleEnvironmentSecrets(node))) return
    within = false // the rows follow what was answered
    await EnvironmentService.Save(node)
  }

  // Share with a collection: the file goes into the collection's own environments folder, so it travels with it.
  let shareOpen = $state(false)
  let shareAt = $state<MenuAt>({ x: 0, y: 0 })
  let shareItems = $state<MenuItem[]>([])
  async function openShare(e: MouseEvent) {
    if (shareOpen) return void (shareOpen = false)
    const at = anchorAt((e.currentTarget as HTMLElement).getBoundingClientRect(), { end: true })
    try {
      const targets = (await EnvironmentService.ShareTargets())
      shareItems = targets.length
        ? targets.map((t) => ({ label: t.label, onselect: () => share(t.id, t.label, false) }))
        : [{ label: 'Save a collection to a folder first', onselect: () => {}, disabled: true }]
      shareAt = at
      shareOpen = true
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }
  async function share(collection: string, label: string, overwrite: boolean) {
    shareOpen = false
    try {
      const r = await EnvironmentService.Share(node, collection, overwrite)
      if (r.exists) {
        const d = replaceShareText(view.name, label)
        return ui.confirm(d.title, d.text, () => share(collection, label, true), d.action)
      }
      ui.toast(sharedNotice(view.name, label, (r.notes ?? []) as string[]))
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }

  // Variables the requests and flows use that this environment does not set yet, offered as rows.
  let unset = $state<MissingVar[]>([])
  $effect(() => {
    const n = node
    void view.rows
    void view.extends // Before: choosing "Builds on" left the names the base sets listed as not set.
    EnvironmentService.Unset(n).then((u) => {
      if (n === node) unset = u
    })
  })
  function addRows(vars: MissingVar[]) {
    const first = rows.length
    for (const v of vars) rows.push({ name: v.name, value: '', secret: v.secret, secretSet: false, override: false, kind: '', provider: '', ref: '' })
    push()
    filter = ''
    // The box to fill in next takes the focus. Before: the pressed chip went away and what was typed next was lost.
    void tick().then(() => body?.querySelectorAll<HTMLElement>('.row')[first]?.querySelector<HTMLInputElement>('.cell input')?.focus())
  }

  // Reordering. The order of the rows is the order of the file, so it is also the order Compare environments lists the
  // variables in. Dragging the grip moves the row live under the pointer and the order is written when it is let go
  // (pointer events rather than HTML5 drag and drop, which the window's web view does not do reliably); the up and down
  // arrows on a focused grip move it by one. With a filter on, the rows shown are not neighbours, so the grips are off.
  let body = $state<HTMLElement>()
  let dragging = $state<number | null>(null)
  function grab(e: PointerEvent, i: number) {
    if (e.button !== 0) return
    ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
    dragging = i
  }
  function drag(e: PointerEvent) {
    if (dragging === null || !body) return
    const els = [...body.querySelectorAll<HTMLElement>('.row')]
    const over = els.findIndex((r) => e.clientY >= r.getBoundingClientRect().top && e.clientY <= r.getBoundingClientRect().bottom)
    if (over < 0 || over === dragging) return
    slideRows(els, dragging, over, tick())
    rows = moved(rows, dragging, over)
    dragging = over
  }
  function drop() {
    if (dragging === null) return
    dragging = null
    push()
  }
  function gripKeys(e: KeyboardEvent, i: number) {
    if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return
    e.preventDefault()
    const to = i + (e.key === 'ArrowUp' ? -1 : 1)
    if (to < 0 || to >= rows.length) return
    rows = moved(rows, i, to)
    push()
    void tick().then(() => body?.querySelectorAll<HTMLElement>('.row > .iconbtn:first-child')[to]?.focus())
  }

  function onkeydown(e: KeyboardEvent) {
    if ((e.metaKey || e.ctrlKey) && isLetter(e, 's')) {
      e.preventDefault()
      void save()
    }
  }
</script>

<svelte:window {onkeydown} />

<div class="env">
  <header style:border-left={envSwatch(view.colour) ? `4px solid ${envSwatch(view.colour)}` : undefined}>
    <strong>{view.name}</strong>
    {#if view.dirty}<span class="dirty">unsaved</span>{/if}
    {#if app.tree?.selected === view.name}
      <span class="inuse" title="Requests and flows run with this environment">In use</span>
    {:else}
      <Button small title="Run requests and flows with this environment" onclick={() => void app.selectEnvironment(view.name)}>Use this environment</Button>
    {/if}
    <span class="spacer"></span>
    <label class="base" title="Variables of the base apply unless this environment sets the same name. Secrets are not inherited.">
      <span>Builds on</span>
      <Select value={view.extends} onchange={(e) => EnvironmentService.SetExtends(node, e.currentTarget.value)}>
        <option value="">nothing</option>
        {#each view.bases as b}<option value={b}>{b}</option>{/each}
      </Select>
    </label>
    <span class="colours"><ColourPicker colours={view.colours} value={view.colour} onpick={(c) => EnvironmentService.SetColour(node, c)} /></span>
    <span class="base"><Checkbox checked={view.protected} onchange={(v) => EnvironmentService.SetProtected(node, v)} title="Ask before a request that changes data (anything but GET, HEAD or OPTIONS) is sent with this environment, and before a flow runs in it.">Ask before writes</Checkbox></span>
    <span class="share">
      <Button aria-haspopup="menu" aria-expanded={shareOpen} title={view.dirty ? 'Save first: sharing writes what is saved' : "Write this environment into a collection's own environments folder, so it travels with the collection"} disabled={view.dirty} onclick={openShare}>Share with…</Button>
      {#if shareOpen}<Menu at={shareAt} label="Share with a collection" items={shareItems} onclose={() => (shareOpen = false)} />{/if}
    </span>
    <Button variant="primary" disabled={!view.dirty} onclick={() => void save()}>Save</Button>
  </header>
  <FileBanner
    onDisk={view.onDisk}
    dirty={view.dirty}
    needsDrop={view.needsDrop}
    revert={() => EnvironmentService.Revert(node)}
    saveDropping={() => EnvironmentService.SaveDroppingComments(node)}
    declineDrop={() => EnvironmentService.DeclineDrop(node)}
  />
  {#if view.error}<p class="err">{view.error}</p>{/if}
  <div class="body" bind:this={body} onfocusin={() => (within = true)} onfocusout={leave}>
    {#if unset.length}
      <div class="unset">
        <span>Used by your requests and flows but not set here:</span>
        {#each unset as v}<button class="chip" title="Add a row for it" onclick={() => addRows([v])}>+ {v.name}{v.secret ? ' 🔒' : ''}</button>{/each}
        {#if unset.length > 1}<Button variant="link" onclick={() => addRows(unset)}>Add all</Button>{/if}
      </div>
    {/if}
    <p class="muted">Secrets (🔒) are kept in the encrypted workspace vault, never in the file, and are not shown again once saved. To change one, type a new value; leave the box blank to keep the saved one.<Hint>To see a stored secret again, open <b>Workspace → Secrets…</b> and choose <b>Show</b> on that secret, or run <code>flowi secret get &lt;env&gt; &lt;name&gt; --reveal</code> in a terminal. It shows one secret for a few seconds.</Hint></p>
    {#if rows.length >= FILTER_FROM}<div class="find"><SearchField bind:value={filter} placeholder="Filter variables…" label="Filter variables" small /></div>{/if}
    <div class="head"><span></span><span>Name</span><span>Value</span><span>Type</span><span>Secret</span><span></span></div>
    {#each rows as r, i}
      {#if envRowMatches(r, filter)}
      <div class="row" class:lifted={dragging === i}>
        <IconButton
          icon="grip"
          size="sm"
          label="Move {r.name || 'variable'}"
          hint={filter ? 'Clear the filter to reorder' : 'Drag to reorder (or use the up and down arrows)'}
          disabled={!!filter}
          onpointerdown={(e) => grab(e, i)}
          onpointermove={drag}
          onpointerup={drop}
          onpointercancel={drop}
          onkeydown={(e) => gripKeys(e, i)}
        />
        <input placeholder="name" bind:value={r.name} oninput={push} spellcheck="false" />
        <span class="cell sensitive">
          <input
            type={r.secret ? 'password' : 'text'}
            placeholder={r.provider ? 'read from the provider when used' : r.secret ? (r.secretSet ? '•••••• (stored; type to replace)' : 'value (stored in the vault)') : 'value'}
            disabled={!!r.provider}
            bind:value={r.value}
            oninput={push}
            spellcheck="false"
          />
          <HiddenChars value={r.value} onclean={(t) => { r.value = t; push() }} />
        </span>
        <Select fill label="Type of {r.name || 'variable'}" bind:value={r.kind} onchange={push} disabled={r.secret} title="A number, true/false or an object keeps its type when used on its own, so a JSON body gets 5 and not &quot;5&quot;.">
          <option value="">text</option>
          <option value="number">number</option>
          <option value="boolean">true/false</option>
          <option value="json">object</option>
        </Select>
        <span class="secret"><Checkbox bind:checked={r.secret} onchange={push} label="Secret: {r.name || 'variable'}" title={r.override ? 'Overridden by an environment variable' : ''}>{r.override ? 'override' : 'secret'}</Checkbox></span>
        <IconButton icon="close" size="xs" danger label="Remove variable" onclick={(e: MouseEvent) => leaveThen((e.currentTarget as Element).closest('.row') as HTMLElement | null, () => { rows.splice(i, 1); push() })} />
      </div>
      {#if r.secret}
        <EnvSecretSource bind:provider={r.provider} bind:ref={r.ref} providers={view.providers ?? []} note={view.providersNote ?? ''} name={r.name} onchange={push} />
      {:else}
        {@const why = secretLike(r.name, r.value)}
        {#if why}
          <p class="looks"><Icon name="alert" size="xs" /> {why} It is saved in the file as plain text. <Button variant="link" onclick={() => { r.secret = true; push() }}>Make secret</Button></p>
        {/if}
      {/if}
      {/if}
    {/each}
    <Button variant="link" onclick={() => rows.push({ name: '', value: '', secret: false, secretSet: false, override: false, kind: '', provider: '', ref: '' })}>+ Add variable</Button>
  </div>
</div>

<style>
  .env { position: absolute; inset: 0; display: flex; flex-direction: column; }
  .base { display: flex; align-items: center; gap: var(--sp-1-5); margin-right: var(--sp-3); font-size: var(--fs-sm); color: var(--muted); }
  .colours { margin-right: var(--sp-2); }
  header { height: var(--head-h); flex: none; display: flex; align-items: center; gap: var(--sp-2); padding: 0 var(--sp-3); border-bottom: 1px solid var(--line); }
  .inuse { color: var(--ok); font-size: var(--fs-xs); font-weight: var(--fw-strong); }
  .dirty { color: var(--accent); font-size: var(--fs-sm); }
  .body { padding: var(--sp-3) var(--sp-4); overflow: auto; display: flex; flex-direction: column; gap: var(--sp-1-5); max-width: 900px; }
  .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0 0 var(--sp-1-5); }
  .err { margin: 0; padding: var(--sp-1-5) var(--sp-3); color: var(--fail-text); }
  .head, .row { display: grid; grid-template-columns: 24px 1fr 1.6fr 96px 70px 24px; gap: var(--sp-1-5); align-items: center; }
  .find { max-width: 280px; }
  .row > :global(.iconbtn:first-child) { cursor: grab; touch-action: none; }
  .row.lifted > :global(.iconbtn:first-child) { cursor: grabbing; color: var(--text); }
  .row.lifted { background: var(--tint-hover); border-radius: var(--r-md); }
  .head { color: var(--muted); font-size: var(--fs-sm); }
  input[type='text'], input[type='password'], input:not([type]) {
    min-width: 0; background: var(--panel); color: var(--text); border: 1px solid var(--line); border-radius: var(--r-md); padding: var(--sp-1-5) var(--sp-2);
    font: var(--fs-sm) var(--mono); -webkit-user-select: text; user-select: text;
  }
  input:focus { border-color: var(--accent); }
  .cell { position: relative; display: flex; min-width: 0; }
  .cell input { flex: 1; min-width: 0; }
  .secret { display: flex; align-items: center; gap: var(--sp-1); font-size: var(--fs-sm); color: var(--muted); }
  button { background: var(--raised); color: var(--text); border: 0; box-shadow: inset 0 0 0 1px var(--line); border-radius: var(--r-md); padding: 0 var(--sp-3); min-height: var(--ctl-h); font: inherit; font-weight: var(--fw-strong); }
  button:hover:not(:disabled) { background: var(--raised-3); }
  button:disabled { opacity: var(--op-disabled); }
  .looks { margin: calc(var(--sp-0-5) * -1) 0 var(--sp-0-5); font-size: var(--fs-sm); color: var(--warn); display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; }
  .unset { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-2); padding: var(--sp-2) var(--sp-3); margin-bottom: var(--sp-2); border: 1px solid color-mix(in srgb, var(--warn) 45%, var(--line)); border-radius: var(--r-lg); background: color-mix(in srgb, var(--warn) 8%, transparent); font-size: var(--fs-sm); }
  .chip { font-family: var(--mono); font-size: var(--fs-sm); border-radius: var(--r-pill); padding: 1px var(--sp-2-5); }
  .chip:hover { border-color: var(--accent); }
</style>
