import { describe, expect, it } from 'vitest'
import { type Chain, type ChainInput, type ChainShape, type ChainPlan, type ChainSource, type ChainStep, evidenceLine, canCreate, coverOptions, coverValue, runOptions, runValue, shapeLabel, sourceGroups, chainSummary, cleanupText, groupGoals, inputChip, relatedLede, relatedRole, optionLabel, bodyPath, pickId, pickOf, wireParts, wireText, writesNote, writesText } from './chain'
import { type ChainTry, type ChainTryStep, canCleanUp, canTry, millisText, progressStep, tryKey, trySignature, tryStatusText, tryTone, tryValueText } from './chain'

const step = (o: Partial<ChainSource>): ChainSource => ({ key: 'step|orders/create|$.id', kind: 'step', from: 'orders/create', node: 'n', field: '$.id', status: 'confirmed', band: '', reasons: ['you confirmed it'], name: 'Create order', how: '', ...o })
const flow: ChainSource = { key: 'flow', kind: 'flow', from: '', node: '', field: '', status: '', band: '', reasons: [], name: '', how: '' }
const literal: ChainSource = { key: 'literal', kind: 'literal', from: '', node: '', field: '', status: '', band: '', reasons: [], name: '', how: '' }
const input = (o: Partial<ChainInput> = {}): ChainInput => ({ name: 'order_id', where: ['url'], state: 'confirmed', options: [step({}), flow, literal], chosen: step({}), choose: false, guess: false, value: '', expr: '{{nodes.create.body.id}}', typed: '', token: false, unseen: [], ...o })
const aStep = (o: Partial<ChainStep> = {}): ChainStep => ({ id: 'get', request: 'orders/get', node: 'n', name: 'Get', method: 'GET', writes: '', goal: true, extra: false, cleanup: false, undoes: '', inputs: [input()], role: '', loop: false, listen: false, poll: false, page: false, after: false, over: '', ...o })
const chain = (o: Partial<Chain> = {}): Chain => ({ goal: 'orders/get', steps: [aStep({ id: 'create', request: 'orders/create', method: 'POST', writes: 'POST', goal: false, inputs: [] }), aStep()], flowInputs: [], cleanups: [], related: [], writes: ['create'], guesses: 0, choices: 0, notes: [], kind: 'look', checks: [], triggers: [], rows: [], each: '', shapes: [], pages: null, poll: null, ...o })
const plan = (o: Partial<ChainPlan> = {}): ChainPlan => ({ chain: chain(), collection: 'C1', collectionName: 'Shop', environment: 'staging', name: 'reach-get', file: 'flows/reach-get.arazzo.yaml', source: '', problems: [], blocked: '', edits: [], ...o })

