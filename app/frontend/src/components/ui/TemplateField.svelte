<script lang="ts">
  import { isEnter } from '$lib/keys/enterkey'
  import ExprHelp from '../display/ExprHelp.svelte'
  import HiddenChars from './HiddenChars.svelte'
  import VariableCard from '../env/VariableCard.svelte'
  import { isShowVariableKey, NO_VARIABLE_HERE, variableAt } from '$lib/request/variableat'
  import { ui } from '$lib/app/ui.svelte'
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { canSet, chipAt, exprOfChip, type ChipBox } from '$lib/code/chiphint'
  import type { VariableHint } from '$lib/app/types'
  import { CHECK_SUGGEST, DEFAULT_SUGGEST, inTemplate, pickOf, suggestFor, type Item } from '$lib/code/exprcomplete'
  import { menuPlace, type Box } from '$lib/menu/menuplace'
  // A single-line input for text with {{templates}}: it colours the text when
  // Go can (spans), and offers what a template can be completed with.
  // The input keeps what the user types while Go round-trips the edit.
  interface Span {
    text: string
    part: string
    pair: number
    note?: string
    /** For a variable: where its value comes from (env, secret, generator, value, missing), which tints the chip. */
    source?: string
  }
  interface Suggest {
    from: number
    to: number
    items: { insert: string; detail: string; apply?: string }[]
  }

  let {
    value,
    oninput,
    onenter,
    label = '',
    help = '',
    placeholder = '',
    mono = true,
    spans,
    suggest,
    vocabulary,
    plain = false,
    aria = '',
    cardNode = '',
  }: {
    value: string
    oninput?: (text: string) => void
    onenter?: (text: string) => void
    label?: string
    help?: string // an ExprHelp context: shows a ? beside the label
    placeholder?: string
    mono?: boolean
    spans?: (text: string) => Promise<Span[]>
    suggest?: (text: string, caret: number) => Promise<Suggest>
    /** What a bare expression (no braces) can name; completes the word before the caret. Read on first use. */
    vocabulary?: () => Promise<Item[]>
    /** Without its own border and background, for a field that sits in a card. */
    plain?: boolean
    /** The accessible name when there is no visible label. */
    aria?: string
    /** The request being edited. With it a {{variable}} opens its card (VariableCard): on Ctrl- or Cmd-click, and on Alt+Enter with the caret in it. */
    cardNode?: string
  } = $props()

  let local = $state('')
  let focused = $state(false)
  let input = $state<HTMLInputElement>()
  let scroll = $state(0)
  $effect(() => {
    if (!focused) local = value
  })
  // Text put in from outside (a value replaced by its secret's name) starts the input at its left again, with no scroll event to say so.
  $effect(() => {
    void local
    if (!focused && input) input.scrollLeft = scroll = 0
  })
  /** Empties the field even while it has focus, for a field that adds a row and stays for the next one. */
  export function clear() {
    local = ''
    open = null
  }

  // Coloured spans, trusted only while they are for the text shown. `again` asks for them anew (a value was set from a card).
  let coloured = $state<{ text: string; spans: Span[] } | null>(null)
  let token = 0
  let again = $state(0)
  $effect(() => {
    void again
    const text = local
    if (!spans || !text) {
      coloured = null
      return
    }
    const mine = ++token
    spans(text).then((s) => {
      if (mine === token) coloured = { text, spans: s }
    })
  })
  const inSync = $derived(coloured !== null && coloured.text === local)

  // ---- what a {{variable}} chip says when hovered: its value and where it comes from; a click on an unset one adds it
  // to the selected environment. The chips are drawn behind the input, so the mouse is matched to their boxes.
  let hl = $state<HTMLDivElement>()
  let wrap = $state<HTMLDivElement>()
  let tip = $state<{ hint: VariableHint; left: number } | null>(null)
  let tipKey = ''
  let hovered = 0
  function chipsDrawn(): ChipBox[] {
    if (!hl) return []
    return [...hl.querySelectorAll<HTMLElement>('.p-variable, .p-unknown-variable')].map((el) => {
      const r = el.getBoundingClientRect()
      return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, text: el.textContent ?? '', unknown: el.classList.contains('p-unknown-variable'), note: el.dataset.note ?? '' }
    })
  }
  async function overChip(e: MouseEvent) {
    const chip = inSync ? chipAt(chipsDrawn(), e.clientX, e.clientY) : undefined
    const key = chip ? `${chip.left}:${chip.text}` : ''
    if (key === tipKey) return
    tipKey = key
    const mine = ++hovered
    if (!chip) {
      tip = null
      return
    }
    // The request knows this name itself (its own default, or a value another send keeps): the environment cannot say.
    const hint = chip.note ? { text: chip.note, known: true, environment: '', name: '', secret: false } : ((await RequestService.VariableHint(exprOfChip(chip.text))))
    if (mine !== hovered) return
    tip = { hint, left: Math.max(0, chip.left - (wrap?.getBoundingClientRect().left ?? 0)) }
  }
  function leaveChip() {
    tipKey = ''
    hovered++
    tip = null
  }
  // ---- the card of a variable: Ctrl- or Cmd-click on its chip, or Alt+Enter with the caret in it. The chips are not
  // controls, so the caret stands for one; the card returns focus to this field when it closes.
  let card = $state<{ expr: string; at: { x: number; y: number } } | null>(null)
  function showVariable() {
    const found = variableAt(local, input?.selectionStart ?? 0)
    if (!found) return void ui.toast(NO_VARIABLE_HERE)
    const text = local.slice(found.from, found.to)
    const chip = chipsDrawn().find((c) => c.text === text)
    const box = wrap?.getBoundingClientRect()
    card = { expr: found.expr, at: { x: chip?.left ?? box?.left ?? 0, y: chip?.bottom ?? box?.bottom ?? 0 } }
  }
  function clickField(e: MouseEvent) {
    const chip = cardNode && (e.ctrlKey || e.metaKey) && inSync ? chipAt(chipsDrawn(), e.clientX, e.clientY) : undefined
    if (chip) {
      card = { expr: exprOfChip(chip.text), at: { x: chip.left, y: chip.bottom } }
      return
    }
    setFromChip()
    ask()
  }
  function setFromChip() {
    if (tip && canSet(tip.hint)) void app.addEnvironmentRows(tip.hint.environment, [{ name: tip.hint.name, secret: tip.hint.secret }])
  }

  // ---- suggestions
  let open = $state<(Suggest & { bare: boolean }) | null>(null)
  let choice = $state(0)
  let asked = 0
  let words: Item[] | null = null // the vocabulary, fetched once the field is first used
  async function ask() {
    if (!input) return
    const mine = ++asked
    const caret = input.selectionStart ?? local.length
    const found = await suggestions(caret)
    // A late answer must not reopen the list of a field the person has left.
    if (mine !== asked || document.activeElement !== input) return
    open = found && found.items.length ? found : null
    choice = 0
    placeMenu()
  }

  // Before: the list was absolute inside the field, so a field in a panel that scrolls (the card's value popup on
  // the canvas) clipped it and showed no suggestions at all. It is fixed to the window instead, under the field, or
  // above it when there is no room below.
  let menuBox = $state<Box>({ left: 0, width: 0 })
  function placeMenu() {
    if (wrap) menuBox = menuPlace(wrap.getBoundingClientRect(), window.innerHeight)
  }

  // Inside {{ }} the template completion answers; elsewhere a field that reads a bare expression
  // completes the word before the caret.
  async function suggestions(caret: number): Promise<(Suggest & { bare: boolean }) | null> {
    // Go answers nothing outside an unclosed {{, so it is not asked: Before: every key typed in an address made a call.
    if (suggest && inTemplate(local, caret)) return { ...(await suggest(local, caret)), bare: false }
    if (!vocabulary) return null
    words ??= await vocabulary().catch(() => [])
    // A field with no template completion of its own (a check) completes between braces too, as {{name}} is an expression there.
    const s = suggestFor(local, caret, words, suggest ? DEFAULT_SUGGEST : CHECK_SUGGEST)
    return s && { ...s, bare: true }
  }

  function apply(i: number) {
    if (!open) return
    const s = open
    const item = s.items[i]
    const rest = local.slice(s.to)
    // A word completed between braces in a field with no template completion (a check) closes them, like the others.
    const pick = pickOf(item, rest, s.bare && !inTemplate(local, s.from))
    const next = local.slice(0, s.from) + pick.text + rest
    local = next
    oninput?.(next)
    open = null
    queueMicrotask(() => {
      input?.setSelectionRange(s.from + pick.select[0], s.from + pick.select[1])
      // "body." and "len(" are the start of a longer word: keep offering what follows.
      if ((s.bare && /[.(]$/.test(item.insert)) || item.insert.endsWith('.')) ask()
    })
  }

  function onkeydown(e: KeyboardEvent) {
    if (cardNode && isShowVariableKey(e)) {
      e.preventDefault()
      showVariable()
      return
    }
    if (open) {
      if (e.key === 'ArrowDown') (e.preventDefault(), (choice = (choice + 1) % open.items.length))
      else if (e.key === 'ArrowUp') (e.preventDefault(), (choice = (choice - 1 + open.items.length) % open.items.length))
      else if (isEnter(e) || e.key === 'Tab') (e.preventDefault(), apply(choice))
      else if (e.key === 'Escape') (e.stopPropagation(), (open = null))
      return
    }
    if (isEnter(e)) onenter?.(local)
  }

  // The pair colours cycle, as in the URL bar of the other window.
  // Theme colours, so each query pair stays readable in light themes too.
  const PAIRS = ['var(--accent)', 'var(--warn)', 'var(--ok)', 'var(--literal)', 'var(--info)', 'var(--fail)']
  const colour = (s: Span) => (s.pair >= 0 && ['key', 'value', 'equals', 'variable', 'unknown-variable'].includes(s.part) ? PAIRS[s.pair % PAIRS.length] : undefined)
</script>

<label class="field">
  {#if label}<span class="label">{label}{#if help}<ExprHelp context={help} />{/if}</span>{/if}
  <div class="wrap" bind:this={wrap}>
    {#if inSync}
      <div class="hl" bind:this={hl} class:mono aria-hidden="true"><span class="run" style:transform={`translateX(${-scroll}px)`}>{#each coloured!.spans as s}<span class="p-{s.part}{s.source ? ` v-${s.source}` : ''}" style:color={colour(s)} data-note={s.note || undefined}>{s.text}</span>{/each}</span></div>
    {/if}
    <input
      bind:this={input}
      class:mono
      class:plain
      class:hide={inSync}
      class:setchip={tip && canSet(tip.hint)}
      value={local}
      {placeholder}
      aria-label={aria || undefined}
      spellcheck="false"
      autocomplete="off"
      onfocus={() => ((focused = true), (words = null))}
      onblur={() => ((focused = false), (open = null))}
      oninput={(e) => {
        local = e.currentTarget.value
        oninput?.(local)
        ask()
      }}
      onscroll={(e) => (scroll = e.currentTarget.scrollLeft)}
      onkeyup={(e) => ['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(e.key) && ask()}
      onclick={clickField}
      onmousemove={overChip}
      onmouseleave={leaveChip}
      {onkeydown}
    />
    {#if tip}
      <div class="tip" role="tooltip" class:unset={!tip.hint.known} style:left={`${tip.left}px`}>{tip.hint.text}{#if cardNode}{' '}<span class="more">Alt+Enter for details</span>{/if}</div>
    {/if}
    <HiddenChars value={local} onclean={(t) => { local = t; oninput?.(t) }} />
    {#if open}
      <ul class="menu" role="listbox" style:left={`${menuBox.left}px`} style:width={`${menuBox.width}px`} style:top={menuBox.top === undefined ? 'auto' : `${menuBox.top}px`} style:bottom={menuBox.bottom === undefined ? 'auto' : `${menuBox.bottom}px`}>
        {#each open.items as it, i}
          <li role="option" aria-selected={i === choice} class:on={i === choice}>
            <button type="button" onpointerdown={(e) => (e.preventDefault(), apply(i))}>
              <code>{it.insert}</code><span>{it.detail}</span>
            </button>
          </li>
        {/each}
      </ul>
    {/if}
  </div>
</label>
{#if card}<VariableCard expr={card.expr} node={cardNode} at={card.at} onclose={() => (card = null)} onchanged={() => again++} />{/if}

<style>
  .field { display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  .label { color: var(--muted); font-size: var(--fs-sm); }
  .wrap { position: relative; }
  input {
    width: 100%;
    box-sizing: border-box;
    background: var(--bg);
    color: var(--text);
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    padding: var(--sp-1-5) var(--sp-2);
    font: inherit;
    -webkit-user-select: text;
    user-select: text;
    position: relative;
  }
  input:focus { border-color: var(--accent); }
  input.plain { background: transparent; border: 0; padding: var(--sp-0-5) 0; }
  .mono { font-family: var(--mono); font-size: var(--fs-sm); }
  /* With colours drawn behind, the input's own text is clear but its caret stays. */
  .hide { background: transparent; color: transparent; caret-color: var(--text); }
  /* Selected text is drawn by the input itself: WebKit's selection is opaque and covered the colours behind, so a
     selected address looked empty. */
  .hide::selection { color: var(--text); background: color-mix(in srgb, var(--accent) 35%, var(--bg)); }
  .wrap:has(.hide)::before { content: ''; position: absolute; inset: 0; background: var(--bg); border-radius: var(--r-md); }
  .hl {
    position: absolute;
    inset: 0;
    padding: var(--sp-1-5) var(--sp-2);
    white-space: pre;
    overflow: hidden;
    pointer-events: none;
    z-index: 1;
    line-height: normal;
    font: inherit;
  }
  /* The text moves with the input's scroll, inside a box that stays put and cuts it off. */
  .run { display: inline-block; }
  .hl.mono { font-family: var(--mono); font-size: var(--fs-sm); }
  .p-scheme { color: var(--accent); }
  .p-separator, .p-query-mark, .p-equals, .p-fragment-mark { color: var(--muted); }
  .p-subdomain { color: var(--info); }
  .p-host { color: var(--ok); }
  .p-port { color: var(--warn); }
  /* A template value reads as a chip: its text on a tint of its own colour. */
  .p-variable { color: var(--literal); background: color-mix(in srgb, var(--literal) 16%, transparent); border-radius: var(--r-sm); }
  /* A chip is tinted by where its value comes from, as the code editor's are: environment and plain values, a secret, a generator. */
  .p-variable.v-env, .p-variable.v-value { color: var(--info); background: var(--info-t); }
  .p-variable.v-secret { color: var(--data); background: var(--data-t); }
  .p-variable.v-generator { color: var(--literal); }
  .p-unknown-variable { color: var(--fail-text); text-decoration: underline wavy; }
  .p-unknown-variable.v-missing { background: var(--fail-t); border-radius: var(--r-sm); }
  .p-fragment { color: var(--muted); }
  .setchip { cursor: pointer; }
  .tip { position: absolute; top: 100%; margin-top: var(--sp-0-5); max-width: min(520px, 90vw); padding: var(--sp-1) var(--sp-2); background: var(--raised); color: var(--text); border: 1px solid var(--line); border-radius: var(--r-md); box-shadow: var(--shadow); font-size: var(--fs-sm); overflow-wrap: anywhere; pointer-events: none; }
  .tip.unset { border-color: var(--fail); }
  .tip .more { color: var(--muted); }
  .menu, .tip { z-index: 30; }
  .menu { position: fixed; box-sizing: border-box; margin: 0; padding: var(--sp-1); list-style: none; background: var(--raised); border: 1px solid var(--line); border-radius: var(--r-lg); box-shadow: var(--shadow); max-height: 220px; overflow: auto; }
  .menu li.on button { background: var(--tint-sel); }
  .menu button { display: flex; gap: var(--sp-2-5); width: 100%; text-align: left; background: none; border: 0; color: var(--text); font: inherit; padding: var(--sp-1) var(--sp-2); border-radius: var(--r-sm); }
  .menu code { font-family: var(--mono); font-size: var(--fs-sm); }
  .menu span { color: var(--muted); font-size: var(--fs-sm); margin-left: auto; }
</style>
