// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/dataset"
)

// Before: n/a. There was no database browser.

func TestDatabaseView_Given_a_catalog_When_shown_Then_rows_are_short_and_keys_are_badges(t *testing.T) {
	// Arrange
	db := flowi.Database{Tables: []dataset.CatalogTable{
		{Schema: "public", Name: "orders", Rows: 1_234_567, Columns: []dataset.CatalogColumn{
			{Name: "id", Type: "uuid", Primary: true},
			{Name: "customer_id", Type: "uuid", References: "customers.id", Nullable: true},
		}},
		{Name: "report", View: true, Rows: -1},
		{Name: "unknown", Rows: -1},
	}}

	// Act
	got := databaseView(db)

	// Assert
	orders := got.Tables[0]
	if orders.Title != "public.orders" || orders.Short != "1.2 M rows" || orders.About != "about 1.2 M rows" {
		t.Errorf("orders %+v", orders)
	}
	if orders.Columns[0].Keys[0].Text != "primary" || orders.Columns[1].Keys[0].Text != "→ customers.id" || orders.Columns[1].Null != "yes" {
		t.Errorf("columns %+v", orders.Columns)
	}
	if got.Tables[1].About != "view" || got.Tables[2].About != "" {
		t.Errorf("view %q, unknown %q", got.Tables[1].About, got.Tables[2].About)
	}
}

func TestRowCount_Given_sizes_Then_they_are_short(t *testing.T) {
	for n, want := range map[int64]string{61: "61", 2140: "2140", 88_000: "88 k", 4_800_000: "4.8 M", 250_000_000: "250 M", 3_000_000_000: "3 B"} {
		if got := rowCount(n); got != want {
			t.Errorf("rowCount(%d) = %q, want %q", n, got, want)
		}
	}
}
