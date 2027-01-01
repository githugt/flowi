// SPDX-License-Identifier: Apache-2.0

package yamlcodec

import "github.com/githugt/flowi/lib/model"

// destinations reads the places a flowi.yaml sends reports to: a list of {name, kind, url, headers, key,
// request, severity, description}. Whether one can be used is Destination.Problem's business, so the file still loads and the problem is
// reported with its place.
func (m *mapping) destinations() []model.Destination {
	e, ok := m.take("destinations")
	if !ok {
		return nil
	}
	items, ok := m.d.sequence(e.value, e.path, "destinations")
	if !ok {
		return nil
	}
	out := make([]model.Destination, 0, len(items))
	for i, item := range items {
		dm, ok := m.d.mapping(item, indexPath(e.path, i), "destinations")
		if !ok {
			continue
		}
		out = append(out, model.Destination{
			Name: dm.str("name"), Description: dm.str("description"), Kind: dm.str("kind"),
			URL: dm.str("url"), Headers: dm.keyValues("headers"), Key: dm.str("key"), Request: dm.str("request"), Severity: dm.str("severity"),
		})
		dm.closeStrict()
	}
	return out
}

func encodeDestinations(list []model.Destination) []any {
	out := make([]any, 0, len(list))
	for _, d := range list {
		var o omap
		o.put("name", d.Name)
		o.put("description", d.Description)
		o.put("kind", d.Kind)
		o.put("url", d.URL)
		o.put("headers", keyValues(d.Headers))
		o.put("key", d.Key)
		o.put("request", d.Request)
		o.put("severity", d.Severity)
		out = append(out, o.items)
	}
	return out
}
