// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// Before: the names of tables and columns had to come from somewhere else.

func TestSendingDatabase_Given_a_database_request_When_browsed_Then_tables_columns_keys_and_rows_are_read(t *testing.T) {
	// Arrange
	ws := demoWorkspace(t)
	dir := filepath.Join(t.TempDir(), "shop")
	m, err := ws.Collections().Init(dir, "shop", true)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "shop.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(context.Background(), `CREATE TABLE customers (id INTEGER PRIMARY KEY, api_token TEXT);
		CREATE TABLE orders (id INTEGER PRIMARY KEY, customer_id INTEGER NOT NULL REFERENCES customers(id), status TEXT NOT NULL, note TEXT);
		CREATE INDEX by_status ON orders(status);
		INSERT INTO customers VALUES (1, 'abc123'); INSERT INTO orders VALUES (1, 1, 'paid', NULL), (2, 1, 'new', 'x')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	rt, err := ws.Requests().NewDataset(m.ID, "shop-query", model.DriverSQLite)
	if err != nil {
		t.Fatal(err)
	}
	_, r, err := ws.requestFor(rt)
	if err != nil {
		t.Fatal(err)
	}
	r.Versions[0].Dataset = &model.Dataset{Driver: model.DriverSQLite, Server: "shop.db", Query: "SELECT 1"}
	if err := ws.Requests().Save(rt, r, SaveOptions{DropComments: true}); err != nil {
		t.Fatal(err)
	}

	// Act
	sources := slices.DeleteFunc(ws.Sending().DatabaseSources(), func(x DatabaseSource) bool { return x.Collection != m.ID })
	if len(sources) != 1 {
		t.Fatalf("sources %+v", sources)
	}
	got, err := ws.Sending().Database(context.Background(), sources[0].ID, "")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ws.Sending().DatabaseSample(context.Background(), sources[0].ID, "", "", "customers", []string{"id", "api_token"}, 3)
	if err != nil {
		t.Fatal(err)
	}
	query, err := ws.Sending().NewDatabaseQuery(sources[0].ID, "orders", `SELECT * FROM "orders" LIMIT 50`)
	if err != nil {
		t.Fatal(err)
	}
	send, err := ws.Sending().Send(context.Background(), query, SendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for range send.Events() {
	}
	sent := send.Wait()

	// Assert
	if sources[0].Name != "shop.db" || len(got.Tables) != 2 {
		t.Fatalf("source %q, tables %+v", sources[0].Name, got.Tables)
	}
	orders := got.Tables[1]
	if orders.Name != "orders" || orders.Rows != 2 || len(orders.Columns) != 4 {
		t.Fatalf("orders %+v", orders)
	}
	if !orders.Columns[0].Primary || orders.Columns[1].References != "customers.id" || !orders.Columns[2].Index || orders.Columns[1].Nullable || !orders.Columns[3].Nullable {
		t.Errorf("columns %+v", orders.Columns)
	}
	if len(rows) != 1 || rows[0][0] != "1" || rows[0][1] != HiddenValue {
		t.Errorf("sample %q", rows)
	}
	// The new request runs as it is: it is beside the file it reads.
	if count, _ := sent.Record.Rows(); query.Collection != m.ID || count != 2 {
		t.Errorf("new query %+v, %d rows, %+v", query, count, sent.Diags)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "requests", "database-browser.req.yaml")); statErr == nil {
		t.Error("browsing wrote a request file")
	}
}
