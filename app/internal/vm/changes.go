// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"errors"
	"fmt"
	"strings"

	"github.com/githugt/flowi/lib/changes"
)

// The states of the Changes screen.
const (
	ChangesOK            = "ok"             // a review was made (it may have found nothing)
	ChangesNotRepository = "not-repository" // the collection is in no git repository
	ChangesNoGit         = "no-git"         // git cannot be run
	ChangesFailed        = "failed"         // git or the collection could not be read
)

// Levels of a gate in the "before you commit" list.
const (
	GateOK   = "ok"
	GateFail = "fail"
	GateInfo = "info"
)

// ChangeGate is one line of "before you commit": a check, how it came out, and what to look at.
type ChangeGate struct {
	Level  string
	Title  string
	Detail string
}

// ChangesModel is what the Changes screen shows for one collection: the headline, the checks, and the items with their
// changes, impact and warnings. It only reads: there is nothing on the screen that stages, commits or reverts.
type ChangesModel struct {
	State string
	// Message says, in the states other than ok, what is wrong and what the person can do.
	Message  string
	Headline string
	Unborn   bool
	Gates    []ChangeGate
	Items    []changes.Item
	Counts   changes.Counts
}

// ReviewDraftMessage is said instead of the git advice for a collection that has no folder yet.
const ReviewDraftMessage = "This collection is a draft with no folder of its own yet. Save it to a folder first (Collections, then Save to a folder), and put that folder under git to see what you change here."

// ReviewModel words a review for the screen. err is what the review returned; the two "nothing to review" errors are
// states of their own, said plainly, and offer nothing to press.
//
// Before: the only trace of git in the window was the branch name in the footer.
func ReviewModel(r changes.Report, err error) ChangesModel {
	switch {
	case errors.Is(err, changes.ErrNotRepository):
		return ChangesModel{State: ChangesNotRepository, Message: "This collection is not in a git repository, so there is no commit to compare it with. Put its folder under git to see what you change here."}
	case errors.Is(err, changes.ErrGitUnavailable):
		return ChangesModel{State: ChangesNoGit, Message: "Flowi could not run git, so it cannot tell what changed. Install git, or make sure it is on the PATH of the app."}
	case err != nil:
		return ChangesModel{State: ChangesFailed, Message: "Flowi could not read what changed: " + ErrorText(err)}
	}
	m := ChangesModel{State: ChangesOK, Unborn: r.Unborn, Items: r.Items, Counts: r.Count()}
	if m.Items == nil {
		m.Items = []changes.Item{}
	}
	m.Headline = changesHeadline(r)
	m.Gates = changeGates(r, m.Counts)
	return m
}

func changesHeadline(r changes.Report) string {
	n := len(r.Items)
	switch {
	case n == 0 && r.Unborn:
		return "Nothing in this collection yet."
	case n == 0:
		return "Nothing has changed since the last commit."
	case r.Unborn:
		return fmt.Sprintf("%s, none committed yet.", plural(n, "item"))
	}
	return fmt.Sprintf("%s since the last commit.", plural(n, "change"))
}

// changeGates are the checks to read before committing. The two that matter always show, as passed or failed; the
// others show only when they have something to say.
func changeGates(r changes.Report, c changes.Counts) []ChangeGate {
	if len(r.Items) == 0 {
		return nil
	}
	var gates []ChangeGate
	if c.Secrets > 0 {
		gates = append(gates, ChangeGate{Level: GateFail, Title: plural(c.Secrets, "possible credential") + " in the changes",
			Detail: firstFew(secretPlaces(r), "These would be published with the commit. Keep the value in the vault and write {{secret.name}} here.")})
	} else {
		gates = append(gates, ChangeGate{Level: GateOK, Title: "No credentials in the changes", Detail: "Headers, parameters, bodies, authentication and variables were checked for typed-in keys and tokens."})
	}
	if c.Breaks > 0 {
		gates = append(gates, ChangeGate{Level: GateFail, Title: breakTitle(c.Breaks),
			Detail: firstFew(breakPlaces(r), "Flows, schedules and requests that use what changed are listed under each item.")})
	} else {
		gates = append(gates, ChangeGate{Level: GateOK, Title: "Nothing that works today stops working", Detail: "Checked against every flow, schedule and request that uses a changed item."})
	}
	if c.Problems > 0 {
		gates = append(gates, ChangeGate{Level: GateFail, Title: plural(c.Problems, "changed file") + " cannot be read", Detail: "Flowi cannot run a file it cannot read. Git's conflict markers are the usual cause: fix them in a text editor, and run `flowi merge-driver install` in this repository so later merges of these files resolve themselves."})
	}
	if r.Unborn {
		gates = append(gates, ChangeGate{Level: GateInfo, Title: "This repository has no commit yet", Detail: "Everything is new, so there is nothing to compare with."})
	}
	return gates
}

func secretPlaces(r changes.Report) []string {
	var out []string
	for _, it := range r.Items {
		for _, f := range it.Secrets {
			out = append(out, it.File+": "+f.Where)
		}
	}
	return out
}

func breakPlaces(r changes.Report) []string {
	var out []string
	for _, it := range r.Items {
		for _, im := range it.Impact {
			if im.Level == changes.LevelBreaks {
				out = append(out, it.Name+": "+im.Text)
			}
		}
	}
	return out
}

// firstFew is the first three places, then how many more, then the closing advice.
func firstFew(places []string, advice string) string {
	const most = 3
	shown := places
	if len(shown) > most {
		shown = shown[:most]
	}
	text := strings.Join(shown, "\n")
	if more := len(places) - len(shown); more > 0 {
		text += fmt.Sprintf("\nand %d more", more)
	}
	return text + "\n" + advice
}

// ChangesBrief is what the footer needs: whether there is anything to look at, and how bad it is.
type ChangesBrief struct {
	State   string
	Changed int
	Secrets int
	Breaks  int
}

// BriefOf counts a review for the footer's "5 changed".
func BriefOf(r changes.Report, err error) ChangesBrief {
	m := ReviewModel(r, err)
	return ChangesBrief{State: m.State, Changed: m.Counts.Items, Secrets: m.Counts.Secrets, Breaks: m.Counts.Breaks}
}

// KindLabel is what an item's kind is called on screen.
func KindLabel(k changes.Kind) string {
	switch k {
	case changes.KindCollection:
		return "Collection"
	case changes.KindEnvironment:
		return "Environment"
	case changes.KindAuth:
		return "Authentication"
	case changes.KindRequest:
		return "Request"
	case changes.KindFlow:
		return "Flow"
	case changes.KindFolder:
		return "Folder"
	case changes.KindBlueprint:
		return "Blueprint"
	case changes.KindOverlay:
		return "Overlay"
	}
	return "File"
}

// StateLabel is what happened to an item, in one word.
func StateLabel(s changes.State) string {
	switch s {
	case changes.Added:
		return "New"
	case changes.Deleted:
		return "Deleted"
	case changes.Renamed:
		return "Moved"
	}
	return "Changed"
}

// breakTitle counts what stops working, the verb agreeing with the count ("2 things that work").
func breakTitle(n int) string {
	if n == 1 {
		return "1 thing that works today would break"
	}
	return fmt.Sprintf("%d things that work today would break", n)
}
