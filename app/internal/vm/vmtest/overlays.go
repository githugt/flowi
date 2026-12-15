// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"errors"
	"slices"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/flowioverlay"
	"github.com/githugt/flowi/lib/model"
)

// The calls of vm.OverlaysBackend, over the state in Backend.

// Overlays returns the flowi overlays the test set up (OverlayList).
func (f *Backend) Overlays(model.ID) ([]model.Overlay, error) {
	f.record("Overlays")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.OverlayList), nil
}

// ApplyOverlay lays an overlay of OverlayList over v with the real rules.
func (f *Backend) ApplyOverlay(t flowi.RequestTarget, name string, v model.RequestVersion) (model.RequestVersion, []flowioverlay.Problem, error) {
	f.record("ApplyOverlay " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	ops, missing := flowioverlay.Resolve(f.OverlayList, name, t.Request)
	if missing != "" {
		return v, nil, errors.New("no flowi overlay named " + missing)
	}
	out, problems := flowioverlay.Apply(v, ops)
	return out, problems, nil
}

// DiffForOverlay diffs against the saved version of the request the test set up.
func (f *Backend) DiffForOverlay(_ flowi.RequestTarget, base string, edited model.RequestVersion) (flowi.OverlayDiff, error) {
	f.record("DiffForOverlay " + base)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	for _, c := range f.Cols {
		for _, r := range c.Requests {
			for _, v := range r.Versions {
				if v.Label == base {
					ops, unsupported := flowioverlay.Diff(v, edited)
					return flowi.OverlayDiff{Ops: ops, Unsupported: unsupported}, nil
				}
			}
		}
	}
	return flowi.OverlayDiff{}, errors.New("no version " + base)
}

// SaveAsOverlay records the call.
func (f *Backend) SaveAsOverlay(_ flowi.RequestTarget, in flowi.SaveOverlayInput, _ bool) error {
	f.record("SaveAsOverlay " + in.Name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.SavedOverlays = append(f.SavedOverlays, in)
	return f.OverlayErr
}

// DeleteOverlay records the call.
func (f *Backend) DeleteOverlay(_ model.ID, name string) error {
	f.record("DeleteOverlay " + name)
	return nil
}

// OverlayText returns the overlay's file as OverlayFiles holds it.
func (f *Backend) OverlayText(_ model.ID, name string) (string, error) {
	f.record("OverlayText " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.OverlayFiles[name], nil
}

// ExportOverlayAsSpec returns the export in OverlayExports under the overlay's name.
func (f *Backend) ExportOverlayAsSpec(_ model.ID, name string) (flowi.OverlayExport, error) {
	f.record("ExportOverlayAsSpec " + name)
	return f.OverlayExports[name], f.OverlayErr
}

// WriteOverlayText keeps the text in OverlayFiles.
func (f *Backend) WriteOverlayText(_ model.ID, name, text string) error {
	f.record("WriteOverlayText " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.OverlayErr != nil {
		return f.OverlayErr
	}
	if f.OverlayFiles == nil {
		f.OverlayFiles = map[string]string{}
	}
	f.OverlayFiles[name] = text
	return nil
}
