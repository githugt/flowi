// SPDX-License-Identifier: Apache-2.0

// Package changes tells a person what they changed in a collection since the last git commit, in the terms the
// app uses (requests, flows, environments, authentications) and not as lines of YAML: a structural difference for
// each item, who uses a changed request, which flows it would break, and which new text looks like a credential
// that is about to be committed.
//
// Before: the only trace of git in the app was the branch name in the footer. To see what had changed, a person
// left the app and read raw YAML diffs, in which a one-word URL edit and a renamed extraction look equally
// harmless, and a literal key typed into an environment file was one commit from the team's remote with nothing
// in the app noticing.
//
// Everything here reads. The repository is reached only through the Git interface, which has no write method, and
// the last commit's files are decoded from a temporary copy the review makes and removes.
package changes

import "github.com/githugt/flowi/lib/model"

// Kind is what sort of thing an item is.
type Kind string

// The kinds of item, in the order a review lists them.
const (
	KindCollection  Kind = "collection" // flowi.yaml: the collection's own settings, variables and hooks
	KindEnvironment Kind = "environment"
	KindAuth        Kind = "auth"
	KindRequest     Kind = "request"
	KindFlow        Kind = "flow"
	KindFolder      Kind = "folder" // _folder.yaml: settings, hooks and order of a folder
	KindBlueprint   Kind = "blueprint"
	KindOverlay     Kind = "overlay"
	KindFile        Kind = "file" // a changed file the app keeps but does not read as an item (a layout, a saved example)
)

// State is what happened to an item.
type State string

// The states of an item.
const (
	Added    State = "added"
	Modified State = "modified"
	Deleted  State = "deleted"
	// Renamed is an item whose file moved (the same id, another path): git sees a deleted file and a new one.
	Renamed State = "renamed"
)

// Level says how much a note matters. The same words serve impact and secrets: breaks and high stop a commit
// from being safe, changes and medium are worth a look, info is for the record.
type Level string

// The levels of a note, worst first.
const (
	LevelBreaks  Level = "breaks"  // something that works today stops working
	LevelHigh    Level = "high"    // text that is a credential, by its shape or because of where it is
	LevelChanges Level = "changes" // something that works today behaves differently
	LevelMedium  Level = "medium"  // text that may be a credential
	LevelInfo    Level = "info"
)

// Rank orders levels: the lower the worse.
func (l Level) Rank() int {
	switch l {
	case LevelBreaks:
		return 0
	case LevelHigh:
		return 1
	case LevelChanges:
		return 2
	case LevelMedium:
		return 3
	}
	return 4
}

// Report is everything a review found in one collection.
type Report struct {
	Collection string // the collection's name
	Root       string // its folder
	// Unborn says the repository has no commit yet, so every file is new.
	Unborn bool
	Items  []Item
}

// Item is one thing that differs from the last commit: a request, a flow, an environment…
type Item struct {
	Kind  Kind
	State State
	ID    model.ID
	// Name is what the collection calls it: a request's or flow's path, an environment's or authentication's name.
	Name string
	// File is where it is now (where it was, for a deleted item), dir-relative and slash-separated.
	File string
	// OldFile is where a renamed item was.
	OldFile string
	// Changes say what differs, field by field. None for an item that is added or deleted whole.
	Changes []Change
	// Summary is the one-line gist of the changes: "URL changed, header added".
	Summary string
	// FormatOnly says the file differs but nothing the app reads does: a comment, the order of keys, white space.
	FormatOnly bool
	// Problem says in words why the file could not be read ("it holds git's conflict markers"); the item then
	// has no changes to show, and the file as it is cannot be run.
	Problem string
	Impact  []Impact
	Secrets []Finding
}

// Change is one difference inside an item.
type Change struct {
	// Section groups changes: url, method, headers, query, body, auth, extract, assert, expect, steps, variables…
	Section string
	// Version is the request version it is in, "" for a change that is not in one.
	Version string
	// Label is what happened, in a few words: "Header added", "Extraction renamed".
	Label string
	// Before and After are the old and the new value as short text, "" for the side that has none. A credential
	// is never in either: it reads "(hidden)".
	Before string
	After  string
	// Detail is one sentence for a reader who wants more than the label.
	Detail string
}

// Impact is one thing the changes of an item do to the rest of the collection.
type Impact struct {
	Level Level
	// Text is one sentence: "Breaks checkout (step Get order): it reads the extraction token, which this version
	// no longer has."
	Text  string
	Users []User
}

// User is something that uses a changed item.
type User struct {
	Kind string // "flow", "schedule", "hook" or "request"
	// Name is the flow's path, the schedule's name, or the request's path.
	Name string
	// Step is the step of the flow that makes the use, as its person named it; "" for a use as a whole.
	Step string
	// ID is the id of the flow when Kind is "flow", so the screen can open it.
	ID model.ID
}

// Finding is text in a changed file that looks like a credential.
type Finding struct {
	Level Level // LevelHigh or LevelMedium
	// Where says what holds it: "header X-Api-Key", "variable api_key", "auth parameter client_secret".
	Where string
	// Why says in words why it was flagged: "the value is shaped like a Stripe secret key".
	Why string
	// Hint is what to do, in words.
	Hint string
	// Name is the name of the header, parameter or field that holds it, and Version the request version it is in ("" when
	// it is in none). SecretName is the name a secret for it would get.
	Name       string
	Version    string
	SecretName string
	// List is the list of the request version that holds it as a row ("Headers", "Query", "Form", "Variables"), "" when it
	// is not such a row (a password in an address, a field of a JSON body): only a row can be moved to the vault in one step.
	List string
}

// Counts totals what a report holds, for the headline and the footer.
type Counts struct {
	Items    int // every item
	Secrets  int // findings of every item
	Breaks   int // impacts at LevelBreaks
	Problems int // items whose file could not be read
}

// Count totals the report.
func (r Report) Count() Counts {
	c := Counts{Items: len(r.Items)}
	for _, it := range r.Items {
		c.Secrets += len(it.Secrets)
		if it.Problem != "" {
			c.Problems++
		}
		for _, im := range it.Impact {
			if im.Level == LevelBreaks {
				c.Breaks++
			}
		}
	}
	return c
}
