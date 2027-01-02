// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/githugt/flowi/lib/diag"
)

const (
	maxDecodeInput = 1 << 20 // what can be pasted
	maxInflated    = 4 << 20 // a compressed value is cut here, so a small paste cannot fill the memory
	maxDecodeSteps = 5       // encodings inside encodings
)

// Decoded is what the Decoder page shows for one pasted value. Nothing of it is kept.
type Decoded struct {
	Chips []DecodedChip `json:"chips"`
	Note  string        `json:"note,omitempty"`
	Cards []DecodedCard `json:"cards"`
}

// DecodedChip is one thing said about the value: what it is, or how it stands.
type DecodedChip struct {
	Text string `json:"text"`
	Tone string `json:"tone"` // sky, red, green, amber or grey
	Icon string `json:"icon,omitempty"`
}

// DecodedCard is one thing read from the value. Copy is the text without the notes added for reading.
type DecodedCard struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	Copy  string `json:"copy"`
}

// DecodeExample is a value the page can read, offered to try.
type DecodeExample struct {
	Value  string `json:"value"`
	Detail string `json:"detail"`
}

// Decode works out what a pasted value is and undoes each encoding it finds.
func Decode(input string, now time.Time) Decoded {
	s := strings.TrimSpace(input)
	switch {
	case s == "":
		return Decoded{Chips: []DecodedChip{}, Cards: []DecodedCard{}}
	case len(s) > maxDecodeInput:
		return plainReading("Too large to read here", "The box reads up to 1 MB at a time.")
	}
	for _, read := range []func(string, time.Time) (Decoded, bool){readJWT, readFlowiCode, readStatus, readClock, readLayers} {
		if d, ok := read(s, now); ok {
			return d
		}
	}
	return plainReading("Not something it reads", "It reads times, Base64, URL encoding, hex, gzip, JSON, JWTs, Flowi codes and HTTP statuses.")
}

func plainReading(text, note string) Decoded {
	return Decoded{Chips: []DecodedChip{{Text: text, Tone: "grey"}}, Note: note, Cards: []DecodedCard{}}
}

func isChip(kind string) DecodedChip {
	return DecodedChip{Text: "This is " + kind, Tone: "sky", Icon: "check"}
}

func decodedCard(title, text string) DecodedCard {
	return DecodedCard{Title: title, Text: text, Copy: text}
}

// readJWT reads the two readable parts of a token; the signature is never checked here.
func readJWT(s string, now time.Time) (Decoded, bool) {
	token := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(s, "Bearer "), "bearer "))
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Decoded{}, false
	}
	header, okH := jwtPart(parts[0])
	claims, okC := jwtPart(parts[1])
	var head struct{ Alg, Typ string }
	if !okH || !okC || json.Unmarshal(header, &head) != nil || head.Alg == "" && head.Typ == "" {
		return Decoded{}, false
	}
	headerText, claimsText := prettyJSON(header), indentJSON(claims) // one claim a line, for the time notes
	d := Decoded{
		Chips: append([]DecodedChip{isChip("a JWT")}, jwtState(claims, head.Alg, now)...),
		Note:  "The signature is not checked.",
		Cards: []DecodedCard{decodedCard("Header", headerText), {Title: "Claims", Text: noteClaimTimes(claimsText), Copy: claimsText}},
	}
	return d, true
}

func jwtPart(p string) ([]byte, bool) {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(p, "="))
	return b, err == nil && len(b) > 0 && b[0] == '{' && json.Valid(b)
}

