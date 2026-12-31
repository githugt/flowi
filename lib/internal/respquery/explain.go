// SPDX-License-Identifier: Apache-2.0

package respquery

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Problem is what is wrong with a statement, said for the person who wrote it.
type Problem struct {
	Message string
	Hint    string
	// Start and End are the byte offsets of the part at fault; both are -1 when the statement as a whole is.
	Start, End int
	Fix        string // what to write there instead; "" when there is no good guess
}

var (
	nearToken    = regexp.MustCompile(`near "(.*)": syntax error`)
	noSuch       = regexp.MustCompile(`no such (column|table|function): ([^\s()]+)`)
	ambiguous    = regexp.MustCompile(`ambiguous column name: (\S+)`)
	atPosition   = regexp.MustCompile(`at position (\d+)`)
	driverDetail = regexp.MustCompile(`^(running the query: )?(SQL logic error: )?|\s*\(\d+\)$`)
)

// keywords are the words a misspelling is corrected to.
var keywords = strings.Fields("SELECT FROM WHERE GROUP ORDER HAVING LIMIT LEFT JOIN ON AND OR NOT NULL LIKE DESC ASC DISTINCT COUNT") //nolint:gochecknoglobals // a fixed list, never changed

// explain finds where a statement went wrong and what would likely put it right. probe runs another statement over the
// same tables: which of several equal words SQL stopped at is found by trying the statement up to each.
func explain(statement string, tables []TableInfo, err error, probe func(string) error) Problem {
	said := err.Error()
	toks := lex(statement)
	p := Problem{Message: driverDetail.ReplaceAllString(said, ""), Start: -1, End: -1}
	mark := func(t token) { p.Start, p.End = t.start, t.end }

	switch {
	case strings.Contains(said, "not read-only"):
		p.Message = "Only reading is possible here: a statement starts with SELECT or WITH."
		if len(toks) > 0 {
			mark(toks[0])
			p.Fix = near(toks[0].text, []string{"SELECT", "WITH"})
		}
	case strings.Contains(said, "more than one statement"):
		p.Message = "Only one statement can be run at a time."
		if i := slices.IndexFunc(toks, func(t token) bool { return t.punct(";") }); i >= 0 {
			p.Start, p.End = toks[i].start, len(statement)
		}
	case strings.Contains(said, "unrecognized token"), strings.Contains(said, "incomplete input"):
		if i := slices.IndexFunc(toks, func(t token) bool { return t.kind == tokUnclosed }); i >= 0 {
			p.Message = "A quote is opened and not closed."
			p.Start, p.End = toks[i].start, toks[i].end
		} else if len(toks) > 0 {
			p.Message = "The statement ends before it is finished."
			mark(toks[len(toks)-1])
			if open := unclosedBracket(toks); open >= 0 {
				p.Message = "A bracket is opened and not closed."
				mark(toks[open])
			}
		}
	case noSuch.MatchString(said):
		m := noSuch.FindStringSubmatch(said)
		what, name := m[1], m[2]
		p.Message = "There is no " + what + " called " + strconv.Quote(name) + "."
		bare := name[strings.LastIndex(name, ".")+1:]
		if i := slices.IndexFunc(toks, func(t token) bool { return t.kind == tokWord && strings.EqualFold(t.text, bare) }); i >= 0 {
			mark(toks[i])
		}
		switch what {
		case "column":
			columns := allColumns(tables)
			p.Fix, p.Hint = near(bare, columns), "Columns here: "+strings.Join(columns, ", ")
			if p.Fix == "" && bare != name {
				p.Hint = "Is the table in front of it in the statement? " + p.Hint
			}
		case "table":
			var names []string
			for _, t := range tables {
				names = append(names, t.Name)
			}
			p.Fix, p.Hint = near(bare, names), "Tables here: "+strings.Join(names, ", ")
			if p.Fix == "" && len(names) == 1 {
				p.Fix = names[0]
			}
		}
	case ambiguous.MatchString(said):
		name := ambiguous.FindStringSubmatch(said)[1]
		p.Message = "More than one table has a column called " + strconv.Quote(name) + "."
		p.Hint = "Write its table in front of it, as table." + name
		if i := slices.IndexFunc(toks, func(t token) bool { return t.kind == tokWord && strings.EqualFold(t.text, name) }); i >= 0 {
			mark(toks[i])
		}
	case nearToken.MatchString(said):
		word := nearToken.FindStringSubmatch(said)[1]
		p.Message = "SQL cannot read this near " + strconv.Quote(word) + "."
		i := stoppedAt(statement, toks, word, said, probe)
		if i < 0 {
			break
		}
		mark(toks[i])
		if j := misspelt(toks[:i+1], tables); j >= 0 {
			mark(toks[j])
			p.Fix = near(toks[j].text, keywords)
			p.Message = strconv.Quote(toks[j].text) + " is not a word SQL knows."
			break
		}
		if i > 0 && (toks[i-1].word("GROUP") || toks[i-1].word("ORDER")) && !toks[i].word("BY") {
			p.Hint = "Write BY after " + strings.ToUpper(toks[i-1].text) + "."
			p.Fix = "BY " + statement[toks[i].start:toks[i].end]
		} else if open := unclosedBracket(toks); open >= 0 {
			p.Hint = "A bracket is opened and not closed."
		} else if i > 0 && toks[i-1].punct(",") {
			p.Hint = "Is there a comma too many before it?"
		}
	case atPosition.MatchString(said): // a JSONPath says where by number
		n, _ := strconv.Atoi(atPosition.FindStringSubmatch(said)[1])
		p.Message = strings.Replace(strings.Replace(said, "jsonpath: ", "", 1), atPosition.FindString(said), "", 1)
		p.Start, p.End = min(n, len(statement)), min(n+1, len(statement))
	}
	if p.Fix != "" && p.Hint == "" {
		p.Hint = "Did you mean " + p.Fix + "?"
	}
	return p
}

