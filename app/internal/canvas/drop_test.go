// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// A step dragged by its left edge has its centre outside a narrow lane while
// the pointer is inside it. The place follows the pointer: in the room of a
// lane, away from its steps, that is the end of the lane, not the gap of the
// connector that leaves the container (which reaches into the container and
// used to turn this drop into "already there" or a place after the container).
func TestReorderTarget_Given_a_pointer_in_the_room_of_a_lane_When_dropping_Then_the_step_goes_to_the_lane_end(t *testing.T) {
	f := model.Flow{Nodes: []model.Node{
		{ID: "c", Type: "condition", Then: []model.Node{{ID: "x", Type: "log"}}},
		{ID: "z", Type: "request"},
		{ID: "m", Type: "request"},
	}}
	d := Layout(f, nil, nil)
	lane := d.Lanes[0]
	// the strip of the lane above its step: inside the lane, on no step
	inRoom := Point{X: lane.X + lane.W/2, Y: lane.Y + laneInset/4}
	if on, over := UnitAt(d, inRoom); over && on.ID == "x" {
		t.Fatalf("the point %+v is on the step: lane %+v", inRoom, lane)
	}

	list, index, ok := ReorderTarget(d, inRoom, "m", "m", 20, func(string) (string, int, bool) { return "", 0, false })

	if !ok || list != lane.Path || index != LaneLength(d, lane) {
		t.Fatalf("got list %q index %d ok %v, want the end of lane %q (%d)", list, index, ok, lane.Path, LaneLength(d, lane))
	}
}

func stripDiagram(t *testing.T) (Diagram, Unit) {
	t.Helper()
	f := model.Flow{Nodes: []model.Node{
		{ID: "a", Type: "log"}, {ID: "b", Type: "log"}, {ID: "c", Type: "log"},
		{ID: "r", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R1"}}},
	}}
	d := Layout(f, nil, nil)
	for _, u := range d.Units {
		if u.Kind == KindStrip {
			return d, u
		}
	}
	t.Fatalf("no strip in %+v", d.Units)
	return d, Unit{}
}

func notFound(string) (string, int, bool) { return "", 0, false }

func TestSlotIn_Given_a_strip_When_the_pointer_is_before_between_or_after_its_cards_Then_the_gap_is_clamped_to_the_strip(t *testing.T) {
	_, u := stripDiagram(t)
	n := len(u.Nodes)

	far := SlotIn(u, u.X-1000)
	beyond := SlotIn(u, u.X+u.W+1000)
	middle := SlotIn(u, u.X+StripPad/2+ActionW) // right on the gap after the first card

	if n != 3 || far != 0 || beyond != n || middle != 1 {
		t.Fatalf("n %d far %d beyond %d middle %d", n, far, beyond, middle)
	}
}

func TestCardTarget_Given_a_new_card_dropped_over_a_strip_Then_it_lands_in_the_gap_under_the_pointer_with_a_marker(t *testing.T) {
	d, u := stripDiagram(t)
	list, first, _ := SplitPath(u.Path)

	slot := CardTarget(d, Point{X: u.X + StripPad/2 + 2*ActionW, Y: u.Y + u.H/2}, "new", 20, notFound)

	if !slot.OK || slot.List != list || slot.Index != first+2 || slot.H != u.H || slot.X != u.X+StripPad/2+2*ActionW {
		t.Fatalf("slot %+v, want index %d in %q", slot, first+2, list)
	}
}

func TestCardTarget_Given_a_card_dropped_where_it_already_is_Then_there_is_no_slot(t *testing.T) {
	d, u := stripDiagram(t)
	list, first, _ := SplitPath(u.Path)
	at := func(node string) (string, int, bool) {
		if node == "b" {
			return list, first + 1, true
		}
		return "", 0, false
	}

	before := CardTarget(d, Point{X: u.X + StripPad/2 + ActionW, Y: u.Y + u.H/2}, "b", 20, at)  // the gap before it
	after := CardTarget(d, Point{X: u.X + StripPad/2 + 2*ActionW, Y: u.Y + u.H/2}, "b", 20, at) // the gap after it
	moved := CardTarget(d, Point{X: u.X + StripPad/2, Y: u.Y + u.H/2}, "b", 20, at)

	if before.OK || after.OK {
		t.Fatalf("dropping a card beside itself changes nothing: %+v %+v", before, after)
	}
	if !moved.OK || moved.Index != first {
		t.Fatalf("to the front: %+v", moved)
	}
}

func TestCardTarget_and_UnitTarget_Given_empty_space_Then_there_is_no_slot(t *testing.T) {
	d, _ := stripDiagram(t)
	away := Point{X: -5000, Y: -5000}

	card := CardTarget(d, away, "new", 20, notFound)
	unit := UnitTarget(d, away, "u", "a", 20, notFound)

	if card.OK || unit.OK || card != (Slot{}) || unit != (Slot{}) {
		t.Fatalf("card %+v unit %+v", card, unit)
	}
}

func TestRequestAt_Given_a_point_over_a_request_block_Then_it_is_found_unless_it_is_the_one_excluded(t *testing.T) {
	d, _ := stripDiagram(t)
	var req Unit
	for _, u := range d.Units {
		if u.Kind == KindRequest {
			req = u
		}
	}
	inside := Point{X: req.X + req.W/2, Y: req.Y + req.H/2}

	found, ok := RequestAt(d, inside, "")
	_, excluded := RequestAt(d, inside, req.ID)
	_, outside := RequestAt(d, Point{X: req.X - 500, Y: req.Y - 500}, "")

	if !ok || found.ID != req.ID || excluded || outside {
		t.Fatalf("found %+v %v excluded %v outside %v", found, ok, excluded, outside)
	}
}

func TestCellsOf_Given_a_request_with_nothing_drawn_with_it_Then_it_has_the_one_default_cell(t *testing.T) {
	cells := CellsOf(Unit{Nodes: []string{"r"}})
	drawn := CellsOf(Unit{Nodes: []string{"r", "x"}, Cells: []Cell{{W: 10, H: 5}, {X: 10, W: 20, H: 5}}})

	if len(cells) != 1 || cells[0].W != requestW || cells[0].H != requestH || len(drawn) != 2 {
		t.Fatalf("cells %+v drawn %+v", cells, drawn)
	}
}
