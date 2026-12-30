// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Codes of a Failure. They are stable: a model learns them, and a skill names them.
const (
	CodeInvalidArguments = "invalid_arguments"
	// CodeInvalidCollection says the collection does not validate, so nothing was sent or changed.
	CodeInvalidCollection = "collection_invalid"
	CodeNotFound          = "not_found"
	CodeAmbiguous         = "ambiguous"
	CodeOutOfScope        = "out_of_scope"
	CodeReadOnly          = "read_only"
	CodeToolsetOff        = "toolset_off"
	CodeNeedsConfirm      = "needs_confirmation"
	CodeConflict          = "conflict"
	CodeTooLarge          = "too_large"
	CodeExpiredHandle     = "expired_handle"
	CodeRateLimited       = "rate_limited"
	CodeUpstream          = "upstream"
	CodeInternal          = "internal"
)

// Next is a call the model could make to recover or to go on: a tool and ready arguments.
type Next struct {
	Tool string         `json:"tool"`
	Args map[string]any `json:"args,omitempty"`
	Why  string         `json:"why,omitempty"`
}

// Failure is an error a model can act on: a stable code, what went wrong, close names or valid values, and the calls
// that would help. A tool returns it for everything the model can fix; the server shows it as text and as structured
// content, with isError set.
type Failure struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Suggest []string       `json:"suggest,omitempty"`
	Next    []Next         `json:"next,omitempty"`
	Details map[string]any `json:"details,omitempty"`
}

// maxSuggest and maxNext keep a failure short: more is noise.
const (
	// maxCloseWord is how much of a word Closest compares.
	maxCloseWord = 64
	maxSuggest   = 5
	maxNext      = 3
)

// Fail starts a Failure with a code and a message.
func Fail(code, format string, args ...any) *Failure {
	return &Failure{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Error makes a Failure an error; the text is what the model reads.
func (f *Failure) Error() string { return f.Text() }

// Suggesting adds close names or valid values.
func (f *Failure) Suggesting(names ...string) *Failure {
	f.Suggest = append(f.Suggest, names...)
	if len(f.Suggest) > maxSuggest {
		f.Suggest = f.Suggest[:maxSuggest]
	}
	return f
}

// Then adds a call that would help.
func (f *Failure) Then(tool string, args map[string]any, why string) *Failure {
	if len(f.Next) < maxNext {
		f.Next = append(f.Next, Next{Tool: tool, Args: args, Why: why})
	}
	return f
}

// With adds a detail the model may need (the allowed environments, the field that was wrong).
func (f *Failure) With(key string, value any) *Failure {
	if f.Details == nil {
		f.Details = map[string]any{}
	}
	f.Details[key] = value
	return f
}

// Text is the failure as a few lines of plain text.
func (f *Failure) Text() string {
	var b strings.Builder
	b.WriteString(f.Code + ": " + f.Message)
	if len(f.Suggest) > 0 {
		b.WriteString("\nclosest or valid: " + strings.Join(f.Suggest, ", "))
	}
	for _, n := range f.Next {
		b.WriteString("\nnext: " + n.Tool)
		if len(n.Args) > 0 {
			b.WriteString(" " + compactJSON(n.Args))
		}
		if n.Why != "" {
			b.WriteString(" (" + n.Why + ")")
		}
	}
	return b.String()
}

// AsFailure returns err as a Failure: its own when it is one, otherwise an internal failure that does not repeat err's
// text, which may hold something a tool did not mean to show.
func AsFailure(err error) *Failure {
	var f *Failure
	if errors.As(err, &f) {
		return f
	}
	return Fail(CodeInternal, "the tool failed in a way it did not expect; nothing was changed by this message")
}

// Closest returns up to n of names nearest to word, nearest first: a name that contains word or is within a small edit
// distance of it. It is what "did you mean" uses.
func Closest(word string, names []string, n int) []string {
	word = strings.ToLower(word)
	if r := []rune(word); len(r) > maxCloseWord { // text from a model is not a name: compare its start only
		word = string(r[:maxCloseWord])
	}
	type scored struct {
		name  string
		score int
	}
	var out []scored
	for _, name := range names {
		low := strings.ToLower(name)
		limit := max(2, len(word)/3)
		d := limit + 1
		if len(low) <= len(word)+limit && len(word) <= len(low)+limit && len(low) <= 4*maxCloseWord { // a length gap beyond the limit is never close
			d = editDistance(word, low)
		}
		switch {
		case d <= limit:
			out = append(out, scored{name, d})
		case word != "" && (strings.Contains(low, word) || strings.Contains(word, low)):
			out = append(out, scored{name, limit + 1})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].score < out[j].score })
	if len(out) > n {
		out = out[:n]
	}
	names = names[:0:0]
	for _, s := range out {
		names = append(names, s.name)
	}
	return names
}

// editDistance is the Levenshtein distance between a and b, by runes.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}
