// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestProducerElsewhere_Given_several_requests_take_a_value_When_asked_Then_one_keeping_it_everywhere_then_the_last_sent_wins(t *testing.T) {
	taking := func(id model.ID, keep string) model.Collection {
		return model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: id}}, Requests: []model.Request{{Meta: model.Meta{ID: id + "-r"}, Default: "1",
			Versions: []model.RequestVersion{{Label: "1", Extract: []model.Extraction{{Name: "token", Keep: keep}}}}}}}
	}
	cs := []model.Collection{taking("A", ""), taking("B", ""), taking("C", model.KeepCollection)}
	sentB := []flowi.RequestTarget{{Collection: "B", Request: "B-r"}}

	first, _, _ := vm.ProducerElsewhere(cs, "token", "own", nil)
	last, _, _ := vm.ProducerElsewhere(cs, "token", "own", sentB)
	kept, _, _ := vm.ProducerElsewhere(append(cs, taking("D", model.KeepGlobal)), "token", "own", sentB)
	_, _, none := vm.ProducerElsewhere(cs[:1], "token", "A", sentB)

	if first.Manifest.ID != "A" || last.Manifest.ID != "B" || kept.Manifest.ID != "D" || none {
		t.Errorf("first %s, last sent %s, kept %s, in its own only %v", first.Manifest.ID, last.Manifest.ID, kept.Manifest.ID, none)
	}
}