// jwtState says whether the token can still be used, as far as its own claims tell.
func jwtState(claims []byte, alg string, now time.Time) []DecodedChip {
	var c struct{ Exp, Nbf float64 }
	_ = json.Unmarshal(claims, &c) // a claim of another type is simply not a time
	out := []DecodedChip{}
	switch {
	case c.Exp > 0 && !time.Unix(int64(c.Exp), 0).After(now):
		out = append(out, DecodedChip{Text: "expired " + relative(time.Unix(int64(c.Exp), 0), now), Tone: "red", Icon: "clock"})
	case c.Nbf > 0 && time.Unix(int64(c.Nbf), 0).After(now):
		out = append(out, DecodedChip{Text: "not valid until " + relative(time.Unix(int64(c.Nbf), 0), now), Tone: "amber", Icon: "clock"})
	case c.Exp > 0:
		out = append(out, DecodedChip{Text: "expires " + relative(time.Unix(int64(c.Exp), 0), now), Tone: "green", Icon: "clock"})
	default:
		out = append(out, DecodedChip{Text: "never expires", Tone: "amber", Icon: "clock"})
	}
	if strings.EqualFold(alg, "none") {
		out = append(out, DecodedChip{Text: "not signed", Tone: "red", Icon: "alert"})
	}
	return out
}

var claimTime = regexp.MustCompile(`^  "(exp|iat|nbf|auth_time)": (\d{9,11}),?$`)

// noteClaimTimes writes the date behind each time claim at the end of its line.
func noteClaimTimes(text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		m := claimTime.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		sec, err := strconv.ParseInt(m[2], 10, 64)
		if err == nil {
			lines[i] = l + "   // " + time.Unix(sec, 0).UTC().Format("2006-01-02 15:04 MST")
		}
	}
	return strings.Join(lines, "\n")
}

var flowiCode = regexp.MustCompile(`(?i)^FLW-[A-Z]+-\d{3}$`)
var placeholder = regexp.MustCompile(`\{[a-z_]+\}`)

func readFlowiCode(s string, _ time.Time) (Decoded, bool) {
	if !flowiCode.MatchString(s) {
		return Decoded{}, false
	}
	code := diag.Code(strings.ToUpper(s))
	known := false
	for _, c := range diag.Codes() {
		known = known || c == code
	}
	if !known {
		return plainReading("No such Flowi code", string(code)+" is not a code of this version of Flowi."), true
	}
	message, hint := diag.English().Message(diag.Diagnostic{Code: code})
	severity := DecodedChip{Text: "error", Tone: "red"}
	if diag.DefaultSeverity(code) != diag.SeverityError {
		severity = DecodedChip{Text: "warning", Tone: "amber"}
	}
	d := Decoded{Chips: []DecodedChip{isChip("a Flowi code"), severity}, Cards: []DecodedCard{decodedCard("What it means", placeholder.ReplaceAllString(message, "…"))}}
	if hint != "" {
		d.Cards = append(d.Cards, decodedCard("What to do", placeholder.ReplaceAllString(hint, "…")))
	}
	return d, true
}

var threeDigits = regexp.MustCompile(`^[1-5]\d\d$`)

func readStatus(s string, _ time.Time) (Decoded, bool) {
	if !threeDigits.MatchString(s) {
		return Decoded{}, false
	}
	n, err := strconv.Atoi(s)
	name := http.StatusText(n)
	if err != nil || name == "" {
		return Decoded{}, false
	}
	class, tone := statusClass(n)
	text := s + " " + name
	if advice := statusAdvice(n); advice != "" {
		text += "\n" + advice
	}
	return Decoded{Chips: []DecodedChip{isChip("an HTTP status"), {Text: class, Tone: tone}}, Cards: []DecodedCard{decodedCard("What it means", text)}}, true
}

func statusClass(n int) (string, string) {
	switch n / 100 {
	case 1:
		return "informational", "grey"
	case 2:
		return "success", "green"
	case 3:
		return "redirect", "sky"
	case 4:
		return "the request was refused", "amber"
	default:
		return "the server failed", "red"
	}
}

