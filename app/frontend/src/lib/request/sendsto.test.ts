import { describe, expect, it } from 'vitest'
import type { ChainPlan } from '$lib/flow/chain'
import { ADDRESS_BUTTON_LABEL, addressButtonShown, addressMark, addressMarkNote, candidatesFor, isGuarded, kindWords, pieceLabel, pieceStyle, pieceText, rowNote, rowText, type SendPiece, type SendsTo, type VarRow } from './sendsto'

const piece = (source: SendPiece['source'], text: string, expr = 'x'): SendPiece => ({ source, text, expr })

describe('the parts of the Sends to line', () => {
  it('shows a missing value as its name in angle marks, and any other part as the text Go sent', () => {
    // Before: nothing showed what a request would send, so a missing value was found by sending it.
    expect(pieceText(piece('missing', '', 'sku'))).toBe('⟨sku⟩')
    expect(pieceText(piece('env', 'cus_1042', 'customer_id'))).toBe('cus_1042')
    expect(pieceText(piece('secret', '••••••', 'secret.token'))).toBe('••••••')
  })

  it('tints each source from theme tokens, never a colour of its own, and marks a missing one with a dashed edge', () => {
    const styles = (['text', 'env', 'value', 'secret', 'generator', 'missing'] as const).map(pieceStyle)

    expect(styles[0]).toBe('')
    for (const s of styles) expect(s).not.toMatch(/#[0-9a-f]{3,6}\b|rgb\(/i)
    expect(styles[3]).toContain('var(--data)')
    expect(styles[5]).toContain('dashed')
    expect(styles[1]).not.toContain('dashed')
  })

  it('names a secret without its value and a value with it, for a screen reader', () => {
    expect(pieceLabel(piece('secret', '••••••', 'secret.token'), 'staging')).not.toContain('••••')
    expect(pieceLabel(piece('env', 'cus_1042', 'customer_id'), 'staging')).toContain('cus_1042')
    expect(pieceLabel(piece('missing', '', 'sku'), 'staging')).toContain('no value in staging')
  })
})

describe('the cells of the variable card', () => {
  const row = (state: string, value = '', source = ''): VarRow => ({ environment: 'staging', state, value, source, current: false })

  it('says a value, "(empty)", the mask for a secret that holds one, and "not set" for the rest', () => {
    expect(rowText(row('set', 'https://s.test'))).toBe('https://s.test')
    expect(rowText(row('set', ''))).toBe('(empty)')
    expect(rowText(row('secret', '••••••'))).toBe('••••••')
    expect(rowText(row('secret-unset'))).toBe('not set')
    expect(rowText(row('missing'))).toBe('not set')
  })

  it('says where an inherited value comes from and nothing for the others', () => {
    expect(rowNote(row('inherited', 'eu', 'base'))).toBe('from base')
    expect(rowNote(row('set', 'eu'))).toBe('')
  })

  it('warns that a plain variable or a secret has no value, but not a generator', () => {
    expect(kindWords('env', false)).toBe('no value')
    expect(kindWords('secret', false)).toBe('no value')
    expect(kindWords('env', true)).toBe('environment variable')
    expect(kindWords('generator', false)).toBe('generator')
    // A name read as env.x that is a secret there is called one.
    expect(kindWords('env', true, true)).toBe('secret')
  })
})

describe('the requests offered for a missing value', () => {
  const plan = (inputs: unknown[]) => ({ chain: { steps: [{ id: 'goal', goal: true, inputs }, { id: 'other', goal: false, inputs: [{ name: 'sku', options: [] }] }] } }) as unknown as ChainPlan
  const input = (name: string, options: unknown[]) => ({ name, options })

  it('lists the other steps that the chain builder says supply that input of the goal, not a typed value or a flow input', () => {
    const got = candidatesFor(
      plan([
        input('sku', [
          { kind: 'step', from: 'list-orders', field: 'body[0].sku', status: 'confirmed' },
          { kind: 'step', from: 'catalog', field: 'body.sku', status: 'suggested' },
          { kind: 'flow', from: '', field: '', status: '' },
          { kind: 'literal', from: '', field: '', status: '' },
        ]),
      ]),
      'sku',
    )

    expect(got).toEqual([
      { from: 'list-orders', field: 'body[0].sku', confidence: 'confirmed' },
      { from: 'catalog', field: 'body.sku', confidence: 'suggested' },
    ])
  })

  // Before: the card said "orders/create $.id", the schema's half of the path; the value that is sent is body.id.
  it('names the whole path of the value, as the flow reads it from the response', () => {
    const got = candidatesFor(plan([input('order_id', [{ kind: 'step', from: 'orders/create', field: '$.id', status: 'suggested' }, { kind: 'step', from: 'orders/list', field: '$.items[].id', status: 'suggested' }])]), 'order_id')

    expect(got.map((c) => c.field)).toEqual(['body.id', 'body.items[0].id'])
  })

  it('offers nothing for a name the goal does not read', () => {
    expect(candidatesFor(plan([input('token', [])]), 'sku')).toEqual([])
  })
})

describe('the resolved address button', () => {
  const sends = (pieces: SendPiece[], over: Partial<SendsTo> = {}): SendsTo => ({ environment: 'staging', pieces, text: '', error: '', ...over })
  const plain = sends([piece('text', 'https://api.test/items', '')])
  const withVar = sends([piece('text', 'https://api.test/items/', ''), piece('env', '42', 'example_id')])
  const missing = sends([piece('text', 'https://api.test/items/', ''), piece('missing', '', 'example_id')])
  const failed = sends([], { error: 'unterminated {{' })

  it('is there when the URL has a variable or cannot be worked out, and not for a plain address', () => {
    // Before: a permanent row under the bar said "Sends to" for these requests, and the bar had no way to ask on demand.
    expect(addressButtonShown(withVar)).toBe(true)
    expect(addressButtonShown(missing)).toBe(true)
    expect(addressButtonShown(failed)).toBe(true)
    expect(addressButtonShown(plain)).toBe(false)
    expect(addressButtonShown(null)).toBe(false)
  })

  it('has no mark when all is well, a warn mark in a protected environment, and a missing mark for a missing value or an error', () => {
    expect(addressMark(withVar, [])).toBe('')
    expect(addressMark(withVar, ['production'])).toBe('')
    expect(addressMark(withVar, ['staging'])).toBe('warn')
    expect(addressMark(missing, [])).toBe('missing')
    expect(addressMark(failed, [])).toBe('missing')
    expect(addressMark(null, ['staging'])).toBe('')
  })

  it('lets a missing value or an error outrank the protected environment, and gives no mark where there is no button', () => {
    expect(addressMark(missing, ['staging'])).toBe('missing')
    expect(addressMark(failed, ['staging'])).toBe('missing')
    expect(addressMark(plain, ['staging'])).toBe('')
  })

  it('says the mark in words, so it is not told by colour alone', () => {
    expect(addressMarkNote(withVar, '')).toBe('')
    expect(addressMarkNote(withVar, 'warn')).toContain('staging asks before')
    expect(addressMarkNote(missing, 'missing')).toBe('A variable has no value')
    expect(addressMarkNote(failed, 'missing')).toContain('cannot be worked out')
    expect(ADDRESS_BUTTON_LABEL).toBe('Show the address with variables filled in')
  })

  it('knows when the environment asks before writes', () => {
    expect(isGuarded(withVar, ['staging'])).toBe(true)
    expect(isGuarded(withVar, ['production'])).toBe(false)
    expect(isGuarded(sends([], { environment: '' }), [''])).toBe(false)
    expect(isGuarded(null, ['staging'])).toBe(false)
  })
})
