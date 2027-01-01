<script lang="ts">
  import { folding } from '$lib/ui/motion'
  import Mark from '../display/Mark.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import { radiogroup } from '$lib/ui/radiogroup'
  import { acceptsText, defaultNote } from '$lib/settings/settinghint'
  import { helpText, optionLabel, themeChoices } from '$lib/settings/settingwords'
  import { isEnter } from '$lib/keys/enterkey'
  import Select from '../ui/Select.svelte'
  import TrashSettings from './TrashSettings.svelte'
  import AppearancePreview from './AppearancePreview.svelte'
  import { TRASH_SETTINGS } from '$lib/settings/trashsettings'
  import TextInput from '../ui/TextInput.svelte'
  import Toggle from '../ui/Toggle.svelte'
  import { SettingsService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { APPEARANCE_GROUPS, SECTIONS, appearanceGroup, labelOf, layerOf, matches, modifiedFields, modifiedIn, sectionOf, shortDescription, type Section } from '$lib/settings/settings'
  import Button from '../ui/Button.svelte'
  import Tabs from '../ui/Tabs.svelte'
  import { posture, weakLines } from '$lib/settings/posture'
  import { settingAnnouncement } from '$lib/settings/settingsaid'
  import type { SettingView } from '$lib/app/types'

  // About Flowi, at the foot of the side list: the build number is on that page, not here.
  // Before: the list said "Flowi v1.4", a number beside the settings of a request's versions.

  let query = $state('')
  // The last change, said once to a screen reader: settings apply as a field changes or loses focus.
  let announced = $state('')
  let seen: { name: string; value: string; problem?: string }[] = []
  // Show only the settings the person has changed, across every section.
  let onlyModified = $state(false)
  const all = $derived((app.settings?.groups ?? []).flatMap((g) => g.fields))
  const modified = $derived(modifiedFields(all).length)
  const names = $derived(new Set(all.map((f) => f.name)))
  $effect(() => {
    const now = all.map((f) => ({ name: f.name, value: f.value, problem: f.problem }))
    const said = settingAnnouncement(seen, now)
    seen = now
    if (said) announced = said
  })
  const fields = $derived(all.filter((f) => matches(f, query) && (!onlyModified || f.userSet)))
  // A search or the Modified filter looks across all sections; otherwise a tab narrows the page.
  const searching = $derived(!!query || onlyModified)
  const isURLColour = (f: SettingView) => f.name.startsWith('appearance.url.')
  // The four Trash rules are one control (TrashSettings, the same as on the Trash tab), shown once in the section of
  // the first of them that the search or the Modified filter lets through, instead of four raw fields.
  const isTrash = (f: SettingView) => (TRASH_SETTINGS as readonly string[]).includes(f.name)
  const trashHome = $derived(fields.find(isTrash))
  // Each section's settings, URL colours kept apart at the end of Appearance.
  const bySection = $derived(
    SECTIONS.map((s) => ({ name: s, fields: fields.filter((f) => sectionOf(f.name) === s && !isURLColour(f)) })),
  )
  const urlColours = $derived(fields.filter(isURLColour))
  const shown = (s: { name: Section; fields: SettingView[] }) => s.fields.length > 0 || (s.name === 'Appearance' && urlColours.length > 0)

  // One tab for each section. A search looks across all of them and shows what matches whichever tab is in front, so
  // a tab only narrows the page while the search is empty; the tab remembers where you were.
  const TAB_KEY = 'flowi.settings.tab'
  const remembered = (): Section => {
    try {
      const saved = localStorage.getItem(TAB_KEY)
      return SECTIONS.find((s) => s === saved) ?? SECTIONS[0]
    } catch {
      return SECTIONS[0] // storage can be blocked; the first tab is a fine start
    }
  }
  let tab = $state<Section>(remembered())
  // The list beside the settings stays put, so a section picked from far down a long one starts at its top.
  let scroller = $state<HTMLDivElement>()
  function pick(s: Section) {
    tab = s
    scroller?.scrollTo(0, 0)
    try {
      localStorage.setItem(TAB_KEY, s)
    } catch {
      // a tab that is not remembered is not a problem
    }
  }
  const visible = $derived(searching ? bySection.filter(shown) : bySection.filter((s) => s.name === tab && shown(s)))
  // While searching, a tab shows how many of its settings match, so you can see where the hits are.
  const hits = (s: Section) => (searching ? (bySection.find((b) => b.name === s)?.fields.length ?? 0) + (s === 'Appearance' ? urlColours.length : 0) : 0)

  // A description longer than a line shows its first sentence; "More" opens the rest, for the rows asked about.
  let openMore = $state<Record<string, boolean>>({})
  // Each section's rows are one card; Appearance is three, under headings.
  const partsOf = (s: { name: Section; fields: SettingView[] }) =>
    s.name === 'Appearance' ? APPEARANCE_GROUPS.map((g) => ({ name: g as string, fields: s.fields.filter((f) => appearanceGroup(f.name) === g) })).filter((g) => g.fields.length > 0) : [{ name: '', fields: s.fields }]

  // Text inputs apply on Enter or blur; the typed text stays until then.
  let typed = $state<Record<string, string>>({})
  const text = (f: SettingView) => typed[f.name] ?? f.value
  function apply(f: SettingView) {
    if (typed[f.name] === undefined || typed[f.name] === f.value) return
    SettingsService.Set(f.name, typed[f.name])
    delete typed[f.name]
  }
  // The themes app.css defines colours for; system and custom follow the OS or a file, so their swatch shows the current one.
  const THEMES_WITH_COLOURS = ['classic', 'light', 'dark', 'high-contrast', 'solarized-light', 'solarized-dark', 'nord', 'anuppuccin-dark', 'anuppuccin-light', 'flowi-dark', 'flowi-light']
</script>

{#snippet field(f: SettingView)}
  <!-- Name and explanation on the left, the control beside them; the previews are wide and go underneath. -->
  <div class="field" class:wide={f.name === 'appearance.theme' || f.name === 'appearance.send_button'}>
    <div class="about">
      <div class="head">
        <label for={'set-' + f.name} title={'Key in settings.yaml: ' + f.name}>{labelOf(f.name)}</label>
        <span class="layer {layerOf(f).id}" title={layerOf(f).title}>{layerOf(f).label}</span>
        {#if f.userSet}<Button variant="link" onclick={() => SettingsService.Reset(f.name)}>Reset</Button>{/if}
      </div>
      {#if f.name === 'appearance.theme' || f.name === 'appearance.send_button'}
        <p class="desc">{helpText(f, names)}</p>
      {:else}
        {@const full = helpText(f, names)}
        {@const d = shortDescription(full)}
        <p class="desc">{openMore[f.name] ? full : d.head}{#if d.rest}{' '}<Button variant="link" small aria-expanded={!!openMore[f.name]} onclick={() => (openMore[f.name] = !openMore[f.name])}>{openMore[f.name] ? 'Less' : 'More'}</Button>{/if}</p>
      {/if}
    </div>
    <div class="control">
    {#if f.kind === 'bool'}
      <Toggle id={'set-' + f.name} checked={f.value === 'true'} onchange={(on) => SettingsService.Set(f.name, String(on))}>{f.value === 'true' ? 'On' : 'Off'}</Toggle>
    {:else if f.name === 'appearance.send_button'}
      <div class="swatches" role="radiogroup" use:radiogroup aria-label="Send button colour">
        {#each f.enum ?? [] as o}
          <button class="swatch" role="radio" aria-checked={f.value === o} class:on={f.value === o} data-send={o} title={o} onclick={() => SettingsService.Set(f.name, o)}>
            <span class="sample">Send</span>{o}
          </button>
        {/each}
      </div>
    {:else if f.name === 'appearance.theme'}
      <div class="swatches" role="radiogroup" use:radiogroup aria-label="Theme">
        {#each themeChoices(f.enum ?? [], f.value) as o}
          <!-- Only the sample takes the theme's colours. Before: the whole card did, so High contrast repainted its neighbours' cards. -->
          <button class="swatch themeswatch" role="radio" aria-checked={f.value === o} class:on={f.value === o} title={optionLabel(o)} onclick={() => SettingsService.Set(f.name, o)}>
            {#if o === 'system'}
              <span class="themesample split" aria-hidden="true">{#each ['anuppuccin-dark', 'anuppuccin-light'] as half}<span class="half" data-theme={half}><i class="line"></i><i class="dot"></i></span>{/each}</span>
            {:else}
              <span class="themesample" aria-hidden="true" data-theme={THEMES_WITH_COLOURS.includes(o) ? o : undefined}><i class="bar"></i><i class="line"></i><i class="dot"></i></span>
            {/if}
            {optionLabel(o)}
          </button>
        {/each}
      </div>
    {:else if f.kind === 'enum'}
      <Select id={'set-' + f.name} value={f.value} onchange={(e) => SettingsService.Set(f.name, e.currentTarget.value)}>
        {#each f.enum ?? [] as o}<option value={o}>{optionLabel(o)}</option>{/each}
      </Select>
    {:else}
      <TextInput
        id={'set-' + f.name}
        value={text(f)}
        placeholder={f.kind === 'list' ? 'comma-separated' : ''}
        invalid={!!f.problem}
        describedby={f.problem ? 'prob-' + f.name : undefined}
        oninput={(e) => (typed[f.name] = (e.currentTarget as HTMLInputElement).value)}
        onblur={() => apply(f)}
        onkeydown={(e) => isEnter(e) && apply(f)}
      />
    {/if}
    {#if acceptsText(f) && f.kind !== 'bool' && f.kind !== 'enum'}<p class="desc">{acceptsText(f)}</p>{/if}
    {#if defaultNote(f)}<p class="desc">{f.kind === 'enum' ? `Default: ${optionLabel(f.default ?? '')}` : defaultNote(f)}</p>{/if}
    {#if f.problem}<p class="problem" id={'prob-' + f.name} role="alert">{f.problem}</p>{/if}
    {#if (f.name === 'appearance.theme' || f.name === 'appearance.palette_file') && app.paletteProblem}
      <p class="problem">The custom theme was not applied: {app.paletteProblem} The window keeps the theme it has.</p>
    {/if}
    </div>
  </div>
{/snippet}

<div class="page">
  <p class="sr-only" aria-live="polite" role="status">{announced}</p>
  <nav class="tabbar"><Tabs label="Settings sections" vertical active={searching ? null : tab} items={SECTIONS.map((s) => ({ id: s, label: s, ...(searching ? { count: hits(s) > 0 ? hits(s) : undefined } : { count: modifiedIn(all, s) || undefined, title: modifiedIn(all, s) ? `${modifiedIn(all, s)} changed` : undefined }) }))} onpick={(s) => { query = ''; onlyModified = false; pick(s as Section) }} /><span class="version"><Button variant="link" small title="About Flowi: the build number and the licence" onclick={() => app.openScreen('screen:about', 'About')}>About Flowi</Button></span></nav>
  <div class="scroll" bind:this={scroller}>
  <div class="content">
  <header>
    <h2>Settings</h2>
    <TextInput bind:value={query} placeholder="Search settings" label="Search settings" style="width: 260px" />
    {#if modified > 0 || onlyModified}<Button small aria-pressed={onlyModified} variant={onlyModified ? 'primary' : 'secondary'} title="Show only the settings you have changed" onclick={() => (onlyModified = !onlyModified)}>Modified ({modified})</Button>{/if}
  </header>
  <p class="note">Your personal settings. Collections, folders and requests can override some of them.</p>
  {#each visible as s (s.name)}
    <section role="tabpanel">
      <h3>{s.name}</h3>
      {#if s.name === 'Security'}
        <ul class="posture" aria-label="Security posture">
          {#each posture(all) as p (p.name)}
            <li class:weak={!p.ok}><span aria-hidden="true"><Mark g={p.ok ? '✓' : '!'} /></span> {p.text}{#if !p.ok}{' '}<Button small onclick={() => SettingsService.Set(p.name, p.safe)}>Fix</Button>{/if}</li>
          {/each}
        </ul>
        {#if weakLines(posture(all)).length > 1}
          <Button small title="Put every weaker choice above back to the built-in one" onclick={() => weakLines(posture(all)).forEach((p) => SettingsService.Set(p.name, p.safe))}>Reset to safe defaults</Button>
        {/if}
      {/if}
      {#if s.name === 'Appearance' && !searching}<AppearancePreview {all} />{/if}
      {#each partsOf(s) as part (part.name)}
        {#if part.name}<h4>{part.name}</h4>{/if}
        <div class="card">
          {#each part.fields as f (f.name)}{#if !isTrash(f)}{@render field(f)}{:else if f.name === trashHome?.name}<TrashSettings />{/if}{/each}
        </div>
      {/each}
      {#if s.name === 'Appearance' && urlColours.length}
        <details use:folding class="sub">
          <summary>URL colours <Button variant="link" onclick={() => SettingsService.ResetGroup('appearance.url')}>Reset all</Button></summary>
          <p class="urlnote">These are kept in your settings file for tools that draw the address with colours. The window's address bar does not use them yet, so changing them does not change the preview above.</p>
          {#each urlColours as f (f.name)}{@render field(f)}{/each}
        </details>
      {/if}
    </section>
  {:else}
    <EmptyState kind="filtered" compact title={onlyModified && !query ? 'You have not changed any setting' : undefined} {query} onclear={() => { query = ''; onlyModified = false }} />
  {/each}
  </div>
  </div>
</div>

<style>
  .page { position: absolute; inset: 0; display: flex; }
  .tabbar { flex: none; display: flex; flex-direction: column; width: 168px; overflow: auto; padding: var(--sp-4) var(--sp-2) var(--sp-3); border-right: 1px solid var(--line); background: var(--panel); }
  .version { margin-top: auto; padding: var(--sp-3) var(--sp-2) 0; }
  .scroll { flex: 1; min-width: 0; overflow: auto; }
  .content { max-width: 720px; padding: var(--sp-4) var(--sp-6) calc(var(--sp-8) + var(--sp-4)); }
  header { display: flex; align-items: center; gap: var(--sp-3); }
  h2 { margin: 0; font-size: var(--fs-lg); flex: 1; }
  .note { color: var(--muted); margin: var(--sp-2) 0 0; font-size: var(--fs-sm); }
  h3, summary { margin: var(--sp-6) 0 var(--sp-2); font-size: var(--fs-lg); font-weight: var(--fw-strong); }
  summary { cursor: pointer; display: flex; align-items: center; gap: var(--sp-2); }
  .sub summary { font-weight: var(--fw-strong); margin-top: var(--sp-4); }
  .urlnote { margin: var(--sp-1) 0 var(--sp-2); color: var(--muted); font-size: var(--fs-sm); }
  /* A narrow window puts the control under its explanation by itself. */
  /* A part of a section is a card: rows with a rule between them, the last without one. */
  .card { background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-lg); padding: 0 var(--sp-4); }
  .card > :global(.field:last-child) { border-bottom: 0; }
  h4 { margin: var(--sp-4) 0 var(--sp-1-5); font-size: var(--fs-sm); font-weight: var(--fw-strong); color: var(--muted); text-transform: uppercase; letter-spacing: 0.06em; }
  .field { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2) var(--sp-6); padding: var(--sp-3) 0; border-bottom: 1px solid var(--line); }
  .about { flex: 1 1 260px; min-width: 0; }
  .control { flex: 0 1 220px; min-width: 0; display: flex; flex-direction: column; align-items: flex-end; }
  .control > :global(input), .control > :global(select) { width: 100%; }
  .wide .about, .wide .control { flex: 1 1 100%; }
  .wide .control { align-items: flex-start; }
  .head { display: flex; align-items: baseline; gap: var(--sp-2); }
  label { font-weight: var(--fw-strong); }
  .desc { margin: var(--sp-0-5) 0 0; color: var(--muted); font-size: var(--fs-sm); }
  .control .desc { margin-top: var(--sp-1); }
  .swatches { display: flex; flex-wrap: wrap; gap: var(--sp-2); }
  .swatch { display: flex; flex-direction: column; align-items: center; gap: var(--sp-1-5); padding: var(--sp-2-5) calc(var(--sp-3) + var(--sp-0-5)); background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-lg); color: var(--muted); font: inherit; font-size: var(--fs-sm); }
  .swatch.on { border-color: var(--accent); color: var(--text); box-shadow: 0 0 0 3px var(--tint-accent); }
  .layer { font-size: var(--fs-sm); color: var(--muted); }
  .layer.you { color: var(--accent); font-weight: var(--fw-strong); }
  .sample { display: inline-block; padding: 0 calc(var(--sp-3) + var(--sp-0-5)); line-height: 26px; border-radius: var(--r-md); background: var(--send-fill); color: var(--on-send); box-shadow: var(--send-edge), 0 4px 14px var(--send-glow); font-size: var(--fs-sm); font-weight: var(--fw-strong); text-transform: none; }
  .themeswatch { background: var(--panel); }
  .themesample { position: relative; display: block; width: 72px; height: 44px; border-radius: var(--r-md); background: var(--bg); border: 1px solid var(--line); overflow: hidden; }
  .themesample i { position: absolute; display: block; }
  .themesample .bar { left: 0; top: 0; bottom: 0; width: 18px; background: var(--panel); border-right: 1px solid var(--line); }
  .themesample .line { left: 26px; top: 12px; width: 34px; height: 5px; border-radius: var(--r-pill); background: var(--text); opacity: 0.7; }
  .themesample .dot { left: 26px; top: 26px; width: 22px; height: 8px; border-radius: var(--r-pill); background: var(--accent); }
  .split { display: flex; }
  .half { position: relative; flex: 1; background: var(--bg); }
  .split .line { left: 8px; width: 22px; }
  .split .dot { left: 8px; width: 16px; }
  .problem { color: var(--fail-text); margin: var(--sp-1) 0 0; font-size: var(--fs-sm); }
  .posture { list-style: none; padding: 0; font-size: var(--fs-sm); }
</style>
