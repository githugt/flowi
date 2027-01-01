// SPDX-License-Identifier: Apache-2.0

package changes

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/flowdiff"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/internal/credname"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/modeldiff"
	"github.com/githugt/flowi/lib/respdiff"
)

// Hidden stands where a credential's text would be. A review is shown on screen and copied into chat and pull
// requests, so a credential is never in it, not even when it is the thing that changed.
const Hidden = "(hidden)"

// maxText bounds a before or after value: a body of a megabyte is not a line in a list.
const maxText = 4000

// show is a value as a change displays it: a credential, by its name or its shape, is Hidden. A template
// reference ({{secret.token}}) is not a credential, it is where one is kept, so it stays.
func show(name, value string) string {
	if masked, ok := maskURLPassword(value); ok {
		return clip(masked)
	}
	switch {
	case value == "" || importers.HasVar(value):
		return clip(value)
	case credname.Sensitive(name):
		return Hidden
	case looksSecret(value):
		return Hidden
	}
	return clip(value)
}

// maskURLPassword hides the password of an address that has one (scheme://user:password@host), keeping the rest so
// the change is still readable.
func maskURLPassword(value string) (string, bool) {
	u, err := url.Parse(value)
	if err != nil || u.User == nil {
		return "", false
	}
	pw, ok := u.User.Password()
	if !ok || pw == "" || importers.HasVar(pw) {
		return "", false
	}
	masked := strings.Replace(value, ":"+pw+"@", ":"+Hidden+"@", 1)
	if masked == value {
		return Hidden, true // the password is written escaped; the address as a whole is not shown
	}
	return masked, true
}

// addressPassword finds the password of an address written inside some text: scheme://user:password@host, as a
// database connection string or a broker address is.
var addressPassword = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.\-]*://[^\s/:@"]*:)([^\s/@"]+)(@)`)

// hideAddressPasswords hides every address password in text that is shown as it was found (a field of a setting the
// review has no sentence for), so a connection string of a database never carries its password into a review.
func hideAddressPasswords(text string) string {
	return addressPassword.ReplaceAllStringFunc(text, func(m string) string {
		parts := addressPassword.FindStringSubmatch(m)
		if importers.HasVar(parts[2]) {
			return m
		}
		return parts[1] + Hidden + parts[3]
	})
}

func clip(s string) string {
	if len(s) <= maxText {
		return s
	}
	return s[:maxText] + "…"
}

// pair is "key: value" as a header or parameter reads, with the value shown by show.
func pair(key, value string) string { return key + ": " + show(key, value) }

// pairDisabled marks a switched-off row.
func pairDisabled(kv model.KeyValue) string {
	s := pair(kv.Key, kv.Value)
	if kv.Disabled {
		s += "  (switched off)"
	}
	return s
}

// diffKeyValues compares two ordered lists of rows by key (case-insensitively when fold is set, as header names
// are). A row that moved is no change. noun is "Header", "Query parameter"…; section names them for the screen.
func diffKeyValues(section, noun string, fold bool, a, b []model.KeyValue) []Change {
	norm := func(k string) string {
		if fold {
			return strings.ToLower(k)
		}
		return k
	}
	var out []Change
	used := make([]bool, len(b))
	for _, x := range a {
		j := firstUnused(b, used, func(y model.KeyValue) bool { return norm(y.Key) == norm(x.Key) })
		if j < 0 {
			out = append(out, Change{Section: section, Label: noun + " removed: " + x.Key, Before: pairDisabled(x)})
			continue
		}
		used[j] = true
		y := b[j]
		switch {
		case x.Value != y.Value:
			out = append(out, Change{Section: section, Label: noun + " changed: " + y.Key, Before: pairDisabled(x), After: pairDisabled(y), Detail: changedHidden(y.Key, x.Value, y.Value)})
		case x.Disabled != y.Disabled:
			word := "switched on"
			if y.Disabled {
				word = "switched off"
			}
			out = append(out, Change{Section: section, Label: noun + " " + word + ": " + y.Key, Before: pairDisabled(x), After: pairDisabled(y)})
		}
	}
	for j, y := range b {
		if !used[j] {
			out = append(out, Change{Section: section, Label: noun + " added: " + y.Key, After: pairDisabled(y)})
		}
	}
	return out
}

