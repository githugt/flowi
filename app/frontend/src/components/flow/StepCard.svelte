<script lang="ts">
  // One step drawn as a calm card inside the canvas SVG: a header with the step's tile and name, a sub-line
  // that says what it does, at most four summary rows (an icon and a short phrase, opened in place), and
  // control ports on its right edge. It draws what internal/card decided; it never reads a step's fields.
  import Icon from '../display/Icon.svelte'
  import { barHeights, FOOT_BARS, footLabel, footState, resultParts, type RunBar } from '$lib/run/runbars'
  import { untrack } from 'svelte'
  import type { Face, Unit } from '$lib/app/types'
  import { verbKey } from '$lib/ui/verbs'
  import { SKIP_TITLE } from '$lib/flow/skipwords'
  import { CARD, COLOUR_NAMES, categoryToken, colourToken, portToken, rowIcon, typeIcon } from '$lib/canvas/card'
  import { clipWidth } from '$lib/canvas/measure'
  import { PORT_HIT, startsLink } from '$lib/canvas/porthit'
  import type { Detail } from '$lib/canvas/detail'
  import { stepMark } from '$lib/flow/stepstate'
  import { placeGuards } from '$lib/canvas/guards'
  import NoteField from './NoteField.svelte'

  let {
    u,
    face,
    title,
    tip = '',
    selected = false,
    status = '',
    result = '',
    differs = false,
    colour,
    skipped = false,
    runs = [],
    breakpoint = false,
    paused = false,
    note = '',
    userNote = '',
    onnote,
    toolbar = false,
    ontool,
    oncolour,
    arrowStyle = '',
    onarrows,
    onopen,
    openLabel = '',
    oncase,
    onrow,
    onport,
    onaddon,
    pickedPorts = [],
    ondataport,
    detail = 'full',
    portR = 6,
  }: {
    u: Unit
    face: Face
    title: string
    tip?: string // the tooltip of the title: the step's id and description
    selected?: boolean
    status?: string
    result?: string
    differs?: boolean // it passed, but differs from the last passing run: an amber edge and the word in its result line
    runs?: RunBar[] // how the step did in the latest saved runs, oldest first
    colour?: string // a colour the person gave the step
    skipped?: boolean // this run leaves the step out: the header is hatched
    paused?: boolean // a debug session waits before this step: it is outlined and says so
    note?: string // why the step has no value (it reads from a skipped one)
    userNote?: string // the line the person put above the step: not a step, never run
    onnote?: (text: string) => void // the note was typed (or, empty, removed)
    toolbar?: boolean // the step is the one selected, in Edit: its toolbar floats above it
    breakpoint?: boolean // a debug session pauses before this step: a red dot in the header
    ontool?: (tool: 'add' | 'skip' | 'break' | 'duplicate' | 'delete', e: MouseEvent) => void
    oncolour?: (colour: string) => void // '' for the category's own
    arrowStyle?: string // how the arrows leaving the step are drawn: 'curved', or '' for the default, square
    onarrows?: (style: string) => void // '' for square, 'curved' for curves
    onopen?: () => void // a request or subflow step: the small "open" button in the header opens what it calls, in its own tab
    openLabel?: string // what that button says: "Open request" or "Open flow"
    oncase?: (index: number, e: MouseEvent) => void // a case's port label was clicked: edit its test in place
    onrow?: (key: string) => void
    onport?: (e: PointerEvent, port: string) => void // the pointer went down on an outcome port (done, fail or a named one): a link starts
    pickedPorts?: string[] // outcome ports picked together with shift-click: dragging one takes them all
    onaddon?: (port: string, e: MouseEvent) => void // the + beside a port was clicked: add a step that runs on that outcome
    ondataport?: (e: PointerEvent) => void // …on the data port: a value wire starts
    detail?: Detail // 'tile' when zoomed far out: a big title and the status mark, no rows, labels or sub-line
    portR?: number // the radius of a port, larger when zoomed out so it can still be hit
  } = $props()
  const tiled = $derived(detail === 'tile')
  // The foot shows the latest runs that fit, and how the last stands against the others (a dot, and a word when it was slow).
  const footRuns = $derived(runs.slice(-FOOT_BARS))
  const heights = $derived(barHeights(footRuns))
  const foot = $derived(footState(runs))
  // Set for a moment when the step finishes while it is on screen: its tick draws itself, or the card shakes. A card
  // that is merely redrawn, or opens already finished, stays still.
  let landed = $state(false)
  let was = untrack(() => status)
  $effect(() => {
    const now = status
    if (now === was) return
    was = now
    landed = stepMark(now) === 'tick' || stepMark(now) === 'cross'
    if (!landed) return
    const t = setTimeout(() => (landed = false), 600)
    return () => clearTimeout(t)
  })

  const w = $derived(u.headW || u.w)
  const mark = $derived(stepMark(status))
  const h = $derived(u.headH || u.h)
  const type = $derived(u.types[0] ?? '')
  const tile = $derived(colourToken(type, colour))
  // The ink on the tile: each colour has its own (--on-c-*), white or near-black, so the icon and badge read on every tile.
  const tileInk = $derived(tile.replace('--c-', '--on-c-'))
  // A request has no icon: what it does (GET, SQL, PUBLISH…) is the chip in the header, in the tile's colour. Any
  // other step keeps its icon, and a chip under the name when it has an action word.
  const chipInHeader = $derived(type === 'request' && !!face.badge)
  const chipW = $derived(Math.max(34, 18 + (face.badge?.length ?? 0) * 8))
  const headX = $derived(chipInHeader ? 12 + chipW + 10 : 50)
  const badgeW = $derived(face.badge ? 10 + face.badge.length * 7.4 : 0)
  const subX = $derived(14 + (face.badge && !chipInHeader ? badgeW + 8 : 0))
  const guards = $derived(placeGuards(face.guards, w, subX))
  const subChars = $derived(Math.max(8, Math.floor((w - subX - 14 - guards.used) / 7.2)))
  const NAMES: Record<string, string> = {
    inputs: 'Inputs', send: 'Message', receive: 'Receive', connection: 'Connection', hooks: 'Hooks',
    settings: 'Settings', values: 'Values', checks: 'Checks', steps: 'Steps', message: 'Message',
  }
  const nameOf = (key: string) => NAMES[key] ?? key
  const rowsTop = CARD.header + CARD.subline

  // The toolbar floats above the card (above the note, when there is one); the swatches open beside it.
  const TOOLS = [
    { id: 'colour', icon: 'palette', label: 'Colour' },
    { id: 'arrows', icon: 'elbow', label: 'Arrows' },
    { id: 'add', icon: 'plus', label: 'Add a step after this one' },
    { id: 'skip', icon: 'skip', label: SKIP_TITLE },
    { id: 'break', icon: 'breakpoint', label: 'Pause before this step when debugging' },
    { id: 'duplicate', icon: 'copy', label: 'Duplicate this step' },
    { id: 'note', icon: 'note', label: 'Add a note above this step' },
    { id: 'delete', icon: 'trash', label: 'Delete this step' },
  ] as const
  // The arrows tool shows what its arrows are now and says what a press does: square is the default, a press makes curves.
  const toolIcon = (t: (typeof TOOLS)[number]) => (t.id === 'arrows' && arrowStyle === 'curved' ? 'curve' : t.icon)
  const toolLabel = (t: (typeof TOOLS)[number]) =>
    t.id === 'arrows' ? (arrowStyle === 'curved' ? 'Arrows from this step are curved: draw them square' : 'Arrows from this step are square: draw them as curves') : t.label
  const BTN = 32
  // Above the card, from the card up: why it has no value, the person's note, then the toolbar.
  let noting = $state(false)
  const noteRows = $derived((note ? 1 : 0) + (userNote || noting ? 1 : 0))
  const barTop = $derived(-48 - 32 * noteRows)
  const userNoteY = $derived(note ? -66 : -34)
  let swatches = $state(false)
  $effect(() => {
    if (!toolbar) {
      swatches = false
      noting = false
    }
  })
  function tool(id: (typeof TOOLS)[number]['id'], e: MouseEvent) {
    if (id === 'colour') swatches = !swatches
    else if (id === 'arrows') onarrows?.(arrowStyle === 'curved' ? '' : 'curved')
    else if (id === 'note') noting = true
    else ontool?.(id, e)
  }
