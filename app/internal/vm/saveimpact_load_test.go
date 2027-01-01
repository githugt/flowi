// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"errors"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// editedImpact is a backend whose impact of the edited request differs from the saved one.
type editedImpact struct {
	*vmtest.Backend
	edited    analysis.Report
	editedErr error
	savedErr  error
}

func (b editedImpact) Impact(t flowi.RequestTarget, v string) (analysis.Report, diag.List, error) {
	if b.savedErr != nil {
		return analysis.Report{}, nil, b.savedErr
	}
	return b.Backend.Impact(t, v)
}

func (b editedImpact) ImpactOfDraft(flowi.RequestTarget, model.Request) (analysis.Report, diag.List, error) {
	return b.edited, nil, b.editedErr
}

func consumerOf(node string, s analysis.Status) analysis.Consumer {
	return analysis.Consumer{Kind: analysis.KindNode, File: "flows/signup.flow.yaml", Flow: "signup", Node: node, Version: "1", Status: s, Reason: "the edit renamed the field"}
}

func reportOf(cs ...analysis.Consumer) analysis.Report {
	return analysis.Report{Versions: []analysis.VersionUsage{{Version: "1", Consumers: cs}}}
}

func loadImpact(t *testing.T, b vm.ChangesBackend) *vm.SaveImpact {
	t.Helper()
	s := vm.NewSaveImpact(b, vmtest.SyncWorker(), flowi.RequestTarget{Collection: "C1", Request: "R1"}, model.Request{Meta: model.Meta{ID: "R1"}})
	notified := 0
	s.OnChange(func() { notified++ })
	s.Load()
	if notified != 1 {
		t.Fatalf("the check told the window %d times, want once", notified)
	}
	return s
}

func TestSaveImpact_Load_Given_an_edit_that_breaks_a_step_that_works_today_Then_one_line_names_it(t *testing.T) {
	b := editedImpact{Backend: &vmtest.Backend{ImpactReport: reportOf(consumerOf("a", analysis.Compatible), consumerOf("b", analysis.Broken))},
		edited: reportOf(consumerOf("a", analysis.Broken), consumerOf("b", analysis.Broken))}

	s := loadImpact(t, b)

	if s.Err() != "" || len(s.Lines()) != 1 || !strings.Contains(s.Lines()[0], "node a") || !strings.Contains(s.Lines()[0], "version 1") {
		t.Fatalf("lines %q err %q", s.Lines(), s.Err())
	}
}

func TestSaveImpact_Load_Given_an_edit_that_breaks_nothing_new_Then_there_are_no_lines_and_no_error(t *testing.T) {
	b := editedImpact{Backend: &vmtest.Backend{ImpactReport: reportOf(consumerOf("a", analysis.Compatible))}, edited: reportOf(consumerOf("a", analysis.Compatible))}

	s := loadImpact(t, b)

	if s.Err() != "" || len(s.Lines()) != 0 {
		t.Fatalf("lines %q err %q", s.Lines(), s.Err())
	}
}

func TestSaveImpact_Load_Given_the_library_cannot_judge_Then_the_reason_is_kept_and_no_lines_are_made_up(t *testing.T) {
	cases := map[string]editedImpact{
		"saved":  {Backend: &vmtest.Backend{}, savedErr: errors.New("the flows could not be read")},
		"edited": {Backend: &vmtest.Backend{}, editedErr: errors.New("the flows could not be read")},
	}
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			s := loadImpact(t, b)

			if !strings.Contains(s.Err(), "could not be read") || len(s.Lines()) != 0 {
				t.Fatalf("lines %q err %q", s.Lines(), s.Err())
			}
		})
	}
}
