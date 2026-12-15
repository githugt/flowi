// SPDX-License-Identifier: Apache-2.0

package model

import "iter"

// Walk yields every node of list and, depth first, every node nested in it (in Children order), a parent before its
// children. Breaking out of the loop stops the walk.
func Walk(list []Node) iter.Seq[Node] {
	return func(yield func(Node) bool) {
		walk(list, yield)
	}
}

func walk(list []Node, yield func(Node) bool) bool {
	for _, n := range list {
		if !yield(n) {
			return false
		}
		for _, child := range n.Children() {
			if !walk(child, yield) {
				return false
			}
		}
	}
	return true
}