// statusAdvice says what to look at for the statuses people meet most.
func statusAdvice(n int) string {
	switch n {
	case http.StatusBadRequest:
		return "Check the body and the parameters against the API's description."
	case http.StatusUnauthorized:
		return "No usable credential: check the token is sent and has not expired."
	case http.StatusForbidden:
		return "The credential is known but may not do this."
	case http.StatusNotFound:
		return "Check the address, and that the thing asked for exists in this environment."
	case http.StatusMethodNotAllowed:
		return "The address exists but not for this method; see the Allow header."
	case http.StatusConflict:
		return "The request clashes with the current state, for example it was done already."
	case http.StatusUnsupportedMediaType:
		return "Check the Content-Type header."
	case http.StatusUnprocessableEntity:
		return "The body was read but its values were refused; the response usually says which."
	case http.StatusTooManyRequests:
		return "Slow down; see the Retry-After header."
	case http.StatusInternalServerError:
		return "Look in the server's logs; the request may also be one it did not expect."
	case http.StatusBadGateway, http.StatusGatewayTimeout:
		return "A proxy could not reach the service behind it, or waited too long."
	case http.StatusServiceUnavailable:
		return "The service is down or overloaded; see Retry-After."
	}
	return ""
}

var digitsOnly = regexp.MustCompile(`^\d+$`)

// readClock reads an epoch number or a written date.
func readClock(s string, now time.Time) (Decoded, bool) {
	at, ok := parseClock(s)
	if !ok {
		return Decoded{}, false
	}
	utc := at.UTC()
	lines := []string{
		utc.Format("2006-01-02 15:04:05 MST"),
		at.In(now.Location()).Format("2006-01-02 15:04:05 -07:00") + "  (this computer)",
		"",
		"seconds       " + strconv.FormatInt(at.Unix(), 10),
		"milliseconds  " + strconv.FormatInt(at.UnixMilli(), 10),
		"RFC 3339      " + utc.Format(time.RFC3339Nano),
	}
	return Decoded{
		Chips: []DecodedChip{isChip("a time"), {Text: relative(at, now), Tone: "grey", Icon: "clock"}},
		Cards: []DecodedCard{{Title: "Time", Text: strings.Join(lines, "\n"), Copy: utc.Format(time.RFC3339Nano)}},
	}, true
}

func parseClock(s string) (time.Time, bool) {
	if digitsOnly.MatchString(s) {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return time.Time{}, false
		}
		switch len(s) {
		case 10:
			return time.Unix(n, 0), true
		case 13:
			return time.UnixMilli(n), true
		case 16:
			return time.UnixMicro(n), true
		case 19:
			return time.Unix(0, n), true
		}
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, http.TimeFormat, "2006-01-02 15:04:05", "2006-01-02"} {
		if at, err := time.Parse(layout, s); err == nil {
			return at, true
		}
	}
	return time.Time{}, false
}

// layer is one encoding that was undone: its name and what came out.
type layer struct {
	name string
	text string // "" when what came out is not text
	raw  []byte
}

// readLayers undoes encodings one after the other until none is left.
func readLayers(s string, now time.Time) (Decoded, bool) {
	var layers []layer
	text := s
	for range maxDecodeSteps {
		next := peel(text)
		if len(next) == 0 {
			break
		}
		layers = append(layers, next...)
		last := next[len(next)-1]
		if last.text == "" {
			break
		}
		text = strings.TrimSpace(last.text)
		if d, ok := readJWT(text, now); ok {
			d.Chips = append([]DecodedChip{chainChip(append(layers, layer{name: "JWT"}))}, d.Chips...)
			return d, true
		}
	}
	if len(layers) == 0 {
		return readPlainJSON(s)
	}
	return layersView(layers), true
}

func chainChip(layers []layer) DecodedChip {
	names := make([]string, len(layers))
	for i, l := range layers {
		names[i] = l.name
	}
	return DecodedChip{Text: strings.Join(names, " → "), Tone: "sky", Icon: "check"}
}

// layersView is a card for each step that gave text, the last one first to be read.
func layersView(layers []layer) Decoded {
	last := layers[len(layers)-1]
	var cards []DecodedCard
	for i, l := range layers {
		if l.text == "" {
			continue
		}
		title, text := "After "+l.name, l.text
		if json.Valid([]byte(strings.TrimSpace(text))) && looksStructured(text) {
			text = prettyJSON([]byte(strings.TrimSpace(text)))
		}
		if i == len(layers)-1 {
			title = "Decoded"
		}
		cards = append(cards, decodedCard(title, text))
	}
	if last.text != "" && json.Valid([]byte(strings.TrimSpace(last.text))) && looksStructured(last.text) {
		layers = append(layers, layer{name: "JSON"})
	}
	note := sizeText(len(last.raw))
	if last.text == "" {
		note = binaryNote(last.raw)
	}
	if cards == nil {
		cards = []DecodedCard{}
	}
	return Decoded{Chips: []DecodedChip{chainChip(layers)}, Note: note, Cards: cards}
}

