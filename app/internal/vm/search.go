// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// What "Find anything" (Cmd/Ctrl+K) searches: one entry for each thing a person can ask for by a word, built in memory
// from the workspace the tree already loaded. The window ranks and groups them; nothing here reads a file, and no
// value of a variable, secret or token is put in an entry, only names.
//
// Before: Cmd+K narrowed the tree by a row's name, method, status and tags, so a request could not be found by its URL,
// a flow by a step's name, or a variable, an authentication or a schedule at all.

// Kinds of search entry, in the order the window lists their groups.
const (
	SearchRequest     = "request"
	SearchFlow        = "flow"
	SearchEnvironment = "environment"
	SearchVariable    = "variable"
	SearchAuth        = "auth"
	SearchSchedule    = "schedule"
	SearchNotebook    = "notebook"
)

// Limits that keep the index small however big the workspace is.
const (
	maxSearchText  = 160  // one field's text
	maxSearchSteps = 60   // the steps of one flow that can be found by name
	maxSearchBody  = 4000 // the part of a request's body that can be found
	maxSearchUses  = 80   // the names one request or flow can be found by with `uses:`
)

// SearchField is a piece of text of an entry besides its title that a word can match, with what it is called.
type SearchField struct {
	Label string
	Text  string
}

// SearchEntry is one thing that can be found.
type SearchEntry struct {
	ID    string
	Kind  string
	Title string
	// Method, Type, Status and Tags are what a request or flow shows in the tree, for the filters (`type:`, `status:`, `tag:`).
	Method string
	Type   string
	Status string
	Tags   []string
	// Where is "Collection / folder", or the environment a variable belongs to.
	Where string
	// Detail is a short quiet line about the entry: "secret", "collection variable", a cron line.
	Detail string
	Fields []SearchField
	// Body is the text of a request's body (or a GraphQL query) with anything that looks like a credential left out, for
	// a word to find; it is long, so the window shows only a stretch of it around the match. See maskCredentials.
	Body string
	// Uses are the names a request or flow reads: variables, secrets, inputs and the named authentication, for `uses:`.
	Uses []string
	// Node is the tree row that opens it; Screen and ScreenLabel the screen when it has no row of its own.
	Node        string
	Screen      string
	ScreenLabel string
}

// SearchIndex lists what can be found in the loaded workspace: requests, flows and environments (the tree's rows, with
// a request's URL and header names and a flow's step names as fields), environment and collection variables by name,
// named authentications and schedules. Call it on the UI goroutine; it reads the snapshot only.
func (ws *Workspace) SearchIndex(schedules []model.Schedule) []SearchEntry {
	requests, flows := map[string]model.Request{}, map[string]model.Flow{}
	for _, c := range ws.snap.collections {
		for _, r := range c.Requests {
			requests["r:"+string(c.Manifest.ID)+":"+string(r.ID)] = r
		}
		for _, f := range c.Flows {
			flows["f:"+string(c.Manifest.ID)+":"+string(f.ID)] = f
		}
	}
	var out []SearchEntry
	var walk func(ids []string)
	walk = func(ids []string) {
		for _, id := range ids {
			n := ws.snap.nodes[id]
			switch n.Kind {
			case NodeRequest:
				out = append(out, ws.requestEntry(n, requests[id]))
			case NodeFlow:
				out = append(out, ws.flowEntry(n, flows[id]))
			case NodeEnvironment:
				out = append(out, SearchEntry{ID: id, Kind: SearchEnvironment, Title: n.Label, Node: id})
			}
			walk(ws.snap.children[id])
		}
	}
	walk(ws.snap.children[""])
	out = append(out, ws.variableEntries()...)
	out = append(out, ws.authEntries()...)
	return append(out, scheduleEntries(schedules)...)
}

