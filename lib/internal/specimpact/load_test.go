// SPDX-License-Identifier: Apache-2.0

package specimpact

import (
	"os"
	"strings"
	"testing"

	yamlcodec "github.com/githugt/flowi/lib/internal/codec/yaml"
	"github.com/githugt/flowi/lib/internal/specdiff"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/store"
)

const shopID model.ID = "01JD0000000000000000000001"

func loadShop(t *testing.T) []model.Collection {
	t.Helper()
	c, diags, err := store.New(yamlcodec.New(settings.Schema())).Load("testdata/shop")
	if err != nil || diags.HasErrors() {
		t.Fatalf("loading the shop collection: %v %v", err, diags)
	}
	return []model.Collection{c}
}

func shopSpec(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("testdata/shop.openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// change makes the shop description different by replacing one piece of it (which must be there once), and says what
// that does to the collection.
func changeSpec(t *testing.T, from, to string) ([]specdiff.Change, []Hit) {
	t.Helper()
	old := shopSpec(t)
	if strings.Count(old, from) != 1 {
		t.Fatalf("%q is in the description %d times, want once", from, strings.Count(old, from))
	}
	a, err := specdiff.Parse([]byte(old))
	if err != nil {
		t.Fatal(err)
	}
	b, err := specdiff.Parse([]byte(strings.Replace(old, from, to, 1)))
	if err != nil {
		t.Fatal(err)
	}
	changes := specdiff.Diff(a, b)
	return changes, Find(loadShop(t), shopID, changes)
}