</script>

<g class="stepcard {status}" class:differs class:landed class:selected class:skipped class:paused role="group" aria-label={`${title}, ${type}`}>
  <!-- A ring outside the card marks the selected one, so a card that failed keeps its red edge and still reads as chosen. -->
  {#if selected}<rect class="selring" x="-4" y="-4" width={w + 8} height={h + 8} rx="18" />{/if}
  <rect class="body" width={w} height={h} rx="14" />
  <!-- The header is a band a step lighter than the card; a step that has run tints it with how it went. -->
  <path class="band" d={`M0,${CARD.header} V14 a14,14 0 0 1 14,-14 H${w - 14} a14,14 0 0 1 14,14 V${CARD.header} Z`} />
  <line class="bandline" x1="0" x2={w} y1={CARD.header} y2={CARD.header} />

  {#if skipped}<path class="hatch" d={`M0,${h > CARD.header ? CARD.header : h} V14 a14,14 0 0 1 14,-14 H${w - 14} a14,14 0 0 1 14,14 V${CARD.header} Z`} />{/if}
  {#if chipInHeader}
    {#if colour}
      <rect class="tile" x="12" y="9" width={chipW} height="28" rx="8" style:fill={`var(${tile})`} />
      <text class="chip" x={12 + chipW / 2} y="27.5" text-anchor="middle" style:fill={`var(${tileInk})`}>{face.badge}</text>
    {:else}
      <!-- The chip wears the verb's own colour, as the pill in the tree does, not the one blue of every request. -->
      <g style:--v={`var(--v-${verbKey(face.verb || face.badge || '')})`}>
        <rect class="verbtile" x="12" y="9" width={chipW} height="28" rx="8" />
        <text class="chip" x={12 + chipW / 2} y="27.5" text-anchor="middle" style:fill="var(--v)">{face.badge}</text>
      </g>
    {/if}
  {:else}
    <rect class="tile" x="12" y="9" width="28" height="28" rx="8" style:fill={`var(${tile})`} />
    <g class="tileicon" transform="translate(16 13)" style:color={colour ? `var(${tileInk})` : 'var(--text)'}><Icon name={typeIcon(type)} size="lg" /></g>
  {/if}
  <text class="title" class:big={tiled} x={headX} y={tiled ? 31 : 28}>{clipWidth(title, Math.floor((w - headX - 30 - (onopen && !tiled ? 34 : 0)) / (tiled ? 11 : 7.6)))}<title>{tip || title}</title></text>
  <!-- Double-click opens the request too, but nothing on the card said so: a button in the header, quiet until the card is hovered or chosen. -->
  {#if onopen && !tiled}
    <g class="opencard" role="button" tabindex="-1" aria-label={openLabel} transform={`translate(${w - (mark !== 'none' ? 64 : 40)} 12)`}
      onpointerdown={(e) => e.stopPropagation()} ondblclick={(e) => e.stopPropagation()} onclick={(e) => { e.stopPropagation(); onopen() }} onkeydown={() => {}}>
      <title>{openLabel}</title>
      <rect x="-2" y="-2" width="24" height="24" rx="7" />
      <g transform="translate(2 2)"><Icon name="open" size="md" /></g>
    </g>
  {/if}
  <!-- How it went is a shape as well as a colour: a tick, a cross, or a ring for a step still running. -->
  {#if mark !== 'none'}
    <g class="state {status}" transform={`translate(${w - 28} 12)`} aria-hidden="true">
      {#if mark === 'tick'}
        <circle cx="10" cy="10" r="9" /><path pathLength="1" d="M5.8,10.4 L8.8,13.2 L14.4,7.2" />
      {:else if mark === 'cross'}
        <circle cx="10" cy="10" r="9" /><path pathLength="1" d="M6.8,6.8 L13.2,13.2 M13.2,6.8 L6.8,13.2" />
      {:else if mark === 'dash'}
        <circle cx="10" cy="10" r="9" /><path d="M6,10 L14,10" />
      {:else}
        <circle class="ring" cx="10" cy="10" r="7" />
      {/if}
    </g>
  {/if}

  {#if !tiled}<g transform={`translate(0 ${CARD.header})`}>
    {#if face.badge && !chipInHeader}
      <rect class="badge" x="14" y="4" width={badgeW} height="19" rx="5" />
      <text class="badgetext" x={14 + badgeW / 2} y="17.5" text-anchor="middle">{face.badge}</text>
    {/if}
    <text class="subtext" x={subX} y="18">{clipWidth(face.subline, subChars)}<title>{face.subline}</title></text>
    {#each guards.chips as gd (gd.glyph)}
      <g class="guard"><rect x={gd.x} y="4" width={gd.w} height="19" rx="5" /><text x={gd.x + gd.w / 2} y="17.5" text-anchor="middle">{gd.glyph}</text><title>{gd.tip}</title></g>
    {/each}
  </g>{/if}

  {#each tiled ? [] : face.rows as row, i (row.key + i)}
    {@const y = rowsTop + i * CARD.row}
    <g class="row" role="button" tabindex="-1" aria-label={`${nameOf(row.key)}: ${row.summary}`}
      onpointerdown={(e) => e.stopPropagation()} onclick={() => onrow?.(row.key)} onkeydown={() => {}}>
      <title>{`${nameOf(row.key)}: ${row.summary}`}</title>
      <rect class="rowhit" x="6" {y} width={w - 12} height={CARD.row} rx="8" />
      <g class="rowicon" transform={`translate(16 ${y + 9})`}><Icon name={rowIcon(row.key)} size="md" /></g>
      <text class="rowtext" x="42" y={y + 22}>{clipWidth(row.summary, Math.floor((w - 42 - 34) / 7.2))}</text>
      <path class="chev" d={`M${w - 26},${y + 13} l5,4 l-5,4`} />
    </g>
  {/each}

  {#each face.ports as p, i (p.id)}
    {@const py = CARD.inPort + i * CARD.portGap}
    <!-- An invisible target of 24px behind the port: the circle itself is 12px, too small to hit. -->
    <circle class="porthit" cx={w} cy={py} r={Math.max(PORT_HIT, portR * 2)} aria-hidden="true" onpointerdown={(e) => startsLink(p.id) && onport?.(e, p.id)} />
    <circle class="port {p.tone}" class:picked={pickedPorts.includes(p.id)} cx={w} cy={py} r={portR} style:stroke={`var(${portToken(p)})`}
      role="button" tabindex="-1" aria-label={p.label} onpointerdown={(e) => startsLink(p.id) && onport?.(e, p.id)}>
      <title>{(p.description ? p.description + '. ' : '') + (p.id === 'done' ? 'Drag onto another step to make it wait for this one' : p.id === 'fail' ? 'Drag onto a step to run it when this one fails' : p.id.startsWith('outcome-') ? `Drag onto a step to run it on ${p.label}` : p.label)}</title>
    </circle>
    <!-- The failure port carries a cross, so it is not told from the success port by its red alone. -->
    {#if p.tone === 'fail'}<path class="portmark" d={`M${w - portR * 0.45},${py - portR * 0.45} l${portR * 0.9},${portR * 0.9} m0,${-portR * 0.9} l${-portR * 0.9},${portR * 0.9}`} style:stroke={`var(${portToken(p)})`} />{/if}
    {#if tiled}
      <!-- zoomed out: the port is a dot, its label unreadable -->
    {:else if p.tone === 'case' && oncase}
      <text class="portlabel edit" x={w + 12} y={py + 4} style:fill={`var(${portToken(p)})`} role="button" tabindex="-1" aria-label={`Edit the test ${p.label}`}
        onpointerdown={(e) => e.stopPropagation()} onclick={(e) => oncase(Number(p.id.replace('case-', '')), e)} onkeydown={() => {}}>{clipWidth(p.label, 22)}<title>Edit this test</title></text>
    {:else if p.tone !== 'done'}<text class="portlabel" x={w + 12} y={py + 4} style:fill={`var(${portToken(p)})`}>{clipWidth(p.label, 22)}</text>{/if}
    <!-- a + beside the failure and each named outcome: a new step that runs on it, joined by an arrow of that outcome -->
    {#if !tiled && onaddon && (p.tone === 'fail' || p.tone === 'outcome')}
      {@const px = w + 24 + Math.min(p.label.length, 22) * 7.4}
      <g class="portadd" role="button" tabindex="-1" aria-label={`Add a step that runs on ${p.label}`} onpointerdown={(e) => e.stopPropagation()} onclick={(e) => onaddon(p.id, e)} onkeydown={() => {}}>
        <title>{`Add a step that runs on ${p.label}`}</title>
        <circle class="addhit" cx={px} cy={py} r={PORT_HIT} />
        <circle cx={px} cy={py} r="8" style:stroke={`var(${portToken(p)})`} />
        <path d={`M${px - 3.5},${py} h7 M${px},${py - 3.5} v7`} style:stroke={`var(${portToken(p)})`} />
      </g>
    {/if}
  {/each}

  <!-- The data port: a square at the foot of the card, seen on hover, while selected, or while a wire is being dragged. -->
  {#if ondataport}
    <g class="dataport" transform={`translate(${w / 2 - 9} ${h - 9})`} role="button" tabindex="-1" aria-label="Drag onto another step to pass a value to it"
      onpointerdown={(e) => ondataport(e)}>
      <title>Drag onto another step to pass a value to it</title>
      <rect width="18" height="18" rx="5" />
      <!-- an arrow leaving a tray: a value going out, so it is not taken for the green "done" port -->
      <path d="M9,3.5 V10.5 M6,7.5 L9,10.5 L12,7.5 M5,14 H13" />
    </g>
  {/if}

  {#if note}
    <g class="note"><rect x="10" y="-34" width={w - 20} height="26" rx="8" /><text x="20" y="-17">{clipWidth(note, Math.floor((w - 40) / 6.2))}<title>{note}</title></text></g>
  {/if}
  {#if noting && toolbar}
    <NoteField x={10} y={userNoteY - 2} w={Math.max(180, w - 20)} value={userNote} label="Note above the step" centred placeholder="A line about this step" onsave={(t) => { noting = false; onnote?.(t) }} oncancel={() => (noting = false)} />
  {:else if userNote}
    <!-- Centred over the card; before, the note started at its left edge. -->
    {@const pillW = Math.min(w - 20, 20 + userNote.length * 6.4)}
    {@const pillX = (w - pillW) / 2}
    <g class="usernote"><rect x={pillX} y={userNoteY} width={pillW} height="26" rx="8" /><text x={w / 2} y={userNoteY + 17} text-anchor="middle">{clipWidth(userNote, Math.floor((w - 40) / 6.2))}<title>{userNote}</title></text></g>
    {#if toolbar}
      <g class="noteX" role="button" tabindex="-1" aria-label="Remove the note" onpointerdown={(e) => e.stopPropagation()} onclick={() => onnote?.('')} onkeydown={() => {}}>
        <title>Remove the note</title>
        <circle cx={pillX + pillW + 4} cy={userNoteY + 13} r="9" />
        <g class="xicon" transform={`translate(${pillX + pillW - 2} ${userNoteY + 7})`}><Icon name="close" size="xs" /></g>
      </g>
    {/if}
  {/if}
  {#if toolbar}
    <g class="toolbar" transform={`translate(0 ${barTop})`} role="toolbar" aria-label="Step tools">
      <rect class="bar" width={TOOLS.length * BTN + 12} height="40" rx="12" />
      {#each TOOLS as t, i (t.id)}
        <g class="tool" class:on={(t.id === 'skip' && skipped) || (t.id === 'break' && breakpoint) || (t.id === 'colour' && swatches)} role="button" tabindex="-1" aria-label={toolLabel(t)}
          onpointerdown={(e) => e.stopPropagation()} onclick={(e) => tool(t.id, e)} onkeydown={() => {}}>
          <title>{toolLabel(t)}</title>
          <rect x={6 + i * BTN} y="4" width={BTN} height="32" rx="8" />
          <g class="toolicon" transform={`translate(${6 + i * BTN + 8} 12)`}><Icon name={toolIcon(t)} size="md" /></g>
        </g>
      {/each}
      {#if swatches}
        <g class="swatches" transform={`translate(${TOOLS.length * BTN + 20} 0)`}>
          <rect class="bar" width={(COLOUR_NAMES.length + 1) * 28 + 12} height="40" rx="12" />
          <g role="button" tabindex="-1" aria-label="The category's own colour" onpointerdown={(e) => e.stopPropagation()} onclick={() => oncolour?.('')} onkeydown={() => {}}>
            <title>The step type's own colour: the one it has when no colour is chosen</title>
            <circle class="swatch none" class:chosen={!colour} cx="26" cy="20" r="9" style:fill={`var(${categoryToken(type)})`} />
          </g>
          {#each COLOUR_NAMES as c, i (c)}
            <g role="button" tabindex="-1" aria-label={c} onpointerdown={(e) => e.stopPropagation()} onclick={() => oncolour?.(c)} onkeydown={() => {}}>
              <title>{c}</title>
              <circle class="swatch {c}" class:chosen={colour === c} cx={26 + (i + 1) * 28} cy="20" r="9" style:fill={`var(--c-${c})`} />
            </g>
          {/each}
        </g>
      {/if}
    </g>
  {/if}
  {#if breakpoint}<circle class="bpdot" cx="-5" cy={CARD.header / 2} r="6"><title>A debug run pauses before this step</title></circle>{/if}
  {#if paused}<text class="skiptag pausedtag" x={w - 36} y="28" text-anchor="end">Paused here</text>
  {:else if skipped}<text class="skiptag" x={w - 36} y="28" text-anchor="end">Skipped</text>{/if}

  <!-- The foot of the card: how the step did in the latest runs on the left, what it did in this one on the right. -->
  <!-- Before: the bars were 9 units high on the card's bottom border, with no number. They have a foot of their own now, and a dot
       for how the last run stands; zoomed far out (tile) the dot moves to the card's corner. -->
  {#if runs.length && !tiled}
    <line class="footline" x1="1" x2={w - 1} y1={h - 26} y2={h - 26} />
    <g class="runbars" role="img" aria-label={footLabel(runs)}>
      <title>{footLabel(runs)}</title>
      <circle class="footdot {foot}" cx="16" cy={h - 13} r="4" />
      <g transform={`translate(28 ${h - 7})`}>
        {#each footRuns as b, i (i)}
          <rect class:failed={b.failed} class:passed={b.status === 'passed'} x={i * 7} y={-14 * heights[i]} width="5" height={14 * heights[i]} rx="1"><title>{b.status} · {b.took}</title></rect>
        {/each}
      </g>
      {#if foot === 'slow'}<text class="slowtag" x={28 + footRuns.length * 7 + 6} y={h - 9}>Slower</text>{/if}
    </g>
  {:else if runs.length}
    <circle class="cornerdot {foot}" cx={w - 4} cy="4" r="9"><title>{footLabel(runs)}</title></circle>
  {/if}
  {#if result}<text class="result {status}" x={w - 12} y={h - 9} text-anchor="end">{#each resultParts(differs ? `${result} · differs` : result) as part, i (i)}{#if i}<tspan class="muted">{' · '}</tspan>{/if}<tspan class={part.tone}>{part.text}</tspan>{/each}</text>{/if}
</g>

<style>
  .body { fill: var(--panel); stroke: var(--line-strong); stroke-width: 1; filter: var(--float-node); transition: stroke var(--t-base) var(--ease-out), filter var(--t-base) var(--ease-out); }
  /* A step that finishes recolours its band instead of switching it (the edge does the same, above). */
  .band { fill: var(--raised); pointer-events: none; transition: fill var(--t-base) var(--ease-out); }
  .bandline { stroke: var(--line); stroke-width: 1; pointer-events: none; }
  .passed .band { fill: color-mix(in srgb, var(--ok) 11%, var(--raised)); }
  .failed .band, .error .band, .aborted .band { fill: color-mix(in srgb, var(--fail) 14%, var(--raised)); }
  .running .band { fill: color-mix(in srgb, var(--accent) 12%, var(--raised)); }
  .stepcard:hover .body { filter: var(--float-node-hover); }
  .selring { fill: none; stroke: var(--accent); stroke-width: 2; opacity: 0.85; pointer-events: none; }
  .selected .body { stroke: var(--accent); stroke-width: 1.6; filter: drop-shadow(0 0 0 transparent) drop-shadow(0 0 10px color-mix(in srgb, var(--accent) 45%, transparent)); }
  .passed .body { stroke: color-mix(in srgb, var(--ok) 55%, var(--line-strong)); }
  .failed .body, .error .body, .aborted .body { stroke: var(--fail); stroke-width: 1.6; }
  .running .body { stroke: var(--accent); }
  /* Passed, but not as the last passing run did it: amber, and the card says so in words too. */
  .differs.passed .body { stroke: var(--warn); stroke-width: 1.6; }
  .differs.passed .band { fill: color-mix(in srgb, var(--warn) 12%, var(--raised)); }
  .selected.passed .body { stroke: var(--accent); }
  .state circle { fill: var(--ok); stroke: none; }
  .state path { fill: none; stroke: var(--on-tile); stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
  .state.failed circle, .state.error circle, .state.aborted circle { fill: var(--fail); }
  .state.cancelled circle, .state.skipped circle { fill: var(--muted); }
  .state circle.ring { fill: none; stroke: var(--accent); stroke-width: 2.2; stroke-dasharray: 22 22; stroke-linecap: round; }
  .hatch { fill: url(#skiphatch); pointer-events: none; }
  .skipped .body { stroke-dasharray: 5 4; }
  .paused .body { stroke: var(--warn); stroke-width: 2.4; }
  .pausedtag { fill: var(--warn); }
  /* Forced colours drop the shadows and the status tints: the edges are drawn in the system's own colours. */
  @media (forced-colors: active) {
    .body { stroke: CanvasText; filter: none; }
    .failed .body, .error .body, .aborted .body { stroke-width: 3; }
    .selring { stroke: Highlight; stroke-width: 3; opacity: 1; }
    .band { fill: Canvas; }
  }
  .bpdot { fill: var(--fail); stroke: var(--bg); stroke-width: 2; pointer-events: none; }
  .skiptag { fill: var(--muted); font-size: var(--cv-sm); font-weight: var(--fw-strong); pointer-events: none; }
  .note rect { fill: color-mix(in srgb, var(--warn, var(--fail)) 18%, var(--panel)); stroke: var(--warn, var(--fail)); stroke-width: 1; }
  .note text { fill: var(--text); font-size: var(--cv-sm); pointer-events: none; }
  .usernote rect { fill: var(--tint-accent); stroke: var(--accent); stroke-width: 1; pointer-events: none; }
  .usernote text { fill: var(--text); font-size: var(--cv-sm); pointer-events: none; }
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
  .tile { stroke: none; }
  .verbtile { fill: color-mix(in srgb, var(--v) 16%, var(--raised)); stroke: color-mix(in srgb, var(--v) 50%, transparent); stroke-width: 1; }
  .tileicon { pointer-events: none; }
  .chip { font-size: var(--cv-sm); font-weight: var(--fw-bold); letter-spacing: var(--ls-caps); pointer-events: none; }
  .title { fill: var(--text); font-size: var(--cv-lg); font-weight: var(--fw-strong); pointer-events: none; }
  .title.big { font-size: var(--cv-tile); }
  .badge { fill: color-mix(in srgb, var(--accent) 24%, transparent); }
  .badgetext { fill: var(--accent); font-size: var(--cv-xs); font-weight: var(--fw-bold); letter-spacing: var(--ls-caps); pointer-events: none; }
  .subtext { fill: var(--muted); font-size: var(--cv-md); pointer-events: none; }
  .guard rect { fill: color-mix(in srgb, var(--warn) 20%, transparent); }
  .guard text { fill: var(--text); font-size: var(--cv-xs); font-weight: var(--fw-strong); }
  .row { cursor: pointer; }
  .rowhit { fill: transparent; }
  .row:hover .rowhit { fill: var(--tint-hover); }
  .rowicon { color: var(--muted); pointer-events: none; }
  .rowtext { fill: var(--text); font-size: var(--cv-md); pointer-events: none; }
  .chev { fill: none; stroke: var(--muted); stroke-width: 1.8; stroke-linecap: round; stroke-linejoin: round; opacity: 0; pointer-events: none; }
  .row:hover .chev { opacity: 1; }
  .porthit, .addhit { fill: transparent; stroke: none; pointer-events: all; cursor: crosshair; }
  .addhit { cursor: pointer; }
  .port { fill: var(--bg); stroke-width: 2; cursor: crosshair; }
  .port:hover { fill: var(--tint-sel); }
  .portmark { fill: none; stroke-width: 1.6; stroke-linecap: round; pointer-events: none; }
  .port.picked { fill: var(--accent); stroke-width: 3; }
  .dataport { cursor: crosshair; opacity: 0; transition: opacity 0.15s; }
  .dataport rect { fill: var(--bg); stroke: var(--data); stroke-width: 2; }
  .dataport path { fill: none; stroke: var(--data); stroke-width: 1.7; stroke-linecap: round; stroke-linejoin: round; pointer-events: none; }
  .stepcard:hover .dataport, .selected .dataport { opacity: 1; }
  .dataport:hover rect { fill: color-mix(in srgb, var(--data) 28%, var(--bg)); }
  .opencard { cursor: pointer; opacity: 0.45; transition: opacity 0.15s; color: var(--muted); }
  .opencard rect { fill: transparent; }
  .opencard:hover rect { fill: var(--tint-hover); }
  .stepcard:hover .opencard, .selected .opencard, .opencard:hover { opacity: 1; color: var(--text); }
  .portadd { cursor: pointer; opacity: 0; transition: opacity 0.15s; }
  .portadd circle { fill: var(--bg); stroke-width: 1.6; stroke-dasharray: 3 2; }
  .portadd path { fill: none; stroke-width: 1.6; stroke-linecap: round; pointer-events: none; }
  .portadd:hover circle { fill: var(--tint-hover); }
  .stepcard:hover .portadd, .selected .portadd, .portadd:hover { opacity: 1; }
  /* A halo in the canvas colour, so an arrow that runs down beside the card stays readable behind the label. */
  .portlabel { font-size: var(--cv-sm); font-weight: var(--fw-strong); pointer-events: none; paint-order: stroke; stroke: var(--bg); stroke-width: 4px; stroke-linejoin: round; }
  .portlabel.edit { pointer-events: auto; cursor: text; }
  .portlabel.edit:hover { text-decoration: underline; }
  .result { fill: var(--muted); font-size: var(--cv-sm); pointer-events: none; }
  .result.failed, .result.error { fill: var(--fail); }
  .result .ok { fill: var(--ok); font-weight: var(--fw-bold); }
  .result .bad { fill: var(--fail); font-weight: var(--fw-bold); }
  .result .muted { fill: var(--muted); font-weight: var(--fw-normal); }
  .footline { stroke: var(--line); stroke-width: 1; pointer-events: none; }
  .footdot { fill: var(--ok); }
  .footdot.failed, .cornerdot.failed { fill: var(--fail); }
  .footdot.slow, .cornerdot.slow { fill: var(--warn); }
  .cornerdot { fill: var(--ok); stroke: var(--bg); stroke-width: 3; pointer-events: none; }
  .slowtag { fill: var(--warn); font-size: var(--cv-sm); font-weight: var(--fw-bold); pointer-events: none; }
  .runbars rect { fill: var(--muted); stroke: none; }
  .runbars rect.passed { fill: var(--ok); opacity: 0.75; }
  .runbars rect.failed { fill: var(--fail); opacity: 1; }
  .landed .state { animation: land var(--t-base) var(--ease-out); transform-box: view-box; }
  .landed .state path { stroke-dasharray: 1; animation: draw var(--t-slow) var(--ease-out); }
  .landed.failed, .landed.error { animation: shake var(--t-slow) var(--ease-inout); }
  @keyframes land { from { opacity: 0; } }
  @keyframes draw { from { stroke-dashoffset: 1; } to { stroke-dashoffset: 0; } }
  @keyframes shake { 20% { transform: translateX(-5px); } 45% { transform: translateX(4px); } 70% { transform: translateX(-2px); } }
</style>