// NotebookEntry is a saved notebook of a collection as Find anything lists it: by its name, a folder's name included,
// and by the page's heading. Before: "sign up" did not find the page headed "Sign up and verify".
func NotebookEntry(collectionID model.ID, collection, name, heading string) SearchEntry {
	id := string(collectionID) + "/" + name
	title := name[strings.LastIndex(name, "/")+1:]
	e := SearchEntry{ID: "n:" + id, Kind: SearchNotebook, Title: title, Where: collection, Fields: appendField(nil, "Notebook", name),
		Screen: "notebook:" + id, ScreenLabel: title} // the tab a notebook opens in (frontend lib/notebooks)
	e.Fields = appendField(e.Fields, "Heading", heading)
	return e
}

func (ws *Workspace) requestEntry(n TreeNode, r model.Request) SearchEntry {
	e := SearchEntry{ID: n.ID, Kind: SearchRequest, Title: ws.Display(n.ID), Method: n.Method, Type: n.Type, Status: n.Status.Name, Tags: n.Tags, Where: n.Where, Node: n.ID}
	if len(r.Versions) == 0 {
		return e
	}
	v := r.Versions[defaultIndex(r)]
	label, target, facts := targetOf(v)
	e.Fields = appendField(e.Fields, label, target)
	for _, f := range facts {
		e.Fields = appendField(e.Fields, f.Label, f.Value)
	}
	e.Fields = appendField(e.Fields, "Path", r.Path)
	e.Fields = appendField(e.Fields, "Operation", r.Operation)
	var headers []string
	for _, h := range v.Headers {
		headers = append(headers, h.Key)
	}
	e.Fields = appendField(e.Fields, "Headers", strings.Join(headers, ", "))
	e.Body = bodyText(v)
	e.Uses = usesOf(r, authNames(r))
	return e
}

// authNames are the named authentications a request's versions use.
func authNames(r model.Request) []string {
	var out []string
	for _, v := range r.Versions {
		if v.Auth != nil && v.Auth.Use != "" && !slices.Contains(out, v.Auth.Use) {
			out = append(out, v.Auth.Use)
		}
	}
	return out
}

// bodyText is what a word can find in a request's body: the JSON, the text, the form's rows or the GraphQL query. The
// body is the person's own file, but a pasted token in it must not be put in an index that a window shows from, so a
// text that looks like a credential is cut out of it.
func bodyText(v model.RequestVersion) string {
	b := v.Body
	var parts []string
	for _, t := range []string{b.JSON, b.Text} {
		if t != "" {
			parts = append(parts, t)
		}
	}
	for _, kv := range b.Form {
		parts = append(parts, kv.Key+"="+kv.Value)
	}
	if b.GraphQL != nil {
		parts = append(parts, b.GraphQL.Query)
	}
	if v.Async != nil && v.Async.Send != nil {
		parts = append(parts, v.Async.Send.Body.JSON, v.Async.Send.Body.Text)
	}
	return clip(maskCredentials(strings.Join(parts, "\n")), maxSearchBody)
}

var credentialLike = regexp.MustCompile(`[A-Za-z0-9_\-+/=.]{24,}`)

// maskCredentials replaces each long run of token characters that mixes letters and digits (an API key, a JWT, a
// generated id) with a bullet, so a word cannot find it and the window never holds it. Plain words, URLs with spaces
// around them and short ids are kept.
func maskCredentials(text string) string {
	return credentialLike.ReplaceAllStringFunc(text, func(m string) string {
		letters, digits := false, false
		for _, c := range m {
			letters = letters || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
			digits = digits || (c >= '0' && c <= '9')
		}
		if letters && digits {
			return "•••"
		}
		return m
	})
}

var templateRef = regexp.MustCompile(`\{\{([^{}]*)\}\}`)
var refPath = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)*`)

// quotedText is a string written inside a template, as it looks in marshalled JSON ('x' or \"x\"): what is in it is
// text, not a name that is read.
var quotedText = regexp.MustCompile(`'[^']*'|\\"[^"]*?\\"`)

