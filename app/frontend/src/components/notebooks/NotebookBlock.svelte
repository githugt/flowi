<script lang="ts">
  // One live block of a notebook, read as a step of a runbook: the request or flow it runs (its title opens it), the INPUT
  // it needs as a form, the CHECKS it makes on the answer (Advanced view, folded away until asked for), and the OUTPUT of
  // a run: what was checked, what it left for the blocks below (the names are shown before it runs), and the response, folded and coloured. While it runs, the request page's line plays along the header. Its settings (name, environment, version) are behind the
  // cog in its header, which is lit when one is not the default. It holds a draft of the form; the screen turns the draft
  // into a change of the page's own draft, which is saved with the page. What a block needs and what an earlier block
  // leaves that would fit come from Go, as the rows' suggestions.
  // Before: a block was YAML typed by hand inside a Markdown page, and a value from an earlier block was typed as
  // {{blocks.login.token}} by someone who knew the login leaves a token. Its title could not be clicked to open the request,
  // and the whole response was shown under every run as plain text.
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { folding } from '$lib/ui/motion'
  import { elapsedText } from '$lib/format/elapsed'
  import type { CodeLang } from '$lib/code/highlight'
  import { anchorAt, type MenuAt } from '$lib/menu/menuanchor'
  import Button from '../ui/Button.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import Menu, { type MenuItem } from '../ui/Menu.svelte'
  import Popover from '../ui/Popover.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Code from '../code/Code.svelte'
  import SendLine from '../request/SendLine.svelte'
  import Icon from '../display/Icon.svelte'
  import Mark from '../display/Mark.svelte'
  import Verb from '../display/Verb.svelte'
  import type { NotebookBlock, NotebookNeed, NotebookResult } from '$lib/app/types'
  import { bodyLabel, checksText, namesApart, needRows, optionsText, resultTone, suggestionLabel, verdictMark, type BlockDraft } from '$lib/notebooks/notebooks'

  let {
    block,
    draft = $bindable(),
    needs,
    environments,
    advanced,
    result,
    saved = '',
    running = false,
    busy = false,
    error = '',
    onrun,
    onremove,
    onaddbelow,
  }: {
    block: NotebookBlock
    draft: BlockDraft
    needs: NotebookNeed[]
    /** The environments a block can name as its own. */
    environments: string[]
    advanced: boolean
    result?: NotebookResult
    /** The result a run saved under the block in the file, as Markdown. */
    saved?: string
    running?: boolean
    /** Something else is running or being written: Run waits. */
    busy?: boolean
    /** Why the last change to this block was refused. */
    error?: string
    onrun: () => void
    onremove: () => void
    onaddbelow: () => void
  } = $props()

  // The settings are lit when one is not the default (the notebook's environment, the request's default version).
  const customised = $derived(!!draft.number.trim() || !!draft.env || !!draft.version.trim())
  let optsAt = $state<{ x: number; y: number } | null>(null)
  const form = $derived(needRows(needs, draft.values))
  const label = $derived(block.label || block.target)

  // The title opens what the block runs, in its own tab (and its response, once it has been sent there).
  async function openTarget() {
    const n = block.node ? app.find(block.node) : undefined
    if (n) await app.open(n)
    else ui.toast(`${label} is not in the open collections.`, 'error')
  }
  // How long this run has been going: the chip in the header counts it, as the Cancel button of a request does.
  let runMs = $state(0)
  $effect(() => {
    if (!running) return
    const from = Date.now()
    runMs = 0
    const tick = setInterval(() => (runMs = Date.now() - from), 100)
    return () => clearInterval(tick)
  })
  const bodyLang = $derived((['json', 'yaml', 'xml', 'sql', 'graphql'].includes(result?.lang ?? '') ? result?.lang : undefined) as CodeLang | undefined)

  // The value of a row: what the draft holds, or nothing.
  const valueOf = (name: string) => draft.values[name] ?? ''
  const setValue = (name: string, v: string) => (draft.values = { ...draft.values, [name]: v })
  const removeValue = (name: string) => {
    const { [name]: _gone, ...rest } = draft.values
    draft.values = rest
  }

  // The Pick menu of a row: what the blocks above left, then the ways to give something else.
  let pickFor = $state<string | null>(null)
  let pickAt = $state<MenuAt>({ x: 0, y: 0 })
  const pickItems = $derived.by<MenuItem[]>(() => {
    const row = form.rows.find((r) => r.name === pickFor)
    if (!row) return []
    const items: MenuItem[] = row.suggest.map((s, i) => {
      const l = suggestionLabel(s)
      return { label: l ? `${l.block} › ${l.value}` : s, detail: i === 0 ? 'left by a block above' : undefined, heading: i === 0 ? 'From an earlier block' : undefined, onselect: () => setValue(row.name, s) }
    })
    if (row.default) items.push({ label: `The request's own: ${row.default}`, heading: items.length ? 'Other' : undefined, separated: false, onselect: () => setValue(row.name, row.default) })
    items.push({ label: 'Leave it empty', heading: !items.length ? 'Other' : undefined, onselect: () => removeValue(row.name) })
    return items
  })
  function openPick(e: MouseEvent, name: string) {
    pickAt = anchorAt((e.currentTarget as HTMLElement).getBoundingClientRect(), { gap: 2 })
    pickFor = name
  }

  // The block's menu.
  let menuAt = $state<MenuAt | null>(null)
  const menuItems = $derived<MenuItem[]>([
    { label: 'Add a block below…', icon: 'plus', onselect: onaddbelow },
    { label: 'Remove block…', icon: 'trash', danger: true, separated: true, onselect: onremove },
  ])

  // The checks: one row each, a field for the next, and starters that suggest some. A check is judged by Go when saved.
  let nextCheck = $state('')
  const starters = $derived(['status == 200', 'time < 1000', 'response.body != empty'].filter((s) => !draft.assert.includes(s)))
  function addCheck(line: string) {
    const l = line.trim()
    if (!l || draft.assert.includes(l)) return
    draft.assert = [...draft.assert, l]
    nextCheck = ''
  }
  const verdictOf = (line: string) => result?.checks.find((c) => c.name === line)
