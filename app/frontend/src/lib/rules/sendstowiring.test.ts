import { describe, expect, it } from 'vitest'

describe('variables you can see', () => {
  // Before: a {{customer_id}} was text; what the request would really send, and what the variable was in each environment, was found in the environment screens.
  it('should show the resolved address in a popover from a button in the address bar, asked of Go and asked again after an edit or an environment change', async () => {
    // Before: a permanent "Sends to" row sat under the address bar and mostly repeated the URL.
    const editor = (await import('../../components/request/RequestEditor.svelte?raw')).default as string
    const line = (await import('../../components/request/ResolvedAddress.svelte?raw')).default as string

    expect(editor).not.toContain('SendsTo')
    expect(editor).toContain('<ResolvedAddress {view} />')
    // Inside the bar (.addr), after the address field and before the connection test: no row of its own.
    // The controls on the address sit inside the field, after the address, and the eye comes first of them.
    expect(editor.indexOf("{@render tools('http')}")).toBeGreaterThan(editor.indexOf('<div class="url">'))
    expect(editor.indexOf('<ResolvedAddress {view} />')).toBeLessThan(editor.indexOf('<ConnectionTest {node} info={view.connection} {kind} />'))
    expect(line).toContain('RequestService.SendsTo(view.node)')
    expect(line).toContain('void app.tree')
    expect(line).toContain('if (stale) return')
    expect(line).toContain('class:swap={changed}')
    expect(line).toContain('{#if shown && sends}')
    expect(line).toContain('addressButtonShown(sends)')
  })

  it('should open a Popover from an IconButton, with the tooltip and the mark, and keep no raw button', async () => {
    const line = (await import('../../components/request/ResolvedAddress.svelte?raw')).default as string

    expect(line).toContain('<IconButton icon="eye"')
    expect(line).toContain('ADDRESS_BUTTON_LABEL')
    expect(line).toContain('aria-haspopup="dialog"')
    expect(line).toContain('<Popover ')
    expect(line).toContain('onclose={() => (at = null)}')
    expect(line).not.toContain('<button')
    // The mark is a dot, hidden from a screen reader: its words are in the button's name.
    expect(line).toContain('<span class="dot {mark}" aria-hidden="true">')
    expect(line).toContain('{#if mark}')
  })

  it('should fade the address with the motion tokens, and not at all under reduced motion', async () => {
    const line = (await import('../../components/request/ResolvedAddress.svelte?raw')).default as string
    const css = line.slice(line.indexOf('<style>'))

    // Before: the swap ran 180 ms (--t-base); the mockup's value swap takes 520 ms, a third of the wash token.
    expect(css).toContain('animation: sendsto-swap calc(var(--t-wash) / 3)')
    // app.css zeroes --t-base and every animation duration under prefers-reduced-motion; the popover adds no motion of its own.
    expect(css).not.toMatch(/\d+ms|\d+s\b/)
    expect(css).not.toMatch(/#[0-9a-f]{3,6}\b|rgb\(/i)
  })

  it('should open the same card from the popover, the missing bar and the Variables tab', async () => {
    const line = (await import('../../components/request/ResolvedAddress.svelte?raw')).default as string
    const bar = (await import('../../components/env/MissingBar.svelte?raw')).default as string
    const screen = (await import('../../components/screens/CollectionScreen.svelte?raw')).default as string
    const link = (await import('../../components/env/VariableLink.svelte?raw')).default as string

    expect(line).toContain('<VariableLink expr={p.expr}')
    expect(bar).toContain('<VariableLink expr={v.expr}')
    expect(screen).toContain('<VariableLink expr="{n.namespace}.{n.name}"')
    expect(link).toContain('<VariableCard {expr}')
  })

  it('should read the card from Go, set a secret through the vault and a plain variable through the environment, and offer the chain builder', async () => {
    const card = (await import('../../components/env/VariableCard.svelte?raw')).default as string

    expect(card).toContain('RequestService.VariableCard(expr)')
    expect(card).toContain('askSecret({ use: expr, name, fixedName: true, value, forEnv: environment, needsValue: true })')
    expect(card).toContain('RequestService.SetVariable(card.environment, card.name, typed)')
    expect(card).toContain('CollectionService.PlanChain(')
    expect(card).toContain('buildChain(reach')
    // A secret is typed into a masked field and its value never shown back.
    expect(card).toContain('secret={secret}')
    expect(card).not.toContain('SecretsService.Reveal')
  })

  it('should ask before a write in a protected environment with the existing confirmation, not a second guard', async () => {
    // The environment's "Ask before writes" flag and its dialog already guard a send; the popover only says it is on.
    const editor = (await import('../../components/request/RequestEditor.svelte?raw')).default as string
    const line = (await import('../../components/request/ResolvedAddress.svelte?raw')).default as string

    expect(editor).toContain('sendNeedsConfirm(env, app.tree?.protected ?? [], shape)')
    expect(line).toContain('asks before writes')
    expect(line).toContain('app.tree?.protected')
    expect(line).toContain('isGuarded(sends, protectedEnvs)')
  })

  it('should tint variables in the body editor by source as marks over the text, and open the card only on Ctrl or Cmd click', async () => {
    // Before: every {{template}} in the body was tinted alike, and typing, selecting and pasting around a chip widget would have been fragile.
    const editor = (await import('../../components/code/CodeEditor.svelte?raw')).default as string
    const area = (await import('../../components/code/CodeArea.svelte?raw')).default as string
    const request = (await import('../../components/request/RequestEditor.svelte?raw')).default as string

    expect(editor).toContain('Decoration.mark({ class: `tok-var-${r.source}`')
    expect(editor).not.toContain('Decoration.replace')
    expect(editor).toContain('if (!el || !(e.ctrlKey || e.metaKey) || !onvariable) return false')
    expect(area).toContain('<VariableCard expr={card.expr} node={cardNode}')
    expect(request).toContain('cardNode={node}')
  })
  it('should open the card from the address bar and the key-value fields too, by Ctrl or Cmd click and by Alt+Enter', async () => {
    // Before: only the body editor and the row under the address could open the card; the address, a header and a query value showed a chip and nothing more.
    const field = (await import('../../components/ui/TemplateField.svelte?raw')).default as string
    const rows = (await import('../../components/request/KVRows.svelte?raw')).default as string
    const request = (await import('../../components/request/RequestEditor.svelte?raw')).default as string

    expect(field).toContain('<VariableCard expr={card.expr} node={cardNode}')
    expect(field).toContain('isShowVariableKey(e)')
    expect(field).toContain('(e.ctrlKey || e.metaKey) && inSync ? chipAt(')
    expect(field).toContain('class="p-{s.part}{s.source ? ` v-${s.source}` : \'\'}"')
    expect(rows).toContain('<TemplateField {cardNode}')
    expect(request).toMatch(/oninput=\{\(t\) => RequestService\.SetURL\(node, t\)\}\s+onenter=\{\(\) => send\(\)\}\s+cardNode=\{node\}/)
    expect(request.match(/<KVRows cardNode=\{node\} spans=/g)?.length).toBeGreaterThanOrEqual(3)
  })

  it('should open the card from the keyboard in the code editor, and say so when the caret is outside a variable', async () => {
    // Before: the code editor opened the card only on a Ctrl- or Cmd-click.
    const editor = (await import('../../components/code/CodeEditor.svelte?raw')).default as string

    expect(editor).toContain("keymap.of([{ key: 'Alt-Enter', run: showVariable }])")
    expect(editor).toContain('variableAt(v.state.doc.toString(), head)')
    expect(editor).toContain('ui.toast(NO_VARIABLE_HERE)')
    // Without an owner for the card the key is the editor's own.
    expect(editor).toContain('if (!onvariable) return false')
  })

  it('should close the card with Escape and give focus back to the field it came from', async () => {
    // The card is a Popover: Escape closes it, and the modal action returns focus to what had it.
    const popover = (await import('../../components/ui/Popover.svelte?raw')).default as string
    const modal = (await import('$lib/ui/modal.ts?raw')).default as string

    expect(popover).toContain("e.key === 'Escape'")
    expect(popover).toContain('use:modal')
    expect(modal).toContain('before.focus()')
  })
})