describe('the chain builder words', () => {
  it('says how sure each source is, from a fact to a guess to nothing at all', () => {
    expect(inputChip(input({ chosen: step({ status: 'wired' }) })).text).toBe('a flow feeds it')
    expect(inputChip(input()).text).toBe('confirmed')
    expect(inputChip(input({ chosen: step({ status: 'suggested', reasons: ['the name matches: id'] }) })).title).toContain('the name matches: id')
    expect(inputChip(input({ chosen: flow })).text).toBe('needs a value')
    expect(inputChip(input({ chosen: literal })).text).toBe('typed')
  })

  // Before: several sources that fit looked like any other pick, with the first quietly used.
  it('marks an input that waits for a choice as one to choose, whatever else it holds', () => {
    const chip = inputChip(input({ choose: true, chosen: { ...flow, key: '', kind: '' }, state: 'ambiguous' }))

    expect(chip.text).toBe('choose one')
    expect(chip.tone).toBe('warn')
  })

  it('names a source by the request and field that supply it, and the other two by what they mean', () => {
    expect(optionLabel(step({}))).toBe('orders/create → body.id')
    expect(optionLabel(flow)).toBe('a value the flow asks for')
    expect(optionLabel(literal)).toBe('type a value…')
  })

  // Before: the select said "orders/create → $.id" and the canvas edge "create.body": neither named the whole path that is sent.
  it('names the whole path of the value a source supplies, as the flow reads it', () => {
    expect(bodyPath('$.id')).toBe('body.id')
    expect(bodyPath('$.items[].id')).toBe('body.items[0].id')
    expect(optionLabel(step({ field: '$.items[].id' }))).toBe('orders/create → body.items[0].id')
    expect(wireParts(input())).toEqual({ name: 'order_id', step: 'create', path: 'body.id' })
    expect(wireParts(input({ expr: '{{inputs.customer_id}}' })).path).toBe('inputs.customer_id')
  })

  it('writes a wire without its braces, and says when the source is not chosen yet', () => {
    expect(wireText(input())).toBe('order_id ← create.body.id')
    expect(wireText(input({ expr: '' }))).toBe('order_id ← (choose a source)')
  })

  it('counts steps, wires, guesses and what is left to choose', () => {
    expect(chainSummary(chain())).toBe('2 steps · 1 wire')
    expect(chainSummary(chain({ guesses: 1, choices: 2 }))).toBe('2 steps · 1 wire · 1 from a guess · 2 to choose')
  })

  it('names the steps that change data and how, and says where', () => {
    expect(writesText(chain())).toBe('create (POST)')
    expect(writesNote(chain(), 'staging')).toBe('Sending this flow changes data on staging, every time it runs: create (POST).')
    expect(writesNote(chain(), '')).toContain('on the server the environment names')
  })

  it('has no warning for a chain of reads', () => {
    const reads = chain({ steps: [aStep()], writes: [] })

    expect(writesNote(reads, 'staging')).toBe('')
  })

  it('describes a cleanup by what it undoes and why it fits', () => {
    const text = cleanupText({ request: 'orders/cancel', node: 'n', method: 'DELETE', undoes: 'orders/create', chosen: false, reasons: 'it reads order_id, which orders/create returns as $.id' })

    expect(text).toBe('Add orders/cancel as the last step, to undo what orders/create makes. It reads order_id, which orders/create returns as $.id.')
  })

  it('lets a flow be created only when nothing blocks it', () => {
    expect(canCreate(plan())).toBe(true)
    expect(canCreate(plan({ blocked: 'Choose where 1 value comes from first.' }))).toBe(false)
    expect(canCreate(plan({ chain: chain({ steps: [] }) }))).toBe(false)
    expect(canCreate(null)).toBe(false)
  })
})

describe('the picks a select makes', () => {
  it('turns a chosen source into the pick Go takes, and a typed value keeps what was typed', () => {
    const i = input()

    expect(pickOf('orders/get', i, 'step|orders/create|$.id')).toEqual({ request: 'orders/get', input: 'order_id', source: 'step', from: 'orders/create', field: '$.id', value: '' })
    expect(pickOf('orders/get', i, 'flow')?.source).toBe('flow')
    expect(pickOf('orders/get', i, 'literal', 'o_42')).toEqual({ request: 'orders/get', input: 'order_id', source: 'literal', from: '', field: '', value: 'o_42' })
  })

  it('has no pick for an option that is not offered', () => {
    expect(pickOf('orders/get', input(), 'step|elsewhere|$.id')).toBeNull()
  })

  it('keeps one pick per input of one request', () => {
    expect(pickId('orders/get', 'order_id')).not.toBe(pickId('orders/cancel', 'order_id'))
  })
})

const tried = (o: Partial<ChainTryStep> = {}): ChainTryStep => ({ id: 'create', request: 'orders/create', name: 'Create', status: 'passed', millis: 70, sent: 'POST https://staging.shop.test/orders', http: 201, problem: '', code: '', values: [], writes: 'POST', cleanup: false, ...o })

