// What the secret picker does with each environment, and what it says about that.

export interface Place {
  environment: string
  colour: string
  state: string
  /** The environment is for collections that do not read this secret. */
  unused?: boolean
}

/** What to do for one environment: leave it as it is, give it the shared value, or give it its own. */
export type Give = 'skip' | 'same' | 'own'

/** Whether a value can be stored for an environment at all, and why not. */
export function blocked(state: string): string {
  if (state === 'overridden') return 'set by an environment variable'
  if (state === 'provider') return 'read from its provider'
  if (state === 'plain') return 'a plain variable has this name'
  return ''
}

export function stateWords(state: string): string {
  if (state === 'stored') return 'has a value'
  if (state === 'unknown') return 'the vault cannot be read'
  return blocked(state) || 'no value'
}

/** The choice each environment starts with: only the one in use gets a typed value, so it reaches no other by itself. */
export function startingChoices(places: Place[], current: string, typed: boolean): Record<string, Give> {
  return Object.fromEntries(places.map((p) => [p.environment, typed && p.environment === current && !blocked(p.state) ? 'same' : 'skip']))
}

export interface Plan {
  values: { environment: string; value: string }[]
  /** Why it cannot be saved yet, or ''. */
  problem: string
  warnings: string[]
}

const list = (names: string[]) => (names.length < 2 ? names.join('') : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`)

export function plan(places: Place[], choices: Record<string, Give>, shared: string, own: Record<string, string>, current: string): Plan {
  const values: Plan['values'] = []
  const replaced: string[] = []
  const without: string[] = []
  let problem = ''
  for (const p of places) {
    const env = p.environment
    const give = blocked(p.state) ? 'skip' : (choices[env] ?? 'skip')
    if (give === 'skip') {
      // An environment for another API is not missing it. Before: saving one API's token warned about the other's.
      if (!p.unused && p.state !== 'stored' && p.state !== 'overridden' && p.state !== 'provider') without.push(env)
      continue
    }
    const value = give === 'same' ? shared : (own[env] ?? '')
    if (!value) problem ||= give === 'same' ? 'Type the value.' : `Type the value for ${env}.`
    if (p.state === 'stored') replaced.push(env)
    values.push({ environment: env, value })
  }
  const warnings: string[] = []
  if (replaced.length) warnings.push(`Replaces the value already stored in ${list(replaced)}. The old one cannot be recovered.`)
  if (without.includes(current)) warnings.push(`${current}, the environment in use, will have no value: a send with it stops and says so.`)
  const others = without.filter((e) => e !== current)
  if (others.length) warnings.push(`Not saved in ${list(others)}: a send there stops and says the value is missing.`)
  return { values, problem, warnings }
}
