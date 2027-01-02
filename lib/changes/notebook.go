// SPDX-License-Identifier: Apache-2.0

package changes

// The secrets check of a notebook.
//
// A notebook is a Markdown page the collection's reader does not load, so no entity stands for it and its text is
// read here. The values its blocks send (with:, inputs:) are rows, as a flow's step inputs are. The rest is prose,
// code fences and saved results, where a credential is found by the name written before it (a header, a variable, a
// JSON field, a table row) or by how it looks (a known shape, a password in an address). The rules that decide what
// is a credential are the ones the other files get (judge).

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/internal/notebook"
)

// isNotebook reports whether a changed file is a notebook of the collection.
func isNotebook(rel string) bool {
	return strings.HasPrefix(rel, "notebooks/") && strings.HasSuffix(rel, ".md")
}

// addNotebookSecrets checks the text of each changed notebook for credentials the last commit did not have.
func (b *builder) addNotebookSecrets(items []Item) {
	gone := b.goneNotebookCandidates()
	for i, it := range items {
		if !isNotebook(it.File) || it.State == Deleted {
			continue
		}
		before := gone
		if old, had := b.head[it.File]; had {
			before = notebookCandidates(string(old))
		}
		items[i].Secrets = findingsOf(firstOfEach(notebookCandidates(b.textOf(it.File))), before)
	}
}

// goneNotebookCandidates are the credentials of the committed notebooks that are no longer where they were. A notebook
// has no id and git reports a move as a deleted file and a new one, so a new notebook is compared with these: what
// an earlier commit holds is not flagged again because the page moved.
func (b *builder) goneNotebookCandidates() []candidate {
	var out []candidate
	for rel, data := range b.head {
		if isNotebook(rel) && b.changed[rel] && b.stateOfFile(rel) == Deleted {
			out = append(out, notebookCandidates(string(data))...)
		}
	}
	return out
}

// textOf is the text of a file of the working copy. A link is not followed: git commits where it points, not the text
// there. A file that is gone or cannot be read has no text to commit either, so both read as empty.
func (b *builder) textOf(rel string) string {
	file := filepath.Join(b.now.Root, filepath.FromSlash(rel))
	if info, err := os.Lstat(file); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	data, err := os.ReadFile(file) //nolint:gosec // a path git listed inside the collection's folder
	if err != nil {
		return ""
	}
	return string(data)
}

// firstOfEach drops a candidate whose value an earlier one already holds: one line is seen by more than one of the
// ways a notebook is read (an input of a block is also "name: value"), and is one finding.
func firstOfEach(all []candidate) []candidate {
	var out []candidate
	for _, c := range all {
		if !slices.ContainsFunc(out, func(kept candidate) bool { return strings.Contains(kept.value, c.value) }) {
			out = append(out, c)
		}
	}
	return out
}

// notebookCandidates lists the text of a page that can be a credential, the most exact reading first.
func notebookCandidates(text string) []candidate {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	w := &walker{}
	w.blockValues(text)
	w.namedValues(text)
	w.tableRows(text)
	w.shapedText(text)
	w.addressPasswords(text)
	return w.out
}

// addNamed judges a value written under a name found in free text. A name that is itself shaped like a token is not
// used: the name is shown in the review.
func (w *walker) addNamed(name, value string, row bool, ctx place) {
	if !looksSecret(name) {
		w.add(name, value, row, ctx)
	}
}

// blockValues judges what each live block sends.
func (w *walker) blockValues(text string) {
	for _, block := range notebook.Parse(text).Blocks() {
		for _, name := range slices.Sorted(maps.Keys(block.With)) {
			w.addNamed(name, block.With[name], true, place{list: "With"})
		}
		for _, name := range slices.Sorted(maps.Keys(block.Inputs)) {
			w.addNamed(name, block.Inputs[name], true, place{list: "Inputs"})
		}
	}
}

