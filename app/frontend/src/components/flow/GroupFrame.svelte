<script lang="ts">
  // The frame of a group of steps, drawn inside the canvas SVG behind its cards: a header with the fold arrow, the name
  // and how the steps went, and the note above it. Folded, or at the overview zoom, the group is one block. A group is
  // for the people reading the flow: it changes nothing about the run. It draws what the layout decided.
  import Icon from '../display/Icon.svelte'
  import NoteField from './NoteField.svelte'
  import { COLOUR_NAMES } from '$lib/canvas/card'
  import { clipWidth } from '$lib/canvas/measure'
  import type { Rollup } from '$lib/canvas/groups'
  import type { GroupBox } from '$lib/app/types'

  let {
    g,
    result,
    block = false,
    selected = false,
    toolbar = false,
    editable = false,
    onpick,
    onfold,
    onzoom,
    onrename,
    onnote,
    oncolour,
    onungroup,
    onadd,
    onskip,
    ondelete,
  }: {
    g: GroupBox
    result: Rollup
    block?: boolean // one block: the overview zoom, or the group is folded
    selected?: boolean
    toolbar?: boolean // the group is the one selected, in Edit: its toolbar floats above it
    editable?: boolean
    onpick: (e: PointerEvent) => void
    onfold: () => void
    onzoom: () => void // a click on a block at the overview: zoom in to it
    onrename: (name: string) => void
    onnote: (text: string) => void
    oncolour: (colour: string) => void
    onungroup: () => void
    onadd: (e: MouseEvent) => void
    onskip: () => void
    ondelete: () => void
  } = $props()

  const HEAD = 34
  const TOOLS = [
    { id: 'colour', icon: 'palette', label: 'Colour of the group' },
    { id: 'add', icon: 'plus', label: 'Add a step after this group' },
    { id: 'skip', icon: 'skip', label: 'Skip every step in this group' },
    { id: 'note', icon: 'note', label: 'Add a note above this group' },
    { id: 'ungroup', icon: 'close', label: 'Ungroup: the steps stay where they are' },
    { id: 'delete', icon: 'trash', label: 'Delete this group and its steps' },
  ] as const
  const BTN = 32
  const tone = $derived(g.colour ? `var(--c-${g.colour})` : 'var(--muted)')
  let swatches = $state(false)
  let editing = $state<'' | 'name' | 'note'>('')
  $effect(() => {
    if (!toolbar) swatches = false
  })
  function tool(id: (typeof TOOLS)[number]['id'], e: MouseEvent) {
    if (id === 'colour') swatches = !swatches
    else if (id === 'add') onadd(e)
    else if (id === 'skip') onskip()
    else if (id === 'note') editing = 'note'
    else if (id === 'ungroup') onungroup()
    else ondelete()
  }
  const noteAbove = $derived(!!g.note || editing === 'note')
  const barTop = $derived(noteAbove ? -HEAD - 36 - 44 : -HEAD - 44)
  const nameChars = $derived(Math.max(6, Math.floor((g.w - 150) / 7.4)))
</script>

