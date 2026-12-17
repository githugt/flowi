<script module lang="ts">
  // The view a body was last read in, kept while the pane is drawn again (a send, another tab and back).
  let remembered = 'pretty'
</script>

<script lang="ts">
  // The Request sent tab: the request as it went, laid out as the Response tab lays out the answer. The request line on a strip
  // (the verb, where it went, the size, a Copy), one row under it with the parts (Body or Message or Query; Headers or
  // Metadata) and the search of the part in front, and the part itself: the body in a well with the views a JSON body has
  // (Pretty, Tree, Compact), the headers in the same table as the response's. It follows the kind of request: HTTP and
  // GraphQL have a body and headers, gRPC and message requests have messages (one well each) and metadata or headers, a
  // database or file request has its query.
  // Before: the parts were drawn one under the other with none of this: no strip, no views, no search, no well.
  import type { PartView } from '$lib/app/types'
  import { guessLang, highlight, HIGHLIGHT_LIMIT, type CodeLang } from '$lib/code/highlight'
  import { childPath, matchPaths, MATCH_LIMIT } from '$lib/response/jsonpath'
  import { visiblePaths } from '$lib/response/jsonvalue'
  import { bodyLabel, bodyViews, compactJson, headersLabel, jsonTree, markSegments, sentSections, sizeOfText } from '$lib/response/sentview'
  import Code from '../code/Code.svelte'
  import JsonNode from '../code/JsonNode.svelte'
  import Verb from '../display/Verb.svelte'
  import CopyButton from '../ui/CopyButton.svelte'
  import Button from '../ui/Button.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import Tabs, { type TabItem } from '../ui/Tabs.svelte'
  import Parts from './Parts.svelte'

  // Go names the language of a body in its own words (a media type, a label); only the ones the highlighter has are used.
  const LANGS: readonly string[] = ['json', 'yaml', 'xml', 'sql', 'graphql', 'text', 'curl', 'http']
  const knownLang = (l?: string): CodeLang | undefined => (l && LANGS.includes(l) ? (l as CodeLang) : undefined)

  let { parts, kind }: { parts: PartView[]; kind: string } = $props()

  const sections = $derived(sentSections(parts))
  const headerRows = $derived(sections.headers?.rows ?? [])
  const bodies = $derived(sections.bodies)
  const bodyName = $derived(bodyLabel(kind, bodies.length))
  const headerName = $derived(headersLabel(kind))
  const partTabs = $derived<TabItem[]>([
    ...(bodies.length ? [{ id: 'body', label: bodyName }] : []),
    ...(sections.headers ? [{ id: 'headers', label: headerName, count: headerRows.length }] : []),
  ])

  // The part in front: the body when there is one, else the headers.
  let picked = $state<'body' | 'headers' | ''>('')
  const part = $derived<'body' | 'headers'>(picked === 'headers' && sections.headers ? 'headers' : picked === 'body' && bodies.length ? 'body' : bodies.length ? 'body' : 'headers')

  let query = $state('')
  let headerQuery = $state('')

  // How the body is read: a JSON body three ways, any other text as it is.
  const views = $derived(bodies.length ? bodyViews(bodies[0].code ?? '') : [])
  let chosen = $state(remembered)
  const view = $derived(views.some((v) => v.id === chosen) ? chosen : 'pretty')
  function pickView(id: string) {
    chosen = remembered = id
  }

  interface Shown {
    part: PartView
    text: string
    lang: CodeLang
    tree: object | undefined
    big: boolean
    hits: number
    segments: { text: string; cls: string; hit?: boolean }[]
  }
  // Each body as it is read now: the text in the view chosen, coloured, with the matches of the search cut out.
  const shown = $derived<Shown[]>(
    bodies.map((b) => {
      const code = b.code ?? ''
      const text = view === 'compact' ? (compactJson(code) ?? code) : code
      const lang = knownLang(b.lang) ?? guessLang(text)
      const big = text.length > HIGHLIGHT_LIMIT
      const marked = big ? { segments: [], hits: 0 } : markSegments(highlight(text, lang), query)
      return { part: b, text, lang, tree: view === 'tree' ? jsonTree(code) : undefined, big, ...marked }
    }),
  )
  const treeShown = $derived(view === 'tree' && shown.some((s) => s.tree !== undefined))
  const hitCount = $derived(treeShown ? shown.reduce((n, s) => n + (s.tree ? matchPaths(s.tree, query.trim()).length : 0), 0) : shown.reduce((n, s) => n + s.hits, 0))
  const searching = $derived(query.trim() !== '')

  // Enter and the arrows go from one match to the next in the text; in the tree the matches are all that is left of it.
  let bodyEl = $state<HTMLElement>()
  let hitAt = $state(-1)
  $effect(() => {
    query
    view
    hitAt = -1
  })
  function goHit(back: boolean) {
    const marks = bodyEl?.querySelectorAll<HTMLElement>('mark.hit')
    if (!marks?.length) return
    hitAt = back ? (hitAt <= 0 ? marks.length - 1 : hitAt - 1) : (hitAt + 1) % marks.length
    marks.forEach((m, i) => m.classList.toggle('cur', i === hitAt))
    marks[hitAt].scrollIntoView({ block: 'center' })
  }

  const totalSize = $derived(bodies.length ? sizeOfText(bodies.map((b) => compactJson(b.code ?? '') ?? b.code ?? '').join('')) : '')
  const heading = (i: number) => (bodies.length > 1 ? `${bodyLabel(kind, 1)} ${i + 1}` : '')
</script>

