<script lang="ts">
  // The requests the kept calls make: one row per endpoint, named, with the batch actions above. The same table is the
  // list while recording and in the review, so what is renamed or removed in one is there in the other.
  // Removing a request does not lose it: it goes to Ignored with the reason "removed by you", and can be added back.
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Status from '../display/Status.svelte'
  import Icon from '../display/Icon.svelte'
  import Verb from '../display/Verb.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import { RecorderService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import type { RecCall, RecRequest } from '$lib/app/types'
  import RecordCalls from './RecordCalls.svelte'
  import { duplicateActions, duplicateNote, isMember, nameSource, requestRows, toggled } from '$lib/run/recorder'
  import { statusTone } from '$lib/response/statustone'

  let {
    requests,
    statuses,
    ticked = $bindable([]),
    examples,
    review = false,
    calls = [],
    total = 0,
  }: {
    requests: RecRequest[]
    statuses: string[]
    /** The keys the person ticked. */
    ticked?: string[]
    /** Answers are pinned as examples: say which. */
    examples: boolean
    /** In the review the ticks are what is kept; while recording they only choose what the batch actions act on. */
    review?: boolean
    /** The calls held, newest first: each request can show its own. */
    calls?: RecCall[]
    total?: number
  } = $props()

  let opened = $state<string[]>([])

  const edit = (keys: string[], patch: { name?: string; prefix?: string; folder?: string; status?: string; action?: string }) =>
    RecorderService.Edit(keys, { name: null, prefix: null, folder: null, status: null, action: null, ...patch })
  const rows = $derived(requestRows(requests))
  const nameOf = (key: string) => requests.find((r) => r.key === key)?.name ?? ''

  // What is ticked and still there: a request that was removed or merged away leaves the ticks it had.
  const chosen = $derived(ticked.filter((k) => requests.some((r) => r.key === k)))
  const all = $derived(requests.length > 0 && chosen.length === requests.length)
  const one = $derived(chosen.length === 1 ? requests.find((r) => r.key === chosen[0]) : undefined)
  // The ticked requests that are another look at an endpoint: the ones "If it is a duplicate" is about.
  const members = $derived(requests.filter((r) => chosen.includes(r.key) && isMember(r)))
  const setAction = (action: string) => action && void edit(members.map((r) => r.key), { action })

  function rename(r: RecRequest, input: HTMLInputElement) {
    const name = input.value.trim()
    if (name === r.name) return
    if (!name) input.value = r.name // a name is not cleared here; the generated one comes back by renaming to it
    else void edit([r.key], { name })
  }
  function ask(title: string, label: string, initial: string, done: (text: string) => void) {
    ui.prompt({ title, label, initial, done })
  }
  const renameDialog = () => one && ask('Rename request', 'Name', one.name, (name) => void edit([one.key], { name }))
  const prefixDialog = () => ask('Add a prefix to the names', 'Prefix, put before each name', '', (prefix) => void edit(chosen, { prefix }))
  const folderDialog = () => ask('Move to a folder', 'Folder, under the recording’s folder (orders, or orders/admin)', one?.folder ?? '', (folder) => void edit(chosen, { folder }))
  const setStatus = (status: string) => status && void edit(chosen, { status })
  function remove() {
    const keys = chosen
    ticked = ticked.filter((k) => !keys.includes(k))
    void RecorderService.Remove(keys)
  }
  function key(e: KeyboardEvent) {
    const input = e.currentTarget as HTMLInputElement
    if (e.key === 'Enter') input.blur()
    else if (e.key === 'Escape') {
      input.value = input.defaultValue
      input.blur()
    }
  }
</script>

