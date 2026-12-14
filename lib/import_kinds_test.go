// SPDX-License-Identifier: Apache-2.0

package flowi

import "testing"

func TestImportKinds_Given_the_table_Then_every_kind_is_named_once_and_has_a_way_to_be_read(t *testing.T) {
	// Before: the kinds were named in six places that could drift; one table now drives them.
	seen := map[ImportKind]bool{}

	for _, k := range ImportKinds() {
		if seen[k.Kind] {
			t.Errorf("kind %q listed twice", k.Kind)
		}
		seen[k.Kind] = true
		if k.Label == "" || k.Short == "" || k.Group == "" || k.Source == "" {
			t.Errorf("kind %q is missing a field: %+v", k.Kind, k)
		}
		_, hasTransform := importerFor(k.Kind)
		own := k.Kind == ImportOpenAPI || k.Kind == ImportAsyncAPI || k.Kind == ImportProto || k.Kind == ImportArazzo
		if hasTransform == own {
			t.Errorf("kind %q: transform %v but own planning %v", k.Kind, hasTransform, own)
		}
	}

	if len(seen) != 14 {
		t.Errorf("got %d kinds, want 14", len(seen))
	}
}
