// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"strconv"

	"github.com/githugt/flowi/lib/analysis"
)

// PageWhere is a place in one request's schemas: which request, which part, and where in it.
type PageWhere struct {
	Request string `json:"request"`
	Node    string `json:"node"`
	Part    string `json:"part"`  // request body, response 200 …
	Where   string `json:"where"` // $ for the whole body, then .field and [] for the items of a list
}

// PageSchemaPart is one stored schema of a request.
type PageSchemaPart struct {
	Label  string `json:"label"`
	Source string `json:"source"` // inferred, openapi or user
	Fields int    `json:"fields"` // properties at the top
}

// PageSchemaRequest is a request and the schemas stored for it.
type PageSchemaRequest struct {
	Request string           `json:"request"`
	Node    string           `json:"node"`
	Parts   []PageSchemaPart `json:"parts"`
}

// PageRef is a request, named.
type PageRef struct {
	Name string `json:"name"`
	Node string `json:"node"`
}

// PageShape is a set of field names that several requests share: the same object, in all likelihood.
type PageShape struct {
	Name     string      `json:"name"`   // after where it sits most often
	Fields   []string    `json:"fields"` // sorted
	Requests int         `json:"requests"`
	Where    []PageWhere `json:"where"`
}

// PageVariant is one type a field has, and where.
type PageVariant struct {
	Type  string      `json:"type"`
	Where []PageWhere `json:"where"`
}

// PageConflict is a field name that is one type in some places and another in others.
type PageConflict struct {
	Field    string        `json:"field"`
	Variants []PageVariant `json:"variants"`
}

// PageSchemas is what the schemas stored for a collection add up to. These are facts about what was seen, not
// decisions: nothing here says two shapes are the same thing.
type PageSchemas struct {
	Total     int                 `json:"total"`
	Inferred  int                 `json:"inferred"`  // learned from sends
	Document  int                 `json:"document"`  // from an API document
	Edited    int                 `json:"edited"`    // written by hand
	Requests  []PageSchemaRequest `json:"requests"`  // with at least one schema
	Without   []PageRef           `json:"without"`   // with none yet
	Shapes    []PageShape         `json:"shapes"`    // seen in more than one request
	Conflicts []PageConflict      `json:"conflicts"` // fields whose type differs between places
	Links     PageLinks           `json:"links"`     // where the inputs of the requests could come from
}

// pageSchemasOf is the Schemas tab's view of the inventory of the stored schemas: the same facts, the parts named in
// words.
func pageSchemasOf(inv analysis.SchemaInventory) PageSchemas {
	out := PageSchemas{Total: inv.Total, Inferred: inv.Inferred, Document: inv.Document, Edited: inv.Edited,
		Requests: []PageSchemaRequest{}, Without: []PageRef{}, Shapes: []PageShape{}, Conflicts: []PageConflict{}}
	for _, r := range inv.Requests {
		pr := PageSchemaRequest{Request: r.Request, Node: r.Node, Parts: []PageSchemaPart{}}
		for _, p := range r.Parts {
			pr.Parts = append(pr.Parts, PageSchemaPart{Label: schemaPartLabel(p.Kind, p.Status), Source: p.Source, Fields: p.Fields})
		}
		out.Requests = append(out.Requests, pr)
	}
	for _, r := range inv.Without {
		out.Without = append(out.Without, PageRef{Name: r.Name, Node: r.Node})
	}
	for _, s := range inv.Shapes {
		out.Shapes = append(out.Shapes, PageShape{Name: s.Name, Fields: s.Fields, Requests: s.Requests, Where: pageWheresOf(s.Where)})
	}
	for _, c := range inv.Conflicts {
		pc := PageConflict{Field: c.Field}
		for _, v := range c.Variants {
			pc.Variants = append(pc.Variants, PageVariant{Type: v.Type, Where: pageWheresOf(v.Where)})
		}
		out.Conflicts = append(out.Conflicts, pc)
	}
	return out
}

func pageWheresOf(in []analysis.SchemaPlace) []PageWhere {
	out := make([]PageWhere, 0, len(in))
	for _, w := range in {
		out = append(out, PageWhere{Request: w.Request, Node: w.Node, Part: schemaPartLabel(w.Kind, w.Status), Where: w.Where})
	}
	return out
}

// schemaPartLabel names a part of a request for the page.
func schemaPartLabel(kind string, status int) string {
	switch kind {
	case "response":
		return "response " + strconv.Itoa(status)
	case "message":
		return "received messages"
	}
	return "request body"
}
