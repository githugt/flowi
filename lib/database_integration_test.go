// SPDX-License-Identifier: Apache-2.0

//go:build integration

// The database browser against real PostgreSQL, MySQL and MariaDB servers: run `just test-integration`, which starts
// testdata/compose/docker-compose.yml. Addresses can be changed with FLOWI_TEST_POSTGRES, _MYSQL and _MARIADB.

package flowi

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/dataset"
	"github.com/githugt/flowi/lib/model"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Before: the browser had only been tried against SQLite.

func TestSendingDatabase_integration_Given_a_real_server_When_browsed_Then_tables_keys_rows_and_a_query_work(t *testing.T) {
	address := func(env, fallback string) string {
		if v := os.Getenv(env); v != "" {
			return v
		}
		return fallback
	}
	for _, s := range []struct{ driver, server string }{
		{model.DriverPostgres, address("FLOWI_TEST_POSTGRES", "postgres://flowi:flowi@127.0.0.1:5433/flowi?sslmode=disable")},
		{model.DriverMySQL, address("FLOWI_TEST_MYSQL", "mysql://flowi:flowi@127.0.0.1:3307/flowi")},
		{model.DriverMariaDB, address("FLOWI_TEST_MARIADB", "mariadb://flowi:flowi@127.0.0.1:3308/flowi")},
	} {
		t.Run(s.driver, func(t *testing.T) {
			// Arrange
			seedBrowserTables(t, s.driver, s.server)
			ws := demoWorkspace(t)
			dir := filepath.Join(t.TempDir(), "shop")
			m, err := ws.Collections().Init(dir, "shop", true)
			if err != nil {
				t.Fatal(err)
			}
			rt, err := ws.Requests().NewDataset(m.ID, "shop-query", s.driver)
			if err != nil {
				t.Fatal(err)
			}
			_, r, err := ws.requestFor(rt)
			if err != nil {
				t.Fatal(err)
			}
			r.Versions[0].Dataset = &model.Dataset{Driver: s.driver, Server: s.server, Query: "SELECT 1"}
			if err := ws.Requests().Save(rt, r, SaveOptions{DropComments: true}); err != nil {
				t.Fatal(err)
			}
			sources := slices.DeleteFunc(ws.Sending().DatabaseSources(), func(x DatabaseSource) bool { return x.Collection != m.ID })
			if len(sources) != 1 {
				t.Fatalf("sources %+v", sources)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()

			// Act
			got, err := ws.Sending().Database(ctx, sources[0].ID, "")
			if err != nil {
				t.Fatal(err)
			}
			table := func(name string) dataset.CatalogTable {
				i := slices.IndexFunc(got.Tables, func(x dataset.CatalogTable) bool { return x.Name == name })
				if i < 0 {
					t.Fatalf("no table %s in %+v", name, got.Tables)
				}
				return got.Tables[i]
			}
			customers, orders, view := table("browse_customers"), table("browse_orders"), table("browse_paid")
			rows, err := ws.Sending().DatabaseSample(ctx, sources[0].ID, "", customers.Schema, customers.Name, []string{"id", "api_token", "born", "balance", "note"}, 3)
			if err != nil {
				t.Fatal(err)
			}
			statement := fmt.Sprintf("SELECT * FROM %s LIMIT 50", dataset.QuoteName(s.driver, orders.Schema, orders.Name))
			query, err := ws.Sending().NewDatabaseQuery(sources[0].ID, orders.Name, statement)
			if err != nil {
				t.Fatal(err)
			}
			send, err := ws.Sending().Send(ctx, query, SendOptions{Save: "none"})
			if err != nil {
				t.Fatal(err)
			}
			for range send.Events() {
			}
			sent := send.Wait()

			// Assert
			column := func(tb dataset.CatalogTable, name string) dataset.CatalogColumn {
				i := slices.IndexFunc(tb.Columns, func(c dataset.CatalogColumn) bool { return c.Name == name })
				if i < 0 {
					t.Fatalf("no column %s in %+v", name, tb)
				}
				return tb.Columns[i]
			}
			if c := column(customers, "id"); !c.Primary || c.Nullable || c.Type == "" {
				t.Errorf("customers.id %+v", c)
			}
			if c := column(customers, "email"); !c.Unique || c.Primary {
				t.Errorf("customers.email %+v", c)
			}
			if c := column(orders, "customer_id"); c.References != "browse_customers.id" || c.Nullable {
				t.Errorf("orders.customer_id %+v", c)
			}
			if c := column(orders, "status"); !c.Index || c.Unique {
				t.Errorf("orders.status %+v", c)
			}
			if customers.View || !view.View || len(view.Columns) == 0 {
				t.Errorf("view %+v", view)
			}
			if len(rows) != 2 || rows[0][1] != HiddenValue || rows[1][4] != "NULL" || rows[0][2] == "" {
				t.Errorf("sample %q", rows)
			}
			if count, _ := sent.Record.Rows(); count != 2 {
				t.Errorf("the new query gave %d rows, %+v", count, sent.Diags)
			}
			t.Logf("tables %+v\nsample %q", got.Tables, rows)
		})
	}
}

// seedBrowserTables (re)creates two tables and a view, once the server answers.
func seedBrowserTables(t *testing.T, driver, server string) {
	t.Helper()
	name, dsn := "pgx", server
	if driver != model.DriverPostgres {
		u, err := url.Parse(server)
		if err != nil {
			t.Fatal(err)
		}
		pass, _ := u.User.Password()
		name, dsn = "mysql", fmt.Sprintf("%s:%s@tcp(%s)%s", u.User.Username(), pass, u.Host, u.Path)
	}
	db, err := sql.Open(name, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	deadline := time.Now().Add(90 * time.Second)
	for db.PingContext(t.Context()) != nil {
		if time.Now().After(deadline) {
			t.Fatalf("%s did not come up: is the compose file running? (just test-integration)", driver)
		}
		time.Sleep(time.Second) // real database container coming up: nothing to hook
	}
	for _, statement := range []string{
		"DROP VIEW IF EXISTS browse_paid",
		"DROP TABLE IF EXISTS browse_orders",
		"DROP TABLE IF EXISTS browse_customers",
		"CREATE TABLE browse_customers (id INTEGER PRIMARY KEY, email VARCHAR(80) NOT NULL UNIQUE, api_token VARCHAR(40), born TIMESTAMP NULL, balance DECIMAL(10,2), note VARCHAR(40))",
		"CREATE TABLE browse_orders (id INTEGER PRIMARY KEY, customer_id INTEGER NOT NULL, status VARCHAR(20) NOT NULL, FOREIGN KEY (customer_id) REFERENCES browse_customers (id))",
		"CREATE INDEX browse_by_status ON browse_orders (status)",
		"CREATE VIEW browse_paid AS SELECT id, status FROM browse_orders WHERE status = 'paid'",
		"INSERT INTO browse_customers VALUES (1, 'ada@example.com', 'not-a-real-token', '2024-03-05 10:20:30', 19.90, 'vip')",
		"INSERT INTO browse_customers VALUES (2, 'grace@example.com', 'not-a-real-token', NULL, 5.00, NULL)",
		"INSERT INTO browse_orders VALUES (1, 1, 'paid')",
		"INSERT INTO browse_orders VALUES (2, 1, 'new')",
	} {
		if _, err := db.ExecContext(t.Context(), statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}