var (
	// nameAndSeparator is a name with the ":" or "=" after it: password:, "token":, **Password:**, X-Api-Key:, API_KEY=.
	nameAndSeparator = regexp.MustCompile("([A-Za-z_][A-Za-z0-9_.\\-]*)[\"'`*]{0,3}[ \t]*([:=])")
	// valueAfter is the value that follows: quoted, or bare up to what ends a field. A {{reference}} stays whole.
	valueAfter = regexp.MustCompile("^[ \t*]*(?:\"((?:\\\\.|[^\"\\\\\n])*)\"|'([^'\n]*)'|`([^`\n]*)`|((?:\\{\\{[^}\n]*\\}\\}|[^&,;<}|\"'`\n])*))")
)

// namedValues judges every "name: value" and "name=value" of the page, wherever it is written.
func (w *walker) namedValues(text string) {
	for _, m := range nameAndSeparator.FindAllStringSubmatchIndex(text, -1) {
		name, separator := text[m[2]:m[3]], text[m[4]:m[5]]
		w.addNamed(name, valueAt(text[m[1]:], separator), false, place{})
	}
}

// valueAt reads the value at the start of rest. A bare value after "=" ends at a space, as in a shell command; after
// ":" it is the rest of the line up to a comment, so a sentence of prose stays a sentence and is not a credential.
func valueAt(rest, separator string) string {
	m := valueAfter.FindStringSubmatch(rest)
	if placeholderTag.MatchString(rest[len(m[0]):]) {
		return "" // Bearer <your-token>: what stands there is a stand-in, not a value
	}
	if quoted := m[1] + m[2] + m[3]; quoted != "" {
		return quoted
	}
	bare, _, _ := strings.Cut(strings.TrimSpace(m[4]), " #")
	if fields := strings.Fields(bare); separator == "=" && len(fields) > 0 {
		bare = fields[0]
	}
	if strings.HasPrefix(bare, "//") {
		return "" // the rest of an address (https://…); its password is looked for by addressPasswords
	}
	if strings.ContainsAny(bare, " \t") {
		return bare // a sentence, or "Bearer ...": taking its full stops off could leave a single word
	}
	return strings.TrimRight(bare, "*.)]")
}

// placeholderTag is a <name> written where a value goes.
var placeholderTag = regexp.MustCompile(`^<[^<>\n]*>`)

var (
	// tableRow is a Markdown table row of two cells, as the values of a saved result are written.
	tableRow = regexp.MustCompile(`^[ \t]*\|([^|\n]+)\|([^|\n]+)\|[ \t]*$`)
	// tableRule is the line under a table's header.
	tableRule = regexp.MustCompile(`^[ \t]*\|[ \t:|-]*-[ \t:|-]*$`)
)

func (w *walker) tableRows(text string) {
	const decoration = " \t`*"
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		header := i+1 < len(lines) && tableRule.MatchString(lines[i+1])
		if m := tableRow.FindStringSubmatch(line); m != nil && !header {
			w.addNamed(strings.Trim(m[1], decoration), strings.Trim(m[2], decoration), true, place{})
		}
	}
}

// privateKey is a whole key block, so that another key under the same first line is another value.
var privateKey = regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----(?s:.*?)(?:-----END [A-Z ]*PRIVATE KEY-----|\z)`)

// shapedText finds the known credential shapes anywhere in the page, named or not.
func (w *walker) shapedText(text string) {
	for _, s := range shapes() {
		re := s.re
		if re.MatchString("-----BEGIN PRIVATE KEY-----") {
			re = privateKey
		}
		for _, found := range re.FindAllString(text, -1) {
			w.addText("text", found, "the text looks like "+s.why)
		}
	}
}

// addressPasswords finds the passwords of addresses written in the page (a connection string in a sentence).
func (w *walker) addressPasswords(text string) {
	for _, m := range addressPassword.FindAllStringSubmatch(text, -1) {
		if password := m[2]; !importers.HasVar(password) && !isPlaceholder(password) && password != Hidden {
			w.addText("address", password, "the address holds a password")
		}
	}
}

// addText records a credential that was told by how it looks, with no name to it.
func (w *walker) addText(where, value, why string) {
	w.out = append(w.out, candidate{where: where, kind: where, value: value, verdict: verdict{LevelHigh, why}})
}
