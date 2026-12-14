// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
)

// Why a request failed, in plain words. Diagnose reads one stored response (status, headers, body shape, the error
// kind of a send that got no answer) and the request as sent, and says what the evidence shows. It is rules, not a
// guess: a response nothing here recognises gets no diagnosis, and the window then shows it exactly as before.
//
// Every claim quotes its evidence. Where the cause is an inference (the body looks like JSON, the message says
// "expired"), the words say so ("looks like", "the server says").

// The kinds of diagnosis.
const (
	DiagAuth       = "auth"       // 401: the credentials were not accepted
	DiagValidation = "validation" // 400 or 422 with a list of rejected fields
	DiagRateLimit  = "rate-limit" // 429
	DiagMediaType  = "media-type" // 415
	DiagTLS        = "tls"        // the server's certificate is outside its dates
	DiagTimeout    = "timeout"    // no answer in time
	DiagRefused    = "refused"    // nothing listens at the address
	DiagDNS        = "dns"        // the host name does not resolve
)

// The kinds of fix. A fix is an offer: the window decides whether the machinery it needs is there.
const (
	FixSetHeader  = "set-header"       // Name and Value: put this header on the request
	FixSetTimeout = "set-timeout"      // Value: a duration for this request's timeout setting
	FixSetValue   = "set-value"        // on a field: Value replaces the number in the request body
	FixRetryAt    = "retry-at"         // send again when Diagnosis.RetryAt arrives
	FixRenewLogin = "fresh-credential" // get a new credential, then send again
)

// Diagnosis is what a failed response means, the evidence for it and what could be done.
type Diagnosis struct {
	Kind     string   `json:"kind"`
	Tone     string   `json:"tone"`  // bad or warn
	Title    string   `json:"title"` // one plain sentence
	Sub      string   `json:"sub"`   // what that means for the request
	Evidence []string `json:"evidence"`
	// Fields are the rejected fields of a validation failure, each with where it is.
	Fields []FieldError `json:"fields"`
	Fixes  []Fix        `json:"fixes"`
	// RetryAt (RFC 3339) is when a rate limit ends, for a 429 that said so; empty otherwise.
	RetryAt string `json:"retryAt,omitempty"`
	// Reason is the title and the evidence as plain lines, for a ticket.
	Reason []string `json:"reason"`
}

// FieldError is one thing the server rejected.
type FieldError struct {
	// Field is the name as the server wrote it ("items[0].qty").
	Field   string `json:"field"`
	Message string `json:"message"`
	// Where is the part of the request it is in: body, query, header, path or cookie.
	Where string `json:"where"`
	// Path is the field as keys and indexes of the body ("items", "0", "qty"); empty for the whole body or when the
	// server's name could not be read as a path.
	Path []string `json:"path"`
	Fix  *Fix     `json:"fix,omitempty"`
}

// Fix is one offer that changes the request or sends it again.
type Fix struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Note  string `json:"note,omitempty"` // why it is safe or what it is based on
	Name  string `json:"name,omitempty"`
	Value string `json:"value,omitempty"`
}

// maxAutoWait is the longest wait Flowi offers to sit through before sending again by itself.
const maxAutoWait = 5 * time.Minute

// Diagnose reads a failed response. diags are the send's problems (a timeout is told there by its code); nil when
// the response is not one it can explain. Only HTTP records are diagnosed.
func Diagnose(rec engine.Record, diags diag.List) *Diagnosis {
	if rec.Kind != "" {
		return nil
	}
	var d *Diagnosis
	switch rec.Status {
	case 0:
		d = diagnoseNoAnswer(rec, diags)
	case http.StatusUnauthorized:
		d = diagnoseAuth(rec)
	case http.StatusTooManyRequests:
		d = diagnoseRateLimit(rec)
	case http.StatusUnsupportedMediaType:
		d = diagnoseMediaType(rec)
	case http.StatusUnprocessableEntity, http.StatusBadRequest:
		d = diagnoseValidation(rec)
	}
	if d == nil {
		return nil
	}
	if d.Evidence == nil {
		d.Evidence = []string{}
	}
	if d.Fields == nil {
		d.Fields = []FieldError{}
	}
	if d.Fixes == nil {
		d.Fixes = []Fix{}
	}
	d.Reason = append([]string{d.Title}, d.Evidence...)
	return d
}