// stoppedAt is the token SQL stopped at: the first of those reading word whose statement so far gives the same error.
func stoppedAt(statement string, toks []token, word, said string, probe func(string) error) int {
	var found []int
	for i, t := range toks {
		if strings.EqualFold(statement[t.start:t.end], word) {
			found = append(found, i)
		}
	}
	if len(found) > 1 && probe != nil {
		for _, i := range found {
			if err := probe(statement[:toks[i].end]); err != nil && err.Error() == said {
				return i
			}
		}
	}
	if len(found) == 0 {
		return -1
	}
	return found[0]
}

// misspelt is the first word that is no name here and is one letter off a keyword, or -1.
func misspelt(toks []token, tables []TableInfo) int {
	names := allColumns(tables)
	for _, t := range tables {
		names = append(names, t.Name)
	}
	known := func(word string) bool {
		same := func(k string) bool { return strings.EqualFold(k, word) }
		return slices.ContainsFunc(keywords, same) || slices.ContainsFunc(names, same) || slices.ContainsFunc(reserved, same)
	}
	for i, t := range toks {
		if t.kind == tokWord && !t.quoted && len(t.text) > 2 && !known(t.text) && near(t.text, keywords) != "" {
			return i
		}
	}
	return -1
}

func unclosedBracket(toks []token) int {
	var open []int
	for i, t := range toks {
		switch {
		case t.punct("("):
			open = append(open, i)
		case t.punct(")") && len(open) > 0:
			open = open[:len(open)-1]
		}
	}
	if len(open) == 0 {
		return -1
	}
	return open[len(open)-1]
}

func allColumns(tables []TableInfo) []string {
	var out []string
	for _, t := range tables {
		for _, c := range t.Columns {
			if !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	return out
}

// near is the one of words closest to word, when it is close enough to be what was meant.
func near(word string, words []string) string {
	best, at := "", 1
	if len(word) > 5 {
		at = 2
	}
	for _, w := range words {
		if d := distance(strings.ToLower(word), strings.ToLower(w)); d > 0 && d <= at {
			best, at = w, d-1
		}
	}
	return best
}

// distance counts the letters added, dropped, changed or swapped with their neighbour to make a into b.
func distance(a, b string) int {
	rows := make([][]int, len(a)+1)
	for i := range rows {
		rows[i] = make([]int, len(b)+1)
		rows[i][0] = i
	}
	for j := range rows[0] {
		rows[0][j] = j
	}
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			rows[i][j] = min(rows[i-1][j]+1, rows[i][j-1]+1, rows[i-1][j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				rows[i][j] = min(rows[i][j], rows[i-2][j-2]+1)
			}
		}
	}
	return rows[len(a)][len(b)]
}
