// SPDX-License-Identifier: Apache-2.0

// Package docsite writes a collection as a small documentation site for people who do not have Flowi: an index, a page
// for each request (what it sends and what it expects, with the examples that were pinned), a page for each flow (its
// steps in order) and a page for each notebook. The pages are plain HTML with the style inline: no script, nothing
// fetched, so the folder can be put on any file server or opened from disk.
//
// What goes into a page is only what is written in the collection: never an environment's values, a secret, or a saved
// response. A header, query parameter or JSON field that is named like a credential is shown as (redacted) unless it
// is a {{template}}, which names where the value comes from and is not the value.
package docsite

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/internal/credname"
	"github.com/githugt/flowi/lib/internal/mdhtml"
	"github.com/githugt/flowi/lib/internal/textredact"
	"github.com/githugt/flowi/lib/model"
)

// Input is what a site is made from.
type Input struct {
	Collection model.Collection
	// Examples are the pinned examples of each request (by request path), by example name: the parsed JSON of the file.
	Examples map[string]map[string]any
	// Notebooks are the notebooks as they are to be read (results shown, markers gone), by name.
	Notebooks map[string]string
	// Style is the page style; each page carries it inline.
	Style string
}

// Build makes the pages: a map of path (slash-separated, relative to the site's folder) to HTML.
func Build(in Input) map[string]string {
	b := &builder{in: in, pages: map[string]string{}}
	c := in.Collection
	reqs := append([]model.Request(nil), c.Requests...)
	sort.Slice(reqs, func(i, j int) bool { return reqs[i].Path < reqs[j].Path })
	flows := append([]model.Flow(nil), c.Flows...)
	sort.Slice(flows, func(i, j int) bool { return flows[i].Path < flows[j].Path })
	b.pages["index.html"] = b.index(reqs, flows)
	for _, r := range reqs {
		b.pages[requestPage(r.Path)] = b.request(r)
	}
	for _, f := range flows {
		b.pages[flowPage(f.Path)] = b.flow(f)
	}
	for name, text := range in.Notebooks {
		b.pages[notebookPage(name)] = b.notebook(name, text)
	}
	return b.pages
}

func requestPage(p string) string  { return "requests/" + safePath(p) + ".html" }
func flowPage(p string) string     { return "flows/" + safePath(p) + ".html" }
func notebookPage(n string) string { return "notebooks/" + safePath(n) + ".html" }

// safePath makes a request or flow path into a file path that stays inside the site: no .. and no absolute path.
func safePath(p string) string {
	parts := strings.Split(strings.ReplaceAll(p, "\\", "/"), "/")
	var out []string
	for _, s := range parts {
		s = strings.TrimSpace(s)
		if s == "" || s == "." || s == ".." {
			continue
		}
		out = append(out, strings.Map(func(r rune) rune {
			if r < 0x20 || strings.ContainsRune(`<>:"|?*`, r) {
				return '_'
			}
			return r
		}, s))
	}
	if len(out) == 0 {
		return "_"
	}
	return strings.Join(out, "/")
}

type builder struct {
	in    Input
	pages map[string]string
}

func esc(s string) string { return html.EscapeString(s) }

// root is the way up from a page to the site's top, "../" for each folder it is in.
func root(page string) string {
	return strings.Repeat("../", strings.Count(page, "/"))
}

func (b *builder) page(file, title, body string) string {
	up := root(file)
	return "<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n<title>" +
		esc(title) + " · " + esc(b.in.Collection.Manifest.Name) + "</title>\n<style>" + b.in.Style + "</style></head><body><main>\n" +
		`<nav><a href="` + up + `index.html">` + esc(b.in.Collection.Manifest.Name) + "</a></nav>\n" + body + "</main></body></html>\n"
}

