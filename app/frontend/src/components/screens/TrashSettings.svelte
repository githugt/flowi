<script lang="ts">
  // The automatic rules of Scratch and the Trash, as two drop-downs with their numbers. One component for the Trash tab
  // and for Settings: both read the same settings view (app.settings) and write through SettingsService, so a change in
  // one shows in the other at once. The settings keep their keys (ui.drafts_trash_*, ui.trash_purge_after); what is
  // stored before this screen existed still reads as one of the choices.
  // Before: four raw fields in either place, two of them durations typed as "720h" with examples in tiny units.
  import { SettingsService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { isEnter } from '$lib/keys/enterkey'
  import {
    DEFAULT_CLEANUP_DAYS,
    DEFAULT_COUNT,
    DEFAULT_EMPTY_DAYS,
    MAX_COUNT,
    ageParts,
    ageText,
    ageWords,
    cleanupMode,
    emptyMode,
    trashFields,
    wholeNumber,
    type AgeUnit,
    type CleanupMode,
    type EmptyMode,
  } from '$lib/settings/trashsettings'
  import Button from '../ui/Button.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Toggle from '../ui/Toggle.svelte'

  // card is the side card of the Trash tab: the same rules as switches. Settings shows the drop-downs.
  let { card = false }: { card?: boolean } = $props()

  const fields = $derived(trashFields(app.settings))
  const get = (name: string) => fields.find((f) => f.name === name)
  const overOn = $derived(get('ui.drafts_trash_over_enabled')?.value === 'true')
  const count = $derived(get('ui.drafts_trash_over')?.value ?? String(DEFAULT_COUNT))
  const after = $derived(get('ui.drafts_trash_after')?.value ?? '0s')
  const purge = $derived(get('ui.trash_purge_after')?.value ?? '0s')
  const cleanup = $derived(cleanupMode(overOn, after))
  const emptying = $derived(emptyMode(purge))
  const anySet = $derived(fields.some((f) => f.userSet))
  // Both rules are on only in a file written by hand or before this screen: say so, and the next choice leaves one.
  const both = $derived(cleanup === 'age' && overOn)

  const set = (name: string, value: string) => SettingsService.Set(name, value)
  const MAX_DAYS = 3650
  const maxOf = (unit: AgeUnit) => (unit === 'days' ? MAX_DAYS : MAX_DAYS / 30)

  // What was typed stays until Enter or leaving the field; a number that is not valid says so and is not written.
  let typed = $state<Record<string, string>>({})
  let bad = $state<Record<string, string>>({})
  // The unit the person picked, kept while it still fits the stored time (60 days read as 2 months would flip it back).
  let units = $state<Record<string, AgeUnit>>({})
  const unitOf = (key: string, stored: string): AgeUnit => units[key] ?? ageParts(stored)?.unit ?? 'days'
  const ageNumber = (stored: string, fallback: number) => String(ageParts(stored)?.n ?? fallback)

  // The order matters when a rule is left for another: the old one goes off first, so the two are never on together
  // (the window sweeps at each change, and a count of 20 must not run while a time is still set).
  async function pickCleanup(mode: CleanupMode) {
    if (mode === cleanup && !both) return
    if (mode === 'never') {
      await set('ui.drafts_trash_over_enabled', 'false')
      await set('ui.drafts_trash_after', '0s')
    } else if (mode === 'count') {
      await set('ui.drafts_trash_after', '0s')
      await set('ui.drafts_trash_over_enabled', 'true')
    } else {
      await set('ui.drafts_trash_over_enabled', 'false')
      await set('ui.drafts_trash_after', ageText(DEFAULT_CLEANUP_DAYS, 'days'))
    }
    reset()
  }
  async function pickEmptying(mode: EmptyMode) {
    if (mode === emptying) return
    await set('ui.trash_purge_after', mode === 'never' ? '0s' : ageText(DEFAULT_EMPTY_DAYS, 'days'))
    reset()
  }
  // The slider of the card: the days it is on while it is dragged, written when it is let go.
  let slid = $state<number | null>(null)
  const purgeDays = $derived(slid ?? Math.round((ageParts(purge)?.n ?? DEFAULT_EMPTY_DAYS) * (ageParts(purge)?.unit === 'months' ? 30 : 1)))
  function commitSlid() {
    if (slid !== null) void set('ui.trash_purge_after', ageText(slid, 'days'))
    slid = null
  }
  function reset() {
    typed = {}
    bad = {}
    units = {}
  }

  function commitCount() {
    const t = typed.count
    if (t === undefined || t === count) return void delete typed.count
    const n = wholeNumber(t)
    if (n === null) return void (bad.count = `Use a whole number from 1 to ${MAX_COUNT}.`)
    delete bad.count
    delete typed.count
    void set('ui.drafts_trash_over', String(n))
  }
  function commitAge(key: 'after' | 'purge', setting: string, stored: string) {
    const u = unitOf(key, stored)
    const t = typed[key]
    if (t === undefined) return
    const n = wholeNumber(t, maxOf(u))
    if (n === null) return void (bad[key] = `Use a whole number of ${u} from 1 to ${maxOf(u)}.`)
    delete bad[key]
    delete typed[key]
    if (ageText(n, u) !== stored) void set(setting, ageText(n, u))
  }
  // Changing the unit keeps the time and rewrites the number: 30 days is 1 month; 2 months is 60 days.
  function pickUnit(key: 'after' | 'purge', setting: string, stored: string, unit: AgeUnit) {
    const from = unitOf(key, stored)
    const shown = wholeNumber(typed[key] ?? ageNumber(stored, key === 'after' ? DEFAULT_CLEANUP_DAYS : DEFAULT_EMPTY_DAYS), MAX_DAYS)
    units[key] = unit
    delete bad[key]
    delete typed[key]
    if (shown === null) return void (bad[key] = `Use a whole number from 1 to ${maxOf(unit)}.`)
    const days = from === 'months' ? shown * 30 : shown
    const n = unit === 'months' ? Math.max(1, Math.round(days / 30)) : days
    void set(setting, ageText(n, unit))
  }
</script>

{#snippet cleanupBox()}
  {#if cleanup === 'count'}
    <TextInput
      label="Number of requests Scratch keeps"
      inputmode="numeric"
      style="width: 90px"
      value={typed.count ?? count}
      invalid={!!bad.count}
      describedby={bad.count ? 'trash-bad-count' : undefined}
      oninput={(e) => (typed.count = (e.currentTarget as HTMLInputElement).value)}
      onblur={commitCount}
      onkeydown={(e) => isEnter(e) && commitCount()}
    />
    <span class="unit">requests</span>
  {:else if cleanup === 'age'}
    <TextInput
      label="Days a request may sit unused"
      inputmode="numeric"
      style="width: 90px"
      value={typed.after ?? ageNumber(after, DEFAULT_CLEANUP_DAYS)}
      invalid={!!bad.after}
      describedby={bad.after ? 'trash-bad-after' : undefined}
      oninput={(e) => (typed.after = (e.currentTarget as HTMLInputElement).value)}
      onblur={() => commitAge('after', 'ui.drafts_trash_after', after)}
      onkeydown={(e) => isEnter(e) && commitAge('after', 'ui.drafts_trash_after', after)}
    />
    <Select label="Unit of time" value={unitOf('after', after)} onchange={(e) => pickUnit('after', 'ui.drafts_trash_after', after, e.currentTarget.value as AgeUnit)}>
      <option value="days">days</option>
      <option value="months">months</option>
    </Select>
  {/if}
{/snippet}

{#snippet purgeBox()}
  {#if emptying === 'age'}
    <TextInput
      label="Days an item stays in the Trash"
      inputmode="numeric"
      style="width: 90px"
      value={typed.purge ?? ageNumber(purge, DEFAULT_EMPTY_DAYS)}
      invalid={!!bad.purge}
      describedby={bad.purge ? 'trash-bad-purge' : undefined}
      oninput={(e) => (typed.purge = (e.currentTarget as HTMLInputElement).value)}
      onblur={() => commitAge('purge', 'ui.trash_purge_after', purge)}
      onkeydown={(e) => isEnter(e) && commitAge('purge', 'ui.trash_purge_after', purge)}
    />
    <Select label="Unit of time" value={unitOf('purge', purge)} onchange={(e) => pickUnit('purge', 'ui.trash_purge_after', purge, e.currentTarget.value as AgeUnit)}>
      <option value="days">days</option>
      <option value="months">months</option>
    </Select>
  {/if}
{/snippet}

{#if fields.length && card}
  <section class="card" aria-label="Automatic clean-up">
    <h4>Tidy up automatically</h4>
    <div class="row between">
      <span>{emptying === 'age' ? `Empty after ${purgeDays} ${purgeDays === 1 ? 'day' : 'days'}` : 'Empty by itself'}</span>
      <Toggle checked={emptying === 'age'} tone="ok" aria-label="Empty the Trash automatically" onchange={(on) => void pickEmptying(on ? 'age' : 'never')} />
    </div>
    {#if emptying === 'age'}
      <input type="range" aria-label="Days an item stays in the Trash" min="1" max={Math.max(90, purgeDays)} value={purgeDays} oninput={(e) => (slid = Number(e.currentTarget.value))} onchange={commitSlid} />
    {/if}
    <div class="row between">
      <span>Move unused drafts here</span>
      <Toggle checked={cleanup !== 'never'} tone="ok" aria-label="Clean up Scratch automatically" onchange={(on) => void pickCleanup(on ? 'age' : 'never')} />
    </div>
    {#if cleanup !== 'never'}
      <Segmented label="Which drafts move" items={[{ id: 'age', label: 'Unused for' }, { id: 'count', label: 'More than' }]} value={cleanup} onpick={(v) => void pickCleanup(v as CleanupMode)} />
      <div class="row">{@render cleanupBox()}</div>
      {#if bad.count}<p class="problem" id="trash-bad-count" role="alert">{bad.count}</p>{/if}
      {#if bad.after}<p class="problem" id="trash-bad-after" role="alert">{bad.after}</p>{/if}
      {#if both}<small>A limit of {count} requests is also on, set in the settings file. Choose an option above to keep just one.</small>{/if}
    {/if}
    {#if anySet}<div><Button variant="link" onclick={() => fields.forEach((f) => SettingsService.Reset(f.name))}>Reset to defaults</Button></div>{/if}
  </section>
{:else if fields.length}
  <section class="rules" aria-label="Automatic clean-up">
    <div class="titlerow">
      <h3>Automatic clean-up</h3>
      {#if anySet}<Button variant="link" onclick={() => fields.forEach((f) => SettingsService.Reset(f.name))}>Reset to defaults</Button>{/if}
    </div>
    <p class="note">Clean-up of Scratch only moves requests to the Trash; nothing leaves for good until the Trash is emptied. A request nobody has touched is deleted for good when you delete it, without going to the Trash.</p>

    <div class="field">
      <label for="trash-cleanup">Clean up Scratch automatically</label>
      <div class="row">
        <Select id="trash-cleanup" value={cleanup} onchange={(e) => void pickCleanup(e.currentTarget.value as CleanupMode)}>
          <option value="never">Never automatically</option>
          <option value="count">Once there are more than…</option>
          <option value="age">Once unused for…</option>
        </Select>
        {@render cleanupBox()}
      </div>
      {#if bad.count}<p class="problem" id="trash-bad-count" role="alert">{bad.count}</p>{/if}
      {#if bad.after}<p class="problem" id="trash-bad-after" role="alert">{bad.after}</p>{/if}
      <p class="desc">
        {#if cleanup === 'never'}Scratch keeps every request until you delete it.
        {:else if cleanup === 'count'}When Scratch holds more than {count} requests, the oldest are moved to the Trash. One open in a tab stays.
        {:else}A request in Scratch that has not been changed for {ageWords(after)} is moved to the Trash, unless it is open in a tab.{/if}
        A request you put back from the Trash stays until you change it.
      </p>
      {#if both}<p class="desc">A limit of {count} requests is also on, set in the settings file. Choose an option above to keep just one.</p>{/if}
    </div>

    <div class="field">
      <label for="trash-empty">Empty the Trash automatically</label>
      <div class="row">
        <Select id="trash-empty" value={emptying} onchange={(e) => void pickEmptying(e.currentTarget.value as EmptyMode)}>
          <option value="never">Never automatically</option>
          <option value="age">Once it has been there for…</option>
        </Select>
        {@render purgeBox()}
      </div>
      {#if bad.purge}<p class="problem" id="trash-bad-purge" role="alert">{bad.purge}</p>{/if}
      <p class="desc">
        {#if emptying === 'never'}Items stay in the Trash until you delete them there.
        {:else}An item is deleted for good {ageWords(purge)} after it was moved to the Trash.{/if}
      </p>
    </div>
  </section>
{/if}

<style>
  h3 { margin: var(--sp-4) 0 var(--sp-1); font-size: var(--fs-md); font-weight: var(--fw-strong); }
  .titlerow { display: flex; align-items: baseline; justify-content: space-between; }
  .note, .desc { color: var(--muted); font-size: var(--fs-sm); margin: var(--sp-0-5) 0 var(--sp-1-5); }
  .field { margin: var(--sp-3) 0; }
  label { font-weight: var(--fw-strong); display: block; margin-bottom: var(--sp-1); }
  .row { display: flex; align-items: center; flex-wrap: wrap; gap: var(--sp-2); }
  .unit { color: var(--muted); font-size: var(--fs-sm); }
  .problem { color: var(--fail-text); margin: var(--sp-1) 0 0; font-size: var(--fs-sm); }
</style>