// firstUnused is the index of the first row of b that is not matched yet and satisfies match, or -1. Rows are
// matched in order, so a repeated key pairs off one by one.
func firstUnused(b []model.KeyValue, used []bool, match func(model.KeyValue) bool) int {
	for i, y := range b {
		if !used[i] && match(y) {
			return i
		}
	}
	return -1
}

// changedHidden explains a change whose two sides both read "(hidden)": the value did change, it is only not shown.
func changedHidden(name, a, b string) string {
	if show(name, a) == Hidden && show(name, b) == Hidden {
		return "The value changed. It is not shown because it looks like a credential."
	}
	return ""
}

// diffRequest lists what differs between two versions of one request file.
func diffRequest(a, b model.Request) []Change {
	var out []Change
	add := func(label, before, after string) {
		out = append(out, Change{Section: "request", Label: label, Before: before, After: after})
	}
	if a.Name != b.Name {
		add("Name changed", a.Name, b.Name)
	}
	if a.Description != b.Description {
		add("Description changed", clip(a.Description), clip(b.Description))
	}
	if !slices.Equal(a.Tags, b.Tags) {
		add("Tags changed", strings.Join(a.Tags, ", "), strings.Join(b.Tags, ", "))
	}
	if a.Status != b.Status {
		add("Status changed", a.Status, b.Status)
	}
	if a.Default != b.Default {
		add("Default version changed", a.Default, b.Default)
	}
	if a.Operation != b.Operation {
		add("Operation id changed", a.Operation, b.Operation)
	}
	out = append(out, generic("hooks", "Hooks", a.Hooks, b.Hooks)...)
	return append(out, diffVersions(a.Versions, b.Versions)...)
}

// diffVersions matches versions by label.
func diffVersions(a, b []model.RequestVersion) []Change {
	var out []Change
	for _, x := range a {
		i := slices.IndexFunc(b, func(y model.RequestVersion) bool { return y.Label == x.Label })
		if i < 0 {
			out = append(out, Change{Section: "version", Version: x.Label, Label: "Version removed", Before: versionLine(x)})
			continue
		}
		for _, c := range diffVersion(x, b[i]) {
			c.Version = x.Label
			out = append(out, c)
		}
	}
	for _, y := range b {
		if !slices.ContainsFunc(a, func(x model.RequestVersion) bool { return x.Label == y.Label }) {
			out = append(out, Change{Section: "version", Version: y.Label, Label: "Version added", After: versionLine(y)})
		}
	}
	return out
}

// versionLine says what a version is in one line: "POST {{env.base_url}}/orders".
func versionLine(v model.RequestVersion) string {
	switch {
	case v.Async != nil:
		return strings.TrimSpace(v.Async.Protocol + " " + v.Async.Server + " " + v.Async.Channel)
	case v.GRPC != nil:
		return "gRPC call"
	case v.Dataset != nil || v.File != nil:
		return "query"
	}
	return strings.TrimSpace(v.Method + " " + show("url", v.URL))
}

func diffVersion(a, b model.RequestVersion) []Change {
	var out []Change
	scalar := func(section, label, before, after string) {
		if before != after {
			out = append(out, Change{Section: section, Label: label, Before: show(section, before), After: show(section, after)})
		}
	}
	scalar("name", "Version name changed", a.Name, b.Name)
	scalar("method", "Method changed", a.Method, b.Method)
	scalar("url", "URL changed", a.URL, b.URL)
	scalar("expect", "Expected status changed", a.Expect, b.Expect)
	out = append(out, diffKeyValues("query", "Query parameter", false, a.Query, b.Query)...)
	out = append(out, diffKeyValues("headers", "Header", true, a.Headers, b.Headers)...)
	out = append(out, diffBody(a.Body, b.Body)...)
	out = append(out, diffAuth(a.Auth, b.Auth)...)
	out = append(out, diffExtractions(a.Extract, b.Extract)...)
	out = append(out, diffLines("assert", "Check", a.Assert, b.Assert)...)
	out = append(out, diffOutcomes(a.Outcomes, b.Outcomes)...)
	out = append(out, diffKeyValues("variables", "Version variable", false, a.Variables, b.Variables)...)
	if a.Docs != b.Docs {
		out = append(out, Change{Section: "docs", Label: "Documentation changed"})
	}
	return append(out, residual(a, b)...)
}

