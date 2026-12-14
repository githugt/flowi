// The question asked before a drift check sends anything. A check sends the request for real, so it always asks, and
// it asks more strictly when the request changes data.
import { WRITES_SHOWN } from '$lib/request/protect'

export interface CheckQuestion {
  title: string
  text: string
  /** The button's words. */
  action: string
  /** Draw it as dangerous: the check will change data. */
  danger: boolean
}

const where = (env: string): string => (env ? `the ${env} environment` : 'the default environment')

const guarded = (env: string, protectedEnvs: readonly string[]): string => (env && protectedEnvs.includes(env) ? ` ${env} is a protected environment.` : '')

/**
 * The question before one request is sent to be compared. `writes` is how it changes data ("POST", "GraphQL mutation"),
 * empty when it only reads.
 * Before: a check of a flow asked once for all of them, in general words, and a request could not be checked at all.
 */
export function requestCheckQuestion(path: string, writes: string, env: string, protectedEnvs: readonly string[]): CheckQuestion {
  const guard = guarded(env, protectedEnvs)
  if (writes) {
    return {
      title: `Send ${path}? It changes data`,
      text: `This is a ${writes} request, and it really runs against ${where(env)}.${guard} What it creates, changes or deletes stays that way: a check does not undo it. If you can, check it against a test environment. Nothing of the response is saved.`,
      action: 'Send and change data',
      danger: true,
    }
  }
  return {
    title: `Send ${path}?`,
    text: `This sends the request for real to ${where(env)}, with its hooks, and compares the response with the stored schema. Nothing is saved.${guard} Some servers count a visit, send a notification or charge for a call even when it only reads.`,
    action: 'Send and compare',
    danger: false,
  }
}

/**
 * The question before a flow, or every flow (`flow` empty), runs to be compared. `lines` are the steps that change data,
 * one line each; `null` when that could not be read, which asks as strictly as if there were some.
 */
export function flowCheckQuestion(flow: string, lines: readonly string[] | null, env: string, protectedEnvs: readonly string[]): CheckQuestion {
  const what = flow ? `The flow ${flow} runs` : 'Every flow of this collection runs'
  const guard = guarded(env, protectedEnvs)
  if (lines === null) {
    return {
      title: flow ? `Run ${flow}?` : 'Run every flow?',
      text: `${what} for real against ${where(env)} and sends its requests. Which of them change data could not be read, so assume some do.${guard}`,
      action: 'Run and change data',
      danger: true,
    }
  }
  if (lines.length === 0) {
    return {
      title: flow ? `Run ${flow}?` : 'Run every flow?',
      text: `${what} for real against ${where(env)} and sends its requests. None of them changes data.${guard} Some servers count a visit or send a notification even for a read.`,
      action: 'Run and compare',
      danger: false,
    }
  }
  const shown = lines.slice(0, WRITES_SHOWN)
  const more = lines.length - shown.length
  const list = [...shown.map((l) => `• ${l}`), ...(more > 0 ? [`and ${more} more`] : [])].join('\n')
  return {
    title: flow ? `Run ${flow}? It changes data` : 'Run every flow? They change data',
    text: `${what} for real against ${where(env)}.${guard} ${lines.length === 1 ? 'This step changes' : `These ${lines.length} steps change`} data, and a check does not undo it:\n${list}`,
    action: 'Run and change data',
    danger: true,
  }
}

/**
 * What the toast says when a request was sent to be compared: that it ended badly, that there was nothing to compare, or
 * that it was checked.
 */
export function checkedText(path: string, status: string, compared: number): string {
  if (status && status !== 'passed') return `Sent ${path}, but it ended ${status}.`
  if (compared === 0) return `Sent ${path}: nothing to compare, the response is not JSON.`
  return `Checked ${path}.`
}
