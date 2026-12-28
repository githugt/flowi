import { describe, expect, it } from 'vitest'
import { approvalBacklog, approvalTitle, approvalWait, firstApproval } from './approvals'

const q = (o: Partial<{ id: string; stepName: string; env: string; timeoutSeconds: number }> = {}) => ({ id: 'a1', run: 'r', step: 'pay', stepName: 'Pay for an order', message: 'Charge a card?', env: 'production', timeoutSeconds: 0, ...o })

// Before: a flow could not hold for a person; there was nothing to ask.
describe('approve step questions', () => {
  it('Given a question Then the heading names the step and the environment', () => {
    expect(approvalTitle(q())).toBe('Pay for an order is waiting for you · production')
    expect(approvalTitle(q({ env: '' }))).toBe('Pay for an order is waiting for you')
  })
  it('Given a timeout Then it is said in words, and no timeout says nothing', () => {
    expect(approvalWait(q())).toBe('')
    expect(approvalWait(q({ timeoutSeconds: 30 }))).toBe('No answer in 30 seconds counts as a no.')
    expect(approvalWait(q({ timeoutSeconds: 600 }))).toBe('No answer in 10 minutes counts as a no.')
    expect(approvalWait(q({ timeoutSeconds: 7200 }))).toBe('No answer in 2 hours counts as a no.')
  })
  it('Given several questions Then the oldest is shown and the rest are counted', () => {
    expect(firstApproval([q({ id: 'a1' }), q({ id: 'a2' })])?.id).toBe('a1')
    expect(firstApproval([])).toBeUndefined()
    expect(approvalBacklog([q(), q()])).toBe('1 more waiting after this.')
    expect(approvalBacklog([q()])).toBe('')
  })
})
