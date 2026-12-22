import { describe, expect, it } from 'vitest'
// @ts-ignore
import screen from './CollectionScreen.svelte?raw'

// Before: the overview listed file paths, and the same names a second time under Export, one long "as it stands, with
// its overlays applied" row for each. These tests read the source: the page is a screen of the app and needs the
// backend to draw.
const source: string = screen

describe('the overview of a collection', () => {
  // Before: the two buttons were inside the <h2>, so they took the heading's size.
  it('should keep Edit details and Review changes beside the heading, not in it', () => {
    expect(source).toContain('<h2>{page.about.name}</h2>')
    expect(source).not.toMatch(/<h2>((?!<\/h2>)[^\n])*<Button/)
  })

  it('should name each document, say its kind and where it came from, and keep the file as a tooltip', () => {
    expect(source).toContain('<span title={d.file}>{d.name}</span>')
    expect(source).toContain('<span class="kind">{d.kind}</span>')
    expect(source).toContain('documentOrigin(d.origin)')
    expect(source).not.toContain('<code>{s}</code>')
  })

  it('should say how many requests match a document, and mark one with none, without calling it safe to lose', () => {
    expect(source).toContain('{#if d.orphan}<span class="kind orphan"')
    expect(source).toContain("plural(d.requests, 'request')")
    expect(source).toContain('no request uses it')
    expect(source).not.toContain('Remove… is safe')
    expect(source).not.toContain('no requests left')
  })

  it('should put Save and Remove on the document row, and ask before removing one', () => {
    expect(source).toContain('saveExport(d.export)')
    expect(source).toContain('removeDescription(d)')
    expect(source).toContain('CollectionService.RemoveDescription(id, d.file)')
    expect(source).toMatch(/ui\.confirm\(\s*`Remove \$\{d\.name\}\?`/)
    expect(source).toContain('This cannot be undone.')
  })

  it('should fold a long list of documents behind a summary of what is in it, and show a short one open', () => {
    expect(source).toContain('page.about.documents.length > FOLD_DOCUMENTS')
    expect(source).toMatch(/<details use:folding class="rules">\s*<summary>\{kindSummary\(page\.about\.documents\)\}<\/summary>/)
  })

  // Before: the kept documents and the generated ones were two lists with different words and different buttons.
  it('should list every document once, in one list, and not a second list of the generated ones', () => {
    expect(source).not.toContain('<h3>Generated from your requests</h3>')
    expect(source).not.toContain('<h3>Imported documents</h3>')
    expect(source.match(/\{@render documentRows\(/g)?.length).toBe(2) // folded or open: the same snippet
    expect(source).toContain('The documents Flowi writes are not checked')
  })

  // Before: the first tab held the API descriptions and Export, and the requests were on the second.
  it('should open on the requests and keep the files in a Documents tab of their own', () => {
    expect(source).toContain("let tab = $state('overview')")
    expect(source).toMatch(/id: 'overview', label: 'Overview'[\s\S]*id: 'variables'[\s\S]*id: 'uses'[\s\S]*id: 'health'[\s\S]*id: 'documents', label: 'Documents'/)
    const overview = source.slice(source.indexOf("tab === 'overview'"), source.indexOf("tab === 'variables'"))
    expect(overview).toContain('<h3>Endpoints</h3>')
    expect(overview).not.toContain('Imported documents')
    expect(overview).not.toContain('saveExport')
  })

  it('should keep every document, the generated ones and the checks on them in the Documents tab', () => {
    const documents = source.slice(source.indexOf("tab === 'documents'"), source.indexOf('{/if}\n  {/if}\n</ScreenPage>'))
    expect(documents).toContain('<h3>Documents')
    expect(documents).toContain('page.about.documents')
    expect(documents).not.toContain('page.about.exports')
    expect(documents).not.toContain('page.about.specs')
    expect(documents).toContain('<h3>Document checks')
    expect(documents).toContain('Rules (')
    expect(documents).toContain('page.about.notIncluded')
  })

  // Before: the checks were one flat list capped at 40, with "no tag" repeated for every operation and nothing to click.
  it('should explain each rule once, then list the places, which open the request and the wording editor', () => {
    const documents = source.slice(source.indexOf("tab === 'documents'"), source.indexOf('{/if}\n  {/if}\n</ScreenPage>'))
    expect(documents).toContain('page.state.spec as g')
    expect(documents).toContain('{g.about}')
    expect(documents).not.toContain('showAllSpec')
    const places = source.slice(source.indexOf('{#snippet findingPlaces'), source.indexOf('{#snippet linkRows'))
    expect(places).toContain('open(p.node)')
    expect(places).toContain('Edit wording…')
    expect(places).toContain('fixableByWording(g.rule)')
  })

  // Before: the Health tab measured only requests imported from a document, listed "no flow calls it" with the failures,
  // and put a file that cannot be read last.
  it('should list problems first, apart from what is not exercised, then every request, and leave the document checks out', () => {
    const health = source.slice(source.indexOf("tab === 'health'"), source.indexOf("tab === 'documents'"))
    const order = ['<h3>Needs attention', 'Not exercised (', '<h3>Requests', '<h3>Flows'].map((h) => health.indexOf(h))
    expect(order.every((i) => i >= 0)).toBe(true)
    expect(order).toEqual([...order].sort((a, b) => a - b))
    expect(health).toContain('page.endpoints')
    expect(health).not.toContain('page.state.operations')
    expect(health).not.toContain('<h3>Coverage</h3>')
    expect(health).not.toContain('Document checks')
  })

  // Before: a flow's drift check asked once in general words, or not at all, and a request could not be checked.
  it('should ask before every drift check, naming what it would change, and say how a request is checked', () => {
    expect(source).toContain('CollectionService.DriftWrites(id, flow)')
    expect(source).toContain('flowCheckQuestion(')
    expect(source).toContain('requestCheckQuestion(e.path, e.writes')
    expect(source).toContain('CollectionService.CheckRequestDrift(id, e.node)')
    expect(source).toContain('q.danger')
    expect(source).not.toContain('onclick={() => checkDrift(f.node)}')
    expect(source).not.toContain('onclick={checkAll}')
  })

  // Before: Setup listed the variables and the environments apart, and the secrets were on Uses, so no page said what a
  // name comes to under the environment in use.
  it('should show every name with its value under the chosen environment, and keep the secrets out of Uses', () => {
    const variables = source.slice(source.indexOf("tab === 'variables'"), source.indexOf("tab === 'uses'"))
    expect(source).toContain('CollectionService.VariableTable(id, app.tree?.selected')
    expect(variables).toContain('<table class="names">')
    expect(variables).toContain('Open Secrets')
    expect(variables).toContain('<h3>Collection variables</h3>')
    const uses = source.slice(source.indexOf("tab === 'uses'"), source.indexOf("tab === 'health'"))
    expect(uses).not.toContain('Secrets')
  })

  // Before: Uses listed bare names, so the default authentication looked as unused as one nobody names, and Depends on sat
  // on the Overview with only whether each was open.
  it('should say where each shared part is used, and keep Depends on with them on Uses', () => {
    const overview = source.slice(source.indexOf("tab === 'overview'"), source.indexOf("tab === 'variables'"))
    const uses = source.slice(source.indexOf("tab === 'uses'"), source.indexOf("tab === 'health'"))
    expect(overview).not.toContain('Depends on')
    expect(uses).toContain('authUseText(a)')
    expect(uses).toContain('overlayUseText(o)')
    expect(uses).toContain('blueprintText(b)')
    expect(uses).toContain('<h3>Depends on</h3>')
    expect(uses).toContain('dependencyText(d)')
  })

  // Before: the plan was a list of what "reaches outside" the collection, which the engine already refuses; the useful
  // question is whether the files the requests name are there.
  it('should list the files the requests read and say which are not there', () => {
    const uses = source.slice(source.indexOf("tab === 'uses'"), source.indexOf("tab === 'health'"))
    expect(uses).toContain('<h3>Files it reads</h3>')
    expect(uses).toContain('filesSummary(page.uses.files)')
    expect(uses).toContain('fileStateText(f)')
  })

  // Before: nothing on the page said what schemas were stored, or where two of them disagreed.
  it('should put the stored schemas side by side without saying two shapes are the same thing', () => {
    const schemas = source.slice(source.indexOf("tab === 'schemas'"), source.indexOf('<style>'))
    expect(source).toContain("{ id: 'schemas', label: 'Schemas'")
    expect(schemas).toContain('Shapes in more than one request')
    expect(schemas).toContain('Fields that are not always the same type')
    expect(schemas).toContain('that is for you to decide')
    expect(schemas).toContain('without a schema')
  })

  // Before: nothing said where the value of an input came from, and a guess could not be told from a fact.
  it('should offer to confirm or reject a suggestion, never a wired one, and keep decisions in the collection', () => {
    const schemas = source.slice(source.indexOf("tab === 'schemas'"), source.indexOf('<style>'))
    expect(schemas).toContain('<h3>Where inputs come from')
    expect(schemas).toContain("{#if c.status === 'suggested'}")
    expect(schemas).toContain('decideLink(i, c, false)')
    expect(schemas).toContain('decideLink(i, c, true)')
    expect(schemas).toContain('link-decisions.yaml')
    expect(schemas).toContain('it is a note, not a flow step')
    expect(schemas).toContain('the values themselves are never shown here')
    expect(source).toContain('CollectionService.DecideLink(id, i.request, i.name, c.from, c.field, rejected)')
  })
})
