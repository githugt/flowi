// SPDX-License-Identifier: Apache-2.0

package secprobe

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/importers"
)

const sendTimeout = 30 * time.Second

// probe is one request with its answer, and the checks on them.
type probe struct {
	transport http.RoundTripper
	request   *http.Request
	body      []byte
	base      answer
	opts      Options
}

func (p probe) check(c Check) Cell {
	var cell Cell
	switch c {
	case NoToken:
		cell = p.noToken()
	case Altered:
		cell = p.altered()
	case Other:
		cell = p.other()
	case CORS:
		cell = p.cors()
	case Cookies:
		cell = p.cookies()
	case Headers:
		cell = p.headers()
	case Leaks:
		cell = p.leaks()
	}
	cell.Check = c
	return cell
}

// credentials are the headers and query parameters of the request that say who is asking.
func (p probe) credentials() (headers, params []string) {
	for name := range p.request.Header {
		if sensitive(name) {
			headers = append(headers, name)
		}
	}
	_, _, params = importers.RedactURL(p.request.URL.String(), "x")
	slices.Sort(headers)
	return headers, params
}

// keptOnly reports that the only credential is a cookie an earlier call left behind. Whether such a call should need a
// login cannot be told from it: an answer without the cookie says nothing, a refusal does.
func (p probe) keptOnly() bool {
	headers, params := p.credentials()
	if len(params) > 0 || len(headers) != 1 || headers[0] != "Cookie" {
		return false
	}
	return !slices.ContainsFunc(p.request.Cookies(), func(c *http.Cookie) bool { return !slices.Contains(p.opts.KeptCookies, c.Name) })
}

func cannotTell() Cell {
	return Cell{Verdict: Skipped, Why: "The request's only credential is a cookie kept from an earlier call, and it answers without it too. " +
		"That is right for a public call. If it needs a login, write the cookie or token in the request and check again."}
}

// compare says why a check that needs the request to work cannot be run.
func (p probe) unusable() (Cell, bool) {
	if !p.base.ok() {
		return Cell{Verdict: Skipped, Why: fmt.Sprintf("The request as it is answers %d, so there is nothing to compare with.", p.base.status)}, true
	}
	return Cell{}, false
}

// send sends a changed copy of the request.
func (p probe) send(change func(*http.Request)) (answer, *http.Request, error) {
	// Each changed request has its own time: the one the request as it is was given is for that one alone.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(p.request.Context()), sendTimeout)
	defer cancel()
	req := clone(ctx, p.request, p.body)
	change(req)
	res, err := p.transport.RoundTrip(req)
	if err != nil {
		return answer{}, req, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	return answer{status: res.StatusCode, header: res.Header, body: body}, req, err
}

// refused judges the answer to a request that should not have been let in.
func refused(got answer, without string) (Verdict, string) {
	switch {
	case got.ok():
		return Open, fmt.Sprintf("It answered %d %s.", got.status, without)
	case got.status >= 500:
		return Weak, fmt.Sprintf("It answered %d %s: refused, but by breaking.", got.status, without)
	}
	return Held, fmt.Sprintf("It answered %d.", got.status)
}

func (p probe) finding(title string, sent *http.Request, got answer, shown map[string]string) *Finding {
	f := p.again(title)
	f.Sent, f.Got = p.requestText(sent, shown), p.answerText(got)
	return f
}

// again is a finding with what is needed to send the request once more, without a credential in it.
func (p probe) again(title string) *Finding {
	u := *p.request.URL
	u.User = nil
	if _, params := p.credentials(); len(params) > 0 {
		q := u.Query()
		for _, name := range params {
			q.Del(name)
		}
		u.RawQuery = q.Encode()
	}
	header := http.Header{}
	for name, values := range p.request.Header {
		// Flowi adds the last two by itself, so a kept request does not need to name them.
		added := name == "Accept-Encoding" || name == "User-Agent" || strings.Join(values, "") == "*/*" && name == "Accept" || strings.Join(values, "") == "no-cache" && name == "Cache-Control"
		if !sensitive(name) && !added {
			header[name] = slices.Clone(values)
		}
	}
	return &Finding{Title: title, Method: p.request.Method, URL: u.String(), Header: header, Body: string(p.body)}
}

func (p probe) noToken() Cell {
	headers, params := p.credentials()
	if len(headers) == 0 && len(params) == 0 {
		return Cell{Verdict: Public, Why: "The request carries no credential."}
	}
	if c, no := p.unusable(); no {
		return c
	}
	got, sent, err := p.send(func(r *http.Request) {
		for _, h := range headers {
			r.Header.Del(h)
		}
		if len(params) > 0 {
			q := r.URL.Query()
			for _, name := range params {
				q.Del(name)
			}
			r.URL.RawQuery = q.Encode()
		}
	})
	if err != nil {
		return failed(err)
	}
	if got.ok() && p.keptOnly() {
		return cannotTell()
	}
	v, why := refused(got, "without the token")
	cell := Cell{Verdict: v, Why: why}
	if v != Held {
		cell.Finding = p.finding("it answers without a token", sent, got, nil)
		cell.Finding.Remove = headers
	}
	return cell
}

func failed(err error) Cell {
	return Cell{Verdict: Skipped, Why: "The changed request got no answer: " + err.Error()}
}

// alteredToken is the token with its end changed, and for a signed token also the one with no signature at all.
func alteredTokens(value string) []string {
	scheme, token, found := strings.Cut(value, " ")
	if !found {
		scheme, token = "", value
	}
	with := func(t string) string {
		if scheme == "" {
			return t
		}
		return scheme + " " + t
	}
	if strings.EqualFold(scheme, "basic") {
		if raw, err := base64.StdEncoding.DecodeString(token); err == nil {
			return []string{with(base64.StdEncoding.EncodeToString(append(raw, 'x')))}
		}
	}
	out := []string{with(changeEnd(token))}
	if parts := strings.Split(token, "."); len(parts) == 3 && strings.HasPrefix(token, "ey") {
		out = append(out, with(base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))+"."+parts[1]+"."))
	}
	return out
}