// usesOf lists the names a request or flow reads in its {{ }} templates: each path as written ("secret.api_key"), and its
// last part for the namespaces a person thinks of by name ("api_key" for env., secret., vars., var. and inputs.), then the
// named authentications. Sorted, each once, and at most maxSearchUses.
func usesOf(v any, auths []string) []string {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil // the model values always marshal; without text there is just nothing to find
	}
	seen := map[string]bool{}
	var out []string
	add := func(name string) {
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, m := range templateRef.FindAllStringSubmatch(string(raw), -1) {
		for _, path := range refPath.FindAllString(quotedText.ReplaceAllString(m[1], " "), -1) {
			add(path)
			head, rest, ok := strings.Cut(path, ".")
			if ok && slices.Contains([]string{"env", "secret", "vars", "var", "inputs", "input"}, head) {
				add(rest)
			}
		}
	}
	for _, a := range auths {
		add(a)
	}
	slices.Sort(out)
	if len(out) > maxSearchUses {
		out = out[:maxSearchUses]
	}
	return out
}

func (ws *Workspace) flowEntry(n TreeNode, f model.Flow) SearchEntry {
	e := SearchEntry{ID: n.ID, Kind: SearchFlow, Title: ws.Display(n.ID), Type: n.Type, Status: n.Status.Name, Tags: n.Tags, Where: n.Where, Node: n.ID}
	e.Fields = appendField(e.Fields, "Path", f.Path)
	steps := 0
	for step := range model.Walk(f.Nodes) {
		if steps == maxSearchSteps {
			break
		}
		steps++
		e.Fields = appendField(e.Fields, "Step", firstNonEmpty(step.Name, step.ID))
	}
	e.Uses = usesOf(f, nil)
	return e
}

// variableEntries are the variables by name: each environment's (a secret is marked, never read) and each collection's.
func (ws *Workspace) variableEntries() []SearchEntry {
	var out []SearchEntry
	for _, env := range ws.snap.environment {
		for _, v := range env.Vars {
			detail := "environment variable"
			if v.Secret {
				detail = "secret"
			}
			out = append(out, SearchEntry{ID: "v:" + env.File + ":" + v.Name, Kind: SearchVariable, Title: v.Name, Where: env.Name, Detail: detail, Node: "e:" + env.File})
		}
	}
	for _, c := range ws.snap.collections {
		where := ws.snap.nodes["c:"+string(c.Manifest.ID)].Label
		for _, v := range c.Manifest.Variables {
			out = append(out, SearchEntry{ID: "v:" + string(c.Manifest.ID) + ":" + v.Key, Kind: SearchVariable, Title: v.Key, Where: where, Detail: "collection variable", Screen: "screen:collection:" + string(c.Manifest.ID), ScreenLabel: where})
		}
	}
	return out
}

func (ws *Workspace) authEntries() []SearchEntry {
	var out []SearchEntry
	for _, c := range ws.snap.collections {
		where := ws.snap.nodes["c:"+string(c.Manifest.ID)].Label
		for _, a := range c.Auths {
			e := SearchEntry{ID: "a:" + string(c.Manifest.ID) + ":" + a.Name, Kind: SearchAuth, Title: a.Name, Where: where, Detail: a.Auth.Type, Screen: "screen:auths", ScreenLabel: "Authentications"}
			e.Fields = appendField(e.Fields, "About", singleLine(a.Description))
			out = append(out, e)
		}
	}
	return out
}

func scheduleEntries(schedules []model.Schedule) []SearchEntry {
	out := make([]SearchEntry, 0, len(schedules))
	for _, s := range schedules {
		e := SearchEntry{ID: "s:" + s.Name, Kind: SearchSchedule, Title: s.Name, Detail: s.Cron, Screen: "screen:schedules", ScreenLabel: "Schedules"}
		e.Fields = appendField(e.Fields, "Flow", s.Flow)
		e.Fields = appendField(e.Fields, "Notebook", s.Notebook)
		e.Fields = appendField(e.Fields, "Environment", s.Env)
		out = append(out, e)
	}
	return out
}

// appendField adds a field when it has text, cut to a length a row can show.
func appendField(fields []SearchField, label, text string) []SearchField {
	text = strings.TrimSpace(text)
	if text == "" {
		return fields
	}
	return append(fields, SearchField{Label: label, Text: clip(singleLine(text), maxSearchText)})
}