func (b *builder) index(reqs []model.Request, flows []model.Flow) string {
	c := b.in.Collection
	var s strings.Builder
	s.WriteString("<h1>" + esc(c.Manifest.Name) + "</h1>\n")
	if c.Manifest.Description != "" {
		s.WriteString(mdhtml.Render(c.Manifest.Description))
	}
	if len(b.in.Notebooks) > 0 {
		s.WriteString("<h2>Notebooks</h2>\n<ul>\n")
		names := make([]string, 0, len(b.in.Notebooks))
		for n := range b.in.Notebooks {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			s.WriteString(`<li><a href="` + esc(notebookPage(n)) + `">` + esc(n) + "</a></li>\n")
		}
		s.WriteString("</ul>\n")
	}
	if len(reqs) > 0 {
		s.WriteString("<h2>Requests</h2>\n<table>\n<thead><tr><th>Request</th><th>Method</th><th>Address</th></tr></thead>\n<tbody>\n")
		for _, r := range reqs {
			v := b.shown(r)
			s.WriteString(`<tr><td><a href="` + esc(requestPage(r.Path)) + `">` + esc(label(r.Name, r.Path)) + "</a></td><td><code>" +
				esc(v.Method) + "</code></td><td><code>" + esc(shownURL(v.URL)) + "</code></td></tr>\n")
		}
		s.WriteString("</tbody>\n</table>\n")
	}
	if len(flows) > 0 {
		s.WriteString("<h2>Flows</h2>\n<ul>\n")
		for _, f := range flows {
			s.WriteString(`<li><a href="` + esc(flowPage(f.Path)) + `">` + esc(label(f.Name, f.Path)) + "</a>")
			if f.Description != "" {
				s.WriteString(" — " + esc(firstLine(f.Description)))
			}
			s.WriteString("</li>\n")
		}
		s.WriteString("</ul>\n")
	}
	return b.page("index.html", c.Manifest.Name, s.String())
}

