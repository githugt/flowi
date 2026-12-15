// What the flow checks (matrix, access, drift) say about where they run and the question they ask first.
// They are runs of the flow, and a run of a flow in a protected environment is asked about; a matrix runs the flow many
// times, so its writes go out that many times.
// Before: the three dialogs ran in whatever environment the engine defaulted to, with no inputs and no question.

import { WRITES_SHOWN } from '$lib/request/protect'

/** The environments a check runs in: the ones picked for a matrix, otherwise the one chosen in the top bar. */
export function checkEnvs(picked: readonly string[], selected: string): string[] {
  return picked.length ? [...picked] : [selected]
}

/** The ones among them that are protected. */
export function protectedAmong(envs: readonly string[], protectedEnvs: readonly string[]): string[] {
  return envs.filter((e) => !!e && protectedEnvs.includes(e))
}

function named(envs: readonly string[]): string {
  return envs.length === 1 ? `${envs[0]} is a protected environment.` : `${envs.join(', ')} are protected environments.`
}

/**
 * The question before a check runs where data is protected: the steps that change data, and how many times the check
 * runs them. `times` is words: "12 times", "once".
 */
export function checkWritesQuestion(envs: readonly string[], lines: readonly string[], times: string): string {
  const shown = lines.slice(0, WRITES_SHOWN)
  const more = lines.length - shown.length
  const head = `${named(envs)} This flow changes data in ${lines.length} ${lines.length === 1 ? 'step' : 'steps'}, and this check runs it ${times}:`
  return [head, ...shown.map((l) => `• ${l}`), ...(more > 0 ? [`and ${more} more`] : [])].join('\n')
}

/** The question when the writing steps could not be listed: a failed look never lets the check through unasked. */
export function checkUnknownQuestion(envs: readonly string[]): string {
  return `${named(envs)} A flow can send requests that change data, and this one could not be checked.`
}

/** Says where a check runs, for the header of its dialog. */
export function envText(envs: readonly string[], selected: string, picked: boolean): string {
  if (picked) return envs.length === 1 ? envs[0] : `each of ${envs.join(', ')}`
  return selected ? `${selected} (the environment chosen at the top)` : 'the default environment (none is chosen at the top)'
}
