// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"bytes"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/report"

	"github.com/spf13/cobra"
)

func ledgerEntry(run, label string) flowi.LedgerEntry {
	return flowi.LedgerEntry{Run: run, FlowPath: "orders", Resource: report.Resource{Label: label, Request: "orders/delete", State: report.ResourcePending}}
}

func TestPrintLedger_Given_none_When_printed_Then_says_nothing_was_left_behind(t *testing.T) {
	var buf bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)

	printLedger(cmd, nil)

	if !strings.Contains(buf.String(), "Nothing left behind") {
		t.Errorf("output %q", buf.String())
	}
}

func TestPrintLedger_Given_entries_When_printed_Then_one_line_each_with_the_reason_a_removal_failed(t *testing.T) {
	var buf bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	failed := jsonLedgerEntry{Run: "r2", Flow: "orders", Label: "order 7", Request: "orders/delete", State: "failed", Detail: "the server answered 500"}

	printLedger(cmd, []jsonLedgerEntry{failed})

	want := "r2  orders  failed: order 7 (orders/delete)\n    the server answered 500\n"
	if buf.String() != want {
		t.Errorf("output %q, want %q", buf.String(), want)
	}
}

func TestLedgerRuns_Given_all_Then_each_run_once_oldest_first_and_given_an_id_Then_only_that_run(t *testing.T) {
	// The ledger lists newest first; removing the oldest run first undoes things in the order they were made backwards.
	entries := []flowi.LedgerEntry{ledgerEntry("new", "a"), ledgerEntry("new", "b"), ledgerEntry("old", "c")}

	all := ledgerRuns(entries, nil, true)
	one := ledgerRuns(entries, []string{"new"}, false)

	if len(all) != 2 || all[0].Run != "old" || all[1].Run != "new" || len(one) != 1 || one[0].Run != "new" {
		t.Fatalf("all %+v one %+v", all, one)
	}
}

func TestJSONLedger_When_an_entry_held_a_secret_Then_it_says_it_cannot_be_removed(t *testing.T) {
	e := ledgerEntry("r", "x")
	e.Secret = true

	got := jsonLedger([]flowi.LedgerEntry{e})

	if got[0].Removable {
		t.Errorf("a masked value cannot be sent: %+v", got[0])
	}
}
