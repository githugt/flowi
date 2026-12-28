import type { ApprovalView } from '../app/types'

/** The question to show now: the oldest one that waits. */
export function firstApproval(list: readonly ApprovalView[]): ApprovalView | undefined {
  return list[0]
}

/** What the heading says: which step is waiting, in which environment. */
export function approvalTitle(a: Pick<ApprovalView, 'stepName' | 'env'>): string {
  return a.env ? `${a.stepName} is waiting for you · ${a.env}` : `${a.stepName} is waiting for you`
}

/** How long the question stays, in words; "" when it stays as long as the run does. */
export function approvalWait(a: Pick<ApprovalView, 'timeoutSeconds'>): string {
  const s = a.timeoutSeconds
  if (!s || s <= 0) return ''
  if (s < 90) return `No answer in ${s} seconds counts as a no.`
  if (s < 5400) return `No answer in ${Math.round(s / 60)} minutes counts as a no.`
  return `No answer in ${Math.round(s / 3600)} hours counts as a no.`
}

/** More than one run asking: the others wait behind this one. */
export function approvalBacklog(list: readonly unknown[]): string {
  return list.length > 1 ? `${list.length - 1} more waiting after this.` : ''
}
