// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func usesFixture() model.Collection {
	named := func(use string) []model.RequestVersion {
		return []model.RequestVersion{{Label: "1", Auth: &model.Auth{Use: use}}}
	}
	bare := []model.RequestVersion{{Label: "1"}}
	return model.Collection{
		Manifest: model.Manifest{
			Meta:      model.Meta{ID: "C1", Name: "Shop"},
			Settings:  model.Settings{"auth.default": "bearer"},
			DependsOn: []model.Dependency{{ID: "C2", Name: "Shared"}, {ID: "C3", Name: "Idle"}},
		},
		Folders: []model.Folder{{Dir: "requests/admin", Settings: model.Settings{"auth.default": "basic"}}},
		Auths:   []model.NamedAuth{{Meta: model.Meta{Name: "bearer"}, Auth: model.Auth{Type: "bearer"}}, {Meta: model.Meta{Name: "basic"}, Auth: model.Auth{Type: "basic"}}, {Meta: model.Meta{Name: "spare"}}},
		Requests: []model.Request{
			{Meta: model.Meta{ID: "r1"}, Path: "shop/list", Versions: bare},
			{Meta: model.Meta{ID: "r2"}, Path: "shop/pay", Versions: named("spare")},
			{Meta: model.Meta{ID: "r3"}, Path: "admin/users", Versions: bare},
			{Meta: model.Meta{ID: "r4"}, Path: "admin/audit", Versions: named("bearer")},
		},
		Blueprints: []model.Blueprint{{Meta: model.Meta{Name: "poll"}, Params: []model.Param{{Name: "a"}, {Name: "b"}}}},
		Overlays:   []model.Overlay{{Name: "slow", Requests: []model.RequestOverlay{{}, {}}, Shared: []model.OverlayOp{{}}}, {Name: "unused"}},
		Flows: []model.Flow{
			{Meta: model.Meta{ID: "f1", Name: "checkout"}, Path: "checkout", Nodes: []model.Node{
				{Request: &model.RequestCall{Request: model.Ref{ID: "r1"}, Overlay: "slow"}},
				{Request: &model.RequestCall{Request: model.Ref{Collection: "Shared", ID: "x1"}}},
			}},
			{Meta: model.Meta{ID: "f2", Name: "nightly"}, Path: "nightly", Nodes: []model.Node{
				{Body: []model.Node{{Request: &model.RequestCall{Request: model.Ref{ID: "r2"}, Overlay: "slow"}}}},
				{Subflow: &model.SubflowCall{Flow: model.Ref{Collection: "C2", ID: "x2"}}},
			}},
		},
	}
}

// Before: the Uses tab listed bare names, so the collection's default authentication looked as unused as one nobody
// names.
func TestPageUsesOf_Given_defaults_When_built_Then_each_auth_says_who_uses_it(t *testing.T) {
	// Arrange
	in := pageInput{Collection: usesFixture()}

	// Act
	auths := pageUsesOf(in).Auths

	// Assert
	if len(auths) != 3 {
		t.Fatalf("auths = %+v", auths)
	}
	bearer, basic, spare := auths[0], auths[1], auths[2]
	if !slices.Equal(bearer.Requests, []string{"admin/audit"}) || !slices.Equal(bearer.DefaultFor, []string{"the collection"}) || bearer.Inherits != 1 {
		t.Fatalf("bearer = %+v", bearer)
	}
	if len(basic.Requests) != 0 || !slices.Equal(basic.DefaultFor, []string{"admin"}) || basic.Inherits != 1 {
		t.Fatalf("basic = %+v", basic)
	}
	if !slices.Equal(spare.Requests, []string{"shop/pay"}) || len(spare.DefaultFor) != 0 || spare.Inherits != 0 {
		t.Fatalf("spare = %+v", spare)
	}
	if bearer.Kind != "bearer" {
		t.Fatalf("kind = %q", bearer.Kind)
	}
}

func TestPageUsesOf_Given_flows_When_built_Then_overlays_name_the_flows_that_apply_them(t *testing.T) {
	// Arrange
	in := pageInput{Collection: usesFixture()}

	// Act
	overlays := pageUsesOf(in).Overlays

	// Assert
	if len(overlays) != 2 {
		t.Fatalf("overlays = %+v", overlays)
	}
	if o := overlays[0]; o.Name != "slow" || o.Requests != 2 || o.Shared != 1 || !slices.Equal(o.Flows, []string{"checkout", "nightly"}) {
		t.Fatalf("slow = %+v", o)
	}
	if o := overlays[1]; len(o.Flows) != 0 {
		t.Fatalf("unused = %+v", o)
	}
}

func TestPageUsesOf_Given_blueprints_When_built_Then_each_has_its_parameter_count(t *testing.T) {
	// Arrange
	in := pageInput{Collection: usesFixture()}

	// Act
	blueprints := pageUsesOf(in).Blueprints

	// Assert
	if len(blueprints) != 1 || blueprints[0].Name != "poll" || blueprints[0].Params != 2 {
		t.Fatalf("blueprints = %+v", blueprints)
	}
}

// Before: Depends on sat on the Overview with only whether each was open.
func TestPageUsesOf_Given_dependencies_When_built_Then_each_names_the_flows_that_reach_into_it(t *testing.T) {
	// Arrange
	in := pageInput{Collection: usesFixture(), Mounted: map[model.ID]bool{"C2": true}}

	// Act
	deps := pageUsesOf(in).DependsOn

	// Assert
	if len(deps) != 2 {
		t.Fatalf("deps = %+v", deps)
	}
	if d := deps[0]; d.Name != "Shared" || !d.Mounted || !slices.Equal(d.Reaches, []string{"checkout", "nightly"}) {
		t.Fatalf("shared = %+v", d)
	}
	if d := deps[1]; d.Mounted || len(d.Reaches) != 0 {
		t.Fatalf("idle = %+v", d)
	}
}