</script>

<section class="block" class:problem={!!block.problem} aria-label={`Block ${block.number}: ${label}`}>
  <div class="head">
  <header>
    <span class="step" aria-hidden="true">{block.number}</span>
    {#snippet what()}
      {#if block.kind === 'flow'}<span class="kind">FLOW</span>{:else if block.method}<Verb verb={block.method} compact />{:else}<span class="kind">REQ</span>{/if}
      <strong class="title">{label}</strong>
      <code class="target">{block.target}</code>
    {/snippet}
    {#if block.node}
      <button class="open" type="button" title={`Open ${label}`} aria-label={`Open ${label}`} onclick={() => void openTarget()}>{@render what()}<span class="go" aria-hidden="true"><Icon name="open" size="xs" /></span></button>
    {:else}
      <span class="open plain">{@render what()}</span>
    {/if}
    {#if namesApart(draft.name, label, block.target)}<code class="named" title="Later blocks use what this one leaves as {'{{blocks.' + draft.name + '.…}}'}">blocks.{draft.name}</code>{/if}
    <span class="grow"></span>
    {#if running}
      <span class="state run" role="status"><span class="pulse" aria-hidden="true"></span>Running{#if runMs >= 400}&nbsp;{elapsedText(runMs)}{/if}</span>
    {:else if result}
      <span class="state {resultTone(result.status)}" role="status">
        <Mark g={verdictMark(result.status)} />
        {#if result.http}{result.http}{:else}{result.status}{/if}{#if result.millis} · {result.millis} ms{/if}
      </span>
    {/if}
    <span class="cog" class:on={customised}>
      <IconButton icon="settings" size="sm" label={`Settings of ${label}`} hint={customised ? `Settings: ${optionsText(draft)}` : 'Settings: number, name, environment, version'} aria-haspopup="dialog" aria-expanded={!!optsAt} onclick={(e) => { const r = e.currentTarget.getBoundingClientRect(); optsAt = { x: r.right, y: r.bottom } }} />
    </span>
    <Button small variant="go" loading={running} disabled={busy || !!block.problem} onclick={onrun} title="Run this block"><Icon name="play" size="xs" /> Run</Button>
    <IconButton icon="more" size="sm" label={`More for ${label}`} aria-haspopup="menu" onclick={(e) => (menuAt = anchorAt(e.currentTarget.getBoundingClientRect(), { gap: 2 }))} />
  </header>
  {#if block.description}<p class="desc">{block.description}</p>{/if}
  <!-- The line of a send, along the header's foot while the block runs (without the timing bar the request page draws afterwards). -->
  <SendLine node={block.node || `notebook:${block.target}`} sending={running} newest={result} answered={!!result} showResult={false} flat />
  </div>
  {#if optsAt}
    <Popover x={optsAt.x} y={optsAt.y} end width={320} height={330} label={`Settings of ${label}`} onclose={() => (optsAt = null)}>
      <div class="opts">
        <label class="of"><span>Number <span class="muted">(the blocks below count on from it)</span></span><TextInput mono label="Block number" placeholder={draft.number.trim() ? '' : `${block.number}, following the block above`} bind:value={draft.number} /></label>
        <label class="of"><span>Name <span class="muted">(later blocks use it as {'{{blocks.name.…}}'})</span></span><TextInput mono label="Block name" placeholder="create" bind:value={draft.name} /></label>
        <label class="of">
          <span>Environment</span>
          <Select bind:value={draft.env} label="Environment for this block" fill>
            <option value="">the notebook's (the one selected)</option>
            {#each environments as e (e)}<option value={e}>{e}</option>{/each}
          </Select>
        </label>
        <label class="of"><span>Version</span><TextInput mono label="Version" placeholder="the request's default" bind:value={draft.version} /></label>
        {#if form.fromEnv.length}<p class="muted wide">Also read, nothing to give: <code>{form.fromEnv.join(', ')}</code> come from the environment.</p>{/if}
      </div>
    </Popover>
  {/if}
  {#if menuAt}<Menu at={menuAt} label={`Block ${label}`} items={menuItems} onclose={() => (menuAt = null)} />{/if}

  {#if block.problem}
    <p class="warn" role="alert">{block.problem}</p>
  {:else}
    <div class="needs" role="group" aria-label="What this block gives">
      <div class="sec">Input <span class="hint">what this {block.kind} needs</span></div>
      {#if form.rows.length}
        {#each form.rows as r (r.name)}
          <div class="need">
            <span class="nname">{r.name}</span>
            <div class="nfield">
              <TextInput mono label={`Value of ${r.name}`} placeholder={r.default || (r.suggest[0] ? 'Pick from a block above, or type' : 'Type a value')} value={valueOf(r.name)} ontext={(t) => setValue(r.name, t)} />
              {#if r.suggest.length || r.default}
                <Button small variant="ghost" aria-haspopup="menu" aria-expanded={pickFor === r.name} onclick={(e) => openPick(e, r.name)}>Pick <Icon name="chevd" size="xs" /></Button>
              {/if}
            </div>
            <span class="where muted">{#if r.extra}nothing reads this{:else if r.suggest.length && !valueOf(r.name)}a block above leaves it{:else}{r.where}{/if}</span>
            {#if r.extra}<IconButton icon="close" size="xs" label={`Remove ${r.name}`} onclick={() => removeValue(r.name)} />{/if}
          </div>
        {/each}
      {:else}
        <p class="muted none">Nothing to fill in{#if form.fromEnv.length}: {form.fromEnv.join(', ')} come from the environment{/if}.</p>
      {/if}
    </div>
    {#if pickFor}<Menu at={pickAt} label={`Pick a value for ${pickFor}`} items={pickItems} onclose={() => (pickFor = null)} />{/if}

    {#if !advanced && checksText(draft) !== 'none'}
      <p class="muted quiet">Checks: {checksText(draft)}. Edit them in the Advanced view.</p>
    {/if}
    {#if advanced}
      <!-- The Advanced view's two sections are shut until asked for; what is in them is said in the heading, so shut is not hidden. -->
      <details class="fold" use:folding>
        <summary><Icon name="chevr" size="xs" /><span class="sec">Checks</span><span class="muted">for this block only; the request is not changed</span><span class="grow"></span><span class="sum">{checksText(draft)}</span></summary>
        <div class="inner">
          <div class="row">
            <label for={`expect-${block.index}`} class="rl">Expect</label>
            <div class="w90"><TextInput mono id={`expect-${block.index}`} label="Expected status" placeholder="201" bind:value={draft.expect} /></div>
            <span class="muted">a status, a range like 4xx, or a list: 200, 404</span>
          </div>
          {#each draft.assert as line, i (i + line)}
            {@const v = verdictOf(line)}
            <div class="check">
              <span class="verdict {v ? resultTone(v.status) : ''}" aria-label={v ? v.status : 'not run'}>{#if v}<Mark g={verdictMark(v.status)} />{/if}</span>
              <code>{line}</code>
              {#if v?.note}<span class="muted">{v.note}</span>{/if}
              <span class="grow"></span>
              <IconButton icon="close" size="xs" label={`Remove check ${line}`} onclick={() => (draft.assert = draft.assert.filter((_, j) => j !== i))} />
            </div>
          {/each}
          <div class="addcheck">
            <div class="grow"><TextInput mono label="Add a check" placeholder="response.body.total > 0" bind:value={nextCheck} onenter={() => addCheck(nextCheck)} /></div>
            <Button small onclick={() => addCheck(nextCheck)} disabled={!nextCheck.trim()}>Add</Button>
          </div>
          {#if starters.length}
            <div class="starters"><span class="muted">or add</span>{#each starters as s (s)}<Button variant="ghost" small class="chip" onclick={() => addCheck(s)}>{s}</Button>{/each}</div>
          {/if}
        </div>
      </details>
    {/if}

    {#if error}<p class="bad errline" role="alert">{error}</p>{/if}
  {/if}

  {#if result}
    <div class="result {resultTone(result.status)}" aria-live="polite">
      <div class="sec">Output <span class="hint meta">{result.summary || result.problem}</span></div>
      {#each result.lines as l (l)}<p class="line">{l}</p>{/each}
      {#if result.checks.length}
        <div class="rcap">Check results</div>
        <ul class="chips" aria-label="Check results">{#each result.checks as c (c.name)}<li class={resultTone(c.status)}><Mark g={verdictMark(c.status)} /> <code>{c.name}</code>{#if c.note} <span class="muted">{c.note}</span>{/if}</li>{/each}</ul>
      {/if}
      {#if result.steps.length}
        <div class="rcap">Steps</div>
        <ul class="chips" aria-label="Steps">{#each result.steps as c (c.name)}<li class={resultTone(c.status)}><Mark g={verdictMark(c.status)} /> {c.name}{#if c.note} <span class="muted">{c.note}</span>{/if}</li>{/each}</ul>
      {/if}
      {#if result.values.length}
        <div class="rcap">Extracted: what the blocks below can use{#if draft.name}&nbsp;<span class="ref">as {'{{blocks.' + draft.name + '.…}}'}</span>{/if}</div>
        <ul class="vals" aria-label="Extracted values">{#each result.values as v (v.name)}<li><span class="vname">{v.name}</span><code class="vval" title={v.value}>{v.value}</code></li>{/each}</ul>
      {/if}
      <!-- The response is folded: it can be long, and the request's own tab is where it is read at length. -->
      {#if result.body}
        <details class="resp" use:folding>
          <summary><Icon name="chevr" size="xs" /><span class="sec">Response</span><span class="muted">{bodyLabel(result.lang, result.body)}</span></summary>
          <!-- A long body scrolls, so the keyboard has to be able to reach it. -->
          <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
          <div class="bodybox" tabindex="0" role="region" aria-label="Response body"><Code text={result.body} lang={bodyLang} /></div>
        </details>
      {/if}
    </div>
  {:else if block.gives.length && !block.problem}
    <!-- What a run will leave is known from the request before it is sent: the names, with the values once it has run. -->
    <div class="result expected">
      <div class="sec">Output <span class="hint">after a run</span></div>
      <div class="rcap">Will extract: what the blocks below can use{#if draft.name}&nbsp;<span class="ref">as {'{{blocks.' + draft.name + '.…}}'}</span>{/if}</div>
      <ul class="vals pending" aria-label="Values it will extract">{#each block.gives as g (g)}<li><span class="vname">{g}</span></li>{/each}</ul>
    </div>
  {:else if saved}
    <details class="fold savedres" use:folding>
      <summary><Icon name="chevr" size="xs" /><span>Result from the last run</span><span class="muted">saved in the page</span></summary>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <pre class="body" tabindex="0" aria-label="Saved result">{saved}</pre>
    </details>
  {/if}
</section>

<style>
  .block { border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--panel); margin: var(--sp-2) 0 var(--sp-3); }
  .block.problem { border-color: var(--fail); }
  header { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-2-5); min-width: 0; }
  .head { position: relative; }
  .desc { margin: 0; padding: 0 var(--sp-3) var(--sp-2) calc(var(--sp-2-5) + 1.5em + var(--sp-2)); color: var(--muted); font-size: var(--fs-sm); }
  .step { flex: none; display: inline-grid; place-items: center; min-width: 1.5em; height: 1.5em; border-radius: 50%; background: var(--tint-accent); color: var(--data); font-size: var(--fs-sm); font-weight: var(--fw-strong); }
  .open { display: inline-flex; align-items: center; gap: var(--sp-2); min-width: 0; padding: var(--sp-0-5) var(--sp-1-5); margin: calc(var(--sp-0-5) * -1) 0; background: none; border: 0; border-radius: var(--r-md); color: var(--text); font: inherit; text-align: left; cursor: default; }
  .open.plain { cursor: inherit; }
  button.open:hover { background: var(--tint-hover); }
  button.open:hover .title { text-decoration: underline; }
  button.open:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .go { color: var(--muted); display: inline-flex; opacity: 0; }
  button.open:hover .go, button.open:focus-visible .go { opacity: 1; }
  .sec { font-size: var(--fs-xs); font-weight: var(--fw-bold); letter-spacing: var(--ls-wide); text-transform: uppercase; color: var(--muted); display: flex; align-items: baseline; gap: var(--sp-2); }
  .sec .hint { text-transform: none; letter-spacing: normal; font-weight: var(--fw-normal); font-size: var(--fs-sm); }
  .title { font-weight: var(--fw-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .target { color: var(--muted); font: var(--fs-sm) var(--mono); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .kind { font-size: var(--fs-xs); font-weight: var(--fw-bold); color: var(--data); letter-spacing: var(--ls-wide); }
  .named { font: var(--fs-sm) var(--mono); color: var(--data); background: var(--tint-accent); border-radius: var(--r-md); padding: 1px var(--sp-1-5); white-space: nowrap; }
  .grow { flex: 1; min-width: 0; }
  .muted { color: var(--muted); }
  .state { display: inline-flex; align-items: center; gap: var(--sp-1); font-size: var(--fs-sm); padding: 1px var(--sp-2); border-radius: var(--r-md); white-space: nowrap; }
  .state.run { color: var(--accent); background: var(--tint-accent); }
  .pulse { width: 0.5em; height: 0.5em; border-radius: 50%; background: currentColor; animation: blink 1.2s ease-in-out infinite; }
  @media (prefers-reduced-motion: reduce) { .pulse { animation: none; } }
  :global([data-animations='off']) .pulse { animation: none; }
  .state.ok { color: var(--ok-text); background: var(--ok-t); }
  .state.bad { color: var(--fail-text); background: var(--fail-t); }
  .warn { margin: 0; padding: var(--sp-2) var(--sp-2-5); color: var(--fail-text); }
  .needs { padding: var(--sp-2) var(--sp-3); border-top: 1px solid var(--line); display: flex; flex-direction: column; gap: var(--sp-1); }
  .need { display: grid; grid-template-columns: minmax(6rem, 9rem) minmax(0, 26rem) 1fr auto; align-items: center; gap: var(--sp-2); }
  .nname { font: var(--fs-sm) var(--mono); overflow: hidden; text-overflow: ellipsis; }
  .nfield { display: flex; align-items: center; gap: var(--sp-1); min-width: 0; }
  .nfield :global(input) { min-width: 0; }
  .where { font-size: var(--fs-sm); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .none { margin: 0; font-size: var(--fs-sm); }
  .quiet { margin: 0; padding: 0 var(--sp-3) var(--sp-2); font-size: var(--fs-sm); }
  .fold { border-top: 1px solid var(--line); }
  .fold > summary { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-3); cursor: default; font-size: var(--fs-sm); list-style: none; }
  .fold > summary::-webkit-details-marker { display: none; }
  .fold > summary :global(svg) { color: var(--muted); }
  .fold[open] > summary :global(svg:first-child) { transform: rotate(90deg); }
  .fold > summary:hover { background: var(--tint-hover); }
  .fold > summary:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .fold > summary .muted { font-weight: var(--fw-normal); }
  .sum { color: var(--muted); font-weight: var(--fw-normal); }
  .inner { padding: var(--sp-1) var(--sp-3) var(--sp-2-5); display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .row { display: flex; align-items: center; gap: var(--sp-2); font-size: var(--fs-sm); }
  .rl { width: 4.5rem; color: var(--muted); }
  .w90 { width: 6rem; }
  .check { display: flex; align-items: center; gap: var(--sp-2); font-size: var(--fs-sm); min-height: var(--row-h); border-bottom: 1px solid var(--line); }
  .check code, .list code { font: var(--fs-sm) var(--mono); }
  .verdict { width: 1.2em; display: inline-flex; justify-content: center; }
  .ok { color: var(--ok-text); }
  .bad { color: var(--fail-text); }
  .addcheck { display: flex; align-items: center; gap: var(--sp-2); }
  .starters { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1); font-size: var(--fs-sm); }
  .starters :global(.chip) { font-family: var(--mono); font-weight: var(--fw-normal); }
  .cog :global(.iconbtn) { color: var(--muted); }
  .cog.on :global(.iconbtn) { color: var(--accent); background: var(--tint-accent); }
  .opts { display: flex; flex-direction: column; gap: var(--sp-2-5); padding: var(--sp-3); }
  .of { display: flex; flex-direction: column; gap: var(--sp-0-5); font-size: var(--fs-sm); color: var(--muted); }
  .wide { flex-basis: 100%; margin: 0; font-size: var(--fs-sm); }
  .errline { margin: 0; padding: var(--sp-1-5) var(--sp-2-5); border-top: 1px solid var(--line); font-size: var(--fs-sm); }
  .rcap { color: var(--muted); font-size: var(--fs-sm); }
  .result { border-top: 1px solid var(--line); padding: var(--sp-2) var(--sp-3); display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .meta { font-family: var(--mono); }
  .ref { font-family: var(--mono); }
  .line { margin: 0; font-size: var(--fs-sm); color: var(--fail-text); }
  .chips { margin: 0; padding: 0; list-style: none; font-size: var(--fs-sm); display: flex; flex-wrap: wrap; gap: var(--sp-1); }
  .chips li { display: inline-flex; align-items: center; gap: var(--sp-1); padding: var(--sp-0-5) var(--sp-2); border-radius: var(--r-md); background: var(--bg); border: 1px solid var(--line); }
  .chips li.ok { color: var(--ok-text); background: var(--ok-t); border-color: transparent; }
  .chips li.bad { color: var(--fail-text); background: var(--fail-t); border-color: transparent; }
  .chips code { font: var(--fs-sm) var(--mono); }
  .vals { margin: 0; padding: 0; list-style: none; display: flex; flex-wrap: wrap; gap: var(--sp-1); font-size: var(--fs-sm); }
  .vals li { display: inline-flex; align-items: baseline; gap: var(--sp-2); max-width: 100%; padding: var(--sp-0-5) var(--sp-2); border-radius: var(--r-md); background: var(--bg); border: 1px solid var(--line); }
  .vals.pending li { border-style: dashed; }
  .vname { color: var(--muted); font-family: var(--mono); }
  .vval { font: var(--fs-sm) var(--mono); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  .resp > summary { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-0-5) 0; cursor: default; list-style: none; font-size: var(--fs-sm); }
  .resp > summary::-webkit-details-marker { display: none; }
  .resp > summary :global(svg) { color: var(--muted); }
  .resp[open] > summary :global(svg:first-child) { transform: rotate(90deg); }
  .resp > summary:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .bodybox { max-height: 16rem; overflow: auto; border-radius: var(--r-md); margin-top: var(--sp-1); }
  .bodybox:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
  .bodybox :global(.code) { border: 1px solid var(--line); }
  .body { margin: 0; max-height: 18rem; overflow: auto; background: var(--bg); border: 1px solid var(--line); border-radius: var(--r-md); padding: var(--sp-2); font: var(--fs-sm) var(--mono); white-space: pre-wrap; overflow-wrap: anywhere; }
  .savedres .body { margin: var(--sp-1) var(--sp-2-5) var(--sp-2-5); }
</style>
