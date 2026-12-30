// SPDX-License-Identifier: Apache-2.0

// Package notebook reads a Markdown page that has live blocks in it: a runbook, an onboarding guide, a "how do I call
// this" page. A block is a fenced code block whose language is flowi, and says in YAML which request or flow to run:
//
//	```flowi
//	name: create
//	request: orders/create
//	with:
//	  email: ada@example.com
//	```
//
// Running a block writes its result under it, between two comment lines; running it again replaces that result and
// leaves the rest of the page as the person wrote it. A later block can use what an earlier one named, as
// {{blocks.create.orderId}}. This package only reads and writes the text; running is the library's.
package notebook

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// Language is the info string of a fence that is a block.
const Language = "flowi"

// Markers around a result. They are comments, so any Markdown reader hides them.
const (
	resultOpen  = "<!-- flowi:result -->"
	resultClose = "<!-- /flowi:result -->"
)

// Block is one live block.
type Block struct {
	Index int    // among the blocks of the page, from 0
	Line  int    // of its opening fence, from 1
	Name  string // optional: what a later block calls it
	// Number is what the block writes as number:, the number it is shown with; the blocks below count on from it. 0 when
	// it writes none and so follows the block above.
	Number  int
	Request string // a request path, or ""
	Flow    string // a flow path, or ""
	Env     string
	Version string
	With    map[string]string // for a request: values of its bare names ({{email}})
	Inputs  map[string]string // for a flow: values of its inputs
	// Expect is the status the response is meant to have (401, 4xx, "200, 404"), as a request's expect: says it. It
	// stands for this block only; the request is not changed.
	Expect string
	// Assert are checks of the response, written as a request's assert: lines are. They stand for this block only.
	Assert []string
	// Problem says why the block cannot run: its YAML is wrong, or it names both a request and a flow. The page is
	// still read, so one wrong block does not hide the others.
	Problem string
}

// Kind is what the block runs.
func (b Block) Kind() string {
	if b.Flow != "" {
		return "flow"
	}
	return "request"
}

// Target is the path of what the block runs.
func (b Block) Target() string {
	if b.Flow != "" {
		return b.Flow
	}
	return b.Request
}

type partKind int

const (
	partText partKind = iota
	partBlock
	partResult
)

type part struct {
	kind  partKind
	raw   string // the lines as they were written, with their line breaks
	block *Block
}

// Notebook is a page read for its blocks. It keeps every line of the page, so writing it back changes nothing.
type Notebook struct {
	parts []part
}

// Blocks lists the blocks in order.
func (n Notebook) Blocks() []Block {
	var out []Block
	for _, p := range n.parts {
		if p.kind == partBlock {
			out = append(out, *p.block)
		}
	}
	return out
}

// Source is the page as written, results included.
func (n Notebook) Source() string {
	var b strings.Builder
	for _, p := range n.parts {
		b.WriteString(p.raw)
	}
	return b.String()
}

// Parse reads a page. It never fails: a block it cannot read has a Problem.
func Parse(src string) Notebook {
	lines := splitKeep(src)
	var n Notebook
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			n.parts = append(n.parts, part{kind: partText, raw: text.String()})
			text.Reset()
		}
	}
	index := 0
	for i := 0; i < len(lines); {
		trimmed := strings.TrimRight(lines[i], "\r\n")
		if strings.TrimSpace(trimmed) == resultOpen {
			end := i + 1
			for end < len(lines) && strings.TrimSpace(strings.TrimRight(lines[end], "\r\n")) != resultClose {
				end++
			}
			if end < len(lines) { // a result with no end is text: it was not written by a run
				flush()
				n.parts = append(n.parts, part{kind: partResult, raw: strings.Join(lines[i:end+1], "")})
				i = end + 1
				continue
			}
		}
		fence, info := openFence(trimmed)
		if fence == "" {
			text.WriteString(lines[i])
			i++
			continue
		}
		end := i + 1
		for end < len(lines) && !closesFence(strings.TrimRight(lines[end], "\r\n"), fence) {
			end++
		}
		closed := end < len(lines)
		last := end
		if !closed {
			last = len(lines) - 1
		}
		raw := strings.Join(lines[i:last+1], "")
		if info != Language {
			text.WriteString(raw)
			i = last + 1
			continue
		}
		flush()
		body := ""
		if closed {
			body = strings.Join(lines[i+1:end], "")
		} else {
			body = strings.Join(lines[i+1:last+1], "")
		}
		b := readBlock(body)
		b.Index, b.Line = index, i+1
		if !closed {
			b.Problem = "the block is not closed"
		}
		index++
		n.parts = append(n.parts, part{kind: partBlock, raw: raw, block: &b})
		i = last + 1
	}
	flush()
	markDuplicates(&n)
	return n
}

