// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"fmt"
	"testing"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestRunLog_SectionsSince_Given_lines_added_When_asked_from_a_number_Then_only_the_later_lines_come(t *testing.T) {
	l := vm.NewRunLog()
	l.Begin("send")
	l.Add("→ GET /a")
	from := l.Seq()
	l.Add("← 200 (1ms)")
	l.Begin("run")
	l.Add("passed")

	got, ok := l.SectionsSince(from)

	if !ok || len(got) != 2 || got[0].Title != "" || len(got[0].Lines) != 1 || got[0].Lines[0] != "← 200 (1ms)" || got[1].Title == "" || got[1].Lines[0] != "passed" {
		t.Fatalf("got %+v ok=%v", got, ok)
	}
}

func TestRunLog_SectionsSince_Given_old_lines_dropped_When_asked_for_them_Then_it_says_so(t *testing.T) {
	l := vm.NewRunLog()
	for i := range 5100 {
		l.Add(fmt.Sprint("line ", i))
	}

	_, oldOK := l.SectionsSince(10)
	got, newOK := l.SectionsSince(5099)

	if oldOK || !newOK || len(got) != 1 || got[0].Lines[0] != "line 5099" {
		t.Fatalf("old ok=%v, new ok=%v %+v", oldOK, newOK, got)
	}
}

func TestRunLog_Epoch_should_change_when_the_lines_are_replaced_but_not_when_added(t *testing.T) {
	l := vm.NewRunLog()
	e := l.Epoch()

	l.Add("a")
	added := l.Epoch()
	l.Clear()
	cleared := l.Epoch()
	l.Restore([]string{"old"})

	if added != e || cleared == e || l.Epoch() == cleared || l.Seq() != 2 {
		t.Fatalf("epochs %d %d %d %d, seq %d", e, added, cleared, l.Epoch(), l.Seq())
	}
}
