// The requests of the workspace as a flat list, for picking one outside the tree: each named with the folders above it.
import type { TreeNode } from '$lib/app/types'

export interface RequestRow {
  node: TreeNode
  label: string
}

export function requestRows(roots: readonly TreeNode[], above: readonly string[] = []): RequestRow[] {
  return roots.flatMap((node) => {
    // The tree's own groups ("Requests") are not part of where a request is.
    const path = node.kind === 'collection' || node.kind === 'folder' || node.kind === 'request' ? [...above, node.label] : above
    if (node.kind === 'request') return [{ node, label: path.join(' / ') }]
    return requestRows(node.children ?? [], path)
  })
}