describe('trying the draft', () => {
  it('writes a step result as its status, the answer of the server and the time', () => {
    expect(tryStatusText(tried())).toBe('passed · 201 · 70 ms')
    expect(tryStatusText(tried({ status: 'failed', http: 402, millis: 1500 }))).toBe('failed · 402 · 1.5 s')
    expect(tryStatusText(tried({ status: 'running', http: 0, millis: 0 }))).toBe('running')
    expect(tryStatusText(tried({ status: '' }))).toBe('not reached')
    expect(tryStatusText(tried({ status: 'skipped' }))).toBe('did not run')
  })

  it('marks a step with a shape and a colour: green passed, red failed, blue running, plain when it was not reached', () => {
    expect(['passed', 'failed', 'error', 'running', '', 'skipped', 'cancelled'].map((s) => tryTone(s as ChainTryStep['status']))).toEqual(['ok', 'bad', 'bad', 'info', '', '', ''])
  })

  it('shows a value, says "not seen" for one the run never got, and leaves a hidden one hidden', () => {
    expect(tryValueText({ input: 'order_id', from: 'nodes.create.body.id', value: 'o-9', masked: false, seen: true })).toBe('o-9')
    expect(tryValueText({ input: 'order_id', from: 'nodes.create.body.id', value: '', masked: false, seen: false })).toBe('not seen')
    expect(tryValueText({ input: 'token', from: 'nodes.login.body.token', value: '••••••', masked: true, seen: true })).toBe('••••••')
  })

  it('counts a duration in milliseconds under a second and in seconds above', () => {
    expect(millisText(70)).toBe('70 ms')
    expect(millisText(1234)).toBe('1.2 s')
  })

  // Before: a try's answer stayed on screen after a source was changed, so it showed values of a chain that was gone.
  it('goes stale when a source, a cleanup or a typed value changes, but not when the flow is renamed', () => {
    const base = { picks: [], cleanups: [], extras: [], inputs: { email: 'a@x.test' }, name: 'reach-get', each: '', check: '', trigger: '', shape: '', cover: '', pageIn: '', pageStop: '', pollOn: '', pollIs: '' }

    expect(trySignature({ ...base, name: 'other' })).toBe(trySignature(base))
    expect(trySignature({ ...base, cleanups: ['orders/cancel'] })).not.toBe(trySignature(base))
    expect(trySignature({ ...base, extras: ['orders/create'] })).not.toBe(trySignature(base))
    expect(trySignature({ ...base, inputs: { email: 'b@x.test' } })).not.toBe(trySignature(base))
  })

  it('can be tried with a taken name, but not while an input waits for a choice', () => {
    expect(canTry(plan({ blocked: 'it already exists' }))).toBe(true)
    expect(canTry(plan({ chain: chain({ choices: 1 }), blocked: 'Choose where 1 value comes from first.' }))).toBe(false)
    expect(canTry(plan({ chain: chain({ steps: [] }) }))).toBe(false)
    expect(canTry(null)).toBe(false)
  })

  it('keys a try by the request, as Go does, and shows a step from a progress event with nothing but its status and time', () => {
    expect(tryKey('C1', 'R2')).toBe('chain:C1:R2')
    expect(progressStep({ key: 'chain:C1:R2', id: 'create', status: 'passed', millis: 70 })).toMatchObject({ id: 'create', status: 'passed', millis: 70, values: [], problem: '' })
  })
})

