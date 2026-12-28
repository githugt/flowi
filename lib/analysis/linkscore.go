// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// IsGenericField says whether a field name is one that turns up in nearly every response, so matching one alone says little.
func IsGenericField(f string) bool {
	switch f {
	case "id", "uuid", "name", "data", "value", "type", "status", "code", "key", "total", "count", "message", "result", "items":
		return true
	}
	return false
}

// ScoreLink says how well a response field fits as the source of an input, with the reasons. Either the name fits or a
// stored value was seen in both places for anything to be suggested; the resource and the verb only add to it.
func ScoreLink(input string, target model.Request, s SourceField, source model.Request, seen bool) (int, []string) {
	if s.Field == LocationField {
		return scoreLocation(input, target, source)
	}
	n, f := NormalName(input), NormalName(s.Name)
	resource := ResourceOf(source)
	score := 0
	var reasons []string
	switch {
	case n == f && !IsGenericField(f):
		score, reasons = 3, []string{"the name matches: " + s.Name}
	case n == f:
		score, reasons = 1, []string{"only a common name matches (" + s.Name + ")"}
	case (f == "id" || f == "uuid") && resource != "" && n == resource+f:
		score, reasons = 3, []string{"its resource, " + resource + ", returns " + s.Name}
	case len(f) >= 4 && !IsGenericField(f) && strings.HasSuffix(n, f):
		score, reasons = 2, []string{"the name ends with " + s.Name}
	case IsGenericID(f) && parentOf(s.Field) != "" && n == NormalName(parentOf(s.Field))+f:
		// The response nests it: {"customer": {"id": …}} is the customerId a later request asks for.
		score, reasons = 3, []string{"it is the " + f + " of the " + parentOf(s.Field) + " object in the response"}
	case len(n) >= 4 && !IsGenericField(n) && len(f) > len(n) && strings.HasSuffix(f, n):
		// The other way round: an input called token reads a field called access_token.
		score, reasons = 2, []string{"the field " + s.Name + " ends with " + input}
	}
	if seen {
		score += EvidencePoints
		reasons = append(reasons, "a value it was sent with turned up in a stored response of this request")
	}
	if score == 0 {
		return 0, nil
	}
	if tr, inPath := InputResource(target, input); tr != "" && tr == resource {
		score++
		reasons = append(reasons, "same resource: "+resource)
		if inPath && MethodOf(source) == "POST" {
			score++
			reasons = append(reasons, "POST creates what this request reads")
		}
	}
	return score, reasons
}

// scoreLocation says how well a created thing's Location header fits as the id a later request reads: only an id in the path
// of a request about the same thing, from a POST. The header's last part is the id (/orders/o_17), so the flow reads that.
// It scores a little under the same thing's own "id" field, so where the body has one the body wins and nothing is ambiguous.
func scoreLocation(input string, target, source model.Request) (int, []string) {
	n := NormalName(input)
	if MethodOf(source) != "POST" || (!strings.HasSuffix(n, "id") && !strings.HasSuffix(n, "uuid")) {
		return 0, nil
	}
	resource := ResourceOf(source)
	tr, inPath := InputResource(target, input)
	if !inPath || resource == "" || tr != resource {
		return 0, nil
	}
	return 3, []string{"its Location header points at the new " + resource}
}

// IsGenericID says whether a field name is one that names a thing by itself: an id or a uuid.
func IsGenericID(f string) bool { return f == "id" || f == "uuid" }

// parentOf is the name of the object a field sits in: "customer" for $.customer.id, "item" for $.items[0].id. An array's
// own name is singular here (items → item) so it reads as one of them. "" for a field at the top.
func parentOf(path string) string {
	parts := strings.Split(strings.TrimPrefix(path, "$"), ".")
	if len(parts) < 3 { // "", "a", "b": a field with a parent has at least two names
		return ""
	}
	name := parts[len(parts)-2]
	if i := strings.IndexByte(name, '['); i >= 0 {
		name = strings.TrimSuffix(name[:i], "s")
	}
	return name
}

// BandOf is the word for a score: strong, likely or weak.
func BandOf(score int) string {
	switch {
	case score >= 5:
		return "strong"
	case score >= 3:
		return "likely"
	}
	return "weak"
}

// NormalName reduces userId, user_id and UserID to one form.
func NormalName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// MethodOf is the upper-case method of the request's default version, "" with none.
func MethodOf(r model.Request) string {
	if len(r.Versions) == 0 {
		return ""
	}
	return strings.ToUpper(r.Versions[DefaultVersion(r)].Method)
}

// ResourceOf is what a request is about, from its URL: the last part of the path that is not itself a parameter,
// singular and normalised (/v1/orders/{{id}} is "order").
func ResourceOf(r model.Request) string {
	if len(r.Versions) == 0 {
		return ""
	}
	segments := strings.Split(URLPath(r.Versions[DefaultVersion(r)].URL), "/")
	for i := len(segments) - 1; i >= 0; i-- {
		s := segments[i]
		if s == "" || strings.ContainsAny(s, "{}:") {
			continue
		}
		return SingularName(s)
	}
	return ""
}

// InputResource is what the target request's input is about, and whether it sits in the path: the part of the path just
// before the placeholder that reads it (/orders/{{orderId}}/pay is "order", not "pay"), else what the request is about.
func InputResource(target model.Request, input string) (resource string, inPath bool) {
	if len(target.Versions) == 0 {
		return "", false
	}
	segments := strings.Split(URLPath(target.Versions[DefaultVersion(target)].URL), "/")
	for i, seg := range segments {
		if !strings.ContainsAny(seg, "{:") || !strings.Contains(strings.ToLower(seg), strings.ToLower(input)) {
			continue
		}
		for j := i - 1; j >= 0; j-- {
			if segments[j] != "" && !strings.ContainsAny(segments[j], "{}:") {
				return SingularName(segments[j]), true
			}
		}
		return "", true
	}
	return ResourceOf(target), false
}

// SingularName is a path segment as one thing: orders is "order", categories "category".
func SingularName(s string) string {
	n := NormalName(s)
	switch {
	case strings.HasSuffix(n, "ies") && len(n) > 3:
		return n[:len(n)-3] + "y"
	case strings.HasSuffix(n, "s") && !strings.HasSuffix(n, "ss") && len(n) > 1:
		return n[:len(n)-1]
	}
	return n
}
