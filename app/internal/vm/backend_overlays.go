// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/flowioverlay"
	"github.com/githugt/flowi/lib/model"
)

// OverlaysBackend is flowi overlays. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type OverlaysBackend interface {
	// Overlays lists the flowi overlays of a collection; ApplyOverlay lays one over a version
	// as a send would; DiffForOverlay and SaveAsOverlay store an edit as one; OverlayText and
	// WriteOverlayText read and write an overlay's file for the overlay editor.
	Overlays(collection model.ID) ([]model.Overlay, error)
	ApplyOverlay(t flowi.RequestTarget, name string, v model.RequestVersion) (model.RequestVersion, []flowioverlay.Problem, error)
	DiffForOverlay(t flowi.RequestTarget, base string, edited model.RequestVersion) (flowi.OverlayDiff, error)
	SaveAsOverlay(t flowi.RequestTarget, in flowi.SaveOverlayInput, dropComments bool) error
	DeleteOverlay(collection model.ID, name string) error
	OverlayText(collection model.ID, name string) (string, error)
	ExportOverlayAsSpec(collection model.ID, name string) (flowi.OverlayExport, error)
	WriteOverlayText(collection model.ID, name, text string) error
}
