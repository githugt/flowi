// SPDX-License-Identifier: AGPL-3.0-or-later

package card

import (
	"cmp"
	"fmt"
	"regexp"
	"strings"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// stepBuilder makes the card of one step type.
type stepBuilder func(model.Node, Facts) Card

// stepBuilders are the cards of every step that is not a request, by type.
func stepBuilders() map[model.NodeType]stepBuilder {
	return map[model.NodeType]stepBuilder{
		"subflow":      flowCard,
		"set":          setCard,
		"assert":       checkCard,
		"fuzz":         fuzzCard,
		"condition":    routeCard,
		"batch":        loopCard,
		"run_till":     loopCard,
		"parallel":     groupCard,
		"try":          tryCard,
		"compare":      compareCard,
		"approve":      approveCard,
		"delay":        waitCard,
		"log":          outputCard,
		"save":         outputCard,
		"digest":       outputCard,
		"report":       reportCard,
		"cleanup":      cleanupCard,
		"paginate":     paginateCard,
		"probe":        probeCard,
		"stop":         stopCard,
		"loop_control": loopControlCard,
		"close":        closeCard,
		"note":         noteCard,
		"fetch":        legacyCallCard,
		"webhook":      legacyCallCard,
	}
}

func summarizeStep(n model.Node, f Facts) Card {
	if build, ok := stepBuilders()[n.Type]; ok {
		return build(n, f)
	}
	return Card{Subline: string(n.Type), Ports: donePorts()}
}

func row(key, editor, summary string) Row {
	return Row{Key: key, Icon: key, Editor: editor, Summary: summary}
}

// param is the text of a node parameter, "" when unset or not text.
func param(n model.Node, key string) string {
	for _, p := range n.Params {
		if p.Key != key {
			continue
		}
		switch v := p.Value.(type) {
		case string:
			return v
		case int64, int, float64, bool:
			return fmt.Sprint(v)
		}
	}
	return ""
}

// bare is a template without its braces, as the person thinks of it.
func bare(src string) string {
	src = strings.TrimSpace(src)
	if inner, ok := strings.CutPrefix(src, "{{"); ok {
		if inner, ok = strings.CutSuffix(inner, "}}"); ok {
			return strings.TrimSpace(inner)
		}
	}
	return src
}

func flowCard(n model.Node, f Facts) Card {
	c := Card{Subline: f.Target, Ports: donePorts()}
	passed := 0
	if n.Subflow != nil {
		passed = len(n.Subflow.With)
	}
	if s := count(passed, "passed", "passed"); s != "" {
		c.Rows = append(c.Rows, row("inputs", "inputs", s))
	} else {
		c.More = append(c.More, row("inputs", "inputs", ""))
	}
	if f.Returns > 0 {
		c.Rows = append(c.Rows, row("values", "returns", fmt.Sprintf("%d returned", f.Returns)))
	}
	return c
}

// setCard lists the names a set step writes: up to three, then "+n".
func setCard(n model.Node, _ Facts) Card {
	names := setNames(n)
	c := Card{Subline: count(len(names), "value", "values"), Ports: donePorts()}
	if len(names) == 0 { // an empty set still has a row to open, or there would be nothing to click
		c.Rows = []Row{row("values", "values", "add a value")}
		return c
	}
	shown := names
	if len(shown) > 3 {
		shown = shown[:3]
	}
	summary := strings.Join(shown, ", ")
	if extra := len(names) - len(shown); extra > 0 {
		summary += fmt.Sprintf(" +%d", extra)
	}
	c.Rows = []Row{row("values", "values", summary)}
	return c
}

func setNames(n model.Node) []string {
	var names []string
	for _, v := range n.Values {
		if v.Name != "" {
			names = append(names, v.Name)
		}
	}
	if target := param(n, "target"); len(names) == 0 && target != "" {
		names = append(names, strings.TrimPrefix(target, "vars."))
	}
	return names
}

func checkCard(n model.Node, _ Facts) Card {
	c := Card{Subline: "1 check", Ports: donePorts()}
	if check := param(n, "check"); check != "" {
		c.Rows = append(c.Rows, row("checks", "checks", check))
	}
	if step := param(n, "schema"); step != "" {
		c.Rows = append(c.Rows, row("checks", "checks", "matches the schema of "+step))
	}
	if len(c.Rows) > 1 {
		c.Subline = fmt.Sprintf("%d checks", len(c.Rows))
	}
	return c
}

// fuzzCard says which request it sends bad bodies to, how many, and what makes it fail. Its rows have no editor
// of their own: the count and the expectation are edited in the side panel.
func fuzzCard(n model.Node, _ Facts) Card {
	count := param(n, "count")
	if count == "" {
		count = "20"
	}
	c := Card{Subline: count + " bad bodies", Ports: donePorts()}
	if n.Request != nil {
		c.Rows = append(c.Rows, Row{Key: "request", Icon: "request", Summary: n.Request.Request.Path})
	}
	expect := "fails on a server error"
	if param(n, "expect") == "rejected" {
		expect = "fails when a bad body is accepted"
	}
	c.Rows = append(c.Rows, Row{Key: "checks", Icon: "checks", Summary: expect})
	return c
}

// routeCard has no rows: the cases are its ports.
func routeCard(n model.Node, _ Facts) Card {
	c := Card{Subline: routeBasis(n)}
	for i, k := range n.Cases {
		c.Ports = append(c.Ports, Port{ID: fmt.Sprintf("case-%d", i), Label: caseLabel(k.When), Tone: "case"})
	}
	if len(n.Cases) == 0 {
		c.Ports = append(c.Ports, Port{ID: "case-0", Label: caseLabel(param(n, "check")), Tone: "case"})
	}
	c.Ports = append(c.Ports, Port{ID: "else", Label: "else", Tone: "else"})
	return c
}

var (
	statusTest  = regexp.MustCompile(`^\s*(?:nodes\.[\w-]+\.)?status\s*(==|!=|>=|<=|>|<)\s*(\d{3})\s*$`)
	statusClass = regexp.MustCompile(`^\s*(?:nodes\.[\w-]+\.)?status\s*>=\s*(\d)00\s*&&\s*(?:nodes\.[\w-]+\.)?status\s*<\s*(\d)00\s*$`)
)

// caseLabel is what a case's port says: a test of the response status in its
// short form ("== 404", "5xx"), anything else as written, cut to fit.
func caseLabel(when string) string {
	if m := statusClass.FindStringSubmatch(when); m != nil && next(m[1]) == m[2] {
		return m[1] + "xx"
	}
	if m := statusTest.FindStringSubmatch(when); m != nil {
		return m[1] + " " + m[2]
	}
	return cut(when, portLabelAt)
}

// next is the digit after d, "" when d is not a digit below 9.
func next(d string) string {
	if len(d) != 1 || d[0] < '0' || d[0] >= '9' {
		return ""
	}
	return string(d[0] + 1)
}

// routeBasis says whether the cases test a response status or a value.
func routeBasis(n model.Node) string {
	conditions := []string{param(n, "check")}
	for _, k := range n.Cases {
		conditions = append(conditions, k.When)
	}
	for _, src := range conditions {
		if readsStatus(src) {
			return "by status"
		}
	}
	return "by value"
}

func readsStatus(src string) bool {
	refs, err := template.References(src, true)
	if err != nil {
		return false
	}
	for _, r := range refs {
		if len(r.Path) > 0 && r.Path[len(r.Path)-1] == "status" {
			return true
		}
	}
	return false
}

func loopCard(n model.Node, _ Facts) Card {
	c := Card{Subline: loopMode(n), Ports: donePorts()}
	c.Rows = []Row{row("steps", "lane", count(len(n.Body), "step", "steps"))}
	if len(n.Body) == 0 {
		c.Rows[0].Summary = "no steps yet"
	}
	return c
}

func loopMode(n model.Node) string {
	if n.Type == "run_till" {
		out := "until " + bare(param(n, "until"))
		if limit := param(n, "max"); limit != "" {
			out += ", max " + limit
		}
		return out
	}
	out := "over " + bare(param(n, "over"))
	if times := param(n, "times"); times != "" {
		out = times + " times"
	}
	if width := param(n, "concurrency"); width != "" && width != "1" {
		out += ", " + width + " at a time"
	}
	return out
}

func groupCard(n model.Node, _ Facts) Card {
	basis := map[string]string{"any": "together, wait for any", "first-success": "together, first success wins"}
	subline, ok := basis[param(n, "wait")]
	if !ok {
		subline = "together, wait for all"
	}
	c := Card{Subline: subline, Ports: donePorts()}
	c.Rows = []Row{row("steps", "lane", count(len(n.Branches), "branch", "branches"))}
	return c
}

// tryCard says what the step does about a failure: the three lanes are drawn on the canvas, so the card only names
// what each is for.
func tryCard(n model.Node, _ Facts) Card {
	c := Card{Subline: "if a step fails, catch it", Ports: donePorts()}
	has := func(id string) bool {
		for _, b := range n.Branches {
			if b.ID == id {
				return true
			}
		}
		return false
	}
	switch {
	case has("catch") && has("finally"):
		c.Subline = "catch a failure, then always finish"
	case has("catch"):
		c.Subline = "catch a failure"
	case has("finally"):
		c.Subline = "always finish"
	}
	return c
}

// compareCard shows what is compared with what.
func compareCard(n model.Node, _ Facts) Card {
	c := Card{Subline: "two values", Ports: donePorts()}
	if a, b := param(n, "a"), param(n, "b"); a != "" || b != "" {
		c.Rows = append(c.Rows, row("checks", "checks", a+" ↔ "+b))
	}
	return c
}

// approveCard shows the question the person will be asked.
func approveCard(n model.Node, _ Facts) Card {
	c := Card{Subline: "waits for a person", Ports: donePorts()}
	if m := param(n, "message"); m != "" {
		c.Rows = append(c.Rows, row("values", "values", m))
	}
	return c
}

// waitCard shows the delay; a range "1s..3s" reads "1s to 3s".
func waitCard(n model.Node, _ Facts) Card {
	return Card{Subline: strings.Replace(param(n, "duration"), "..", " to ", 1), Ports: donePorts()}
}

// outputCard covers log, save and digest: where the value goes, and the value.
func outputCard(n model.Node, _ Facts) Card {
	c := Card{Ports: donePorts()}
	switch n.Type {
	case "save":
		c.Subline = "File (" + cmp.Or(param(n, "mode"), "overwrite") + ")"
	case "digest":
		c.Subline = digestWhere(param(n, "sink"))
	default:
		c.Subline = "Run log"
	}
	if value := param(n, "value"); value != "" {
		c.Rows = []Row{row("values", "values", value)}
	}
	return c
}

// reportCard shows who the report goes to, and when it is sent.
func reportCard(n model.Node, _ Facts) Card {
	c := Card{Subline: cmp.Or(param(n, "destination"), "no destination yet"), Ports: donePorts()}
	when := cmp.Or(param(n, "send_when"), "failed")
	if only := param(n, "only"); only != "" {
		when += ", only " + only
	}
	c.Rows = []Row{row("message", "message", "when "+when)}
	return c
}

// paginateCard shows the request that is paged and how: its subline is the request, its row the style and any limit.
func paginateCard(n model.Node, _ Facts) Card {
	c := Card{Subline: cmp.Or(param(n, "request"), "no request yet"), Ports: donePorts()}
	how := cmp.Or(param(n, "style"), "cursor")
	if size := param(n, "size"); size != "" {
		how += ", " + size + " a page"
	}
	if most := param(n, "max_items"); most != "" {
		how += ", max " + most
	}
	c.Rows = []Row{row("list", "list", how)}
	return c
}

// probeCard shows what is probed and which behaviour is looked at.
func probeCard(n model.Node, _ Facts) Card {
	c := Card{Subline: cmp.Or(param(n, "request"), "no request yet"), Ports: donePorts()}
	c.Rows = []Row{row("assert", "assert", probeWhat(param(n, "kind")))}
	return c
}

func probeWhat(kind string) string {
	switch kind {
	case "idempotent":
		return "same call twice"
	case "conditional":
		return "ETag gets a 304"
	case "race":
		return "calls at once"
	case "rate_limit":
		return "rate limit"
	case "pagination":
		return "page sizes agree"
	}
	return "no kind yet"
}

// cleanupCard shows which request removes what, and when the run sends it.
func cleanupCard(n model.Node, _ Facts) Card {
	c := Card{Subline: cmp.Or(param(n, "request"), "no request yet"), Ports: donePorts()}
	when := cmp.Or(param(n, "remove_when"), "always")
	c.Rows = []Row{row("message", "message", cleanupWhen(when))}
	return c
}

func cleanupWhen(when string) string {
	switch when {
	case "failed":
		return "removed when the run fails"
	case "never":
		return "kept in the ledger"
	}
	return "removed when the run ends"
}

func digestWhere(sink string) string {
	switch sink {
	case "file":
		return "File"
	case "webhook":
		return "Webhook"
	}
	return "Run log"
}

// stopCard has only a fail port when it stops as failed: the run goes no
// further either way, so it has no Done to follow.
func stopCard(n model.Node, _ Facts) Card {
	status := cmp.Or(param(n, "status"), "passed")
	c := Card{Subline: "as " + status}
	if status == "failed" {
		c.Ports = []Port{{ID: "fail", Label: "Fail", Tone: "fail"}}
	} else {
		c.Ports = []Port{{ID: "done", Label: "Done", Tone: "done"}}
	}
	if msg := param(n, "message"); msg != "" {
		c.Rows = []Row{row("message", "message", msg)}
	}
	return c
}

// loopControlCard says what the step does to the loop around it. Like a Stop it ends the flow it sits in (nothing
// after it in the body runs), so it has the one Done port and the canvas adds no step after it.
func loopControlCard(n model.Node, f Facts) Card {
	subline := "Next item"
	switch {
	case param(n, "action") == "leave":
		subline = "Leave the loop"
	case f.Loop == "run_till":
		subline = "Next round"
	}
	c := Card{Subline: subline, Ports: []Port{{ID: "done", Label: "Done", Tone: "done"}}}
	if msg := param(n, "message"); msg != "" {
		c.Rows = []Row{row("message", "message", msg)}
	}
	return c
}

// closeCard says which connections the step closes. It ends nothing: the flow goes on after it.
func closeCard(n model.Node, _ Facts) Card {
	which := strings.TrimSpace(param(n, "connections"))
	for _, p := range n.Params { // written by hand as a YAML list
		if names, ok := p.Value.([]any); ok && p.Key == "connections" {
			parts := make([]string, 0, len(names))
			for _, name := range names {
				parts = append(parts, fmt.Sprint(name))
			}
			which = strings.Join(parts, ", ")
		}
	}
	switch which {
	case "":
		which = "no connection named yet"
	case "all":
		which = "all connections"
	}
	c := Card{Subline: which, Ports: donePorts()}
	if msg := param(n, "message"); msg != "" {
		c.Rows = []Row{row("message", "message", msg)}
	}
	return c
}

// noteCard is a sticky note: its text, no ports.
func noteCard(n model.Node, _ Facts) Card {
	return Card{Badge: "NOTE", Subline: param(n, "text")}
}

// legacyCallCard is a fetch or webhook step: the url and nothing to open.
func legacyCallCard(n model.Node, _ Facts) Card {
	method := strings.ToUpper(cmp.Or(param(n, "method"), "GET"))
	if n.Type == "webhook" {
		method = "POST"
	}
	return Card{Badge: method, Subline: param(n, "url"), Ports: donePorts()}
}