// --- no answer: a timeout, or a certificate outside its dates ---

func diagnoseNoAnswer(rec engine.Record, diags diag.List) *Diagnosis {
	err := lastError(rec)
	if limit, ok := timeoutOf(diags, err); ok {
		return diagnoseTimeout(rec, limit)
	}
	if d := diagnoseCertificate(rec, err); d != nil {
		return d
	}
	return diagnoseUnreachable(rec, err)
}

// connectionRefused and unknownHost are how Go (and Windows) word the two commonest first-run failures.
var (
	connectionRefused = regexp.MustCompile(`(?i)connection refused|actively refused it`)
	unknownHost       = regexp.MustCompile(`(?i)no such host|server misbehaving|name or service not known|temporary failure in name resolution|no address associated with hostname`)
)

// diagnoseUnreachable explains a send that never reached a server: nothing listens at the address, or the host name does
// not exist. Both point at the address, so the advice is to check the environment's base URL.
func diagnoseUnreachable(rec engine.Record, attemptErr string) *Diagnosis {
	host := hostOf(rec.Request.URL)
	switch {
	case connectionRefused.MatchString(attemptErr):
		return &Diagnosis{
			Kind: DiagRefused, Tone: "bad",
			Title: "Nothing is listening at " + hostPortOf(rec.Request.URL),
			Sub:   "The connection was refused, so the request never reached a server. The server may not be running, or the address or port is wrong.",
			Evidence: []string{
				"The connection to " + hostPortOf(rec.Request.URL) + " was refused.",
				"Check that the server is started, and that the environment's base URL (or this request's address) has the right host and port.",
			},
		}
	case unknownHost.MatchString(attemptErr):
		return &Diagnosis{
			Kind: DiagDNS, Tone: "bad",
			Title: "The host name " + host + " could not be found",
			Sub:   "The name does not resolve to an address, so the request never left this computer. The address may have a typo, or the network is down.",
			Evidence: []string{
				"Looking up " + host + " found no address.",
				"Check the spelling of the host in the environment's base URL (or this request's address), and that you are online.",
			},
		}
	}
	return nil
}

// hostPortOf is "host:port" of a URL, with the scheme's usual port when the address has none.
func hostPortOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return "the server"
	}
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	return net.JoinHostPort(u.Hostname(), port)
}

// plainError says a failure of the network or the disk as a sentence a person can act on, and false for any other
// error. The Go text ("listen tcp 127.0.0.1:8080: bind: address already in use") is never shown.
func plainError(err error) (string, bool) {
	if err == nil {
		return "", false
	}
	text := strings.ToLower(err.Error())
	var perr *fs.PathError
	var dns *net.DNSError
	switch {
	case addressInUse(err, text):
		return "That address is already in use by another program. Choose a different port, or stop the program that uses it.", true
	case errors.Is(err, syscall.ECONNREFUSED) || connectionRefused.MatchString(text):
		return "The connection was refused: nothing is listening there. Check that the server is running and that the address and port are right.", true
	case errors.As(err, &dns) && dns.IsNotFound, unknownHost.MatchString(text):
		return "The host name could not be found. Check the address for typos, and that you are online.", true
	case timedOutError(err, text):
		return "The server did not answer in time. It may be slow or not reachable.", true
	case permissionDenied(err, text):
		if errors.As(err, &perr) {
			return fmt.Sprintf("Permission was denied for %s. Check that you may use it.", perr.Path), true
		}
		return "Permission was denied. Check that you may use that file, folder or port.", true
	case fileMissing(err, text):
		if errors.As(err, &perr) {
			return fmt.Sprintf("%s was not found. Check the path.", perr.Path), true
		}
		return "That file or folder was not found. Check the path.", true
	}
	return "", false
}

