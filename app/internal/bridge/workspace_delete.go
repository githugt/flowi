// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"

	"github.com/githugt/flowi/app/internal/vm"
)

// Deleted is the "deleted" event: requests or flows that went to the trash, so the window can offer Undo for a few
// seconds. IDs are the trash items.
type Deleted struct {
	Text string   `json:"text"`
	IDs  []string `json:"ids"`
}

// deletedNotice is what the window says after items went to the trash: the name for one, the count for several.
func deletedNotice(items []flowi.TrashedItem) Deleted {
	d := Deleted{IDs: make([]string, 0, len(items))}
	for _, it := range items {
		d.IDs = append(d.IDs, it.ID)
	}
	switch len(items) {
	case 0:
	case 1:
		name := items[0].Name
		if name == "" {
			name = items[0].Path
		}
		d.Text = fmt.Sprintf("Deleted %s", name)
		if from := items[0].CollectionName; from != "" {
			d.Text += " from " + from
		}
	default:
		d.Text = fmt.Sprintf("Deleted %d items", len(items))
		if from := items[0].CollectionName; from != "" && !slices.ContainsFunc(items, func(it flowi.TrashedItem) bool { return it.CollectionName != from }) {
			d.Text += " from " + from
		}
	}
	return d
}

// leafDeleteQuestion is what to ask before deleting rows that are not folders. Requests and flows go to the trash
// and can be undone, so they are not asked about; an environment is removed for good, so it is.
//
// Before: every delete asked "This cannot be undone", including the ones that now can be.
func leafDeleteQuestion(envNames []string, others int, effects []string) string {
	if len(envNames) == 0 {
		return ""
	}
	const maxNamed = 5
	list := strings.Join(envNames[:min(len(envNames), maxNamed)], ", ")
	if more := len(envNames) - maxNamed; more > 0 {
		list += fmt.Sprintf(" and %d more", more)
	}
	q := fmt.Sprintf("Delete %s? This cannot be undone.", list)
	if len(effects) > 0 {
		q += " " + strings.Join(effects, " ")
	}
	if others > 0 {
		q += " The other selected items go to the Trash."
	}
	return q
}

// envEffects says what deleting an environment takes along or leaves hanging: its stored secret values go with it, and
// an environment that builds on it loses what it gave. Nothing to say gives "".
//
// Before: the question named the environment and nothing of what depended on it.
func envEffects(name string, impact flowi.EnvImpact) string {
	var parts []string
	if n := len(impact.Secrets); n > 0 {
		what := "secret"
		if n > 1 {
			what = "secrets"
		}
		parts = append(parts, fmt.Sprintf("%s's %d %s and their stored values go with it (%s).", name, n, what, strings.Join(impact.Secrets, ", ")))
	}
	if n := len(impact.Dependents); n > 0 {
		verb := "builds"
		if n > 1 {
			verb = "build"
		}
		parts = append(parts, fmt.Sprintf("%s %s on %s and would lose what it gives.", strings.Join(impact.Dependents, ", "), verb, name))
	}
	return strings.Join(parts, " ")
}

// DeleteQuestion is what the window asks before a delete: Text is empty when it just goes. Title and Action are empty
// for the plain "Delete"; a delete that breaks flow steps names that on both, so the button is not a plain "Delete".
type DeleteQuestion struct {
	Text   string `json:"text"`
	Title  string `json:"title"`
	Action string `json:"action"`
}

// deleteUse is one place that runs a request or a flow about to be deleted: Request is the name of what goes (a flow,
// when Flow is set), Where the step or hook that runs it.
type deleteUse struct {
	Request, Where string
	Flow           bool
}

// maxUsesListed is how many steps the question names; the rest are counted.
const maxUsesListed = 6

// hookWords says a hook in words: "post-hook of request auth/login".
func hookWords(c analysis.Caller) string {
	kind := map[string]string{"pre": "pre-hook", "post": "post-hook", "message": "message hook"}[c.HookPhase]
	if kind == "" || c.HookOf == "" {
		return "hook " + c.Hook
	}
	return kind + " of " + c.HookOf
}

