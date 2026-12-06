// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func filesFixture(t *testing.T) model.Collection {
	t.Helper()
	root := t.TempDir()
	for _, f := range []string{"payloads/order.json", "protos/shop.proto"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	version := func(v model.RequestVersion) []model.RequestVersion { return []model.RequestVersion{v} }
	return model.Collection{
		Root: root,
		Requests: []model.Request{
			{Path: "orders/create", Versions: version(model.RequestVersion{Body: model.Body{File: "payloads/order.json"}})},
			{Path: "orders/replay", Versions: version(model.RequestVersion{Body: model.Body{File: "payloads/order.json"}})},
			{Path: "orders/upload", Versions: version(model.RequestVersion{Body: model.Body{Multipart: []model.Field{{Key: "scan", Value: map[string]any{"file": "scans/gone.png"}}, {Key: "note", Value: "hi"}}}})},
			{Path: "shop/call", Versions: version(model.RequestVersion{GRPC: &model.GRPC{Proto: []string{"protos/shop.proto"}, Import: []string{"../shared"}}})},
			{Path: "shop/tpl", Versions: version(model.RequestVersion{Body: model.Body{File: "{{env.dir}}/a.json"}})},
			{Path: "data/rows", Versions: version(model.RequestVersion{File: &model.DataFile{Path: "/etc/rows.csv"}})},
		},
	}
}

// Before: the Uses tab did not say whether the files the requests name were there.
func TestFilesOf_Given_files_on_disk_When_listed_Then_missing_and_outside_come_first_and_each_names_its_requests(t *testing.T) {
	// Arrange
	c := filesFixture(t)

	// Act
	got := filesOf(c)

	// Assert
	var order []string
	for _, f := range got.Files {
		order = append(order, f.State+":"+f.Path)
	}
	want := []string{"missing:scans/gone.png", "outside:../shared", "outside:/etc/rows.csv", "found:payloads/order.json", "found:protos/shop.proto"}
	if !slices.Equal(order, want) {
		t.Fatalf("files = %v, want %v", order, want)
	}
	if o := got.Files[3]; !slices.Equal(o.Requests, []string{"orders/create", "orders/replay"}) {
		t.Fatalf("order.json requests = %v", o.Requests)
	}
	if got.Unchecked != 1 {
		t.Fatalf("unchecked = %d", got.Unchecked)
	}
}

func TestFilesOf_Given_a_collection_with_no_folder_When_listed_Then_nothing_is_called_missing(t *testing.T) {
	// Arrange
	c := filesFixture(t)
	c.Root = ""

	// Act
	got := filesOf(c)

	// Assert
	for _, f := range got.Files {
		if f.State != fileFound {
			t.Fatalf("%+v", f)
		}
	}
}