describe('running the cleanup after a try that stopped', () => {
  const answer = (status: ChainTry['status'], steps: ChainTryStep[]): ChainTry => ({ key: 'chain:C1:R2', environment: 'staging', status, millis: 100, steps, stopped: '', note: '' })
  const create = tried()
  const pay = tried({ id: 'pay', request: 'orders/pay', name: 'Pay', status: 'failed', http: 402 })
  const cleanup = tried({ id: 'cancel', request: 'orders/cancel', name: 'Cancel', status: '', http: 0, millis: 0, cleanup: true })

  // Before: a try that failed midway only said the cleanup step did not run, and the order it created stayed on the server.
  it('offers it when a step wrote data, the run stopped, and the cleanup step was not reached', () => {
    expect(canCleanUp(answer('failed', [create, pay, cleanup]))).toBe(true)
    expect(canCleanUp(answer('cancelled', [create, { ...pay, status: '' }, cleanup]))).toBe(true)
    expect(canCleanUp(answer('failed', [create, pay, { ...cleanup, status: 'skipped' }]))).toBe(true)
  })

  it('does not offer it when the try went all the way, wrote nothing, or has no cleanup step', () => {
    expect(canCleanUp(answer('passed', [create, { ...cleanup, status: 'passed' }]))).toBe(false)
    expect(canCleanUp(answer('failed', [{ ...create, writes: '' }, pay, cleanup]))).toBe(false)
    expect(canCleanUp(answer('failed', [create, pay]))).toBe(false)
    expect(canCleanUp(answer('failed', [{ ...create, status: 'failed' }, cleanup]))).toBe(false)
    expect(canCleanUp(null)).toBe(false)
  })
})

describe('what a flow can be for, and how a typed value reads', () => {
  // Before: the dialog had one long list of every request, sign-ins included, and no word for what a flow was for.
  it('groups the requests of one kind by the thing they are about', () => {
    const goal = (name: string, kind: 'look' | 'change' | 'wait', group: string) => ({ request: name, path: name, node: '', name, method: 'GET', kind, group })
    const goals = [goal('list orders', 'look', 'Orders'), goal('create order', 'change', 'Orders'), goal('list products', 'look', 'Products'), goal('get order', 'look', 'Orders')]

    expect(groupGoals(goals, 'look').map((g) => [g.group, g.goals.map((x) => x.name)])).toEqual([['Orders', ['list orders', 'get order']], ['Products', ['list products']]])
    expect(groupGoals(goals, 'wait')).toEqual([])
  })

  it('offers to keep a typed value by what it is, and never shows a token', () => {
    expect(optionLabel(literal, { typed: 'ord_5001', token: false })).toBe('keep ord_5001')
    expect(optionLabel(literal, { typed: '••••••', token: true })).toBe('keep the token typed in')
    expect(optionLabel(step({ how: 'make' }))).toBe('a new one: Create order → body.id')
    expect(optionLabel(step({ how: 'find', status: 'unseen', field: '' }))).toBe('Create order (not sent yet)')
    expect(optionLabel(step({ kind: 'row', field: 'sku' }))).toBe('each row’s sku')
  })

  it('says when a source has not been seen, and when a value is only assumed', () => {
    expect(inputChip(input({ choose: true, chosen: step({ status: 'unseen' }) })).text).toBe('not seen yet')
    expect(inputChip(input({ chosen: step({ status: 'assumed' }) })).text).toBe('assumed')
    expect(inputChip(input({ typed: 'ord_5001', chosen: literal })).text).toBe('as typed')
  })
})

// Before: why a source was chosen was a tooltip on a chip, and nobody saw it.
describe('evidenceLine', () => {
  const input = (chosen: ChainSource) => ({ chosen })
  it('Given a suggestion Then it says how sure and why', () => {
    expect(evidenceLine(input(step({ status: 'suggested', band: 'likely', reasons: ['it is the id of the customer object in the response'] })))).toBe('likely: it is the id of the customer object in the response')
  })
  it('Given more than one reason Then they are joined', () => {
    expect(evidenceLine(input(step({ band: 'strong', reasons: ['same resource: order', 'POST creates what this request reads'] })))).toBe('strong: same resource: order; POST creates what this request reads')
  })
  it('Given a source that is not a guess from evidence Then there is no line', () => {
    expect(evidenceLine(input(flow))).toBe('')
    expect(evidenceLine(input(literal))).toBe('')
    expect(evidenceLine(input(step({ reasons: [] })))).toBe('')
  })
})

const shape = (o: Partial<ChainShape>): ChainShape => ({ id: 'pages', group: 'run', title: 'Walk through every page', about: 'Ask for page after page.', fit: 'best', chosen: false, ...o })
const row = (request: string, name: string) => ({ request, name, columns: ['id'], chosen: false }) as unknown as Chain['rows'][number]

