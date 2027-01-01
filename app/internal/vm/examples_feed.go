// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"cmp"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// The state of a request in the replayer feed.
const (
	FeedReady        = "ready"        // it has an example
	FeedCanGenerate  = "can_generate" // it has none, and a schema to make one from
	FeedNeedsExample = "needs"        // it has none and nothing to make one from
	FeedNotServed    = "kept"         // it is not HTTP: its examples are kept for viewing and runs
)

// FeedExample is an example as a chip of the feed.
type FeedExample struct {
	Label   string `json:"label"`
	Tone    string `json:"tone"`
	Default bool   `json:"default"`
}

// FeedRow is one request of the replayer feed.
type FeedRow struct {
	Collection string        `json:"collection"`
	Path       string        `json:"path"`
	Badge      string        `json:"badge"` // GET, POST, GQL, PUB …
	Shape      string        `json:"shape"`
	Node       string        `json:"node"`    // the request's row in the tree, to open it
	Request    string        `json:"request"` // its name, as the tree shows it
	Examples   []FeedExample `json:"examples"`
	Saved      int           `json:"saved"`
	State      string        `json:"state"`
}

// FeedView is what the replayer can serve: every request with its examples and what it is missing.
type FeedView struct {
	Rows []FeedRow `json:"rows"`
	// HTTP counts the requests the replayer serves, and Ready those of them with an example.
	HTTP  int `json:"http"`
	Ready int `json:"ready"`
	// Missing counts HTTP requests with no example, Generable those of them with a schema to make one from.
	Missing   int `json:"missing"`
	Generable int `json:"generable"`
	// Described says some collection kept an API description, so an example can be made for each response it documents.
	Described bool `json:"described"`
}

// Feed lists every request with its examples in one pass.
func (e *Examples) Feed() FeedView {
	view := FeedView{Rows: []FeedRow{}}
	overview := e.be.ExamplesOverview()
	view.Described = len(e.described(overview)) > 0
	for _, r := range overview {
		k := ExampleKindOf(ExampleShapeOf(r.Version))
		row := FeedRow{Collection: r.Collection, Path: r.Path, Badge: badgeOf(r.Version, k.Shape), Shape: k.Shape, Saved: r.Saved, Examples: []FeedExample{},
			Node: "r:" + string(r.Target.Collection) + ":" + string(r.Target.Request), Request: requestName(r)}
		for _, i := range r.Examples {
			o := k.OutcomeOf(k.KeyOf(i.Status, i.Outcome))
			row.Examples = append(row.Examples, FeedExample{Label: o.Label, Tone: o.Tone, Default: i.Default})
		}
		switch {
		case !k.Served:
			row.State = FeedNotServed
		default:
			view.HTTP++
			switch {
			case len(r.Examples) > 0:
				row.State = FeedReady
				view.Ready++
			case len(r.SchemaStatuses) > 0:
				row.State = FeedCanGenerate
				view.Missing++
				view.Generable++
			default:
				row.State = FeedNeedsExample
				view.Missing++
			}
		}
		view.Rows = append(view.Rows, row)
	}
	return view
}

func badgeOf(v model.RequestVersion, shape string) string {
	switch shape {
	case ShapeGraphQL:
		return "GQL"
	case ShapeGRPC:
		return "GRPC"
	case ShapePublish:
		return "PUB"
	case ShapeSubscribe:
		return "SUB"
	case ShapeReply:
		return "REQ"
	case ShapeDataset:
		return "SQL"
	}
	return strings.ToUpper(cmp.Or(v.Method, "GET"))
}

// GenerateMissing makes an example for every HTTP request that has none and a schema to make one from, and returns
// how many it made.
func (e *Examples) GenerateMissing() (int, error) {
	made := 0
	for _, r := range e.be.ExamplesOverview() {
		if len(r.Examples) > 0 || len(r.SchemaStatuses) == 0 || ExampleShapeOf(r.Version) != ShapeHTTP {
			continue
		}
		name, err := e.be.GenerateExample(r.Target)
		if err != nil {
			return made, err
		}
		if name != "" {
			made++
		}
	}
	return made, nil
}

// requestName is the request's name for the feed; one without a name (an old file) is shown by its path.
// Before: the feed showed the request's id ("01JA…0010") where the screen names the request.
func requestName(r flowi.RequestExamples) string {
	if r.Name != "" {
		return r.Name
	}
	return r.Path
}