// changeEnd changes a few characters near the end. Not only the last one: the last character of a base64 signature
// can carry bits that are thrown away.
func changeEnd(s string) string {
	r := []rune(s)
	for i := max(0, len(r)-8); i < len(r)-2; i++ {
		switch r[i] {
		case 'A':
			r[i] = 'B'
		case '.':
		default:
			r[i] = 'A'
		}
	}
	if string(r) == s {
		return s + "x"
	}
	return string(r)
}

func (p probe) altered() Cell {
	name := "Authorization"
	var variants []string
	switch {
	case p.request.Header.Get(name) != "":
		variants = alteredTokens(p.request.Header.Get(name))
	case p.request.Header.Get("Cookie") != "":
		name = "Cookie"
		var parts []string
		for _, c := range p.request.Cookies() {
			parts = append(parts, c.Name+"="+changeEnd(c.Value))
		}
		variants = []string{strings.Join(parts, "; ")}
	default:
		return Cell{Verdict: Public, Why: "The request carries no token or cookie."}
	}
	if c, no := p.unusable(); no {
		return c
	}
	worst := Cell{Verdict: Held}
	for _, v := range variants {
		got, sent, err := p.send(func(r *http.Request) { r.Header.Set(name, v) })
		if err != nil {
			return failed(err)
		}
		if got.ok() && p.keptOnly() {
			return cannotTell()
		}
		verdict, why := refused(got, "to an altered "+strings.ToLower(name))
		if worst.Why == "" || rank(verdict) > rank(worst.Verdict) {
			worst = Cell{Verdict: verdict, Why: why}
			if verdict != Held {
				worst.Finding = p.finding("it accepts an altered token", sent, got, map[string]string{name: "‹altered " + strings.ToLower(name) + "›"})
				stand := "Bearer flowi-altered-token"
				if name == "Cookie" {
					stand = "session=flowi-altered"
				}
				worst.Finding.Set = map[string]string{name: stand}
			}
		}
	}
	return worst
}

func rank(v Verdict) int {
	switch v {
	case Open:
		return 2
	case Weak:
		return 1
	case Held, Public, None, Skipped:
	}
	return 0
}

func (p probe) other() Cell {
	current := p.request.Header.Get("Authorization")
	if current == "" {
		return Cell{Verdict: Public, Why: "The request carries no Authorization header."}
	}
	if p.opts.OtherToken == "" {
		return Cell{Verdict: Skipped, Why: "Choose the secret that holds another user's token."}
	}
	if c, no := p.unusable(); no {
		return c
	}
	scheme, _, found := strings.Cut(current, " ")
	value := p.opts.OtherToken
	if found && !strings.HasPrefix(strings.ToLower(value), strings.ToLower(scheme)+" ") {
		value = scheme + " " + value
	}
	if value == current {
		return Cell{Verdict: Skipped, Why: "The other user's token is the one the request already uses."}
	}
	got, sent, err := p.send(func(r *http.Request) { r.Header.Set("Authorization", value) })
	switch {
	case err != nil:
		return failed(err)
	case !got.ok():
		v, why := refused(got, "to the other user")
		return Cell{Verdict: v, Why: why}
	case empty(p.base.body):
		return Cell{Verdict: Skipped, Why: "The answer holds nothing that would tell one user from another."}
	case !sameAnswer(p.base.body, got.body):
		return Cell{Verdict: Held, Why: "The other user got a different answer."}
	}
	cell := Cell{Verdict: Open, Why: "The other user got the same answer. That is right only if it is meant for everyone."}
	cell.Finding = p.finding("another user reads the same answer", sent, got, map[string]string{"Authorization": strings.TrimSpace(scheme + " ‹other user›")})
	cell.Finding.Set = map[string]string{"Authorization": strings.TrimSpace(scheme + " {{secret." + p.opts.OtherName + "}}")}
	return cell
}

