// SPDX-License-Identifier: Apache-2.0

package yamlcodec

import "github.com/githugt/flowi/lib/model"

// connections reads the named services of a flowi.yaml or workspace.yaml: a list of {name, url, description, auth}. Whether one can be used is Connection.Problem's business, so the file still loads.
func (m *mapping) connections() []model.Connection {
	e, ok := m.take("connections")
	if !ok {
		return nil
	}
	items, ok := m.d.sequence(e.value, e.path, "connections")
	if !ok {
		return nil
	}
	out := make([]model.Connection, 0, len(items))
	for i, item := range items {
		cm, ok := m.d.mapping(item, indexPath(e.path, i), "connections")
		if !ok {
			continue
		}
		out = append(out, model.Connection{
			Name: cm.str("name"), Description: cm.str("description"), URL: cm.str("url"), Auth: cm.str("auth"),
		})
		cm.closeStrict()
	}
	return out
}

func encodeConnections(list []model.Connection) []any {
	out := make([]any, 0, len(list))
	for _, c := range list {
		var o omap
		o.put("name", c.Name)
		o.put("description", c.Description)
		o.put("url", c.URL)
		o.put("auth", c.Auth)
		out = append(out, o.items)
	}
	return out
}