func splitKeep(s string) []string {
	var out []string
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			out = append(out, s)
			break
		}
		out = append(out, s[:i+1])
		s = s[i+1:]
	}
	return out
}

// openFence is the fence a line opens (``` or ~~~, three or more, up to three spaces in) and its first word.
func openFence(line string) (fence, info string) {
	t := strings.TrimLeft(line, " ")
	if len(line)-len(t) > 3 || t == "" {
		return "", ""
	}
	c := t[:1]
	if c != "`" && c != "~" {
		return "", ""
	}
	n := 0
	for n < len(t) && t[n:n+1] == c {
		n++
	}
	if n < 3 {
		return "", ""
	}
	rest := strings.TrimSpace(t[n:])
	if c == "`" && strings.Contains(rest, "`") {
		return "", "" // `` ``` `` inside a line of text
	}
	f := strings.Fields(rest)
	if len(f) > 0 {
		info = f[0]
	}
	return t[:n], info
}

func closesFence(line, fence string) bool {
	t := strings.TrimSpace(line)
	return len(t) >= len(fence) && strings.Trim(t, fence[:1]) == ""
}

var namePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// blockKeys are the keys a block may have. A key outside them is named in the block's problem, so a page written by a
// later Flowi (with a kind of block this one does not have) says what is wrong.
var blockKeys = []string{"number", "name", "request", "flow", "env", "version", "with", "inputs", "expect", "assert"} //nolint:gochecknoglobals // a fixed list, never changed

// MaxNumber is the largest number a block may be given.
const MaxNumber = 9999

type blockYAML struct {
	Number  any            `yaml:"number"`
	Name    string         `yaml:"name"`
	Request string         `yaml:"request"`
	Flow    string         `yaml:"flow"`
	Env     string         `yaml:"env"`
	Version string         `yaml:"version"`
	With    map[string]any `yaml:"with"`
	Inputs  map[string]any `yaml:"inputs"`
	Expect  any            `yaml:"expect"`
	Assert  []string       `yaml:"assert"`
}

