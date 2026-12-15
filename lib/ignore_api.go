// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/nethost"
	"github.com/githugt/flowi/lib/internal/yamldoc"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/store"
)

// IgnoredProblemsFile is the file at the root of a collection that lists the problems it has chosen not to be told
// about. It is a plain file in the collection, so the choice is shared through git with the people who use it:
//
//	ignore:
//	  - code: FLW-LINT-005            # this problem, in this file only
//	    file: requests/login.req.yaml
//	  - code: FLW-SPEC-005            # this problem, anywhere in the collection
//	  - code: FLW-LINT-005            # this problem, for this host
//	    host: staging.example.com
const IgnoredProblemsFile = "ignored-problems.yaml"

// IgnoreRule says which problems of a collection are not reported: those with Code, narrowed to one File (relative to
// the collection, written with /), to one Host, or both. A rule with only a code is for the whole collection.
type IgnoreRule struct {
	Code diag.Code
	File string
	Host string
}

// ErrNotIgnorable is returned for a problem that must not be hidden: an error stops a send or a run, and a code the
// program does not know is no problem to choose about.
var ErrNotIgnorable = errors.New("an error cannot be ignored: fix it, or turn the check off where it has a setting")

// Matches says whether the rule covers d, a problem in the collection at root.
func (r IgnoreRule) Matches(root string, d diag.Diagnostic) bool {
	if d.Code != r.Code {
		return false
	}
	if r.File != "" {
		rel, err := filepath.Rel(root, d.File)
		if err != nil || filepath.ToSlash(rel) != r.File {
			return false
		}
	}
	return r.Host == "" || strings.EqualFold(ProblemHost(d), r.Host)
}

// ProblemHost is the host a problem is about, when it names one: the host of a credential sent in clear text, of a gRPC
// call, or of a server of a description. "" for a problem that is not about a host.
func ProblemHost(d diag.Diagnostic) string {
	if h := d.Args["host"]; h != "" {
		return nethost.Authority(h)
	}
	if server, _, _ := strings.Cut(d.Args["server"], " "); server != "" { // "amqp.example.test:5672 (amqp)"
		return nethost.Authority(server)
	}
	return ""
}

// IgnoredProblems lists what the collection has chosen not to be told about, in the order of its file.
func (fa Analysis) IgnoredProblems(collection model.ID) ([]IgnoreRule, error) {
	w := fa.w

	root, err := w.collectionRoot(collection)
	if err != nil {
		return nil, err
	}
	rules, _, err := readIgnoreFile(filepath.Join(root, IgnoredProblemsFile))
	return rules, err
}

// IgnoreProblem adds rule to the collection's ignored problems: the problem is left out of Validate and of the spec
// findings from then on. A rule that is already there is not added twice.
func (fa Analysis) IgnoreProblem(collection model.ID, rule IgnoreRule) error {
	w := fa.w

	if rule.Code == "" || diag.DefaultSeverity(rule.Code) == diag.SeverityError || !knownCode(rule.Code) {
		return ErrNotIgnorable
	}
	rule.File = filepath.ToSlash(rule.File)
	return w.changeIgnored(collection, func(rules []IgnoreRule) []IgnoreRule {
		if slices.Contains(rules, rule) {
			return rules
		}
		return append(rules, rule)
	})
}

// StopIgnoringProblem takes rule out of the collection's ignored problems: it is reported again.
func (fa Analysis) StopIgnoringProblem(collection model.ID, rule IgnoreRule) error {
	w := fa.w

	rule.File = filepath.ToSlash(rule.File)
	return w.changeIgnored(collection, func(rules []IgnoreRule) []IgnoreRule {
		return slices.DeleteFunc(rules, func(r IgnoreRule) bool { return r == rule })
	})
}

func knownCode(c diag.Code) bool {
	return slices.Contains(diag.Codes(), c)
}

func (w *Workspace) changeIgnored(collection model.ID, change func([]IgnoreRule) []IgnoreRule) error {
	root, err := w.collectionRoot(collection)
	if err != nil {
		return err
	}
	return w.applyIgnoreChange(root, change)
}

