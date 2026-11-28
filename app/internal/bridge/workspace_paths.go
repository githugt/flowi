// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"
	"path/filepath"

	"github.com/githugt/flowi/app/internal/vm"
)

// PathOf is where tree row `node` lives on disk, for "Copy path": the file of a request, flow or environment, the
// folder of a folder or a collection. "" for a row with no place of its own (a group, a draft in Scratch, a screen).
func (s *WorkspaceService) PathOf(node string) string {
	var out string
	s.app.actor.Do(func() { out, _ = s.placeOf(node) })
	return out
}

// RevealNode shows the folder that holds tree row `node` in the file manager (the folder itself for a folder or a
// collection). Before, only the collection's folder could be shown, and only from the footer and the tab menu.
func (s *WorkspaceService) RevealNode(node string) error {
	var dir string
	s.app.actor.Do(func() { _, dir = s.placeOf(node) })
	if dir == "" {
		return errNoFolderToShow
	}
	if s.app.pickers.Reveal == nil {
		return errNoReveal
	}
	if err := s.app.pickers.Reveal(dir); err != nil {
		return fmt.Errorf("showing the folder: %w", err)
	}
	return nil
}

// placeOf is the path of a row and the folder to show for it; call it on the actor.
func (s *WorkspaceService) placeOf(node string) (path, dir string) {
	ws := s.app.workspace
	n := ws.Node(node)
	switch n.Kind {
	case vm.NodeRequest, vm.NodeFlow, vm.NodeEnvironment:
		if n.File == "" {
			return "", ""
		}
		return n.File, filepath.Dir(n.File)
	case vm.NodeFolder:
		c, ok := ws.Collection(n.Collection)
		if !ok || ws.InScratch(node) {
			return "", ""
		}
		dir := filepath.Join(c.Root, n.Tree, filepath.FromSlash(n.Path))
		return dir, dir
	case vm.NodeCollection:
		c, ok := ws.Collection(n.Collection)
		if !ok || n.Scratch || n.Draft {
			return "", ""
		}
		return c.Root, c.Root
	}
	return "", ""
}