// empty is an answer with nothing in it: no body, or only empty lists and objects, as a search with no match gives.
func empty(body []byte) bool {
	var v any
	if json.Unmarshal(body, &v) != nil {
		return len(bytes.TrimSpace(body)) == 0
	}
	return hollow(v)
}

func hollow(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case []any:
		return len(t) == 0
	case map[string]any:
		for _, item := range t {
			if !hollow(item) {
				return false
			}
		}
		return true
	}
	return false
}

// changing are fields that differ between two answers that say the same.
var changing = regexp.MustCompile(`(?i)^(request|trace|correlation)[_-]?id$|^(timestamp|time|now|date|generated[_-]?at|served[_-]?at|nonce)$`) //nolint:gochecknoglobals // a compiled regexp, read only

func sameAnswer(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return string(a) == string(b)
	}
	return reflect.DeepEqual(steady(x), steady(y))
}

func steady(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, item := range t {
			if !changing.MatchString(k) {
				out[k] = steady(item)
			}
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = steady(item)
		}
		return out
	}
	return v
}

func (p probe) cors() Cell {
	got, sent, err := p.send(func(r *http.Request) { r.Header.Set("Origin", origin) })
	if err != nil {
		return failed(err)
	}
	allow := got.header.Get("Access-Control-Allow-Origin")
	credentials := strings.EqualFold(got.header.Get("Access-Control-Allow-Credentials"), "true")
	cell := Cell{Verdict: Held, Why: "Another website is not given leave to read the answer."}
	switch {
	case (allow == origin || allow == "null") && credentials:
		cell = Cell{Verdict: Open, Why: "Any website may read the answer with the user's cookies."}
	case allow == origin:
		cell = Cell{Verdict: Weak, Why: "It gives leave to whatever origin asks."}
	case allow == "*" && len(p.request.Header.Get("Authorization")) > 0:
		cell = Cell{Verdict: Weak, Why: "Any website may read the answer if it has a token."}
	}
	if cell.Verdict != Held {
		cell.Finding = p.finding("another website may read it", sent, got, nil)
		cell.Finding.Got = strings.TrimSpace(fmt.Sprintf("%d %s\naccess-control-allow-origin: %s\naccess-control-allow-credentials: %s", got.status, http.StatusText(got.status), allow, got.header.Get("Access-Control-Allow-Credentials")))
	}
	return cell
}

func (p probe) secure() bool { return p.request.URL.Scheme == "https" }

func (p probe) cookies() Cell {
	set := (&http.Response{Header: p.base.header}).Cookies()
	if len(set) == 0 {
		return Cell{Verdict: None, Why: "The answer sets no cookie."}
	}
	var missing []string
	for _, c := range set {
		var flags []string
		if !c.HttpOnly {
			flags = append(flags, "HttpOnly")
		}
		if p.secure() && !c.Secure {
			flags = append(flags, "Secure")
		}
		if c.SameSite == 0 {
			flags = append(flags, "SameSite")
		}
		if len(flags) > 0 {
			missing = append(missing, c.Name+" has no "+strings.Join(flags, ", "))
		}
	}
	if len(missing) == 0 {
		return Cell{Verdict: Held, Why: "The cookies it sets are flagged."}
	}
	why := strings.Join(missing, "; ") + "."
	f := p.again("a cookie is missing a flag")
	f.Sent, f.Got = p.requestText(p.request, nil), why
	return Cell{Verdict: Weak, Why: why, Finding: f}
}

var versioned = regexp.MustCompile(`/\d+(\.\d+)+`) //nolint:gochecknoglobals // a compiled regexp, read only

func (p probe) headers() Cell {
	h := p.base.header
	var missing []string
	if !strings.EqualFold(h.Get("X-Content-Type-Options"), "nosniff") {
		missing = append(missing, "no x-content-type-options: nosniff")
	}
	if p.secure() && h.Get("Strict-Transport-Security") == "" {
		missing = append(missing, "no strict-transport-security")
	}
	if strings.Contains(h.Get("Content-Type"), "html") && h.Get("Content-Security-Policy") == "" && h.Get("X-Frame-Options") == "" {
		missing = append(missing, "a page with no content-security-policy")
	}
	if v := h.Get("X-Powered-By"); v != "" {
		missing = append(missing, "x-powered-by says what runs it")
	}
	if versioned.MatchString(h.Get("Server")) {
		missing = append(missing, "server says its version")
	}
	if len(missing) == 0 {
		return Cell{Verdict: Held, Why: "The headers a browser relies on are there."}
	}
	why := strings.Join(missing, "; ") + "."
	f := p.again("security headers are missing or telling")
	f.Sent, f.Got = p.requestText(p.request, nil), why
	return Cell{Verdict: Weak, Why: why, Finding: f}
}