func label(name, p string) string {
	if name == "" || name == p {
		return p
	}
	return name
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// shown is the version of a request a page speaks of: its default, else its first.
func (b *builder) shown(r model.Request) model.RequestVersion {
	for _, v := range r.Versions {
		if v.Label == r.Default {
			return v
		}
	}
	if len(r.Versions) > 0 {
		return r.Versions[0]
	}
	return model.RequestVersion{}
}

func (b *builder) request(r model.Request) string {
	file := requestPage(r.Path)
	var s strings.Builder
	s.WriteString("<h1>" + esc(label(r.Name, r.Path)) + "</h1>\n<p><code>" + esc(r.Path) + "</code>")
	for _, t := range r.Tags {
		s.WriteString(` <span class="tag">` + esc(t) + "</span>")
	}
	s.WriteString("</p>\n")
	if r.Description != "" {
		s.WriteString(mdhtml.Render(r.Description))
	}
	for _, v := range r.Versions {
		s.WriteString(b.version(r, v))
	}
	if ex := b.in.Examples[r.Path]; len(ex) > 0 {
		s.WriteString("<h2>Examples</h2>\n")
		names := make([]string, 0, len(ex))
		for n := range ex {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			s.WriteString("<h3>" + esc(n) + "</h3>\n" + pre(redactedJSON(ex[n]), "json"))
		}
	}
	return b.page(file, label(r.Name, r.Path), s.String())
}

func (b *builder) version(r model.Request, v model.RequestVersion) string {
	var s strings.Builder
	title := "Version " + v.Label
	if v.Name != "" {
		title += " · " + v.Name
	}
	if v.Label == r.Default && len(r.Versions) > 1 {
		title += " (default)"
	}
	s.WriteString("<h2>" + esc(title) + "</h2>\n<p><code>" + esc(v.Method+" "+shownURL(v.URL)) + "</code></p>\n")
	if v.Docs != "" {
		s.WriteString(mdhtml.Render(v.Docs))
	}
	if v.Auth != nil {
		s.WriteString("<p>Authentication: <strong>" + esc(v.Auth.Type) + "</strong>")
		if v.Auth.Use != "" {
			s.WriteString(" (<code>" + esc(v.Auth.Use) + "</code>)")
		}
		s.WriteString("</p>\n")
	}
	s.WriteString(rows("Query parameters", v.Query))
	s.WriteString(rows("Headers", v.Headers))
	if body := bodyText(v.Body); body != "" {
		s.WriteString("<h3>Body</h3>\n" + pre(body, bodyLang(v.Body)))
	}
	if len(v.Extract) > 0 {
		s.WriteString("<h3>Values it keeps</h3>\n<ul>\n")
		for _, e := range v.Extract {
			s.WriteString("<li><code>" + esc(e.Name) + "</code> from " + esc(extractFrom(e)) + "</li>\n")
		}
		s.WriteString("</ul>\n")
	}
	if len(v.Assert) > 0 {
		s.WriteString("<h3>Checks</h3>\n<ul>\n")
		for _, a := range v.Assert {
			s.WriteString("<li><code>" + esc(a) + "</code></li>\n")
		}
		s.WriteString("</ul>\n")
	}
	return s.String()
}

func extractFrom(e model.Extraction) string {
	switch e.From {
	case "header":
		return "the header " + e.Header
	case "cookie":
		return "the cookie " + e.Cookie
	case "status":
		return "the status"
	}
	if e.Path != "" {
		return "the body at " + e.Path
	}
	return "the " + e.From
}

// rows is a table of key, value and description. A credential-named row shows (redacted) in place of a typed value.
func rows(title string, kv []model.KeyValue) string {
	var enabled []model.KeyValue
	for _, r := range kv {
		if !r.Disabled {
			enabled = append(enabled, r)
		}
	}
	if len(enabled) == 0 {
		return ""
	}
	var s strings.Builder
	s.WriteString("<h3>" + esc(title) + "</h3>\n<table>\n<thead><tr><th>Name</th><th>Value</th><th>About</th></tr></thead>\n<tbody>\n")
	for _, r := range enabled {
		s.WriteString("<tr><td><code>" + esc(r.Key) + "</code></td><td><code>" + esc(shownValue(r.Key, r.Value)) + "</code></td><td>" + esc(r.Description) + "</td></tr>\n")
	}
	s.WriteString("</tbody>\n</table>\n")
	return s.String()
}

// shownValue is a value as a page shows it: as written, but a typed value of a credential-named field is left out.
func shownValue(name, value string) string {
	if value != "" && credname.Sensitive(name) && !strings.Contains(value, "{{") {
		return importers.Redacted
	}
	return value
}

// shownURL is an address as a page shows it: as written, but a typed value of a credential-named query parameter, or a
// typed password in front of the host, is left out. A value that is a {{template}} names where it comes from and stays.
func shownURL(address string) string {
	if scheme, rest, ok := strings.Cut(address, "://"); ok {
		if authority, tail, _ := strings.Cut(rest, "/"); strings.Contains(authority, "@") && !strings.Contains(authority, "{{") {
			user, host, _ := strings.Cut(authority, "@")
			if name, _, hasPassword := strings.Cut(user, ":"); hasPassword {
				user = name + ":" + importers.Redacted
			}
			address = scheme + "://" + user + "@" + host
			if strings.Contains(rest, "/") {
				address += "/" + tail
			}
		}
	}
	base, query, ok := strings.Cut(address, "?")
	if !ok {
		return address
	}
	query, fragment, hasFragment := strings.Cut(query, "#")
	pairs := strings.Split(query, "&")
	for i, pair := range pairs {
		if name, value, has := strings.Cut(pair, "="); has {
			decoded, err := url.QueryUnescape(name)
			if err != nil {
				decoded = name
			}
			pairs[i] = name + "=" + shownValue(decoded, value)
		}
	}
	out := base + "?" + strings.Join(pairs, "&")
	if hasFragment {
		out += "#" + fragment
	}
	return out
}

// quotedField finds a JSON member "name": "value" in text that is not plain JSON (it has a {{template}} outside a
// string), so a typed value of a credential-named member can still be left out.
var quotedField = regexp.MustCompile(`("(?:[^"\\]|\\.)*")(\s*:\s*)("(?:[^"\\]|\\.)*")`)

// shownLooseJSON is text that looks like JSON but does not parse, with the typed value of each credential-named
// member left out.
func shownLooseJSON(text string) string {
	return quotedField.ReplaceAllStringFunc(text, func(m string) string {
		parts := quotedField.FindStringSubmatch(m)
		var name, value string
		if json.Unmarshal([]byte(parts[1]), &name) != nil || json.Unmarshal([]byte(parts[3]), &value) != nil {
			return m
		}
		if shownValue(name, value) == value {
			return m
		}
		return parts[1] + parts[2] + `"` + importers.Redacted + `"`
	})
}

// yamlValue is an indented `name: value` line of a block.
var yamlValue = regexp.MustCompile(`^(\s+)([A-Za-z0-9_.-]+):\s+(\S.*?)\s*$`)

// shownNotebook is a notebook page as the site shows it: as written, but in a flowi block the typed value of a
// credential-named entry (under with: or inputs:) is left out.
func shownNotebook(text string) string {
	lines := strings.Split(text, "\n")
	inBlock := false
	for i, l := range lines {
		trimmed := strings.TrimSpace(l)
		switch {
		case !inBlock && strings.HasPrefix(trimmed, "```flowi"):
			inBlock = true
		case inBlock && strings.HasPrefix(trimmed, "```"):
			inBlock = false
		case inBlock:
			if m := yamlValue.FindStringSubmatch(l); m != nil {
				value := strings.Trim(m[3], `"'`)
				if shown := shownValue(m[2], value); shown != value {
					lines[i] = m[1] + m[2] + ": " + shown
				}
			}
		}
	}
	return strings.Join(lines, "\n")
}

func bodyText(b model.Body) string {
	switch {
	case b.JSON != "":
		var v any
		if err := json.Unmarshal([]byte(b.JSON), &v); err == nil {
			return redactedJSON(v)
		}
		return shownLooseJSON(b.JSON) // not plain JSON (it has {{templates}} in it): as written, bar credential-named members
	case len(b.Form) > 0:
		var parts []string
		for _, kv := range b.Form {
			if !kv.Disabled {
				parts = append(parts, kv.Key+"="+shownValue(kv.Key, kv.Value))
			}
		}
		return strings.Join(parts, "&")
	case b.Text != "":
		return textredact.Text(b.Text, importers.Redacted)
	case b.GraphQL != nil:
		return textredact.GraphQL(b.GraphQL.Query, importers.Redacted)
	case b.File != "":
		return "(file " + b.File + ")"
	case len(b.Multipart) > 0:
		return fmt.Sprintf("(multipart form, %d fields)", len(b.Multipart))
	}
	return ""
}

func bodyLang(b model.Body) string {
	switch {
	case b.JSON != "":
		return "json"
	case b.GraphQL != nil:
		return "graphql"
	}
	return "text"
}

func redactedJSON(v any) string {
	clean, _ := importers.RedactJSON(v)
	data, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return ""
	}
	return string(data)
}