// residual compares what diffVersion has no sentence for (settings, hooks, async, gRPC, dataset…) field by field.
func residual(a, b model.RequestVersion) []Change {
	blank := func(v model.RequestVersion) model.RequestVersion {
		v.Label, v.Name, v.Method, v.URL, v.Expect, v.Query, v.Headers, v.Body, v.Auth = "", "", "", "", "", nil, nil, model.Body{}, nil
		v.Extract, v.Assert, v.Outcomes, v.Variables, v.Docs = nil, nil, nil, nil, ""
		return v
	}
	return generic("other", "Settings", blank(a), blank(b))
}

// generic compares two values field by field through the decoded model (so a comment or the order of keys is no
// change) and words each difference by the field it is in. word names the area for a reader: "Hooks".
func generic(section, word string, a, b any, ignore ...string) []Change {
	res := modeldiff.Compare(a, b, ignore...)
	var out []Change
	for _, c := range res.Changes {
		label := word + " " + verbOf(c.Kind) + ": " + fieldOf(c.Path)
		out = append(out, Change{Section: section, Label: label, Before: clip(hideAddressPasswords(c.Disk)), After: clip(hideAddressPasswords(c.Mine))})
	}
	if res.More > 0 {
		out = append(out, Change{Section: section, Label: fmt.Sprintf("%s: %d more differences not listed", word, res.More)})
	}
	return out
}

func verbOf(k respdiff.Kind) string {
	switch k {
	case respdiff.Added:
		return "added"
	case respdiff.Removed:
		return "removed"
	}
	return "changed"
}

// fieldOf turns "$.Settings.timeout" into "settings timeout".
func fieldOf(path string) string {
	p := strings.TrimPrefix(path, "$")
	p = strings.NewReplacer(".", " ", "[", " ", "]", "").Replace(p)
	return strings.ToLower(strings.TrimSpace(p))
}

func diffBody(a, b model.Body) []Change {
	switch {
	case reflect.DeepEqual(a, b):
		return nil
	case a.Empty():
		return []Change{{Section: "body", Label: "Body added", After: bodyText(b)}}
	case b.Empty():
		return []Change{{Section: "body", Label: "Body removed", Before: bodyText(a)}}
	case bodyKind(a) != bodyKind(b):
		return []Change{{Section: "body", Label: "Body type changed: " + bodyKind(a) + " to " + bodyKind(b), Before: bodyText(a), After: bodyText(b)}}
	case len(a.Form) > 0 || len(b.Form) > 0:
		return diffKeyValues("body", "Form field", false, a.Form, b.Form)
	case a.JSON != "" && sameJSON(a.JSON, b.JSON):
		return nil
	}
	c := Change{Section: "body", Label: "Body changed", Before: bodyText(a), After: bodyText(b)}
	if c.Before == c.After {
		c.Detail = "The body changed. It is not shown because the change is in a credential."
	}
	return []Change{c}
}

func bodyKind(b model.Body) string {
	switch {
	case b.JSON != "":
		return "JSON"
	case b.Text != "":
		return "text"
	case b.File != "":
		return "file"
	case len(b.Form) > 0:
		return "form"
	case len(b.Multipart) > 0:
		return "multipart"
	case b.GraphQL != nil:
		return "GraphQL"
	}
	return "empty"
}