// trace is what an error that reaches the caller looks like: a stack of a language, or a database's complaint.
var trace = regexp.MustCompile(`Traceback \(most recent call last\)|\bgoroutine \d+ \[|\n\s+at [\w.$<>]+ ?\([^)\n]*:\d+(:\d+)?\)|\.java:\d+\)|Exception in thread |\bSQLSTATE\b|syntax error at or near|You have an error in your SQL syntax|ORA-\d{5}|sqlite3?\.\w*Error|Stack trace:`) //nolint:gochecknoglobals // a compiled regexp, read only

// leakedSecret is a secret in an answer that nobody should be given back.
var leakedSecret = regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----|"(password|passwd|password_?hash|client_secret|private_key)"\s*:\s*"[^"]{3,}"`) //nolint:gochecknoglobals // a compiled regexp, read only

func (p probe) leaks() Cell {
	if m := leakedSecret.FindString(string(p.base.body)); m != "" {
		name, _, _ := strings.Cut(m, ":")
		return Cell{Verdict: Open, Why: "The answer holds " + strings.Trim(name, `" `) + ".", Finding: p.finding("the answer gives a secret back", p.request, p.base, nil)}
	}
	if trace.Match(p.base.body) {
		return Cell{Verdict: Open, Why: "The answer holds a stack trace or a database error.", Finding: p.finding("the answer shows its insides", p.request, p.base, nil)}
	}
	if p.request.Method != http.MethodGet && p.request.Method != http.MethodHead {
		return Cell{Verdict: Held, Why: "Nothing in the answer looks like a secret or a stack trace."}
	}
	got, sent, err := p.send(func(r *http.Request) {
		if r.URL.RawQuery != "" {
			r.URL.RawQuery += "&"
		}
		r.URL.RawQuery += "flowi_probe=" + url.QueryEscape(`'"<\`)
		if q := r.URL.Query(); len(q) > 1 {
			for name, values := range q {
				if name != "flowi_probe" && !sensitive(name) {
					q[name] = []string{values[0] + `'"`}
				}
			}
			r.URL.RawQuery = q.Encode()
		}
	})
	switch {
	case err != nil:
		return failed(err)
	case trace.Match(got.body):
		return Cell{Verdict: Open, Why: "A quote in the query brought out a stack trace or a database error.", Finding: p.finding("an error shows its insides", sent, got, nil)}
	case got.status >= 500:
		return Cell{Verdict: Weak, Why: fmt.Sprintf("A quote in the query made it answer %d.", got.status), Finding: p.finding("a quote in the query breaks it", sent, got, nil)}
	}
	return Cell{Verdict: Held, Why: "No secret and no stack trace came back."}
}

// requestText is a request as shown: credentials masked, or said in the words of shown.
func (p probe) requestText(r *http.Request, shown map[string]string) string {
	address, _, _ := importers.RedactURL(r.URL.String(), "‹masked›")
	var out strings.Builder
	fmt.Fprintf(&out, "%s %s\n", r.Method, address)
	for _, name := range slices.Sorted(maps.Keys(r.Header)) {
		if name == "Accept-Encoding" || name == "User-Agent" {
			continue
		}
		for _, v := range r.Header[name] {
			if words, ok := shown[name]; ok {
				v = words
			} else if sensitive(name) {
				v = "‹masked›"
			}
			fmt.Fprintf(&out, "%s: %s\n", strings.ToLower(name), v)
		}
	}
	return strings.TrimRight(out.String(), "\n")
}

// answerText is the start of an answer, with anything that looks like a credential masked.
func (p probe) answerText(a answer) string {
	body, _ := importers.RedactText(string(a.body), "‹masked›")
	// The request's own credentials, should the answer repeat them.
	for name, values := range p.request.Header {
		if !sensitive(name) {
			continue
		}
		for _, v := range values {
			_, token, found := strings.Cut(v, " ")
			if !found {
				token = v
			}
			if len(token) >= 4 {
				body = strings.ReplaceAll(body, token, "‹masked›")
			}
		}
	}
	if p.opts.OtherToken != "" {
		body = strings.ReplaceAll(body, p.opts.OtherToken, "‹masked›")
	}
	if r := []rune(body); len(r) > shownMax {
		body = string(r[:shownMax]) + " …"
	}
	return strings.TrimRight(fmt.Sprintf("%d %s\n%s", a.status, http.StatusText(a.status), body), "\n")
}
