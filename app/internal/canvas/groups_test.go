// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/app/internal/card"

	"github.com/githugt/flowi/lib/model"
)

func TestLayout_Given_two_neighbouring_steps_in_a_group_Then_one_frame_holds_both_units_and_a_third_stays_out(t *testing.T) {
	// Arrange
	f := model.Flow{Nodes: []model.Node{
		{ID: "a", Type: "set", Group: "session", GroupColor: "teal", GroupNote: "logs in"},
		{ID: "b", Type: "set", Group: "session"},
		{ID: "c", Type: "set"},
	}}

	// Act
	d := Layout(f, nil, nil)

	// Assert
	// Before: steps could not be framed together on the canvas.
	if len(d.Groups) != 1 {
		t.Fatalf("groups %+v", d.Groups)
	}
	g := d.Groups[0]
	a, _ := d.Unit("a")
	b, _ := d.Unit("b")
	c, _ := d.Unit("c")
	if g.ID != "a" || g.Name != "session" || g.Colour != "teal" || g.Note != "logs in" || !slices.Equal(g.Steps, []string{"a", "b"}) {
		t.Errorf("group %+v", g)
	}
	if g.X > a.X || g.X+g.W < b.X+b.W || g.Y > min(a.Y, b.Y) || g.Y+g.H < max(a.Y+a.H, b.Y+b.H) {
		t.Errorf("frame %+v does not hold %+v and %+v", g, a, b)
	}
	if c.X < g.X+g.W {
		t.Errorf("the third step at %d is inside the frame that ends at %d", c.X, g.X+g.W)
	}
}

func TestLayout_Given_no_group_Then_the_diagram_has_no_frames(t *testing.T) {
	// Arrange
	f := model.Flow{Nodes: []model.Node{{ID: "a", Type: "set"}}}

	// Act
	d := Layout(f, nil, nil)

	// Assert
	if d.Groups != nil {
		t.Errorf("groups %+v", d.Groups)
	}
}

func TestLayout_Given_a_folded_group_Then_it_is_one_block_the_flow_closes_up_around_and_no_arrow_loops_in_it(t *testing.T) {
	// Arrange
	req := &model.RequestCall{}
	f := model.Flow{Nodes: []model.Node{
		{ID: "a", Type: "request", Request: req},
		{ID: "b", Type: "request", Request: req, Group: "session", Needs: []string{"a"}},
		{ID: "c", Type: "request", Request: req, Group: "session", Needs: []string{"b"}},
		{ID: "d", Type: "request", Request: req, Needs: []string{"c"}},
	}}
	open := Layout(f, nil, nil, WithCards(map[string]card.Card{}))

	// Act
	d := Layout(f, nil, map[string]bool{"b": true}, WithCards(map[string]card.Card{}))

	// Assert
	// Before: a group could not be folded, so a long flow stayed as wide as all its steps.
	block, ok := d.Unit("b")
	if !ok || block.Kind != KindFolded || !slices.Equal(block.Nodes, []string{"b", "c"}) {
		t.Fatalf("units %+v", d.Units)
	}
	if len(d.Groups) != 1 || !d.Groups[0].Folded || d.Groups[0].W != block.W {
		t.Errorf("groups %+v", d.Groups)
	}
	for _, e := range d.Edges {
		if e.From == e.To {
			t.Errorf("an arrow loops on %s", e.From)
		}
	}
	last, _ := d.Unit("d")
	wasLast, _ := open.Unit("d")
	if last.X >= wasLast.X {
		t.Errorf("d is at %d folded and %d open: it did not move left", last.X, wasLast.X)
	}
	if len(open.Groups) != 1 || open.Groups[0].Folded {
		t.Errorf("open groups %+v", open.Groups)
	}
}