<div class="sent">
  {#if sections.line}
    <div class="strip" role="group" aria-label="The request as sent">
      {#if sections.line.method}<Verb verb={sections.line.method} compact />{/if}
      <code class="url">{sections.line.url}</code>
      <span class="grow"></span>
      {#if sections.headers}<span class="fig" title="Headers sent">{headerRows.length} {headerRows.length === 1 ? 'header' : 'headers'}</span>{/if}
      {#if totalSize}<span class="fig" title="Size of what was sent">{totalSize}</span>{/if}
      <CopyButton small variant="ghost" text={sections.line.url} what="the address" label="Copy URL" />
    </div>
  {/if}

  {#if partTabs.length}
    <div class="viewbar">
      {#if partTabs.length > 1}
        <Tabs label="Request part" bare size="sm" items={partTabs} active={part} onpick={(id) => (picked = id === 'headers' ? 'headers' : 'body')} />
      {/if}
      {#if part === 'headers'}
        <span class="grow"></span>
        <input class="narrow" type="search" placeholder="Filter {headerName.toLowerCase()}" aria-label="Filter {headerName.toLowerCase()}" bind:value={headerQuery} spellcheck="false" />
      {:else}
        <input type="search" placeholder="Search the {bodyName.toLowerCase()}" aria-label="Search the {bodyName.toLowerCase()}" bind:value={query} spellcheck="false" onkeydown={(e) => e.key === 'Enter' && goHit(e.shiftKey)} />
        {#if searching}
          <span class="muted-note hitcount" role="status">{hitCount ? `${hitAt >= 0 ? hitAt + 1 + ' of ' : ''}${hitCount}${treeShown && hitCount >= MATCH_LIMIT ? '+' : ''}` : 'No matches'}</span>
          {#if !treeShown}
            <Button small variant="ghost" disabled={!hitCount} title="Previous match (Shift+Enter)" onclick={() => goHit(true)}>↑</Button>
            <Button small variant="ghost" disabled={!hitCount} title="Next match (Enter)" onclick={() => goHit(false)}>↓</Button>
          {/if}
        {/if}
        {#if views.length}<span class="formats"><Segmented label="Body format" items={views} value={view} onpick={pickView} /></span>{/if}
      {/if}
    </div>
  {/if}

  {#if part === 'headers' && sections.headers}
    <div class="body sheet"><Parts parts={[sections.headers]} query={headerQuery} sheet /></div>
  {:else if bodies.length}
    <div class="body" bind:this={bodyEl}>
      {#each shown as s, i (i)}
        {#if heading(i)}<h5>{heading(i)}</h5>{/if}
        {#if s.tree}
          <div class="well mono" role="tree" aria-label={bodyName}>
            <JsonNode value={s.tree} name="$" path="$" selected="" query={query.trim()} visible={searching ? visiblePaths(s.tree, query.trim(), childPath) : null} onpick={() => {}} deep />
          </div>
        {:else if s.big}
          <div class="well"><Code text={s.text} lang={s.lang} /></div>
        {:else}
          <div class="well mono"><pre class="code">{#each s.segments as seg, n (n)}{#if seg.hit}<mark class="hit">{seg.text}</mark>{:else if seg.cls}<span class={seg.cls}>{seg.text}</span>{:else}{seg.text}{/if}{/each}</pre></div>
        {/if}
      {/each}
      {#if sections.rest.length}<div class="rest"><Parts parts={sections.rest} /></div>{/if}
    </div>
  {:else if !sections.headers}
    <p class="muted-note none">This request sent no headers and no body.</p>
  {/if}
</div>

<style>
  .sent { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  /* The strip: the verb and where it went, then the size, as the response's strip says its status and time. */
  .strip { flex: none; display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-3); padding: var(--sp-1) var(--sp-1) var(--sp-1) var(--sp-2); border-bottom: 1px solid var(--line); -webkit-user-select: text; user-select: text; }
  .url { font: var(--fs-sm) var(--mono); overflow-wrap: anywhere; min-width: 0; }
  .fig { color: var(--muted); font-size: var(--fs-sm); white-space: nowrap; }
  .grow { flex: 1; }
  .viewbar { flex: none; display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-2); min-height: var(--ctl-h); border-bottom: 1px solid var(--line); }
  .viewbar input { flex: 1; min-width: 120px; padding: var(--sp-1) var(--sp-2); margin-bottom: var(--sp-1); }
  .viewbar input.narrow { flex: 0 1 190px; }
  .formats { display: flex; margin: 0 0 var(--sp-1) auto; }
  .hitcount { font-size: var(--fs-sm); white-space: nowrap; }
  .body { flex: 1; min-height: 0; overflow: auto; }
  .mono { font: var(--fs-sm)/1.6 var(--mono); -webkit-user-select: text; user-select: text; }
  /* The body in a well of its own, as the response's. */
  .well { background: var(--sunk); border: 1px solid var(--line); border-radius: var(--r-lg); padding: var(--sp-2); }
  .well + .well, h5 + .well { margin-top: 0; }
  h5 { margin: var(--sp-2) 0 var(--sp-1); color: var(--muted); font-size: var(--fs-xs); font-weight: var(--fw-strong); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  h5:first-child { margin-top: 0; }
  .code { margin: 0; padding: 0; background: none; border: 0; font: inherit; line-height: 1.6; white-space: pre-wrap; word-break: break-word; -webkit-user-select: text; user-select: text; }
  .well :global(.code) { overflow: visible; background: none; border: 0; padding: 0; line-height: 1.6; }
  mark.hit { background: var(--warn-t); color: inherit; border-radius: var(--r-sm); }
  mark.hit:global(.cur) { background: var(--tint-sel); box-shadow: 0 0 0 1px var(--accent); }
  .sheet { border: 1px solid var(--line); border-radius: var(--r-lg); }
  .rest { margin-top: var(--sp-2); }
  .none { margin: var(--sp-2) var(--sp-1); }
</style>