func looksStructured(s string) bool {
	t := strings.TrimSpace(s)
	return strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[")
}

func readPlainJSON(s string) (Decoded, bool) {
	var quoted string
	if strings.HasPrefix(s, `"`) && json.Unmarshal([]byte(s), &quoted) == nil {
		d := Decoded{Chips: []DecodedChip{isChip("a JSON string")}, Cards: []DecodedCard{decodedCard("Decoded", quoted)}}
		if inner := strings.TrimSpace(quoted); looksStructured(inner) && json.Valid([]byte(inner)) {
			d.Cards = []DecodedCard{decodedCard("Decoded", prettyJSON([]byte(inner)))}
		}
		return d, true
	}
	if !looksStructured(s) || !json.Valid([]byte(s)) {
		return Decoded{}, false
	}
	return Decoded{Chips: []DecodedChip{isChip("JSON")}, Note: sizeText(len(s)), Cards: []DecodedCard{decodedCard("Formatted", prettyJSON([]byte(s)))}}, true
}

// peel undoes the outermost encoding of s; Base64 and hex may uncover a compressed value, which is a second step.
func peel(s string) []layer {
	if out, ok := unescapeURL(s); ok {
		return []layer{{name: "URL encoding", text: out, raw: []byte(out)}}
	}
	name, raw := "Hex", unhex(s)
	if raw == nil {
		name, raw = "Base64", unbase64(s)
	}
	if raw == nil {
		return nil
	}
	first := layer{name: name, text: asText(raw), raw: raw}
	if kind, out := inflate(raw); kind != "" {
		return []layer{first, {name: kind, text: asText(out), raw: out}}
	}
	// Any word of eight letters is valid Base64: bytes that are no text and no known file are not claimed to be it.
	if first.text == "" && fileKind(raw) == "" && (name != "Hex" || hashName(len(raw)) == "") {
		return nil
	}
	return []layer{first}
}

var escaped = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)

func unescapeURL(s string) (string, bool) {
	if !escaped.MatchString(s) || strings.ContainsAny(s, " \n\t") {
		return "", false
	}
	out, err := url.PathUnescape(s) // a "+" stays a "+": it means a space only in a form
	return out, err == nil && out != s && asText([]byte(out)) != ""
}

func unhex(s string) []byte {
	s = strings.TrimPrefix(s, "0x")
	if len(s) < 4 || len(s)%2 != 0 {
		return nil
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil
	}
	return b
}

func unbase64(s string) []byte {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, s)
	if len(s) < 8 && !strings.HasSuffix(s, "=") || len(s) < 4 {
		return nil
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil {
			return b
		}
	}
	return nil
}

// inflate unpacks gzip or zlib data, cut at maxInflated.
func inflate(raw []byte) (string, []byte) {
	var r io.ReadCloser
	var err error
	kind := ""
	switch {
	case len(raw) > 2 && raw[0] == 0x1f && raw[1] == 0x8b:
		kind = "gzip"
		r, err = gzip.NewReader(bytes.NewReader(raw))
	case len(raw) > 2 && raw[0] == 0x78 && (raw[1] == 0x01 || raw[1] == 0x9c || raw[1] == 0xda):
		kind = "zlib"
		r, err = zlib.NewReader(bytes.NewReader(raw))
	default:
		return "", nil
	}
	if err != nil {
		return "", nil
	}
	defer func() { _ = r.Close() }() // reading from memory: nothing to report
	out, err := io.ReadAll(io.LimitReader(r, maxInflated))
	if err != nil {
		return "", nil
	}
	return kind, out
}

// asText is b as text, or "" when it is not readable text.
func asText(b []byte) string {
	if len(b) == 0 || !utf8.Valid(b) {
		return ""
	}
	for _, r := range string(b) {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return ""
		}
	}
	return string(b)
}

