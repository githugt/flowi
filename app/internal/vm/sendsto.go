// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/template"
	"github.com/githugt/flowi/lib/vault"
)

// Where a part of the address a request would send to comes from.
const (
	SourceText      = "text"      // written in the request itself
	SourceEnv       = "env"       // a variable of the environment
	SourceSecret    = "secret"    // a secret: shown as the mask, never as its value
	SourceGenerator = "generator" // a $generator: new on every send
	SourceValue     = "value"     // any other value that resolves: a variable of the request, a kept value
	SourceMissing   = "missing"   // nothing gives it a value in the selected environment
)

// SendPiece is one part of the "Sends to" line: literal text, or what one {{placeholder}} gives.
type SendPiece struct {
	Text   string // what is sent for it; the mask for a secret, "" for a missing value
	Expr   string // the placeholder between the braces; "" for literal text
	Source string // one of the Source constants
}

// SendPieces turns what the engine's preview rendered into the parts of the "Sends to" line, each with where it comes
// from. A secret is always the mask, whatever the engine put in its text. isEnvName says whether a bare name is a
// variable of the selected environment (a bare {{x}} may also be the request's own variable); missing says whether
// a placeholder is one the request lacks (the same answer the missing bar gives, which also knows secrets that hold no
// value).
//
// Before: nothing showed what a request would really send, only the templates it was written with.
func SendPieces(pieces []template.Piece, isEnvName func(string) bool, missing func(expr string) bool) []SendPiece {
	out := make([]SendPiece, 0, len(pieces))
	for _, p := range pieces {
		if p.Expr == "" {
			out = append(out, SendPiece{Text: p.Text, Source: SourceText})
			continue
		}
		out = append(out, SendPiece{Text: textOf(p), Expr: p.Expr, Source: sourceOf(p, isEnvName, missing)})
	}
	return out
}

// textOf is what the line shows for a placeholder: never a secret's text.
func textOf(p template.Piece) string {
	if p.Secret {
		return vault.Mask
	}
	return p.Text
}

func sourceOf(p template.Piece, isEnvName func(string) bool, missing func(string) bool) string {
	switch {
	case missing != nil && missing(p.Expr), len(p.Undefined) > 0 && !p.Secret, p.Err != "":
		return SourceMissing
	case p.Secret:
		return SourceSecret
	case p.Generator || strings.HasPrefix(p.Expr, "$"):
		return SourceGenerator
	}
	if isEnvExpr(p.Expr, isEnvName) {
		return SourceEnv
	}
	return SourceValue
}

// isEnvExpr says whether a placeholder reads a variable of the environment: env.x, or a bare name the environment
// defines.
func isEnvExpr(expr string, isEnvName func(string) bool) bool {
	if !isPlainName(expr) {
		return false
	}
	root, _ := splitRoot(expr)
	return root == "env" || (isEnvName != nil && isEnvName(root))
}

// SendsToText is the line as one piece of text, for copying: the mask for a secret, ⟨name⟩ for a missing value.
func SendsToText(pieces []SendPiece) string {
	var b strings.Builder
	for _, p := range pieces {
		if p.Source == SourceMissing {
			b.WriteString("⟨" + p.Expr + "⟩")
			continue
		}
		b.WriteString(p.Text)
	}
	return b.String()
}

// SourceOfExpr says where the value of the placeholder expr (between the braces) comes from, for tinting it in the
// editor: a generator, a secret, a variable of the environment, or any other value. own says the request itself knows
// the name (a variable of its own, a value another send keeps), which wins over the environment. A name nothing
// defines is the caller's to mark SourceMissing.
func SourceOfExpr(expr string, own bool) string {
	expr = strings.TrimSpace(expr)
	switch {
	case strings.HasPrefix(expr, "$"):
		return SourceGenerator
	case !isPlainName(expr):
		return SourceValue
	}
	root, _ := splitRoot(expr)
	switch {
	case root == "secret":
		return SourceSecret
	case root == "env":
		return SourceEnv
	case own || slices.Contains(runtimeNamespaces(), root):
		return SourceValue
	}
	return SourceEnv
}
