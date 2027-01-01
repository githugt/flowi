// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/credname"
	"github.com/githugt/flowi/lib/internal/sites"
	"github.com/githugt/flowi/lib/internal/yamlpath"
	"github.com/githugt/flowi/lib/model"
)

// checkDestinations reports a destination of flowi.yaml that cannot be used (FLW-DEST-001), a request kind whose
// request the collection does not have, and a Report step that names a destination the collection does not have
// (FLW-DEST-002), which would otherwise only show when the run reaches it, often at night.
func checkDestinations(ix *index) diag.List {
	var out diag.List
	for ci, c := range ix.collections {
		out = append(out, checkDestinationDefinitions(c)...)
		known := destinationNames(c)
		for _, n := range ix.nodes[ci] {
			if n.Value.Type != "report" {
				continue
			}
			name, _ := sites.ParamValue(n.Value, "destination").(string)
			// A template is known only when the run renders it.
			if name == "" || strings.Contains(name, "{{") || slices.Contains(known, name) {
				continue
			}
			out = append(out, diag.New(diag.CodeDestUnknown, diag.Location{File: n.File, Path: yamlpath.Key(n.Path, "destination")}, map[string]string{
				"name": name, "known": strings.Join(append([]string{}, known...), ", "),
			}))
		}
	}
	return out
}

// checkDestinationDefinitions checks each destination of the manifest, that none is defined twice and that a request
// kind names a request of the collection.
func checkDestinationDefinitions(c model.Collection) diag.List {
	var out diag.List
	seen := map[string]bool{}
	for i, d := range c.Manifest.Destinations {
		loc := diag.Location{File: c.Manifest.File, Path: yamlpath.Index("$.destinations", i)}
		problem := d.Problem()
		switch {
		case problem != "":
		case seen[d.Name]:
			problem = "it is defined twice, and only the first counts"
		case d.Kind == model.DestRequest && !hasRequest(c, d.Request):
			problem = "the collection has no request " + d.Request
		}
		if problem != "" {
			out = append(out, diag.New(diag.CodeDestInvalid, loc, map[string]string{"name": d.Name, "detail": problem}))
		}
		out = append(out, literalCredentials(d, loc)...)
		seen[d.Name] = true
	}
	return out
}

func hasRequest(c model.Collection, pathOrID string) bool {
	return slices.ContainsFunc(c.Requests, func(r model.Request) bool { return r.Path == pathOrID || string(r.ID) == pathOrID })
}

func destinationNames(c model.Collection) []string {
	var out []string
	for _, d := range c.Manifest.Destinations {
		out = append(out, d.Name)
	}
	return out
}

// literalCredentials warns of an address, key or header that is a credential and is written out. A webhook's own
// address and a request kind are left alone: the address is often a plain one, and the request holds its own
// credentials. A webhook's header is warned of when its name says it carries one.
func literalCredentials(d model.Destination, loc diag.Location) diag.List {
	var out diag.List
	warn := func(field, value string) {
		if value != "" && !strings.Contains(value, "{{") {
			l := loc
			l.Path = yamlpath.Key(loc.Path, field)
			out = append(out, diag.New(diag.CodeDestLiteral, l, map[string]string{"name": d.Name, "field": field}))
		}
	}
	switch d.Kind {
	case model.DestSlack, model.DestTeams, model.DestDiscord:
		warn("url", d.URL)
	case model.DestPagerDuty, model.DestOpsgenie:
		warn("key", d.Key)
	case model.DestWebhook:
		for _, h := range d.Headers {
			if credname.Sensitive(h.Key) && !strings.Contains(h.Value, "{{") {
				l := loc
				l.Path = yamlpath.Key(yamlpath.Key(loc.Path, "headers"), h.Key)
				out = append(out, diag.New(diag.CodeDestLiteral, l, map[string]string{"name": d.Name, "field": "header " + h.Key}))
			}
		}
	}
	return out
}