// unknownKeys are the keys of a block body that no block has, in order; none when the body is not a YAML mapping.
func unknownKeys(body string) []string {
	var keys map[string]any
	if err := yaml.Unmarshal([]byte(body), &keys); err != nil {
		return nil
	}
	var out []string
	for k := range keys {
		if !slices.Contains(blockKeys, k) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func readBlock(body string) Block {
	// Before: a key this version does not have read as "the block is not valid YAML".
	if unknown := unknownKeys(body); len(unknown) > 0 {
		return Block{Problem: fmt.Sprintf("this version of Flowi does not know %s in a block; a block has %s", strings.Join(unknown, ", "), strings.Join(blockKeys, ", "))}
	}
	var y blockYAML
	if err := yaml.UnmarshalWithOptions([]byte(body), &y, yaml.Strict()); err != nil {
		return Block{Problem: "the block is not valid YAML: " + firstLine(err.Error())}
	}
	b := Block{Name: y.Name, Request: y.Request, Flow: y.Flow, Env: y.Env, Version: y.Version, With: stringsOf(y.With), Inputs: stringsOf(y.Inputs), Assert: y.Assert}
	if y.Expect != nil {
		b.Expect = strings.TrimSpace(fmt.Sprint(y.Expect))
	}
	numberProblem := ""
	if y.Number != nil {
		if n, err := strconv.Atoi(fmt.Sprint(y.Number)); err == nil && n >= 1 && n <= MaxNumber {
			b.Number = n
		} else {
			numberProblem = fmt.Sprintf("number: is a whole number from 1 to %d", MaxNumber)
		}
	}
	switch {
	case numberProblem != "":
		b.Problem = numberProblem
	case b.Request == "" && b.Flow == "":
		b.Problem = "the block names no request or flow to run"
	case b.Request != "" && b.Flow != "":
		b.Problem = "the block names both a request and a flow"
	case b.Name != "" && !namePattern.MatchString(b.Name):
		b.Problem = fmt.Sprintf("the name %q is not a word (letters, digits and _)", b.Name)
	case b.Flow != "" && len(b.With) > 0:
		b.Problem = "a flow takes inputs, not with"
	case b.Request != "" && len(b.Inputs) > 0:
		b.Problem = "a request takes with, not inputs"
	case b.Flow != "" && (b.Expect != "" || len(b.Assert) > 0):
		b.Problem = "a flow has no response to check: expect and assert are for a request"
	default:
		b.Problem = checksProblem(b)
	}
	return b
}

// checksProblem says what is wrong with a block's expect or assert lines, or "" when they can be read.
func checksProblem(b Block) string {
	if _, err := model.ParseExpect(b.Expect); err != nil {
		return "expect: " + err.Error()
	}
	for _, line := range b.Assert {
		if err := template.CheckSyntax(line); err != nil {
			return fmt.Sprintf("assert %q: %s", line, firstLine(err.Error()))
		}
	}
	return ""
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func stringsOf(m map[string]any) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		switch t := v.(type) {
		case string:
			out[k] = t
		case nil:
			out[k] = ""
		default:
			out[k] = fmt.Sprint(t)
		}
	}
	return out
}

func markDuplicates(n *Notebook) {
	seen := map[string]int{}
	for _, p := range n.parts {
		if p.kind != partBlock || p.block.Name == "" || p.block.Problem != "" {
			continue
		}
		if first, dup := seen[p.block.Name]; dup {
			p.block.Problem = fmt.Sprintf("the name %q is already the name of the block at line %d", p.block.Name, first)
			continue
		}
		seen[p.block.Name] = p.block.Line
	}
}

// Result is what one run of a block says. Render writes it under the block.
type Result struct {
	Status  string // passed, failed or error
	Summary string // one line: "201 in 120 ms"
	Lines   []string
	// Code is a fenced block under the summary (the body), with its language ("json"); empty for none.
	Code, Lang string
	// Values are what the block's request extracted, in a table.
	Values map[string]string
	Checks []Check
	Steps  []Check
}

// Check is a line with a mark: an assertion of a request, or a step of a flow.
type Check struct {
	Name   string
	Status string // passed, failed, error, skipped
	Note   string
}

// Mark is the symbol of a status.
func Mark(status string) string {
	switch status {
	case "passed":
		return "✓"
	case "failed", "error":
		return "✗"
	}
	return "·"
}

func (r Result) markdown() string {
	var b bytes.Buffer
	b.WriteString(resultOpen + "\n")
	fmt.Fprintf(&b, "> %s %s\n", Mark(r.Status), oneLine(r.Summary))
	for _, l := range r.Lines {
		fmt.Fprintf(&b, "> %s\n", oneLine(l))
	}
	if r.Code != "" {
		fence := fenceFor(r.Code)
		fmt.Fprintf(&b, "\n%s%s\n%s\n%s\n", fence, r.Lang, strings.TrimRight(r.Code, "\n"), fence)
	}
	if len(r.Values) > 0 {
		b.WriteString("\n| value | |\n|---|---|\n")
		keys := make([]string, 0, len(r.Values))
		for k := range r.Values {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&b, "| `%s` | %s |\n", cell(k), cell(r.Values[k]))
		}
	}
	for _, list := range []struct {
		title string
		items []Check
	}{{"checks", r.Checks}, {"steps", r.Steps}} {
		if len(list.items) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n| %s | |\n|---|---|\n", list.title)
		for _, c := range list.items {
			note := ""
			if c.Note != "" {
				note = " — " + cell(c.Note)
			}
			fmt.Fprintf(&b, "| %s | %s%s |\n", cell(c.Name), Mark(c.Status), note)
		}
	}
	b.WriteString(resultClose + "\n")
	return b.String()
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// cell makes text safe inside a table cell and on one line.
func cell(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(oneLine(s), "|", `\|`), "\x00", "")
}

// fenceFor is a fence longer than any run of backticks in code, so the code cannot end its block early.
func fenceFor(code string) string {
	longest, run := 0, 0
	for _, c := range code {
		if c == '`' {
			run++
			if run > longest {
				longest = run
			}
		} else {
			run = 0
		}
	}
	n := 3
	if longest >= n {
		n = longest + 1
	}
	return strings.Repeat("`", n)
}

// Render writes the page with the results given put under their blocks (by block index). A block that has no new result
// keeps the one it had; a block that has one gets it in place of the old.
func (n Notebook) Render(results map[int]Result) string {
	var b strings.Builder
	for i := 0; i < len(n.parts); i++ {
		p := n.parts[i]
		switch p.kind {
		case partBlock:
			b.WriteString(p.raw)
			if !strings.HasSuffix(p.raw, "\n") {
				b.WriteString("\n")
			}
			res, has := results[p.block.Index]
			next := i + 1
			var old *part
			if next < len(n.parts) && n.parts[next].kind == partResult {
				old = &n.parts[next]
				i++
			}
			switch {
			case has:
				b.WriteString(res.markdown())
			case old != nil:
				b.WriteString(old.raw)
			}
		case partResult:
			// a result that does not follow a block: it is dropped, nothing made it and nothing reads it
		default:
			b.WriteString(p.raw)
		}
	}
	return b.String()
}

