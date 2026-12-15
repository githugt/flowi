// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

func collectionUsing(id, name string, conns []model.Connection, versions ...model.RequestVersion) model.Collection {
	c := model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: model.ID(id), Name: name}, Connections: conns}}
	for i, v := range versions {
		if v.Label == "" {
			v.Label = "1"
		}
		c.Requests = append(c.Requests, model.Request{Path: "r" + string(rune('a'+i)), Versions: []model.RequestVersion{v}})
	}
	return c
}

// Before: a service's address was copied into each request, and nothing said which requests an address change touched.
func TestConnectionUses_Given_requests_carry_the_connection_and_its_address_Then_they_are_listed_with_their_version_when_there_are_several(t *testing.T) {
	c := collectionUsing("C1", "Shop", nil,
		model.RequestVersion{URL: "https://shop.test/a", Connection: "shop"},
		model.RequestVersion{URL: "https://other/x"},
		model.RequestVersion{URL: "https://shop.test", Connection: "shop"},
		model.RequestVersion{URL: "https://typed.test/over", Connection: "shop"}, // the address was typed over: not a use
	)
	c.Requests[0].Versions = append(c.Requests[0].Versions, model.RequestVersion{Label: "2", URL: "https://shop.test/b", Connection: "shop"})

	got := vm.ConnectionUses([]model.Collection{c}, "C1", model.Connection{Name: "shop", URL: "https://shop.test"})

	if want := []string{"ra (1)", "ra (2)", "rc"}; !slices.Equal(got, want) {
		t.Fatalf("uses %v, want %v", got, want)
	}
}

func TestConnectionUses_Given_a_workspace_connection_Then_every_collection_that_does_not_shadow_it_counts(t *testing.T) {
	db := model.Connection{Name: "db", URL: "postgres://x"}
	mine := collectionUsing("C1", "Shop", []model.Connection{db}, model.RequestVersion{URL: "postgres://x/a", Connection: "db"})
	other := collectionUsing("C2", "Billing", nil, model.RequestVersion{URL: "postgres://x/a", Connection: "db"})

	got := vm.ConnectionUses([]model.Collection{mine, other}, "", db)

	if want := []string{"Billing: ra"}; !slices.Equal(got, want) {
		t.Fatalf("uses %v, want %v", got, want)
	}
}

func TestConnectionChoices_Given_the_same_name_in_the_collection_and_the_workspace_Then_the_collections_wins(t *testing.T) {
	c := collectionUsing("C1", "Shop", []model.Connection{{Name: "db", URL: "own"}})

	got := vm.ConnectionChoices(c, []model.Connection{{Name: "db", URL: "shared"}, {Name: "proxy", URL: "p"}})

	if len(got) != 2 || got[0].URL != "own" || got[1].Name != "proxy" {
		t.Fatalf("choices %+v", got)
	}
}

// Before: n/a. A connection is the start of the address of every kind of request.
func TestConnectionUses_Given_a_message_or_a_database_request_Then_its_server_counts(t *testing.T) {
	bus := model.Connection{Name: "bus", URL: "nats://bus"}
	c := model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: "C1"}}, Requests: []model.Request{
		{Path: "events", Versions: []model.RequestVersion{{Label: "1", Connection: "bus", Async: &model.Async{Server: "nats://bus:4222"}}}},
		{Path: "orders", Versions: []model.RequestVersion{{Label: "1", Connection: "bus", Dataset: &model.Dataset{Server: "nats://bus/db"}}}},
	}}

	got := vm.ConnectionUses([]model.Collection{c}, "C1", bus)

	if want := []string{"events", "orders"}; !slices.Equal(got, want) {
		t.Fatalf("uses %v, want %v", got, want)
	}
}