<g class="group" class:block class:selected style:--gc={tone} role="group" aria-label={`Group ${g.name}, ${result.text}`}>
  {#if block}
    <rect class="blockbody" x={g.x} y={g.y} width={g.w} height={g.h} rx="14" />
    <rect class="stripe" x={g.x} y={g.y + 8} width="5" height={g.h - 16} rx="2.5" />
    <rect class="hit" x={g.x} y={g.y} width={g.w} height={g.h} rx="14" role="button" tabindex="-1" aria-label={`Group ${g.name}`} onpointerdown={onpick} ondblclick={onfold} onkeydown={() => {}} />
    <text class="gname" x={g.x + 20} y={g.y + g.h / 2 - 4}>{clipWidth(g.name, Math.max(6, Math.floor((g.w - 70) / 8)))}</text>
    <text class="gsub {result.status}" x={g.x + 20} y={g.y + g.h / 2 + 15}>{result.text}</text>
    {#if g.note}<text class="gnotemark" x={g.x + g.w - 14} y={g.y + 20} text-anchor="end">note</text>{/if}
    {#if g.foldable && !g.folded}
      <!-- the overview: a click zooms in -->
      <rect class="zoombtn" x={g.x + g.w - 34} y={g.y + g.h - 30} width="24" height="22" rx="6" role="button" tabindex="-1" aria-label={`Zoom in to ${g.name}`} onpointerdown={(e) => e.stopPropagation()} onclick={onzoom} onkeydown={() => {}} />
    {/if}
    {#if g.folded}
      <g class="foldbtn" role="button" tabindex="-1" aria-label={`Unfold ${g.name}`} onpointerdown={(e) => e.stopPropagation()} onclick={onfold} onkeydown={() => {}}>
        <title>Unfold the group</title>
        <rect x={g.x + g.w - 34} y={g.y + 8} width="26" height="26" rx="7" />
        <g class="ficon" transform={`translate(${g.x + g.w - 31} ${g.y + 11})`}><Icon name="chevr" size="md" /></g>
      </g>
    {/if}
  {:else}
    <rect class="frame" x={g.x} y={g.y} width={g.w} height={g.h} rx="16" />
    <rect class="head" x={g.x} y={g.y} width={g.w} height={HEAD} rx="16" role="button" tabindex="-1" aria-label={`Group ${g.name}`} onpointerdown={onpick} ondblclick={() => editable && (editing = 'name')} onkeydown={() => {}} />
    {#if g.foldable}
      <g class="foldbtn" role="button" tabindex="-1" aria-label={`Fold ${g.name}`} onpointerdown={(e) => e.stopPropagation()} onclick={onfold} onkeydown={() => {}}>
        <title>Fold the group into one block</title>
        <rect x={g.x + 6} y={g.y + 4} width="26" height="26" rx="7" />
        <g class="ficon" transform={`translate(${g.x + 9} ${g.y + 7})`}><Icon name="chevd" size="md" /></g>
      </g>
    {/if}
    {#if editing === 'name'}
      <NoteField x={g.x + 38} y={g.y + 3} w={Math.max(120, g.w - 200)} value={g.name} label="Group name" onsave={(t) => { editing = ''; if (t && t !== g.name) onrename(t) }} oncancel={() => (editing = '')} />
    {:else}
      <text class="gname small" x={g.x + 40} y={g.y + 22}>{clipWidth(g.name, nameChars)}<title>{g.name}</title></text>
    {/if}
    <text class="gsub {result.status}" x={g.x + g.w - 14} y={g.y + 22} text-anchor="end">{result.text}</text>
  {/if}

  {#if editing === 'note'}
    <NoteField x={g.x} y={g.y - 36} w={Math.max(180, g.w)} value={g.note ?? ''} label="Note above the group" placeholder="A line about this group" onsave={(t) => { editing = ''; onnote(t) }} oncancel={() => (editing = '')} />
  {:else if g.note}
    <g class="note"><rect x={g.x} y={g.y - 34} width={Math.min(g.w, 20 + g.note.length * 6.4)} height="26" rx="8" /><text x={g.x + 10} y={g.y - 17}>{clipWidth(g.note, Math.floor((g.w - 20) / 6.2))}<title>{g.note}</title></text></g>
    {#if toolbar}
      <g class="noteX" role="button" tabindex="-1" aria-label="Remove the note" onpointerdown={(e) => e.stopPropagation()} onclick={() => onnote('')} onkeydown={() => {}}>
        <title>Remove the note</title>
        <circle cx={g.x + Math.min(g.w, 20 + g.note.length * 6.4) + 4} cy={g.y - 21} r="9" />
        <g class="xicon" transform={`translate(${g.x + Math.min(g.w, 20 + g.note.length * 6.4) - 2} ${g.y - 27})`}><Icon name="close" size="xs" /></g>
      </g>
    {/if}
  {/if}

  {#if toolbar && editable}
    <g class="toolbar" transform={`translate(${g.x} ${g.y + barTop + HEAD})`} role="toolbar" aria-label="Group tools">
      <rect class="bar" width={TOOLS.length * BTN + 12} height="40" rx="12" />
      {#each TOOLS as t, i (t.id)}
        <g class="tool" class:on={t.id === 'colour' && swatches} role="button" tabindex="-1" aria-label={t.label} onpointerdown={(e) => e.stopPropagation()} onclick={(e) => tool(t.id, e)} onkeydown={() => {}}>
          <title>{t.label}</title>
          <rect x={6 + i * BTN} y="4" width={BTN} height="32" rx="8" />
          <g class="toolicon" transform={`translate(${6 + i * BTN + 8} 12)`}><Icon name={t.icon} size="md" /></g>
        </g>
      {/each}
      {#if swatches}
        <g class="swatches" transform={`translate(${TOOLS.length * BTN + 20} 0)`}>
          <rect class="bar" width={(COLOUR_NAMES.length + 1) * 28 + 12} height="40" rx="12" />
          <g role="button" tabindex="-1" aria-label="The default colour" onpointerdown={(e) => e.stopPropagation()} onclick={() => oncolour('')} onkeydown={() => {}}>
            <title>Default</title>
            <circle class="swatch none" class:chosen={!g.colour} cx="26" cy="20" r="9" style:fill="var(--muted)" />
          </g>
          {#each COLOUR_NAMES as c, i (c)}
            <g role="button" tabindex="-1" aria-label={c} onpointerdown={(e) => e.stopPropagation()} onclick={() => oncolour(c)} onkeydown={() => {}}>
              <title>{c}</title>
              <circle class="swatch {c}" class:chosen={g.colour === c} cx={26 + (i + 1) * 28} cy="20" r="9" style:fill={`var(--c-${c})`} />
            </g>
          {/each}
        </g>
      {/if}
    </g>
  {/if}
</g>

<style>
  .frame { fill: color-mix(in srgb, var(--gc) 6%, transparent); stroke: color-mix(in srgb, var(--gc) 55%, var(--line)); stroke-width: 1.5; stroke-dasharray: 6 4; pointer-events: none; }
  .selected .frame { stroke: var(--accent); stroke-dasharray: none; stroke-width: 2; }
  .head { fill: color-mix(in srgb, var(--gc) 12%, transparent); stroke: none; cursor: pointer; }
  .blockbody { fill: var(--panel); stroke: color-mix(in srgb, var(--gc) 55%, var(--line)); stroke-width: 1.5; pointer-events: none; }
  .selected .blockbody { stroke: var(--accent); stroke-width: 2; }
  .stripe { fill: var(--gc); pointer-events: none; }
  .hit { fill: transparent; cursor: pointer; }
  .zoombtn { fill: transparent; cursor: zoom-in; }
  .gname { fill: var(--text); font-size: var(--cv-tile); font-weight: var(--fw-bold); pointer-events: none; }
  .gname.small { font-size: var(--cv-lg); font-weight: var(--fw-strong); }
  .gsub { fill: var(--muted); font-size: var(--cv-md); font-weight: var(--fw-strong); pointer-events: none; }
  .gsub.passed { fill: var(--ok); }
  .gsub.failed, .gsub.error, .gsub.aborted { fill: var(--fail-text, var(--fail)); }
  .group:has(.gsub.failed) .frame, .group:has(.gsub.error) .frame { stroke: var(--fail); }
  .gnotemark { fill: var(--muted); font-size: var(--cv-sm); pointer-events: none; }
  .foldbtn { cursor: pointer; }
  .foldbtn rect { fill: transparent; }
  .foldbtn:hover rect { fill: var(--tint-hover); }
  .ficon { color: var(--text); pointer-events: none; }
  .note rect { fill: var(--tint-accent); stroke: var(--accent); stroke-width: 1; pointer-events: none; }
  .note text { fill: var(--text); font-size: var(--cv-sm); pointer-events: none; }
  .noteX { cursor: pointer; }
  .noteX circle { fill: var(--panel); stroke: var(--line-strong); }
  .xicon { color: var(--text); pointer-events: none; }
  .bar { fill: var(--panel); stroke: var(--line); stroke-width: 1.2; filter: var(--float); }
  .tool { cursor: pointer; }
  .tool rect { fill: transparent; }
  .tool:hover rect, .tool.on rect { fill: var(--tint-hover); }
  .toolicon { color: var(--text); pointer-events: none; }
  .swatch { cursor: pointer; stroke: transparent; stroke-width: 2.4; }
  .swatch.none { stroke: var(--line); stroke-width: 2; }
  .swatch.chosen { stroke: var(--text); }
  .swatch.black { stroke: var(--line); }
  .swatch.black.chosen { stroke: var(--text); }
</style>