// callerPlace says where a step is, the way the rest of the window does: "Collection › Flow name, step Step name", the
// names the person gave and else the path and the id; a hook says which it is, and a hook that runs a flow has no step.
//
// Before: "Shop › checkout/happy, step n3", and for a hook its one joined label.
func callerPlace(c analysis.Caller) string {
	where := cmp.Or(c.FlowName, c.Flow)
	if where == "" {
		where = hookWords(c)
	}
	if c.Node == "" {
		return fmt.Sprintf("%s › %s", c.Collection, where)
	}
	return fmt.Sprintf("%s › %s, step %s", c.Collection, where, cmp.Or(c.StepName, c.Node))
}

// usesKind says what the uses are of: "requests", "flows" or "requests and flows".
func usesKind(uses []deleteUse) string {
	requests, flows := false, false
	for _, u := range uses {
		requests, flows = requests || !u.Flow, flows || u.Flow
	}
	switch {
	case requests && flows:
		return "requests and flows"
	case flows:
		return "flows"
	}
	return "requests"
}

// usesText names the flow steps that would be left without their request. "" when there are none.
//
// Before: deleting a request that flows ran said nothing, and each of them showed "unknown request id" afterwards.
func usesText(uses []deleteUse, move bool) string {
	if len(uses) == 0 {
		return ""
	}
	requests := map[string]bool{}
	for _, u := range uses {
		requests[u.Request] = true
	}
	steps := fmt.Sprintf("%d steps", len(uses))
	if len(uses) == 1 {
		steps = "1 step"
	}
	var b strings.Builder
	if len(requests) == 1 {
		fmt.Fprintf(&b, "%s is used by %s:", uses[0].Request, steps)
	} else {
		fmt.Fprintf(&b, "%s run the %s you are deleting:", steps, usesKind(uses))
	}
	for _, u := range uses[:min(len(uses), maxUsesListed)] {
		if len(requests) == 1 {
			fmt.Fprintf(&b, "\n• %s", u.Where)
		} else {
			fmt.Fprintf(&b, "\n• %s (%s)", u.Where, u.Request)
		}
	}
	if more := len(uses) - maxUsesListed; more > 0 {
		fmt.Fprintf(&b, "\n• and %d more", more)
	}
	kind := map[string]string{"requests": "request", "flows": "flow", "requests and flows": "request or flow"}[usesKind(uses)]
	if move {
		b.WriteString("\nThose steps will show an error until you pick the " + kind + " for them again from its new collection.")
	} else {
		b.WriteString("\nThose steps will show an error until you pick another " + kind + " for them.")
	}
	return b.String()
}

// withUses adds the flow steps a delete would break to the question, and says so on the title and the button. after is
// what is true of this delete once they are named, such as that Undo brings the request back.
func withUses(q DeleteQuestion, uses []deleteUse, after string) DeleteQuestion {
	text := usesText(uses, false)
	if text == "" {
		return q
	}
	if q.Text != "" {
		text = q.Text + "\n\n" + text
	}
	q.Text = text + after
	q.Title, q.Action = "Delete a request in use", "Delete anyway"
	switch usesKind(uses) {
	case "flows":
		q.Title = "Delete a flow in use"
	case "requests and flows":
		q.Title = "Delete what is in use"
	}
	return q
}

// withMoveUses is withUses for a move out of a collection: the same steps are left pointing at nothing, and the button
// says "Move anyway".
func withMoveUses(uses []deleteUse) DeleteQuestion {
	text := usesText(uses, true)
	if text == "" {
		return DeleteQuestion{}
	}
	title := "Move a request in use"
	if kind := usesKind(uses); kind != "requests" {
		title = "Move what is in use"
	}
	return DeleteQuestion{Text: text, Title: title, Action: "Move anyway"}
}

// Undo puts items that a delete sent to the trash back where they were. It returns a problem to show, or "".
func (s *TrashService) Undo(ids []string) string {
	var problem string
	for _, id := range ids {
		if _, err := s.app.backend.RestoreFromTrash(id); err != nil && problem == "" {
			problem = vm.ErrorText(err)
		}
	}
	s.changed()
	return problem
}