describe('the shapes of a flow', () => {
  // Before: the only choice was once or for each row; a list in pages or a read to wait for had no place on the screen.
  it('lists how it runs from the likeliest to the least, with once between them', () => {
    const got = runOptions({ shapes: [shape({ id: 'poll', title: 'Wait until it is ready', fit: 'likely' }), shape({ id: 'pages' }), shape({ id: 'each', title: 'Once for each row', fit: 'possible' })], rows: [row('data/users', 'Users')] })

    expect(got.map((o) => o.value)).toEqual(['pages', 'poll', '', 'each:data/users'])
    expect(got.map(shapeLabel)).toEqual(['Walk through every page (suggested)', 'Wait until it is ready (likely)', 'Once', 'Once for each row of Users'])
  })

  it('reads the option the flow has now: rows, a shape, or once', () => {
    expect(runValue({ shapes: [], each: 'data/users' })).toBe('each:data/users')
    expect(runValue({ shapes: [shape({ chosen: true })], each: '' })).toBe('pages')
    expect(runValue({ shapes: [shape({})], each: '' })).toBe('')
  })

  it('puts what goes around the request in the same order, on its own among them', () => {
    const shapes = [shape({ id: 'lifecycle', group: 'cover', title: 'Its whole life', fit: 'possible' }), shape({ id: 'child', group: 'cover', title: 'With its order', fit: 'best', chosen: true }), shape({ id: 'pages' })]

    expect(coverOptions({ shapes }).map((o) => o.value)).toEqual(['child', '', 'lifecycle'])
    expect(coverValue({ shapes })).toBe('child')
    expect(coverOptions({ shapes: [shape({})] }).map((o) => o.value)).toEqual([''])
  })
})

describe('the sources of an input in groups', () => {
  // Before: every source was one flat list, a link the API description declares beside a weak guess.
  const wired = step({ key: 'a', status: 'wired', reasons: ['the API description declares this link'] })
  const flowWired = step({ key: 'b', status: 'wired', reasons: ['a flow feeds it from here'] })
  const guess = step({ key: 'c', status: 'suggested', band: 'likely' })

  it('puts declared links, then links already made, then guesses, then the rest', () => {
    const got = sourceGroups([flow, guess, flowWired, wired, literal])

    expect(got.map((g) => g.label)).toEqual(['Declared by the API description', 'Already linked', 'Best guesses', 'Other'])
    expect(got[2].options).toEqual([guess])
  })

  it('shows no heading over a single group', () => {
    expect(sourceGroups([flow, literal])).toEqual([{ label: '', options: [flow, literal] }])
  })

  it('names a declared link by its own word', () => {
    expect(inputChip(input({ chosen: wired })).text).toBe('declared')
    expect(inputChip(input({ chosen: flowWired })).text).toBe('a flow feeds it')
  })
})

describe('a value read from a header', () => {
  it('writes a header as the flow reads it, and a Location by its end', () => {
    expect(bodyPath('header:location')).toBe('headers.Location')
    expect(bodyPath('header:x-request-id')).toBe('headers.X-Request-Id')
    expect(bodyPath('$.items[].id')).toBe('body.items[0].id')
    expect(wireParts(input({ expr: '{{last(split(nodes.create.headers.Location, "/"))}}' }))).toEqual({ name: 'order_id', step: 'create', path: 'headers.Location (its end)' })
  })

  it('goes stale when a shape changes, as it changes what is sent', () => {
    const base = { picks: [], cleanups: [], extras: [], inputs: {}, name: '', each: '', check: '', trigger: '', shape: '', cover: '', pageIn: '', pageStop: '', pollOn: '', pollIs: '' }

    expect(trySignature({ ...base, shape: 'pages' })).not.toBe(trySignature(base))
    expect(trySignature({ ...base, cover: 'child' })).not.toBe(trySignature(base))
    expect(trySignature({ ...base, pollIs: 'paid' })).not.toBe(trySignature(base))
  })
})
