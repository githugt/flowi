import { describe, expect, it } from 'vitest'
import { requestRows } from './requestrows'
import type { TreeNode } from '$lib/app/types'

const node = (kind: string, label: string, children: TreeNode[] = []) => ({ id: label, kind, label, children }) as TreeNode

describe('the requests to pick from', () => {
  it('are named by collection and folder, without the tree’s own groups or the flows', () => {
    const tree = [node('collection', 'Shop', [node('requests', 'Requests', [node('folder', 'auth', [node('request', 'Login')])]), node('flow', 'Checkout')])]

    expect(requestRows(tree).map((r) => r.label)).toEqual(['Shop / auth / Login'])
  })
})
