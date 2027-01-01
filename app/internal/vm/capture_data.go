// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// A saved capture file is a CSV inside the collection, which is what a data file request reads. Using it as data is
// therefore not a mechanism of its own: it saves the recording when that is needed and then points a data file request at
// the file, a new one or one the collection has.

// UseAsData saves the ticked messages (to the file they were saved to, or to the one suggested for the request) when
// they are not saved, or changed since, and then offers the data file requests that can read the file: UseData says
// when the choice is open. It says why it cannot start; a failed save arrives as Problem.
func (c *Capture) UseAsData() error {
	switch {
	case !c.editable():
		return errors.New("there is nothing recorded to use")
	case len(c.messages(0)) == 0:
		return errors.New("tick at least one message to use as data")
	}
	c.useData = true
	if c.file != "" && !c.Unsaved() {
		c.changed()
		return nil
	}
	file := c.file
	if file == "" {
		file = CaptureFileFor(c.req.Draft().Name)
	}
	c.save(file)
	return nil
}

// Collection is the id of the collection the recording belongs to: it holds the files.
func (c *Capture) Collection() model.ID { return c.req.Target().Collection }

// UseData says the recording is saved to File and the choice of the request that reads it is open.
func (c *Capture) UseData() bool {
	return c.useData && c.file != "" && c.busy == "" && !c.Unsaved()
}

// CloseData closes the choice of the request that reads the file.
func (c *Capture) CloseData() {
	if c.useData {
		c.useData = false
		c.changed()
	}
}

// DataTargets lists the data file requests of the collection that read a CSV, which can be pointed at the saved file.
func (c *Capture) DataTargets() []CaptureTarget { return dataTargets(c.req.Collection()) }

func dataTargets(col model.Collection) []CaptureTarget {
	var out []CaptureTarget
	for _, r := range col.Requests {
		if v, ok := defaultVersion(r); ok && v.File != nil && v.File.Format == model.FormatCSV {
			t := CaptureTarget{Path: r.Path, Name: r.Name, Protocol: model.FormatCSV}
			if t.Name == "" {
				t.Name = r.Path
			}
			out = append(out, t)
		}
	}
	return out
}

// DataRequestFor suggests the path of the data file request that reads file (captures/orders.csv): its name, orders.
func DataRequestFor(file string) string {
	return strings.TrimSuffix(path.Base(file), path.Ext(file))
}

// UseFileAsData makes a data file request read file (a CSV inside the collection) and shows it with open. With request
// (the path of one the collection has) that request is pointed at the file, as a change to save with the others; with
// "" a new one is made at name (a blank name is DataRequestFor(file)), whose query looks at the first table of the
// file. fail gets what went wrong.
func (ws *Workspace) UseFileAsData(collection model.ID, file, request, name string, open func(nodeID string), fail func(error)) {
	col, ok := ws.Collection(collection)
	if !ok {
		fail(errors.New("the collection is not open"))
		return
	}
	if request == "" {
		if strings.TrimSpace(name) == "" {
			name = DataRequestFor(file)
		}
		name = ws.untitledIfBlank(collection, name)
		ws.create(func() (string, error) {
			t, err := ws.b.NewFileRequestOver(context.Background(), collection, name, model.FormatCSV, file)
			if err == nil {
				if seedErr := ws.b.SeedRequestHooks(t); seedErr != nil {
					err = fmt.Errorf("the request was made, but its hooks could not be added: %w", seedErr)
				}
			}
			return requestNodeID(t), err
		}, open, fail)
		return
	}
	for _, r := range col.Requests {
		if r.Path != request {
			continue
		}
		v, ok := defaultVersion(r)
		if !ok || v.File == nil || v.File.Format != model.FormatCSV {
			fail(fmt.Errorf("%s does not read a CSV file", request))
			return
		}
		block := *v.File
		block.Path = file
		v.File = &block
		target := flowi.RequestTarget{Collection: collection, Request: r.ID}
		ws.create(func() (string, error) { return requestNodeID(target), ws.b.StoreEdit(target, v.Label, "", v) }, open, fail)
		return
	}
	fail(fmt.Errorf("%s is not a request of the collection", request))
}