func addressInUse(err error, text string) bool {
	return errors.Is(err, syscall.EADDRINUSE) || strings.Contains(text, "address already in use") || strings.Contains(text, "only one usage of each socket address")
}

func timedOutError(err error, text string) bool {
	var nerr net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &nerr) && nerr.Timeout()) || strings.Contains(text, "i/o timeout") || strings.Contains(text, "timed out")
}

func permissionDenied(err error, text string) bool {
	return errors.Is(err, fs.ErrPermission) || strings.Contains(text, "permission denied") || strings.Contains(text, "access is denied")
}

func fileMissing(err error, text string) bool {
	return errors.Is(err, fs.ErrNotExist) || strings.Contains(text, "no such file or directory") || strings.Contains(text, "cannot find the file")
}

// sentence starts a message with a capital letter and ends it with a full stop, for text a library wrote as a clause.
func sentence(msg string) string {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return msg
	}
	msg = strings.ToUpper(msg[:1]) + msg[1:]
	if !strings.HasSuffix(msg, ".") && !strings.HasSuffix(msg, "?") && !strings.HasSuffix(msg, "!") {
		msg += "."
	}
	return msg
}

func lastError(rec engine.Record) string {
	if len(rec.Attempts) == 0 {
		return ""
	}
	return rec.Attempts[len(rec.Attempts)-1].Error
}

var timedOut = regexp.MustCompile(`timed out after (\S+)`)

// timeoutOf is the limit a send ran into: told by the timeout's diagnostic code, else by the attempt's own error.
func timeoutOf(diags diag.List, attemptErr string) (time.Duration, bool) {
	for _, d := range diags {
		if d.Code == diag.CodeHTTPTimeout {
			if limit, err := time.ParseDuration(d.Args["timeout"]); err == nil {
				return limit, true
			}
		}
	}
	if m := timedOut.FindStringSubmatch(attemptErr); m != nil {
		if limit, err := time.ParseDuration(m[1]); err == nil {
			return limit, true
		}
	}
	return 0, false
}

func diagnoseTimeout(rec engine.Record, limit time.Duration) *Diagnosis {
	d := &Diagnosis{
		Kind: DiagTimeout, Tone: "bad",
		Title: "No answer within " + spanText(limit),
		Sub:   "Flowi stopped waiting. The server may be slow, busy or not reachable: this send cannot tell which.",
		Evidence: []string{
			"No response arrived in " + spanText(limit) + ", the longest Flowi waits for this request.",
		},
	}
	if n := len(rec.Attempts); n > 1 {
		d.Evidence = append(d.Evidence, fmt.Sprintf("Flowi tried %d times and none was answered.", n))
	}
	if more := raisedTimeout(limit); more != "" {
		d.Fixes = append(d.Fixes, Fix{
			Kind: FixSetTimeout, Value: more, Label: "Raise this request's timeout to " + spanText(mustDuration(more)),
			Note: "sets the timeout setting of this request only",
		})
	}
	return d
}

// timeoutSteps are the limits a raise goes to: the first one longer than the limit that failed.
func timeoutSteps() []time.Duration {
	return []time.Duration{time.Minute, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute}
}

func raisedTimeout(limit time.Duration) string {
	for _, s := range timeoutSteps() {
		if s > limit {
			return fmt.Sprintf("%ds", int(s.Seconds()))
		}
	}
	return ""
}

func mustDuration(s string) time.Duration {
	d, _ := time.ParseDuration(s) // only ever called with a value raisedTimeout wrote
	return d
}

var expiredCert = regexp.MustCompile(`certificate has expired or is not yet valid: current time (\S+) is (after|before) (\S+)`)

