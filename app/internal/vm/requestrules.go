// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"
	"strings"
)

// The rules the request editor and the response pane used to work out from the view: which sections a request has, what
// its checks may read, how its hooks went and what the response says about itself. The bridge puts the answers in
// RequestView and ResponseView; the components only read them.

// Kinds of request, as the editor tells them apart.
const (
	KindHTTP    = "http"
	KindAsync   = "async"
	KindGRPC    = "grpc"
	KindDataset = "dataset"
)

// EditorShape is what the sections of a request's editor depend on.
type EditorShape struct {
	Kind string // http, async, grpc or dataset
	// Method is the HTTP method of an http request ("" for any other kind).
	Method string
	// Preferred is the section the person's setting ui.default_section names ("params", "docs", …); "" or "auto" leaves it to the request.
	Preferred string
	// Driver is the database driver of a dataset request.
	Driver string
	// Protocol is the protocol of a message request; Sends says it has a message to send (SSE has none to write);
	// SignIn is "auth" when it signs in with an auth block, "credentials" when it has credential bindings, else "".
	Protocol string
	Sends    bool
	SignIn   string
}

// EditorSections are the sections of a request's editor: every one, the ones drawn as tabs (the rest are under "More")
// and the ones Simple mode names in words.
type EditorSections struct {
	All    []string `json:"all"`
	Main   []string `json:"main"`
	Simple []string `json:"simple"`
	// First is the section a request opens on when its person has not chosen another: the one it is most likely about.
	First string `json:"first"`
}

// Sections says which sections a request of this shape has. Before: RequestEditor.svelte listed them (and the
// message protocols' exceptions) itself.
func Sections(s EditorShape) EditorSections {
	e := sectionsOf(s)
	e.First = FirstSection(s, e.All)
	return e
}

// FirstSection is the section a request opens on: a request that reads (GET, HEAD, OPTIONS) opens on Params and one that
// sends a body (POST, PUT, PATCH) on Body; a database or dataset query on its Query; a message, a gRPC call or a socket on
// its Message (a stream that sends nothing, like SSE, on the first section it has). Before: every request opened on the
// first section of its tab row, which was Params even for a POST that is all body.
func FirstSection(s EditorShape, all []string) string {
	want := "Params"
	// Before: ui.default_section was in Settings and read by nothing, so choosing a section there changed nothing.
	if pref := strings.ToLower(strings.TrimSpace(s.Preferred)); pref != "" && pref != "auto" {
		for _, name := range all {
			if strings.ToLower(name) == pref {
				return name
			}
		}
	}
	switch s.Kind {
	case KindDataset:
		want = "Query"
	case KindGRPC, KindAsync:
		want = "Message"
	default:
		if slices.Contains([]string{"POST", "PUT", "PATCH"}, strings.ToUpper(s.Method)) {
			want = "Body"
		}
	}
	if slices.Contains(all, want) {
		return want
	}
	if len(all) > 0 {
		return all[0]
	}
	return ""
}

func sectionsOf(s EditorShape) EditorSections {
	switch s.Kind {
	case KindDataset:
		// Connection: where the server is and who connects, the parts of the URL. The others (sqlite, data files) have no URL.
		login := slices.Contains([]string{"postgres", "mysql", "mariadb"}, s.Driver)
		cred := []string{}
		if login {
			cred = []string{"Connection"}
		}
		return EditorSections{
			All:    slices.Concat([]string{"Query", "Values"}, cred, []string{"Extract", "Assert", "Outcomes", "Variables", "Settings", "Hooks", "Docs", "Code", "Examples", "Used by"}),
			Main:   slices.Concat([]string{"Query", "Values"}, cred, []string{"Extract", "Assert"}),
			Simple: []string{"Query", "Values", "Assert"},
		}
	case KindGRPC:
		return EditorSections{
			All:    []string{"Message", "Headers", "Receive", "Auth", "Proto", "Variables", "Extract", "Assert", "Outcomes", "Settings", "Hooks", "Schema", "Docs", "Code", "Examples", "Used by"},
			Main:   []string{"Message", "Headers", "Receive", "Auth", "Extract", "Assert"},
			Simple: []string{"Message", "Headers", "Auth", "Assert"},
		}
	case KindAsync:
		return EditorSections{All: asyncSections(s), Main: []string{"Message", "Headers", "Receive", "Credentials", "Auth", "Extract", "Assert"}, Simple: []string{"Message", "Headers", "Auth", "Assert"}}
	}
	return EditorSections{
		All:    []string{"Params", "Headers", "Body", "Auth", "Extract", "Assert", "Trace", "Outcomes", "Variables", "Settings", "Hooks", "Schema", "Fuzz", "Docs", "Code", "Examples", "Used by", "Cookies"},
		Main:   []string{"Params", "Headers", "Body", "Auth", "Extract", "Assert"},
		Simple: []string{"Params", "Body", "Headers", "Auth", "Assert"},
	}
}

