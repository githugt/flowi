// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"os"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// useConnection notes on the login request that it starts with the connection, keeping the address it has.
func useConnection(t *testing.T, w *Workspace, name string) (RequestTarget, string) {
	t.Helper()
	target, base := overlayLoginTarget(t, w)
	_, r, _ := w.requestFor(target)
	r.Versions[0].Connection = name
	if err := w.Requests().Save(target, r, SaveOptions{DropComments: true}); err != nil {
		t.Fatal(err)
	}
	return target, base.URL
}

func TestSetCollectionConnections_should_write_them_to_the_manifest_and_keep_them_after_a_reload(t *testing.T) {
	// Before: the address of a service was written out in every request.
	w := demoWorkspace(t)
	target, _ := overlayLoginTarget(t, w)
	conns := []model.Connection{
		{Name: "shop", Description: "The shop API", URL: "{{env.base_url}}", Auth: "partner"},
		{Name: "orders-db", URL: "postgres://orders@localhost:5432/orders"},
	}

	err := w.Settings().SetCollectionConnections(target.Collection, conns, SaveOptions{DropComments: true})

	c, _ := w.collection(target.Collection)
	if err != nil || len(c.Manifest.Connections) != 2 || c.Manifest.Connections[0].Auth != "partner" || c.Manifest.Connections[1].URL != "postgres://orders@localhost:5432/orders" {
		t.Fatalf("connections %+v, err %v", c.Manifest.Connections, err)
	}
}

func TestSetCollectionConnections_should_refuse_what_cannot_be_used_and_save_nothing(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := overlayLoginTarget(t, w)
	bad := [][]model.Connection{
		{{Name: "with space", URL: "http://x"}},
		{{Name: "", URL: "http://x"}},
		{{Name: "shop", URL: ""}},
		{{Name: "shop", URL: "http://x/{{secret.token}}"}},
		{{Name: "dup", URL: "http://x"}, {Name: "dup", URL: "http://y"}},
	}
	for _, conns := range bad {
		if err := w.Settings().SetCollectionConnections(target.Collection, conns, SaveOptions{DropComments: true}); err == nil {
			t.Errorf("%v was accepted", conns)
		}
	}

	c, _ := w.collection(target.Collection)
	if len(c.Manifest.Connections) != 0 {
		t.Fatalf("connections %+v were saved", c.Manifest.Connections)
	}
}

func TestSetWorkspaceConnections_should_write_them_to_workspace_yaml(t *testing.T) {
	// Before: a local database or a proxy had to be written into every collection that used it.
	w := demoWorkspace(t)

	err := w.Settings().SetWorkspaceConnections([]model.Connection{{Name: "local-db", URL: "postgres://postgres@localhost:5432/postgres"}}, SaveOptions{})

	got := w.Settings().WorkspaceConnections()
	if err != nil || len(got) != 1 || got[0].Name != "local-db" {
		t.Fatalf("connections %+v, err %v", got, err)
	}
	if bad := w.Settings().SetWorkspaceConnections([]model.Connection{{Name: "x y", URL: "u"}}, SaveOptions{}); bad == nil {
		t.Fatal("a name with a space was accepted")
	}
}

// Before: n/a. Changing the address of a connection rewrote nothing, so a request kept sending to the old one, or (when
// the address was read out of {{conn.x}}) could not be read without Flowi. The request holds the address, and the change
// is written into it.
func TestSetCollectionConnections_Given_a_request_uses_the_connection_When_its_address_changes_Then_the_request_file_has_the_new_address(t *testing.T) {
	w := demoWorkspace(t)
	target, addr := useConnection(t, w, "shop")
	base := strings.TrimSuffix(addr, strings.TrimPrefix(addr, "{{env.base_url}}"))
	if base != "{{env.base_url}}" {
		t.Skipf("the demo login address is %q", addr)
	}
	rest := strings.TrimPrefix(addr, base)
	if err := w.Settings().SetCollectionConnections(target.Collection, []model.Connection{{Name: "shop", URL: base}}, SaveOptions{DropComments: true}); err != nil {
		t.Fatal(err)
	}

	err := w.Settings().SetCollectionConnections(target.Collection, []model.Connection{{Name: "shop", URL: "https://api.example.test"}}, SaveOptions{DropComments: true})

	_, r, _ := w.requestFor(target)
	data, _ := os.ReadFile(r.File)
	if err != nil || r.Versions[0].URL != "https://api.example.test"+rest || r.Versions[0].Connection != "shop" || !strings.Contains(string(data), "connection: shop") {
		t.Fatalf("address %q, connection %q, err %v\n%s", r.Versions[0].URL, r.Versions[0].Connection, err, data)
	}
}

// Before: n/a. A request whose address was typed over is not tied to the connection: an edit of the connection leaves its
// address alone and drops the stale name. Deleting the connection leaves every address as written.
func TestSetCollectionConnections_Given_the_address_was_typed_over_or_the_connection_is_deleted_Then_the_address_is_kept_and_the_name_goes(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := overlayLoginTarget(t, w)
	_, r, _ := w.requestFor(target)
	r.Versions[0].URL = "https://typed.example.test/login"
	r.Versions[0].Connection = "shop"
	if err := w.Requests().Save(target, r, SaveOptions{DropComments: true}); err != nil {
		t.Fatal(err)
	}
	save := func(conns ...model.Connection) {
		t.Helper()
		if err := w.Settings().SetCollectionConnections(target.Collection, conns, SaveOptions{DropComments: true}); err != nil {
			t.Fatal(err)
		}
	}
	save(model.Connection{Name: "shop", URL: "https://api.example.test"})

	save(model.Connection{Name: "shop", URL: "https://api2.example.test"})

	_, after, _ := w.requestFor(target)
	if after.Versions[0].URL != "https://typed.example.test/login" || after.Versions[0].Connection != "" {
		t.Fatalf("typed over: address %q, connection %q", after.Versions[0].URL, after.Versions[0].Connection)
	}

	// Linked again, then the connection is deleted: the address stays and the name goes.
	_, r, _ = w.requestFor(target)
	r.Versions[0].URL, r.Versions[0].Connection = "https://api2.example.test/login", "shop"
	if err := w.Requests().Save(target, r, SaveOptions{DropComments: true}); err != nil {
		t.Fatal(err)
	}
	save()
	_, gone, _ := w.requestFor(target)
	if gone.Versions[0].URL != "https://api2.example.test/login" || gone.Versions[0].Connection != "" {
		t.Fatalf("deleted: address %q, connection %q", gone.Versions[0].URL, gone.Versions[0].Connection)
	}
}

// Before: n/a. A workspace connection reaches the requests of every collection that uses it; one a collection also
// defines is the collection's own, and is left alone.
func TestSetWorkspaceConnections_Given_a_request_uses_a_workspace_connection_When_it_changes_Then_the_request_follows(t *testing.T) {
	w := demoWorkspace(t)
	target, addr := useConnection(t, w, "gateway")
	if err := w.Settings().SetWorkspaceConnections([]model.Connection{{Name: "gateway", URL: addr}}, SaveOptions{DropComments: true}); err != nil {
		t.Fatal(err)
	}

	err := w.Settings().SetWorkspaceConnections([]model.Connection{{Name: "gateway", URL: "https://gw.example.test/v2"}}, SaveOptions{DropComments: true})

	_, r, _ := w.requestFor(target)
	if err != nil || r.Versions[0].URL != "https://gw.example.test/v2" || r.Versions[0].Connection != "gateway" {
		t.Fatalf("address %q, connection %q, err %v", r.Versions[0].URL, r.Versions[0].Connection, err)
	}
}