// diagnoseCertificate explains a TLS failure only when Go's own message says the certificate is outside its dates.
// Any other certificate problem (unknown authority, wrong name) is left to the message the window already shows.
func diagnoseCertificate(rec engine.Record, attemptErr string) *Diagnosis {
	m := expiredCert.FindStringSubmatch(attemptErr)
	if m == nil {
		return nil
	}
	now, errNow := time.Parse(time.RFC3339, m[1])
	edge, errEdge := time.Parse(time.RFC3339, m[3])
	host := hostOf(rec.Request.URL)
	d := &Diagnosis{Kind: DiagTLS, Tone: "bad", Sub: "The connection failed during the TLS handshake, before the request was sent, so the request itself is not the problem."}
	switch {
	case errNow == nil && errEdge == nil && m[2] == "after":
		d.Title = "The server's certificate has expired"
		d.Evidence = []string{fmt.Sprintf("%s presented a certificate that expired on %s, %s before this send.", host, edge.UTC().Format("2006-01-02"), spanText(now.Sub(edge)))}
	case errNow == nil && errEdge == nil:
		d.Title = "The server's certificate is not valid yet"
		d.Evidence = []string{fmt.Sprintf("%s presented a certificate that starts on %s, %s after this send.", host, edge.UTC().Format("2006-01-02"), spanText(edge.Sub(now)))}
	case m[2] == "after":
		d.Title = "The server's certificate has expired"
	default:
		d.Title = "The server's certificate is not valid yet"
	}
	d.Evidence = append(d.Evidence, "The TLS error says: "+strings.TrimPrefix(attemptErr, "tls: failed to verify certificate: "))
	if m[2] == "before" {
		d.Evidence = append(d.Evidence, "A certificate that is not valid yet can also mean this computer's clock is behind.")
	}
	return d
}

func hostOf(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	return "The server"
}

// --- 401 ---

var paramPair = regexp.MustCompile(`(\w+)="([^"]*)"`)

func diagnoseAuth(rec engine.Record) *Diagnosis {
	d := &Diagnosis{Kind: DiagAuth, Tone: "bad", Sub: "A 401 means the credentials were missing, wrong or out of date."}
	d.Evidence = append(d.Evidence, "The server answered 401 Unauthorized.")
	said, expiredSaid := "", false
	if www := headerValue(rec.Header, "WWW-Authenticate"); www != "" {
		params := map[string]string{}
		for _, p := range paramPair.FindAllStringSubmatch(www, -1) {
			params[strings.ToLower(p[1])] = p[2]
		}
		line := "WWW-Authenticate: " + clipText(www, 140)
		if e := params["error"]; e != "" {
			line = fmt.Sprintf("The server's WWW-Authenticate header says %q", e)
			if desc := params["error_description"]; desc != "" {
				line += fmt.Sprintf(": %q", desc)
				said = desc
			}
		}
		d.Evidence = append(d.Evidence, line+".")
		expiredSaid = strings.Contains(strings.ToLower(www), "expired")
	}
	if msg := serverMessage(rec.Body); msg != "" && msg != said {
		d.Evidence = append(d.Evidence, fmt.Sprintf("The response body says %q.", msg))
		expiredSaid = expiredSaid || strings.Contains(strings.ToLower(msg), "expired")
	}
	exp, hasExp := sentTokenExpiry(rec)
	switch {
	case hasExp && exp.Before(rec.At):
		d.Title = "Your token expired " + spanText(rec.At.Sub(exp)) + " before this was sent"
		d.Sub = "The request itself may be fine: the credential in it was out of date."
		d.Evidence = append(d.Evidence, fmt.Sprintf("The Authorization header carries a JWT whose exp claim is %s; this was sent at %s.", exp.Local().Format(time.TimeOnly), rec.At.Local().Format(time.TimeOnly)))
	case hasExp:
		d.Title = "The server did not accept the credentials"
		d.Evidence = append(d.Evidence, fmt.Sprintf("The JWT in the Authorization header is not expired by its own exp claim (%s), so the server refused it for another reason.", exp.Local().Format(time.TimeOnly)))
	case expiredSaid:
		d.Title = "The server says the token expired"
		d.Sub = "The request itself may be fine: the credential in it was out of date."
	default:
		d.Title = "The server did not accept the credentials"
	}
	if !hasExp && headerValue(rec.Request.Header, "Authorization") == "" {
		d.Evidence = append(d.Evidence, "No Authorization header was sent with this request.")
	}
	d.Fixes = []Fix{{Kind: FixRenewLogin, Label: "Get a fresh credential, then send again", Note: "only where the request takes its credential from a variable another request can set"}}
	return d
}

