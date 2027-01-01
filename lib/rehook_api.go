// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"reflect"
	"slices"

	"github.com/githugt/flowi/lib/blueprint"
	"github.com/githugt/flowi/lib/model"
)

// Rehook returns r, an edit of was, with the starting hooks and outcomes of the variant of request r has become: a GET
// made a POST, HTTP made gRPC, or a GraphQL query made a subscription. Only what Flowi gave is replaced. Hooks must be
// exactly the defaults of was's variant (the built-ins, the ones c keeps of its own, see DefaultBlueprintPath, or what
// an earlier Flowi gave its kind); hooks the user added to, edited or removed are left alone. Outcomes follow in the
// same way. r is returned as it is when the variant did not change and its outcomes need no restoring. c is the
// collection both are in; nothing is read from disk.
func Rehook(c model.Collection, was, r model.Request) model.Request {
	from, to := variantOf(was), variantOf(r)
	want := defaultOutcomesOf(c, to)
	if from == to {
		want = openingVersionOutcomes(was) // switched and switched back: what it had
	}
	if isDefaultOutcomes(c, openingVersionOutcomes(r)) && isDefaultOutcomes(c, want) {
		r = withOpeningOutcomes(r, want)
	}
	if from != to && slices.ContainsFunc(givenHooks(c, from), func(h model.Hooks) bool { return reflect.DeepEqual(h, was.Hooks) }) {
		r.Hooks = hooksOf(keptDefaults(c, to))
	}
	return r
}

// keptDefaults are the default blueprints of a variant as c has them. For each phase that is c's own copy for the
// variant where it keeps one, else its own copy for the variant's kind, else the built-in.
func keptDefaults(c model.Collection, variant string) []model.Blueprint {
	v, ok := blueprint.FindVariant(variant)
	if !ok {
		return nil
	}
	var out []model.Blueprint
	for _, phase := range []string{"pre", "post"} {
		builtIn := blueprint.VariantDefaults(variant)
		i := slices.IndexFunc(builtIn, func(b model.Blueprint) bool { return phaseOf(b) == phase })
		own := ownDefault(c, variant, phase)
		if own < 0 {
			own = ownDefault(c, v.Kind, phase)
		}
		switch {
		case own >= 0:
			out = append(out, c.Blueprints[own])
		case i >= 0:
			out = append(out, builtIn[i])
		}
	}
	return out
}

// ownDefault is the index of c's own copy of the default of a kind or variant and phase; -1 when it keeps none.
func ownDefault(c model.Collection, name, phase string) int {
	path := DefaultBlueprintPath(name, phase)
	return slices.IndexFunc(c.Blueprints, func(b model.Blueprint) bool { return b.Path == path })
}

// hooksOf is what seeding a request from bps gives it.
func hooksOf(bps []model.Blueprint) model.Hooks {
	var h model.Hooks
	for _, bp := range bps {
		addSeedStep(&h, model.Hooks{}, bp)
	}
	return h
}

// givenHooks are the hooks a new request of a variant may have been given: c's own defaults and the built-ins, now and
// as they were when there was one default for each kind.
func givenHooks(c model.Collection, variant string) []model.Hooks {
	v, ok := blueprint.FindVariant(variant)
	if !ok {
		return nil
	}
	ofKind := DefaultBlueprints(v.Kind)
	kept := slices.Clone(ofKind)
	for i, bp := range kept {
		if own := ownDefault(c, v.Kind, phaseOf(bp)); own >= 0 {
			kept[i] = c.Blueprints[own]
		}
	}
	return []model.Hooks{
		hooksOf(keptDefaults(c, variant)), hooksOf(blueprint.VariantDefaults(variant)), hooksOf(kept), hooksOf(ofKind),
	}
}

func defaultOutcomesOf(c model.Collection, variant string) []model.Outcome {
	for _, bp := range keptDefaults(c, variant) {
		if len(bp.Outcomes) > 0 {
			return bp.Outcomes
		}
	}
	return nil
}

// isDefaultOutcomes reports whether outcomes are exactly the ones some variant of request starts with.
func isDefaultOutcomes(c model.Collection, outcomes []model.Outcome) bool {
	for _, v := range blueprint.Variants() {
		for _, bp := range append(keptDefaults(c, v.ID), blueprint.VariantDefaults(v.ID)...) {
			if len(bp.Outcomes) > 0 && slices.Equal(bp.Outcomes, outcomes) {
				return true
			}
		}
	}
	return false
}

// openingIndex is the version a request opens on; -1 when it has none.
func openingIndex(r model.Request) int {
	if len(r.Versions) == 0 {
		return -1
	}
	return max(0, slices.IndexFunc(r.Versions, func(v model.RequestVersion) bool { return v.Label == r.Default }))
}

// variantOf is the variant of the version a request opens on.
func variantOf(r model.Request) string {
	if i := openingIndex(r); i >= 0 {
		return blueprint.VariantOf(r.Versions[i])
	}
	return blueprint.VariantHTTPRead
}

func openingVersionOutcomes(r model.Request) []model.Outcome {
	if i := openingIndex(r); i >= 0 {
		return r.Versions[i].Outcomes
	}
	return nil
}

func withOpeningOutcomes(r model.Request, outcomes []model.Outcome) model.Request {
	i := openingIndex(r)
	if i < 0 {
		return r
	}
	r.Versions = slices.Clone(r.Versions)
	r.Versions[i].Outcomes = slices.Clone(outcomes)
	return r
}

func phaseOf(bp model.Blueprint) string {
	if bp.Phase == "pre" {
		return "pre"
	}
	return "post"
}