func pre(text, lang string) string {
	return `<pre><code class="language-` + esc(lang) + `">` + esc(text) + "</code></pre>\n"
}

func (b *builder) flow(f model.Flow) string {
	var s strings.Builder
	s.WriteString("<h1>" + esc(label(f.Name, f.Path)) + "</h1>\n<p><code>" + esc(f.Path) + "</code>")
	for _, t := range f.Tags {
		s.WriteString(` <span class="tag">` + esc(t) + "</span>")
	}
	s.WriteString("</p>\n")
	if f.Description != "" {
		s.WriteString(mdhtml.Render(f.Description))
	}
	if len(f.Inputs) > 0 {
		s.WriteString("<h2>Inputs</h2>\n<table>\n<thead><tr><th>Name</th><th>Type</th><th>Default</th></tr></thead>\n<tbody>\n")
		for _, in := range f.Inputs {
			s.WriteString("<tr><td><code>" + esc(in.Name) + "</code></td><td>" + esc(in.Type) + "</td><td><code>" + esc(shownValue(in.Name, in.Default)) + "</code></td></tr>\n")
		}
		s.WriteString("</tbody>\n</table>\n")
	}
	s.WriteString("<h2>Steps</h2>\n<ol>\n")
	for _, n := range f.Nodes {
		s.WriteString("<li><strong>" + esc(stepName(n)) + "</strong> <span class=\"tag\">" + esc(string(n.Type)) + "</span>")
		if n.Request != nil && n.Request.Request.Path != "" {
			s.WriteString(` runs <a href="` + esc(root(flowPage(f.Path))+requestPage(n.Request.Request.Path)) + `"><code>` + esc(n.Request.Request.Path) + "</code></a>")
		}
		if n.When != "" {
			s.WriteString(" when <code>" + esc(n.When) + "</code>")
		}
		if n.Description != "" {
			s.WriteString("<br>" + esc(firstLine(n.Description)))
		}
		s.WriteString("</li>\n")
	}
	s.WriteString("</ol>\n")
	if len(f.Outputs) > 0 {
		s.WriteString("<h2>Outputs</h2>\n<ul>\n")
		for _, o := range f.Outputs {
			s.WriteString("<li><code>" + esc(o.Name) + "</code></li>\n")
		}
		s.WriteString("</ul>\n")
	}
	return b.page(flowPage(f.Path), label(f.Name, f.Path), s.String())
}

func stepName(n model.Node) string {
	if n.Name != "" {
		return n.Name
	}
	return n.ID
}

func (b *builder) notebook(name, text string) string {
	return b.page(notebookPage(name), name, mdhtml.Render(shownNotebook(text)))
}

// Dir is the folder of a page, for a caller that makes the folders.
func Dir(file string) string { return path.Dir(file) }