func fileKind(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG")):
		return "a PNG image"
	case bytes.HasPrefix(b, []byte("\xff\xd8\xff")):
		return "a JPEG image"
	case bytes.HasPrefix(b, []byte("%PDF")):
		return "a PDF document"
	case bytes.HasPrefix(b, []byte("PK\x03\x04")):
		return "a zip archive"
	}
	return ""
}

func hashName(n int) string {
	switch n {
	case 16:
		return "an MD5 hash or a UUID"
	case 20:
		return "a SHA-1 hash"
	case 32:
		return "a SHA-256 hash"
	case 64:
		return "a SHA-512 hash"
	}
	return ""
}

func binaryNote(b []byte) string {
	note := sizeText(len(b)) + " of binary data"
	if k := fileKind(b); k != "" {
		return note + ": " + k
	}
	if h := hashName(len(b)); h != "" {
		return note + ", the length of " + h
	}
	return note
}

func sizeText(n int) string {
	switch {
	case n < 1024:
		return strconv.Itoa(n) + " bytes"
	case n < 1<<20:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

// prettyJSON indents valid JSON, keeping the order of its keys; a short flat object stays on one line.
func prettyJSON(b []byte) string {
	var compact bytes.Buffer
	if err := json.Compact(&compact, b); err == nil {
		if line, ok := flatLine(compact.String()); ok {
			return line
		}
	}
	return indentJSON(b)
}

// indentJSON writes valid JSON one key a line, in the order the keys came.
func indentJSON(b []byte) string {
	var compact, out bytes.Buffer
	if json.Compact(&compact, b) != nil || json.Indent(&out, compact.Bytes(), "", "  ") != nil {
		return string(b)
	}
	return out.String()
}

var flatPair = regexp.MustCompile(`^\{"[\w-]+":("[\w+./ -]*"|\d+)(,"[\w-]+":("[\w+./ -]*"|\d+))?\}$`)

func flatLine(s string) (string, bool) {
	if len(s) > 48 || !flatPair.MatchString(s) {
		return "", false
	}
	return "{ " + strings.NewReplacer(`":`, `": `, `,"`, `, "`).Replace(s[1:len(s)-1]) + " }", true
}

// relative says how far at is from now, in the largest unit that fits.
func relative(at, now time.Time) string {
	d := now.Sub(at)
	future := d < 0
	if future {
		d = -d
	}
	if d < 2*time.Second {
		return "now"
	}
	units := []struct {
		size time.Duration
		name string
	}{{365 * 24 * time.Hour, "year"}, {30 * 24 * time.Hour, "month"}, {24 * time.Hour, "day"}, {time.Hour, "hour"}, {time.Minute, "minute"}, {time.Second, "second"}}
	for _, u := range units {
		if n := int(d / u.size); n > 0 {
			text := fmt.Sprintf("%d %s", n, u.name)
			if n > 1 {
				text += "s"
			}
			if future {
				return "in " + text
			}
			return text + " ago"
		}
	}
	return "now"
}

// DecodeExamples are values to try, with what the page reads from each.
func DecodeExamples(now time.Time) []DecodeExample {
	then := now.Add(-3 * time.Hour).Truncate(time.Minute)
	body := `{"orders":[{"id":"A-1041","status":"paid","total":98.89},{"id":"A-1042","status":"new","total":12}]}`
	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	_, _ = w.Write([]byte(body)) // a buffer does not fail to be written
	_ = w.Close()
	return []DecodeExample{
		{strconv.FormatInt(then.Unix(), 10), "Time: " + then.UTC().Format("2006-01-02 15:04:05 MST") + ", " + relative(then, now)},
		{base64.StdEncoding.EncodeToString(packed.Bytes()), "Base64 → gzip → JSON, " + sizeText(len(body))},
		{"a%20b%26c", "URL encoding: a b&c"},
		{"FLW-RUN-027", "The endpoint is announced as going away"},
		{"429", "Too Many Requests: slow down; see Retry-After"},
		{"7b2261223a317d", `Hex → JSON: {"a":1}`},
	}
}
