// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// memoryConnections keeps the connections in memory, as the library keeps them in files.
type memoryConnections struct {
	shared []model.Connection
	saved  map[string][]model.Connection
	err    error
}

func (m *memoryConnections) WorkspaceConnections() []model.Connection { return slices.Clone(m.shared) }
func (m *memoryConnections) SetWorkspaceConnections(c []model.Connection, _ flowi.SaveOptions) error {
	m.shared = c
	return m.err
}
func (m *memoryConnections) SetCollectionConnections(id model.ID, c []model.Connection, _ flowi.SaveOptions) error {
	if m.saved == nil {
		m.saved = map[string][]model.Connection{}
	}
	m.saved[string(id)] = c
	return m.err
}

func connectionsFixture(t *testing.T, mem *memoryConnections) *bridge.App {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Manifest.Connections = []model.Connection{{Name: "shop", Description: "The shop API", URL: "{{env.base_url}}", Auth: "partner"}}
	c.Auths = []model.NamedAuth{{Meta: model.Meta{Name: "partner"}}}
	c.Requests[2].Versions[0].URL = "{{env.base_url}}/health"
	c.Requests[2].Versions[0].Connection = "shop"
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit, bridge.WithConnections(mem))
	app.Start(t.Context())
	return app
}

// Before: the address of a service was written into every request, and no screen listed what was shared.
func TestConnectionsService_State_Given_a_collection_and_a_workspace_connection_Then_each_scope_lists_its_own_with_who_uses_it(t *testing.T) {
	app := connectionsFixture(t, &memoryConnections{shared: []model.Connection{{Name: "local-db", URL: "postgres://localhost/db"}}})

	v := app.Connections().State()

	if len(v.Scopes) != 2 || v.Scopes[0].Scope != bridge.WorkspaceScope || len(v.Scopes[0].Connections) != 1 || v.Scopes[0].Connections[0].Name != "local-db" {
		t.Fatalf("scopes %+v", v.Scopes)
	}
	shop := v.Scopes[1]
	if shop.Scope != "C1" || len(shop.Connections) != 1 || shop.Connections[0].Auth != "partner" || !slices.Equal(shop.Connections[0].Uses, []string{"health"}) ||
		!slices.Equal(shop.Auths, []string{"partner"}) {
		t.Fatalf("collection scope %+v", shop)
	}
}

// Before: n/a. The address box offers the connections of the request's collection, then the workspace's.
func TestConnectionsService_ForRequest_Given_a_request_Then_its_collections_connections_come_first_then_the_workspaces_it_does_not_shadow(t *testing.T) {
	app := connectionsFixture(t, &memoryConnections{shared: []model.Connection{{Name: "shop", URL: "shadowed"}, {Name: "local-db", URL: "postgres://localhost/db"}}})

	got := app.Connections().ForRequest("r:C1:R3")

	if len(got) != 2 || got[0].Name != "shop" || got[0].Where != "Shop" || got[0].URL != "{{env.base_url}}" || got[1].Name != "local-db" || got[1].Where != "" {
		t.Fatalf("choices %+v", got)
	}
	if none := app.Connections().ForRequest("screen:home"); len(none) != 0 {
		t.Fatalf("a screen was offered %+v", none)
	}
}

// Before: n/a. A scope is saved whole, and a name is trimmed.
func TestConnectionsService_Save_Given_rows_for_a_collection_and_for_the_workspace_Then_each_goes_to_its_place(t *testing.T) {
	mem := &memoryConnections{}
	app := connectionsFixture(t, mem)

	_, err1 := app.Connections().Save("C1", []bridge.NamedConnectionView{{Name: " api ", URL: "https://api"}}, false)
	_, err2 := app.Connections().Save(bridge.WorkspaceScope, []bridge.NamedConnectionView{{Name: "db", URL: "postgres://x"}}, false)

	got := mem.saved["C1"]
	if err1 != nil || err2 != nil || len(got) != 1 || got[0].Name != "api" || mem.shared[0].Name != "db" {
		t.Fatalf("collection %+v, workspace %+v, errors %v %v", got, mem.shared, err1, err2)
	}
}

// Before: n/a. A refusal comes back with its reason.
func TestConnectionsService_Save_Given_the_library_refuses_Then_the_reason_is_the_error(t *testing.T) {
	app := connectionsFixture(t, &memoryConnections{err: errors.New("no")})

	_, err := app.Connections().Save("C1", []bridge.NamedConnectionView{{Name: "x", URL: "u"}}, false)

	if err == nil {
		t.Fatal("a refusal was not reported")
	}
}

// Before: a request noted nothing about a connection, and the address box offered no way to start from one. Using a
// connection writes its address into the request and notes its name, and the view says the request is linked to it.
func TestRequestService_UseConnection_Given_a_connection_When_used_Then_the_address_is_written_out_and_the_name_noted(t *testing.T) {
	app := connectionsFixture(t, &memoryConnections{shared: []model.Connection{{Name: "gateway", URL: "https://gw.test/v1"}}})
	node := "r:C1:R1"
	if _, err := app.Requests().Open(node); err != nil {
		t.Fatal(err)
	}

	app.Requests().UseConnection(node, "gateway")
	v, _ := app.Requests().Open(node)

	if v.FullURL != "https://gw.test/v1" || v.Current.Connection != "gateway" || v.LinkedWith != "gateway" {
		t.Fatalf("address %q, connection %q, linked with %q", v.FullURL, v.Current.Connection, v.LinkedWith)
	}
}

func TestConnectionsService_Check_Given_one_service_answers_and_one_does_not_Then_each_says_so_and_nothing_else_is_dialed(t *testing.T) {
	// Before: nothing said whether a named service was there.
	m := &memoryConnections{shared: []model.Connection{
		{Name: "up", URL: "postgres://db.test/shop"}, {Name: "down", URL: "nats://bus.test"}, {Name: "later", URL: "{{env.nowhere}}"}}}
	var mu sync.Mutex
	var dialed []string
	dial := func(_ context.Context, _, address string) (net.Conn, error) {
		mu.Lock()
		defer mu.Unlock()
		dialed = append(dialed, address)
		if strings.HasPrefix(address, "bus.") {
			return nil, errors.New("refused")
		}
		a, b := net.Pipe()
		_ = b.Close()
		return a, nil
	}
	app := bridge.NewApp(&vmtest.Backend{}, bridge.NewInlineActor(), (&published{}).emit, bridge.WithConnections(m), bridge.WithDial(dial))
	app.Start(t.Context())

	got := app.Connections().Check()

	slices.Sort(dialed)
	if len(got) != 3 || got[0].State != "up" || got[1].State != "down" || got[2].State != "unknown" || !slices.Equal(dialed, []string{"bus.test:4222", "db.test:5432"}) {
		t.Fatalf("reach %+v, dialed %v", got, dialed)
	}
	view := app.Connections().State()
	if c := view.Scopes[0].Connections[0]; c.Kind != "postgres" || c.Protocol != "PostgreSQL" {
		t.Errorf("connection %+v", c)
	}
}