// bodyText is the body as a change shows it. A JSON body has its credential values replaced, as the importers do.
func bodyText(b model.Body) string {
	switch {
	case b.JSON != "":
		return redactedJSON(b.JSON)
	case b.Text != "":
		return show("body", b.Text)
	case b.File != "":
		return "file " + b.File
	case len(b.Form) > 0:
		parts := make([]string, len(b.Form))
		for i, kv := range b.Form {
			parts[i] = kv.Key + "=" + show(kv.Key, kv.Value)
		}
		return strings.Join(parts, "&")
	case len(b.Multipart) > 0:
		return fmt.Sprintf("%d multipart fields", len(b.Multipart))
	case b.GraphQL != nil:
		return clip(b.GraphQL.Query)
	}
	return ""
}

func redactedJSON(text string) string {
	var v any
	if json.Unmarshal([]byte(text), &v) != nil {
		return show("body", text) // text that is not JSON (a template, a fragment) is shown as it is, unless it looks like a credential
	}
	clean, n := importers.RedactJSON(v)
	if n == 0 && !jsonHoldsSecret(v) {
		return clip(strings.TrimSpace(text))
	}
	pretty, err := json.MarshalIndent(maskJSON(clean), "", "  ")
	if err != nil {
		return Hidden
	}
	return clip(string(pretty))
}

// maskJSON hides string values that look like credentials wherever they sit.
func maskJSON(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = maskJSON(e)
		}
	case []any:
		for i, e := range x {
			x[i] = maskJSON(e)
		}
	case string:
		if !importers.HasVar(x) && looksSecret(x) {
			return Hidden
		}
	}
	return v
}

func jsonHoldsSecret(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		for _, e := range x {
			if jsonHoldsSecret(e) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(x, jsonHoldsSecret)
	case string:
		return !importers.HasVar(x) && looksSecret(x)
	}
	return false
}