// applyIgnoreChange rewrites the ignore file of the collection at root with change applied to its rules.
func (w *Workspace) applyIgnoreChange(root string, change func([]IgnoreRule) []IgnoreRule) error {
	file := filepath.Join(root, IgnoredProblemsFile)
	rules, old, err := readIgnoreFile(file)
	if err != nil {
		return err // writing over a file that was not understood would lose what the person wrote in it
	}
	next := change(slices.Clone(rules))
	if slices.Equal(next, rules) {
		return nil
	}
	if len(next) == 0 {
		if old == nil {
			return nil
		}
		if err := os.Remove(file); err != nil {
			return fmt.Errorf("removing %s: %w", IgnoredProblemsFile, err)
		}
		return nil
	}
	return store.Apply([]store.FileChange{{File: file, Old: old, New: renderIgnoreFile(next)}})
}

// readIgnoreFile reads the file; a missing one ignores nothing and is not an error. The text is returned for the
// change record. An entry without a code is left out.
//
// Before: a file that could not be read or parsed was treated as empty without a word, so one typo switched every
// rule off and a later change overwrote the file. Now the error says which file and why; the rules are nil.
func readIgnoreFile(file string) ([]IgnoreRule, []byte, error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("reading %s: %w", IgnoredProblemsFile, err)
	}
	root, err := yamldoc.Decode(data)
	if err != nil {
		return nil, data, fmt.Errorf("reading %s: it is not valid YAML, so none of its rules apply: %w", IgnoredProblemsFile, err)
	}
	list, _ := root["ignore"].([]any)
	var out []IgnoreRule
	for _, item := range list {
		m, _ := item.(map[string]any)
		code, _ := m["code"].(string)
		file, _ := m["file"].(string)
		host, _ := m["host"].(string)
		if strings.TrimSpace(code) == "" {
			continue
		}
		out = append(out, IgnoreRule{Code: diag.Code(strings.TrimSpace(code)), File: filepath.ToSlash(strings.TrimSpace(file)), Host: strings.TrimSpace(host)})
	}
	return out, data, nil
}

func renderIgnoreFile(rules []IgnoreRule) []byte {
	var b strings.Builder
	b.WriteString("# Problems this collection has chosen not to be told about. A line with only a code covers the whole collection;\n")
	b.WriteString("# file and host narrow it. Delete a line to hear about the problem again.\n")
	b.WriteString("ignore:\n")
	for _, r := range rules {
		fmt.Fprintf(&b, "  - code: %s\n", r.Code)
		if r.File != "" {
			fmt.Fprintf(&b, "    file: %s\n", yamlScalar(r.File))
		}
		if r.Host != "" {
			fmt.Fprintf(&b, "    host: %s\n", yamlScalar(r.Host))
		}
	}
	return []byte(b.String())
}

// yamlScalar writes s as a YAML string, quoted when plain text would be read as something else.
func yamlScalar(s string) string {
	if s == "" || strings.ContainsAny(s, ":#{}[],&*!|>'\"%@`") || strings.TrimSpace(s) != s || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "?") {
		return fmt.Sprintf("%q", s)
	}
	return s
}

// dropIgnored takes out of l the problems that a collection of roots chose not to be told about. Callers hold mu.
func dropIgnored(l diag.List, roots []string) diag.List {
	rules := map[string][]IgnoreRule{}
	for _, root := range roots {
		if root == "" {
			continue
		}
		r, _, err := readIgnoreFile(filepath.Join(root, IgnoredProblemsFile))
		if err != nil {
			slog.Warn("the ignored problems file could not be used; every problem is reported", "Event", "IgnoreFileUnusable", "Root", root, "Error", err)
		}
		if len(r) > 0 {
			rules[root] = r
		}
	}
	if len(rules) == 0 {
		return l
	}
	return slices.DeleteFunc(slices.Clone(l), func(d diag.Diagnostic) bool {
		for root, rs := range rules {
			if within(root, d.File) && slices.ContainsFunc(rs, func(r IgnoreRule) bool { return r.Matches(root, d) }) {
				return true
			}
		}
		return false
	})
}

// ignoreRoots are the roots of the mounted collections. Callers hold mu.
func (w *Workspace) ignoreRoots() []string {
	roots := make([]string, 0, len(w.collections))
	for _, c := range w.collections {
		roots = append(roots, c.Root)
	}
	return roots
}