{#if requests.length === 0}
  <EmptyState compact title="No requests yet" hint="Calls that come through the recorder and are not ignored make requests here, one for each endpoint." />
{:else}
  <!-- Only once something is ticked: the boxes say how to get here, and a row of disabled buttons says nothing. -->
  {#if chosen.length}
  <div class="batch" role="toolbar" aria-label="Actions on the ticked requests">
    <span class="count" role="status">{chosen.length} of {requests.length} ticked</span>
    <Button small disabled={!one} title={one ? '' : 'Tick one request to rename it'} onclick={renameDialog}>Rename…</Button>
    <Button small disabled={!chosen.length} onclick={prefixDialog}>Add prefix…</Button>
    <Button small disabled={!chosen.length} onclick={folderDialog}>Move to folder…</Button>
    {#if members.length}
      <Select size="sm" label="What to do with the ticked duplicates" value="" onchange={(e) => { setAction(e.currentTarget.value); e.currentTarget.value = '' }}>
        <option value="">If it is a duplicate…</option>
        {#each duplicateActions as a (a.value)}<option value={a.value}>{a.label}</option>{/each}
      </Select>
    {/if}
    <Select size="sm" label="Set status of the ticked requests" disabled={!chosen.length} value="" onchange={(e) => { setStatus(e.currentTarget.value); e.currentTarget.value = '' }}>
      <option value="">Set status…</option>
      {#each statuses as s (s)}<option value={s}>{s}</option>{/each}
    </Select>
    <Button small variant="stop" disabled={!chosen.length} title="They move to Ignored, where they can be added back" onclick={remove}>Remove</Button>
  </div>
  {/if}
  <table class="reqs">
    <thead>
      <tr>
        <th scope="col" class="tick"><Checkbox label="Tick all requests" checked={all} onchange={(on) => (ticked = on ? requests.map((r) => r.key) : [])} /></th>
        <th scope="col">Name</th>
        <th scope="col">Request</th>
        <th scope="col">If it is a duplicate</th>
        <th scope="col">Folder</th>
        <th scope="col">Answers</th>
      </tr>
    </thead>
    <tbody>
      {#each rows as row (row.kind === 'saved' ? 'saved:' + row.set : row.r.key)}
        {#if row.kind === 'saved'}
          <tr class="savedrow">
            <td></td>
            <td colspan="5"><span class="tag warn" title="The collection already has this request. What is recorded of the endpoint is measured against it."><Icon name="alert" size="xs" /> you have this</span> <strong>{row.saved.name}</strong> <code>{row.saved.path}</code></td>
          </tr>
        {:else}
          {@const r = row.r}
          {@const from = nameSource(r)}
          <tr class:off={review && !chosen.includes(r.key)} class:member={row.depth === 1}>
            <td class="tick"><Checkbox label="Tick {r.name}" checked={chosen.includes(r.key)} onchange={() => (ticked = toggled(chosen, r.key))} /></td>
            <td class="name" class:sub={row.depth === 1}>
              <TextInput label="Name of {r.method} {r.path}" value={r.name} onblur={(e) => rename(r, e.currentTarget as HTMLInputElement)} onkeydown={key} />
              <span class="tags">
                {#if from}<span class="tag" title={from === 'guessed' ? 'Worked out from the method and the path; rename it if it is not right' : 'Taken from the API description'}>{from}</span>{/if}
                {#if r.set && !r.saved}<span class="tag warn" title={duplicateNote(r, nameOf(r.of))}><Icon name="alert" size="xs" /> {r.base ? 'base' : r.variation > 0 ? 'another look' : 'duplicate'}</span>{/if}
                {#if r.known && !r.set}<span class="tag warn" title="The collection already has a request for this endpoint"><Icon name="alert" size="xs" /> you have this</span>{/if}
                {#if r.secrets}<span class="tag" title="Credentials in these calls are written as secrets, not as values">{r.secrets} secret{r.secrets === 1 ? '' : 's'}</span>{/if}
              </span>
              {#if isMember(r) && r.why}<span class="why" title="How it differs from the base">{r.why}</span>{/if}
            </td>
            <td class="ep"><Verb verb={r.method} short /> <code>{r.path}</code><Button small variant="ghost" aria-expanded={opened.includes(r.key)} title="The calls that made this request" onclick={() => (opened = toggled(opened, r.key))}>{r.calls} call{r.calls === 1 ? '' : 's'} <Icon name={opened.includes(r.key) ? 'chevd' : 'chevr'} size="sm" /></Button></td>
            <td class="act">
              {#if isMember(r)}
                <Select size="sm" label="What to do with {r.name}" value={r.action} onchange={(e) => void edit([r.key], { action: e.currentTarget.value })}>
                  {#each duplicateActions as a (a.value)}<option value={a.value}>{a.label}</option>{/each}
                </Select>
                {#if !r.saved}<Button small variant="ghost" title="Measure the others against this one" onclick={() => RecorderService.SetBase(r.key)}>Make base</Button>{/if}
              {:else}<span class="dim">—</span>{/if}
            </td>
            <td class="folder">{r.folder || '—'}{#if r.status}<span class="tag">{r.status}</span>{/if}</td>
            <td class="ans">
              {#each r.statuses as s (s)}<Status mark={false} tone={statusTone(s)}>{s}</Status>{/each}
              {#if examples && r.examples.length}<span class="n" title="Pinned as examples, one for each of these statuses">{r.examples.length} example{r.examples.length === 1 ? '' : 's'}</span>{/if}
            </td>
          </tr>
          {#if opened.includes(r.key)}
            <tr class="calls"><td></td><td colspan="5"><RecordCalls bare calls={calls.filter((c) => c.request === r.key)} {total} /></td></tr>
          {/if}
        {/if}
      {/each}
    </tbody>
  </table>
{/if}

<style>
  .batch { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) 0; }
  .count { margin-right: auto; color: var(--muted); font-size: var(--fs-sm); }
  .reqs { width: 100%; border-collapse: collapse; font-size: var(--fs-sm); }
  th { text-align: left; color: var(--muted); font-weight: var(--fw-normal); font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: var(--ls-caps); padding: var(--sp-1) var(--sp-2); border-bottom: 1px solid var(--line); }
  td { padding: var(--sp-1-5) var(--sp-2); border-bottom: 1px solid var(--line); vertical-align: top; }
  .tick { width: 28px; }
  .name { min-width: 200px; }
  .tags { display: flex; flex-wrap: wrap; gap: var(--sp-1); margin-top: var(--sp-0-5); }
  .tag { border: 1px solid var(--line); border-radius: var(--r-pill); padding: 0 var(--sp-1-5); color: var(--muted); font-size: var(--fs-sm); }
  .tag.warn { color: var(--warn); border-color: var(--warn); }
  .ep code { font-family: var(--mono); overflow-wrap: anywhere; }
  .n { margin-left: var(--sp-2); color: var(--muted); }
  tr.calls td { background: var(--sunk); padding-block: var(--sp-1); }
  .folder { color: var(--muted); font-family: var(--mono); }
  .ans { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1-5); border-bottom: 0; }
  tr.off .name, tr.off .ep, tr.off .folder, tr.off .ans { opacity: 0.55; }
  tr.savedrow td { background: var(--sunk); }
  .savedrow code { font-family: var(--mono); color: var(--muted); }
  .sub { padding-left: var(--sp-6); border-left: 2px solid var(--line); }
  .why { display: block; margin-top: var(--sp-0-5); color: var(--muted); font-size: var(--fs-sm); overflow-wrap: anywhere; }
  .act { display: flex; align-items: center; gap: var(--sp-1-5); flex-wrap: wrap; border-bottom: 0; }
  .dim { color: var(--muted); }
</style>