func sameJSON(a, b string) bool {
	var x, y any
	if json.Unmarshal([]byte(a), &x) != nil || json.Unmarshal([]byte(b), &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

func diffAuth(a, b *model.Auth) []Change {
	switch {
	case a == nil && b == nil:
		return nil
	case a == nil:
		return []Change{{Section: "auth", Label: "Authentication added", After: authLine(b)}}
	case b == nil:
		return []Change{{Section: "auth", Label: "Authentication removed", Before: authLine(a)}}
	}
	var out []Change
	if a.Type != b.Type {
		out = append(out, Change{Section: "auth", Label: "Authentication type changed", Before: a.Type, After: b.Type})
	}
	if a.Use != b.Use {
		out = append(out, Change{Section: "auth", Label: "Named authentication changed", Before: a.Use, After: b.Use})
	}
	return append(out, diffKeyValues("auth", "Authentication setting", false, a.Params, b.Params)...)
}

func authLine(a *model.Auth) string {
	if a.Use != "" {
		return "uses " + a.Use
	}
	return a.Type
}

// diffExtractions matches extractions by name. An extraction that disappeared while another with the same selector
// appeared was renamed, and is said so: it is the change that breaks the steps that read the old name.
func diffExtractions(a, b []model.Extraction) []Change {
	var out []Change
	var removed, added []model.Extraction
	for _, x := range a {
		i := slices.IndexFunc(b, func(y model.Extraction) bool { return y.Name == x.Name })
		switch {
		case i < 0:
			removed = append(removed, x)
		case b[i] != x:
			out = append(out, Change{Section: "extract", Label: "Extraction changed: " + x.Name, Before: extractionLine(x), After: extractionLine(b[i])})
		}
	}
	for _, y := range b {
		if !slices.ContainsFunc(a, func(x model.Extraction) bool { return x.Name == y.Name }) {
			added = append(added, y)
		}
	}
	for _, x := range removed {
		j := slices.IndexFunc(added, func(y model.Extraction) bool { return sameSource(x, y) })
		if j < 0 {
			out = append(out, Change{Section: "extract", Label: "Extraction removed: " + x.Name, Before: extractionLine(x)})
			continue
		}
		y := added[j]
		added = slices.Delete(added, j, j+1)
		out = append(out, Change{Section: "extract", Label: "Extraction renamed: " + x.Name + " to " + y.Name, Before: extractionLine(x), After: extractionLine(y),
			Detail: "A step that reads " + x.Name + " finds nothing under that name any more."})
	}
	for _, y := range added {
		out = append(out, Change{Section: "extract", Label: "Extraction added: " + y.Name, After: extractionLine(y)})
	}
	return out
}

func sameSource(a, b model.Extraction) bool {
	a.Name, b.Name, a.Keep, b.Keep = "", "", "", ""
	return a == b
}

func extractionLine(e model.Extraction) string {
	where := e.Path
	switch {
	case e.Header != "":
		where = e.Header
	case e.Cookie != "":
		where = e.Cookie
	case e.Regex != "":
		where = e.Regex
	}
	line := e.Name + " = " + strings.TrimSpace(e.From+" "+where)
	if e.Keep != "" {
		line += " (kept: " + e.Keep + ")"
	}
	return line
}

// diffLines compares a list of lines by content: a line that went and one that came, in the same count, are one
// change each of the two ("Check changed").
func diffLines(section, noun string, a, b []string) []Change {
	var gone, came []string
	for _, x := range a {
		if !slices.Contains(b, x) {
			gone = append(gone, x)
		}
	}
	for _, y := range b {
		if !slices.Contains(a, y) {
			came = append(came, y)
		}
	}
	var out []Change
	for len(gone) > 0 && len(came) > 0 {
		out = append(out, Change{Section: section, Label: noun + " changed", Before: clip(gone[0]), After: clip(came[0])})
		gone, came = gone[1:], came[1:]
	}
	for _, x := range gone {
		out = append(out, Change{Section: section, Label: noun + " removed", Before: clip(x)})
	}
	for _, y := range came {
		out = append(out, Change{Section: section, Label: noun + " added", After: clip(y)})
	}
	return out
}

func diffOutcomes(a, b []model.Outcome) []Change {
	var out []Change
	for _, x := range a {
		i := slices.IndexFunc(b, func(y model.Outcome) bool { return y.Name == x.Name })
		switch {
		case i < 0:
			out = append(out, Change{Section: "outcomes", Label: "Outcome removed: " + x.Name, Before: outcomeLine(x)})
		case b[i] != x:
			out = append(out, Change{Section: "outcomes", Label: "Outcome changed: " + x.Name, Before: outcomeLine(x), After: outcomeLine(b[i])})
		}
	}
	for _, y := range b {
		if !slices.ContainsFunc(a, func(x model.Outcome) bool { return x.Name == y.Name }) {
			out = append(out, Change{Section: "outcomes", Label: "Outcome added: " + y.Name, After: outcomeLine(y)})
		}
	}
	return out
}

func outcomeLine(o model.Outcome) string {
	s := o.Name
	if o.When != "" {
		s += " when " + o.When
	}
	if o.Disabled {
		s += " (switched off)"
	}
	return s
}

// diffEnvironment lists what differs between two versions of an environment file. A secret's value is not in the
// file (it is in the vault), so it is never here either; a plain value that looks like a credential is Hidden.
func diffEnvironment(a, b model.Environment) []Change {
	var out []Change
	scalar := func(label, before, after string) {
		if before != after {
			out = append(out, Change{Section: "environment", Label: label, Before: before, After: after})
		}
	}
	scalar("Name changed", a.Name, b.Name)
	scalar("Colour changed", a.Colour, b.Colour)
	scalar("Builds on another environment", a.Extends, b.Extends)
	if a.Protected != b.Protected {
		out = append(out, Change{Section: "environment", Label: protectedLabel(b.Protected)})
	}
	if !slices.Equal(a.Groups, b.Groups) {
		out = append(out, Change{Section: "environment", Label: "Groups changed", Before: strings.Join(a.Groups, ", "), After: strings.Join(b.Groups, ", ")})
	}
	return append(out, diffVars(a.Vars, b.Vars)...)
}

func protectedLabel(on bool) string {
	if on {
		return "Protection turned on"
	}
	return "Protection turned off"
}

func varLine(v model.EnvVar) string {
	if v.Secret {
		return v.Name + ": (secret, kept in the vault)"
	}
	return v.Name + ": " + show(v.Name, v.Value)
}

func diffVars(a, b []model.EnvVar) []Change {
	var out []Change
	for _, x := range a {
		i := slices.IndexFunc(b, func(y model.EnvVar) bool { return y.Name == x.Name })
		if i < 0 {
			out = append(out, Change{Section: "variables", Label: "Variable removed: " + x.Name, Before: varLine(x)})
			continue
		}
		y := b[i]
		switch {
		case x.Secret != y.Secret:
			out = append(out, Change{Section: "variables", Label: secretFlipLabel(y), Before: varLine(x), After: varLine(y)})
		case x.Value != y.Value || x.Kind != y.Kind:
			out = append(out, Change{Section: "variables", Label: "Variable changed: " + x.Name, Before: varLine(x), After: varLine(y), Detail: changedHidden(x.Name, x.Value, y.Value)})
		}
	}
	for _, y := range b {
		if !slices.ContainsFunc(a, func(x model.EnvVar) bool { return x.Name == y.Name }) {
			out = append(out, Change{Section: "variables", Label: "Variable added: " + y.Name, After: varLine(y)})
		}
	}
	return out
}

func secretFlipLabel(now model.EnvVar) string {
	if now.Secret {
		return "Moved to a secret: " + now.Name
	}
	return "No longer a secret: " + now.Name
}

// diffAuthFile compares two named authentications.
func diffAuthFile(a, b model.NamedAuth) []Change {
	var out []Change
	if a.Name != b.Name {
		out = append(out, Change{Section: "auth", Label: "Name changed", Before: a.Name, After: b.Name})
	}
	return append(out, diffAuth(&a.Auth, &b.Auth)...)
}

// diffFlow words the step-by-step comparison the library already makes.
func diffFlow(a, b model.Flow) []Change {
	var out []Change
	for _, c := range flowdiff.Diff(a, b) {
		out = append(out, flowChange(c))
	}
	return out
}

func flowChange(c flowdiff.Change) Change {
	label := map[flowdiff.Kind]string{
		flowdiff.Added: "added", flowdiff.Removed: "removed", flowdiff.Moved: "moved",
		flowdiff.Renamed: "renamed", flowdiff.Retyped: "retyped", flowdiff.Changed: "changed",
	}[c.Kind]
	what := "Step"
	if c.Step == "" {
		what = "Flow"
	}
	out := Change{Section: "steps", Label: what + " " + label, Before: show(c.Field, c.From), After: show(c.Field, c.To), Detail: c.String()}
	if c.Step != "" {
		out.Label += ": " + c.Path
	}
	if c.Field != "" {
		out.Label += " (" + c.Field + ")"
	}
	if c.Step == "" {
		out.Section = "flow"
	}
	return out
}

// diffGeneric compares kinds that have no sentences of their own (a folder, the collection's own file, a blueprint,
// an overlay): field by field, worded by the field.
func diffGeneric(word string, a, b any) []Change {
	return generic("settings", word, a, b, "File", "ID")
}

// summarise is the gist of a list of changes: the first few labels, without the names after the colon.
func summarise(cs []Change) string {
	seen := map[string]bool{}
	var parts []string
	for _, c := range cs {
		label, _, _ := strings.Cut(c.Label, ":")
		if seen[label] {
			continue
		}
		seen[label] = true
		parts = append(parts, label)
	}
	const most = 4
	if len(parts) > most {
		rest := len(parts) - most
		parts = append(parts[:most], fmt.Sprintf("%d more", rest))
	}
	return strings.Join(parts, ", ")
}

// sortChanges puts changes in the order a person reads a request: what it calls, what it sends, what it reads back.
func sortChanges(cs []Change) {
	rank := map[string]int{"request": 0, "version": 1, "method": 2, "url": 3, "query": 4, "headers": 5, "auth": 6, "body": 7,
		"extract": 8, "assert": 9, "expect": 10, "outcomes": 11, "variables": 12}
	slices.SortStableFunc(cs, func(a, b Change) int {
		ra, oka := rank[a.Section]
		rb, okb := rank[b.Section]
		if !oka {
			ra = len(rank)
		}
		if !okb {
			rb = len(rank)
		}
		return cmp.Compare(ra, rb)
	})
}