// sentTokenExpiry is the exp claim of a JWT in the request's Authorization header, when there is one that reads.
func sentTokenExpiry(rec engine.Record) (time.Time, bool) {
	auth := headerValue(rec.Request.Header, "Authorization")
	_, token, found := strings.Cut(auth, " ")
	if !found {
		return time.Time{}, false
	}
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return time.Time{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return time.Time{}, false
	}
	var claims struct {
		Exp json.Number `json:"exp"`
	}
	if json.Unmarshal(raw, &claims) != nil || claims.Exp == "" {
		return time.Time{}, false
	}
	secs, err := claims.Exp.Float64()
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(int64(secs), 0), true
}

// --- 429 ---

func diagnoseRateLimit(rec engine.Record) *Diagnosis {
	d := &Diagnosis{
		Kind: DiagRateLimit, Tone: "warn", Title: "You are sending too fast",
		Sub:      "Not a mistake in the request: the server is limiting how often it answers.",
		Evidence: []string{"The server answered 429 Too Many Requests."},
	}
	if n := len(rec.Attempts); n > 1 {
		d.Evidence = append(d.Evidence, fmt.Sprintf("Flowi already tried %d times.", n))
	}
	raw := headerValue(rec.Header, "Retry-After")
	wait, ok := retryAfter(raw, rec)
	if !ok {
		d.Evidence = append(d.Evidence, "The response has no usable Retry-After header, so Flowi cannot tell when to send again.")
		return d
	}
	// Whole seconds, rounded up: a time cut short by a fraction would send again just before the server is ready.
	at := rec.At.Add(wait + time.Second - 1).Truncate(time.Second)
	d.RetryAt = at.UTC().Format(time.RFC3339)
	d.Evidence = append(d.Evidence, fmt.Sprintf("Retry-After: %s means you can send again at %s.", raw, at.Local().Format(time.TimeOnly)))
	if wait > maxAutoWait {
		d.Evidence = append(d.Evidence, "That is more than "+spanText(maxAutoWait)+" away: too long to wait here.")
		return d
	}
	d.Fixes = []Fix{{Kind: FixRetryAt, Label: "Retry automatically", Note: "sends once, when the wait ends"}}
	return d
}

// retryAfter reads a Retry-After value: whole seconds, or an HTTP date. A date is measured from the server's own
// clock (its Date header) when it sent one, so a computer clock that is off does not move the wait.
func retryAfter(raw string, rec engine.Record) (time.Duration, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	if secs, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if secs < 0 || secs > 1<<31 {
			return 0, false
		}
		return time.Duration(secs) * time.Second, true
	}
	until, err := http.ParseTime(raw)
	if err != nil {
		return 0, false
	}
	now := rec.At
	if date, err := http.ParseTime(headerValue(rec.Header, "Date")); err == nil {
		now = date
	}
	return max(until.Sub(now), 0), true
}

// --- 415 ---

var mediaToken = regexp.MustCompile(`\b(?:application|text|multipart|image)/[a-z0-9][a-z0-9.+-]*`)