// Lookup is what an earlier block left for a later one to use.
type Lookup struct {
	Status  int            // the HTTP status, 0 for a flow or when nothing was sent
	Outputs map[string]any // the request's extracted values, or the flow's outputs
	Body    any            // the parsed body of the response, when it is JSON
}

var blockRef = regexp.MustCompile(`\{\{\s*blocks\.([A-Za-z_][A-Za-z0-9_]*)\.([^}\s]+)\s*\}\}`)

// Resolve replaces every {{blocks.<name>.<key>}} in text with what the named block left: its status, one of its
// outputs, or a value from its body (body.items[0].id). A reference to a block that has not run, or to a value it does
// not have, is an error that names it: the text is never sent with a hole in it.
func Resolve(text string, done map[string]Lookup) (string, error) {
	var first error
	out := blockRef.ReplaceAllStringFunc(text, func(m string) string {
		g := blockRef.FindStringSubmatch(m)
		name, key := g[1], g[2]
		l, ok := done[name]
		if !ok {
			if first == nil {
				first = fmt.Errorf("{{blocks.%s.%s}}: the block %q has not run (it must be above this one and have a name)", name, key, name)
			}
			return m
		}
		v, found := l.value(key)
		if !found {
			if first == nil {
				first = fmt.Errorf("{{blocks.%s.%s}}: the block %q has no value %q", name, key, name, key)
			}
			return m
		}
		return v
	})
	return out, first
}

func (l Lookup) value(key string) (string, bool) {
	switch {
	case key == "status":
		return strconv.Itoa(l.Status), true
	case strings.HasPrefix(key, "body."):
		return walkBody(l.Body, strings.TrimPrefix(key, "body."))
	}
	if v, ok := l.Outputs[key]; ok {
		return fmt.Sprint(v), true
	}
	return "", false
}

var step = regexp.MustCompile(`^([^.\[\]]+)|\[(\d+)\]|\.([^.\[\]]+)`)

// walkBody follows a path like items[0].id through parsed JSON.
func walkBody(body any, path string) (string, bool) {
	cur := body
	for path != "" {
		m := step.FindStringSubmatchIndex(path)
		if m == nil || m[0] != 0 {
			return "", false
		}
		switch {
		case m[2] >= 0:
			obj, ok := cur.(map[string]any)
			if !ok {
				return "", false
			}
			cur, ok = obj[path[m[2]:m[3]]]
			if !ok {
				return "", false
			}
		case m[4] >= 0:
			list, ok := cur.([]any)
			idx, _ := strconv.Atoi(path[m[4]:m[5]])
			if !ok || idx >= len(list) {
				return "", false
			}
			cur = list[idx]
		default:
			obj, ok := cur.(map[string]any)
			if !ok {
				return "", false
			}
			cur, ok = obj[path[m[6]:m[7]]]
			if !ok {
				return "", false
			}
		}
		path = path[m[1]:]
	}
	switch cur.(type) {
	case map[string]any, []any:
		return "", false // only a value can stand in text
	case nil:
		return "", false
	}
	return fmt.Sprint(cur), true
}

// Segment is one stretch of a page: text, or a block (by its index) with the result a run left under it.
type Segment struct {
	Text  string // the text, for a stretch of text
	Block int    // the block's index; -1 for text
	Saved string // the result under the block, as Markdown without the comment lines; "" for none
}

// Segments splits the page into its text and its blocks, in order, so a screen can draw each as it likes. Results are
// not segments of their own: each is the Saved of the block above it.
func (n Notebook) Segments() []Segment {
	var out []Segment
	for _, p := range n.parts {
		switch p.kind {
		case partText:
			out = append(out, Segment{Text: p.raw, Block: -1})
		case partBlock:
			out = append(out, Segment{Block: p.block.Index})
		case partResult:
			if len(out) == 0 || out[len(out)-1].Block < 0 {
				continue
			}
			var b strings.Builder
			for _, l := range splitKeep(p.raw) {
				if t := strings.TrimSpace(l); t != resultOpen && t != resultClose {
					b.WriteString(l)
				}
			}
			out[len(out)-1].Saved = strings.TrimSpace(b.String())
		}
	}
	return out
}

// Display is the page for reading outside Flowi: the text as written, with the comment lines that mark a result taken
// out, so a reader sees the result and not the markers.
func (n Notebook) Display() string {
	var b strings.Builder
	for _, p := range n.parts {
		if p.kind != partResult {
			b.WriteString(p.raw)
			continue
		}
		for _, l := range splitKeep(p.raw) {
			if t := strings.TrimSpace(l); t != resultOpen && t != resultClose {
				b.WriteString(l)
			}
		}
	}
	return b.String()
}
