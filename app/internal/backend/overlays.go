// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/flowioverlay"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.OverlaysBackend = (*Workspace)(nil)

// Overlays lists the flowi overlays of a collection.
func (b *Workspace) Overlays(collection model.ID) ([]model.Overlay, error) {
	b.guard.Check("Overlays")
	return b.w().Overlays().List(collection)
}

// ApplyOverlay lays a flowi overlay over a version, as a send would.
func (b *Workspace) ApplyOverlay(t flowi.RequestTarget, name string, v model.RequestVersion) (model.RequestVersion, []flowioverlay.Problem, error) {
	b.guard.Check("ApplyOverlay")
	return b.w().Overlays().Apply(t, name, v)
}

// DiffForOverlay works out what saving an edit as an overlay would store.
func (b *Workspace) DiffForOverlay(t flowi.RequestTarget, base string, edited model.RequestVersion) (flowi.OverlayDiff, error) {
	b.guard.Check("DiffForOverlay")
	return b.w().Overlays().Diff(t, base, edited)
}

// SaveAsOverlay stores an edit as a flowi overlay.
func (b *Workspace) SaveAsOverlay(t flowi.RequestTarget, in flowi.SaveOverlayInput, dropComments bool) error {
	b.guard.Check("SaveAsOverlay")
	return b.w().Overlays().Save(t, in, flowi.SaveOptions{DropComments: dropComments})
}

// DeleteOverlay removes a flowi overlay's file.
func (b *Workspace) DeleteOverlay(collection model.ID, name string) error {
	b.guard.Check("DeleteOverlay")
	return b.w().Overlays().Delete(collection, name)
}

// OverlayText reads a flowi overlay's file.
func (b *Workspace) OverlayText(collection model.ID, name string) (string, error) {
	b.guard.Check("OverlayText")
	return b.w().Overlays().Text(collection, name)
}

// ExportOverlayAsSpec writes a flowi overlay as OpenAPI Overlays for the specs the collection keeps.
func (b *Workspace) ExportOverlayAsSpec(collection model.ID, name string) (flowi.OverlayExport, error) {
	b.guard.Check("ExportOverlayAsSpec")
	return b.w().Exports().OverlayAsSpec(collection, name)
}

// WriteOverlayText saves text as the flowi overlay name.
func (b *Workspace) WriteOverlayText(collection model.ID, name, text string) error {
	b.guard.Check("WriteOverlayText")
	return b.w().Overlays().WriteText(collection, name, text)
}