func diagnoseMediaType(rec engine.Record) *Diagnosis {
	sent := sentMediaType(rec)
	d := &Diagnosis{Kind: DiagMediaType, Tone: "bad", Evidence: []string{"The server answered 415 Unsupported Media Type."}}
	if sent == "" {
		d.Title = "The server does not accept this body as sent"
		d.Evidence = append(d.Evidence, "No Content-Type was sent with the body.")
	} else {
		d.Title = fmt.Sprintf("The server does not accept %q bodies", sent)
		d.Evidence = append(d.Evidence, "Content-Type sent: "+sent+".")
	}
	wanted, source := mediaTypesAsked(rec)
	switch {
	case len(wanted) == 1 && wanted[0] != sent:
		d.Sub = "The server names the type it wants."
		d.Evidence = append(d.Evidence, fmt.Sprintf("%s names %s.", source, wanted[0]))
		d.Fixes = []Fix{setContentType(wanted[0], "the type the server named")}
	case len(wanted) > 1:
		d.Sub = "The server lists the types it accepts: pick one that matches the body."
		d.Evidence = append(d.Evidence, fmt.Sprintf("%s lists %s.", source, strings.Join(wanted, ", ")))
	case sent != "" && !strings.Contains(sent, "json") && bodyIsJSON(rec.Request.Body):
		d.Sub = "Looks like the body is JSON but the header says otherwise."
		d.Evidence = append(d.Evidence, "The body sent parses as valid JSON.")
		d.Fixes = []Fix{setContentType("application/json", "the body parses as JSON; the server did not name a type")}
	default:
		d.Sub = "Check the Content-Type header against the body."
	}
	return d
}

func setContentType(value, note string) Fix {
	return Fix{Kind: FixSetHeader, Name: "Content-Type", Value: value, Label: "Set Content-Type to " + value, Note: note}
}

func sentMediaType(rec engine.Record) string {
	ct := headerValue(rec.Request.Header, "Content-Type")
	if ct == "" && rec.Request.Body != nil {
		ct = rec.Request.Body.ContentType
	}
	return mediaOf(ct)
}

func mediaOf(contentType string) string {
	if contentType == "" {
		return ""
	}
	m, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return strings.ToLower(strings.TrimSpace(contentType))
	}
	return m
}

// mediaTypesAsked are the types the server says it takes: Accept-Post or Accept-Patch (RFC 7694) first, else the
// media types its message names. source says which, for the evidence.
func mediaTypesAsked(rec engine.Record) (types []string, source string) {
	for _, name := range []string{"Accept-Post", "Accept-Patch"} {
		if v := headerValue(rec.Header, name); v != "" {
			for _, p := range strings.Split(v, ",") {
				if m := mediaOf(strings.TrimSpace(p)); m != "" && !slices.Contains(types, m) {
					types = append(types, m)
				}
			}
			return types, "The " + name + " header"
		}
	}
	text := rec.Body.Text
	if text == "" && rec.Body.Parsed() != nil {
		if raw, err := json.Marshal(rec.Body.Parsed()); err == nil {
			text = string(raw)
		}
	}
	for _, m := range mediaToken.FindAllString(strings.ToLower(text), -1) {
		if !slices.Contains(types, m) {
			types = append(types, m)
		}
	}
	return types, "The response body"
}

func bodyIsJSON(b *engine.Body) bool {
	if b == nil {
		return false
	}
	if b.Parsed() != nil {
		return true
	}
	t := strings.TrimSpace(b.Text)
	return (strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[")) && json.Valid([]byte(t))
}

// --- small helpers ---

func headerValue(hs []engine.Header, name string) string {
	for _, h := range hs {
		if strings.EqualFold(h.Name, name) {
			return h.Value
		}
	}
	return ""
}

func clipText(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// serverMessage is the one sentence a JSON error body gives (message, error_description, detail, title or error),
// when there is one and it is short enough to quote.
func serverMessage(b engine.Body) string {
	obj, ok := b.Parsed().(map[string]any)
	if !ok {
		return ""
	}
	for _, k := range []string{"message", "error_description", "detail", "title", "error"} {
		if s, ok := obj[k].(string); ok && strings.TrimSpace(s) != "" && len([]rune(s)) <= 160 {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// spanText is a length of time in the words of one unit: "30 seconds", "5 minutes", "3 days".
func spanText(d time.Duration) string {
	unit := func(n int, one string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %ss", n, one)
	}
	switch {
	case d < time.Minute:
		return unit(max(int(d.Round(time.Second).Seconds()), 0), "second")
	case d < time.Hour:
		return unit(int(d.Round(time.Minute).Minutes()), "minute")
	case d < 48*time.Hour:
		return unit(int(d.Round(time.Hour).Hours()), "hour")
	}
	return unit(int(d.Hours()/24), "day")
}