// asyncSections are the sections of a message request's editor. WebSocket and SSE sign in with an auth block, so they
// have an Auth tab like an HTTP request; the protocols with credential bindings have a Credentials tab; the rest have
// neither.
func asyncSections(s EditorShape) []string {
	var signIn []string
	switch s.SignIn {
	case "auth":
		signIn = []string{"Auth"}
	case "credentials":
		signIn = []string{"Credentials"}
	}
	all := slices.Concat([]string{"Message", "Headers", "Receive"}, signIn, []string{"Binding", "Variables", "Extract", "Assert", "Outcomes", "Settings", "Hooks", "Schema", "Docs", "Code", "Examples", "Used by"})
	return slices.DeleteFunc(all, func(name string) bool {
		return (name == "Receive" && s.Protocol == "sns") || (name == "Message" && s.Protocol == "sse" && !s.Sends)
	})
}

// CheckHelp is what a check or an extract on this kind of request can read (the expression help's context) and the
// example its help gives.
func CheckHelp(kind string) (context, example string) {
	switch kind {
	case KindHTTP:
		return "request.check", "status == 200"
	case KindDataset:
		return "dataset.check", "row_count >= 1"
	}
	return "message.check", "received >= 1"
}

// SimpleBodyKind is the choice Simple mode's body picker shows: json, form, file or raw ("" for no body). Raw takes every
// other text format.
func SimpleBodyKind(bodyKind, bodyFormat string) string {
	switch bodyKind {
	case "text":
		if bodyFormat == "json" {
			return "json"
		}
		return "raw"
	case "none":
		return ""
	}
	return bodyKind
}

// HookRow is one row of a request's pipeline, as far as the hook summary reads it.
type HookRow struct {
	Kind  string // section, node, api or builtin
	State string // idle, running, passed, failed or not-run
}

// HookSummary is how the hooks of the last send went.
type HookSummary struct {
	Count   int `json:"count"`   // the hook steps (the request itself and the engine's own steps are not hooks)
	Passed  int `json:"passed"`  //
	Failed  int `json:"failed"`  //
	Waiting int `json:"waiting"` // not run (yet): neither passed, failed nor running
	// Tone colours the Hooks tab's dot: bad, run, ok, or "" when nothing ran.
	Tone string `json:"tone"`
	// BuiltInAt is where the engine's own steps ("Built in" heading) begin in the pipeline, -1 when there are none.
	BuiltInAt int `json:"builtInAt"`
}

// SummariseHooks reads the hooks' outcome from the pipeline rows. Before: ResponsePane.svelte counted them, and chose
// the dot, with six derived values of its own.
func SummariseHooks(rows []HookRow) HookSummary {
	s := HookSummary{BuiltInAt: -1}
	for i, r := range rows {
		if r.Kind == "section" && i+1 < len(rows) && rows[i+1].Kind == "builtin" {
			s.BuiltInAt = i
			break
		}
	}
	own := rows
	if s.BuiltInAt >= 0 {
		own = rows[:s.BuiltInAt]
	}
	for _, r := range rows {
		if r.Kind != "node" {
			continue
		}
		s.Count++
		switch r.State {
		case "passed":
			s.Passed++
		case "failed":
			s.Failed++
		case "running":
		default:
			s.Waiting++
		}
	}
	running, passed := false, false
	for _, r := range own {
		if r.Kind == "section" {
			continue
		}
		switch r.State {
		case "failed":
			s.Tone = "bad"
			return s
		case "running":
			running = true
		case "passed":
			passed = true
		}
	}
	switch {
	case running:
		s.Tone = "run"
	case passed:
		s.Tone = "ok"
	}
	return s
}

// ShowsMessagesTab says whether the response pane has a Messages tab: a message request always has one, any other
// request when its response holds messages.
func ShowsMessagesTab(kind string, messages int) bool { return kind == KindAsync || messages > 0 }

// ShowsPreviousResponse says whether the response under a failed send's banner is an older one that is really shown:
// kept on screen (older) and with something to see (not a send that left nothing of an answer).
func ShowsPreviousResponse(older, noReply bool) bool { return older && !noReply }

// TablePart is a part of a response as far as the header count reads it.
type TablePart struct {
	Kind    string // lines, table or code
	Heading string
	Rows    int
}

// HeaderCount is how many header rows a response lists: the headers of an HTTP response and a gRPC call's trailers,
// which have a tab of their own beside the body.
func HeaderCount(parts []TablePart) int {
	n := 0
	for _, p := range parts {
		if p.Kind == "table" && (p.Heading == "Headers" || p.Heading == "Trailers") {
			n += p.Rows
		}
	}
	return n
}
