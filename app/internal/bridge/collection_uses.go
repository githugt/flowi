// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// settingAuthDefault is the setting that names the authentication a request uses when it has none of its own.
const settingAuthDefault = "auth.default"

// PageAuth is a named authentication and where this collection uses it.
type PageAuth struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // the scheme: oauth2, basic, apikey …
	// Requests are the paths of the requests that name it in a version.
	Requests []string `json:"requests"`
	// DefaultFor says where it is the default (setting auth.default): "the collection", or a folder.
	DefaultFor []string `json:"defaultFor"`
	// Inherits is how many requests, with no authentication of their own, get it as that default.
	Inherits int `json:"inherits"`
}

// PageBlueprint is a blueprint of the collection. A flow or hook made from it is a copy that does not remember
// where it came from, so what uses it is not known.
type PageBlueprint struct {
	Name   string `json:"name"`
	Params int    `json:"params"`
}

// PageOverlay is a flowi overlay and what applies it: it is chosen when sending and by a flow's step.
type PageOverlay struct {
	Name     string   `json:"name"`
	Requests int      `json:"requests"` // requests it changes by name
	Shared   int      `json:"shared"`   // changes it makes to every request that uses it
	Flows    []string `json:"flows"`    // the flows with a step that applies it
}

// PageDependency is another collection this one depends on, whether it is open in the workspace, and which flows reach
// into it.
type PageDependency struct {
	Name    string   `json:"name"`
	Repo    string   `json:"repo"`
	Mounted bool     `json:"mounted"`
	Reaches []string `json:"reaches"` // the flows of this collection with a step in it
}

// PageUses answers "what does it rely on?": the shared parts it defines, with where each is used, the collections it
// depends on, and the files its requests read.
type PageUses struct {
	Auths      []PageAuth       `json:"auths"`
	Blueprints []PageBlueprint  `json:"blueprints"`
	Overlays   []PageOverlay    `json:"overlays"`
	DependsOn  []PageDependency `json:"dependsOn"`
	Files      PageFiles        `json:"files"`
}

// pageUsesOf says, for each shared part, where it is used.
//
// Before: the tab listed bare names, so an authentication that is the collection's default looked as unused as one
// nobody names, and "Depends on" was on another tab.
func pageUsesOf(in pageInput) PageUses {
	c := in.Collection
	u := PageUses{Auths: []PageAuth{}, Blueprints: []PageBlueprint{}, Overlays: []PageOverlay{}, DependsOn: []PageDependency{}, Files: filesOf(c)}
	steps := flowSteps(c)
	for _, a := range c.Auths {
		u.Auths = append(u.Auths, authUseOf(c, a))
	}
	for _, b := range c.Blueprints {
		u.Blueprints = append(u.Blueprints, PageBlueprint{Name: b.Name, Params: len(b.Params)})
	}
	for _, o := range c.Overlays {
		po := PageOverlay{Name: o.Name, Requests: len(o.Requests), Shared: len(o.Shared), Flows: []string{}}
		for _, s := range steps {
			if s.overlay == o.Name && !slices.Contains(po.Flows, s.flow) {
				po.Flows = append(po.Flows, s.flow)
			}
		}
		slices.Sort(po.Flows)
		u.Overlays = append(u.Overlays, po)
	}
	for _, d := range c.Manifest.DependsOn {
		pd := PageDependency{Name: d.Name, Repo: d.Repo, Mounted: in.Mounted[d.ID], Reaches: []string{}}
		for _, s := range steps {
			if s.into != "" && (s.into == d.Name || s.into == string(d.ID)) && !slices.Contains(pd.Reaches, s.flow) {
				pd.Reaches = append(pd.Reaches, s.flow)
			}
		}
		slices.Sort(pd.Reaches)
		u.DependsOn = append(u.DependsOn, pd)
	}
	return u
}

// authUseOf finds where one named authentication is used: the requests that name it, the places it is the default, and
// how many requests get it from such a default.
func authUseOf(c model.Collection, a model.NamedAuth) PageAuth {
	out := PageAuth{Name: a.Name, Kind: a.Auth.Type, Requests: []string{}, DefaultFor: []string{}}
	if name, _ := c.Manifest.Settings[settingAuthDefault].(string); name == a.Name {
		out.DefaultFor = append(out.DefaultFor, "the collection")
	}
	for _, f := range c.Folders {
		if name, _ := f.Settings[settingAuthDefault].(string); name == a.Name {
			out.DefaultFor = append(out.DefaultFor, strings.TrimPrefix(f.Dir, "requests/"))
		}
	}
	slices.Sort(out.DefaultFor)
	for _, r := range c.Requests {
		named, inherited := false, false
		for _, v := range r.Versions {
			switch {
			case v.Auth != nil && v.Auth.Use == a.Name:
				named = true
			case v.Auth == nil && defaultAuthOf(c, r, v) == a.Name:
				inherited = true
			}
		}
		if named {
			out.Requests = append(out.Requests, r.Path)
		} else if inherited {
			out.Inherits++
		}
	}
	return out
}

// defaultAuthOf is the authentication name a version with none of its own would get: the version's own setting, then
// its folders from the nearest up, then the collection's. "" when none sets one here (a setting of the person's, outside
// the collection, may still).
func defaultAuthOf(c model.Collection, r model.Request, v model.RequestVersion) string {
	if name, _ := v.Settings[settingAuthDefault].(string); name != "" {
		return name
	}
	dir := "requests"
	if f := pageFolder(r.Path); f != "" {
		dir += "/" + f
	}
	for {
		for _, f := range c.Folders {
			if f.Dir == dir {
				if name, _ := f.Settings[settingAuthDefault].(string); name != "" {
					return name
				}
			}
		}
		i := strings.LastIndex(dir, "/")
		if i < 0 {
			break
		}
		dir = dir[:i]
	}
	name, _ := c.Manifest.Settings[settingAuthDefault].(string)
	return name
}

// flowStep is what one step of a flow says about what it uses.
type flowStep struct {
	flow    string // the flow's label
	overlay string // the overlay a request step applies
	into    string // the dependency a request or subflow step reaches into, as written in its reference
}

// flowSteps lists the steps of every flow, nested ones included, with the overlay each applies and the dependency each
// reaches into.
func flowSteps(c model.Collection) []flowStep {
	var out []flowStep
	var walk func(label string, nodes []model.Node)
	walk = func(label string, nodes []model.Node) {
		for _, n := range nodes {
			switch {
			case n.Request != nil:
				out = append(out, flowStep{flow: label, overlay: n.Request.Overlay, into: n.Request.Request.Collection})
			case n.Subflow != nil:
				out = append(out, flowStep{flow: label, into: n.Subflow.Flow.Collection})
			}
			for _, children := range n.Children() {
				walk(label, children)
			}
		}
	}
	for _, f := range c.Flows {
		walk(pageFlowLabel(f), f.Nodes)
	}
	return out
}
