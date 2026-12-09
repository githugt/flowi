// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// A collection that is new, or was just imported, holds no variables: a request says GET /orders/ord_5001 with
// Authorization: Bearer abc, and nothing reads a name. The chain builder then had nothing to follow. This file finds
// those typed-in values (ids and bearer tokens), and writes a request again so it reads one by name while still
// sending the same thing by hand: ord_5001 becomes {{orderId ?? 'ord_5001'}}.
//
// Before: the builder showed one step, "Nothing to fill in", for a request that could only ever work against the one
// record someone had typed into it.

// Where a typed value is written.
const (
	spotPath    = "path"    // a part of the URL's path; index counts the parts
	spotQuery   = "query"   // a query parameter of the URL or of the query table; key is its name
	spotBearer  = "bearer"  // the Authorization header
	spotBody    = "body"    // a string field of a JSON body
	spotParam   = "param"   // a value of a database or data file query; index counts them
	spotChannel = "channel" // a part of a message's channel
	spotMessage = "message" // a string field of the JSON message a request sends
)

// typedValue is one value written into a request that another request could supply.
type typedValue struct {
	Name      string // what the value is read as
	Literal   string // what is written now
	Where     string // "url", "query customer_id", "body productId" …, as the links name places
	Thing     string // what it identifies ("order"), singular and lower-case
	Token     bool   // a bearer token: the flow's step overrides the header, so the request is never edited
	Converted bool   // already {{name ?? 'literal'}}: nothing to edit
	spot      string
	index     int
	key       string
}

// fallbackExpr matches a value already written to be read by name with the typed value as what it falls back to.
var fallbackExpr = regexp.MustCompile(`^\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\?\?\s*(?:'([^']*)'|"([^"]*)")\s*\}\}$`)

var (
	uuidLike     = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	ulidLike     = regexp.MustCompile(`^[0-7][0-9A-HJKMNP-TV-Z]{25}$`)
	digitsOnly   = regexp.MustCompile(`^[0-9]+$`)
	prefixedID   = regexp.MustCompile(`^[A-Za-z]{1,12}[_-][A-Za-z0-9]*[0-9][A-Za-z0-9_-]*$`)
	longHex      = regexp.MustCompile(`^[0-9a-f]{12,}$`)
	bearerHeader = regexp.MustCompile(`(?i)^\s*(bearer|token)\s+(\S.*?)\s*$`)
	// bodyField is a string field of a JSON text whose name says it holds an id. The text is read and written as text,
	// so a body with templates in it, comments or its own layout is left as the person wrote it.
	bodyField = regexp.MustCompile(`"([A-Za-z0-9]*(?:Id|ID|_id|-id))"(\s*:\s*)"((?:\{\{[^{}]*\}\}|[^"\\{}])*)"`)
	// queryColumn is "column = placeholder" in a query: $1, $2 or ?.
	queryColumn = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_.]*)\s*=\s*(\$[0-9]+|\?)`)
	fromTable   = regexp.MustCompile(`(?i)\bfrom\s+([A-Za-z_][A-Za-z0-9_.]*)`)
)

// looksLikeID says whether a value reads as the id of one record, not as a word of an address: a UUID, a ULID, a
// number, a prefixed key (ord_5001) or a long hex string.
func looksLikeID(s string) bool {
	return uuidLike.MatchString(s) || ulidLike.MatchString(s) || digitsOnly.MatchString(s) || prefixedID.MatchString(s) || longHex.MatchString(s)
}

// typedIn reads a value as written: a typed id, or one already converted. ok is false for anything else.
func typedIn(written string, isID bool) (name, literal string, converted, ok bool) {
	if m := fallbackExpr.FindStringSubmatch(written); m != nil {
		return m[1], m[2] + m[3], true, true
	}
	if written == "" || strings.Contains(written, "{{") || strings.ContainsAny(written, `'"\`) {
		return "", "", false, false
	}
	if isID && !looksLikeID(written) {
		return "", "", false, false
	}
	return "", written, false, true
}

// idName is the name a value that identifies thing is read as: "order" gives orderId, "line-item" gives lineItemId.
func idName(thing string) string { return camelName(thing) + "Id" }

// camelName joins the words of s as a template can read them: lower-case first word, capitals after.
func camelName(s string) string {
	words := nameWords(s)
	for i := 1; i < len(words); i++ {
		words[i] = strings.ToUpper(words[i][:1]) + words[i][1:]
	}
	return strings.Join(words, "")
}

// thingOfKey is what a field named like an id identifies: "productId", "product_id" and "ProductID" are "product".
func thingOfKey(key string) string {
	words := nameWords(key)
	if n := len(words); n > 1 && (words[n-1] == "id" || words[n-1] == "ids") {
		words = words[:n-1]
	} else if n == 1 {
		words[0] = strings.TrimSuffix(words[0], "id")
	}
	if len(words) == 0 {
		return ""
	}
	return stemWord(words[len(words)-1])
}

// endsInID says whether a parameter's name says it carries an id.
func endsInID(key string) bool {
	words := nameWords(key)
	return len(words) > 0 && words[len(words)-1] == "id"
}

// typedValuesOf lists the typed ids and tokens of a request's default version. taken says a name already has a value
// from an environment or the collection: reading a typed value under it would change what a send by hand does, so the
// new name gets a number.
func typedValuesOf(r model.Request, taken func(string) bool) []typedValue {
	if len(r.Versions) == 0 {
		return nil
	}
	v := r.Versions[pageDefaultVersion(r)]
	f := &typedFinder{taken: taken, used: map[string]string{}}
	switch {
	case v.Async != nil:
		f.channel(v.Async.Channel)
		if v.Async.Send != nil {
			f.body(v.Async.Send.Body.JSON, spotMessage)
		}
	case v.SQL() != nil:
		f.params(*v.SQL())
	case v.GRPC != nil: // a gRPC message is not read yet
	default:
		f.url(v.URL)
		for _, kv := range v.Query {
			f.query(kv.Key, kv.Value)
		}
		f.headers(v.Headers)
		f.body(v.Body.JSON, spotBody)
	}
	return f.found
}

type typedFinder struct {
	taken func(string) bool
	used  map[string]string // name → the literal it stands for, within one request
	found []typedValue
}

// add records a value. A value written already as {{name ?? 'x'}} keeps its name; a new one gets a name no environment
// variable has and no other literal of this request has.
func (f *typedFinder) add(t typedValue) {
	if !t.Converted && !t.Token {
		base := t.Name
		for n := 2; (f.taken != nil && f.taken(t.Name)) || (f.used[t.Name] != "" && f.used[t.Name] != t.Literal); n++ {
			t.Name = base + strconv.Itoa(n)
		}
	}
	f.used[t.Name] = t.Literal
	f.found = append(f.found, t)
}

// pathParts splits a URL into what comes before its query or fragment, by slashes, and the rest. A template counts as
// one part's content: a slash inside {{…}} does not split.
func pathParts(raw string) (parts []string, rest string) {
	depth, start := 0, 0
	for i := 0; i < len(raw); i++ {
		switch {
		case strings.HasPrefix(raw[i:], "{{"):
			depth++
			i++
		case strings.HasPrefix(raw[i:], "}}") && depth > 0:
			depth--
			i++
		case depth == 0 && raw[i] == '/':
			parts = append(parts, raw[start:i])
			start = i + 1
		case depth == 0 && (raw[i] == '?' || raw[i] == '#'):
			return append(parts, raw[start:i]), raw[i:]
		}
	}
	return append(parts, raw[start:]), ""
}

// firstPathPart is the index of the first part of a URL that is path, not scheme or host.
func firstPathPart(parts []string) int {
	switch {
	case len(parts) > 2 && strings.HasSuffix(parts[0], ":") && parts[1] == "":
		return 3 // https://host/…
	case len(parts) > 0 && parts[0] == "":
		return 1 // /orders/1
	}
	return 1 // {{env.base}}/orders/1, host/orders/1
}

func (f *typedFinder) url(raw string) {
	parts, rest := pathParts(raw)
	thing := ""
	for i := firstPathPart(parts); i < len(parts); i++ {
		name, literal, converted, ok := typedIn(parts[i], true)
		switch {
		case ok && (converted || thing != ""):
			t := typedValue{Name: name, Literal: literal, Where: "url", Thing: thing, Converted: converted, spot: spotPath, index: i}
			if converted {
				t.Thing = thingOfKey(name)
			} else {
				t.Name = idName(thing)
			}
			f.add(t)
		case ok: // a number or key with no word before it names nothing
		case !strings.Contains(parts[i], "{{") && !isVersionWord(strings.ToLower(parts[i])) && parts[i] != "":
			thing = singularWord(parts[i])
		}
	}
	query, _, _ := strings.Cut(strings.TrimPrefix(rest, "?"), "#")
	if !strings.HasPrefix(rest, "?") {
		return
	}
	for _, pair := range strings.Split(query, "&") {
		key, value, _ := strings.Cut(pair, "=")
		f.query(key, value)
	}
}

// singularWord is the singular of the last word of a path part: "orders" is "order", "line-items" is "line-item".
func singularWord(part string) string {
	words := nameWords(part)
	if len(words) == 0 {
		return ""
	}
	words[len(words)-1] = stemWord(words[len(words)-1])
	return strings.Join(words, "-")
}

func (f *typedFinder) query(key, value string) {
	if !endsInID(key) {
		return
	}
	name, literal, converted, ok := typedIn(value, true)
	if !ok {
		return
	}
	if !converted {
		name = camelName(key)
	}
	f.add(typedValue{Name: name, Literal: literal, Where: "query " + key, Thing: thingOfKey(key), Converted: converted, spot: spotQuery, key: key})
}

func (f *typedFinder) headers(headers []model.KeyValue) {
	for _, h := range headers {
		if !strings.EqualFold(h.Key, "Authorization") {
			continue
		}
		m := bearerHeader.FindStringSubmatch(h.Value)
		if m == nil || strings.Contains(m[2], "{{") {
			continue
		}
		f.add(typedValue{Name: "token", Literal: m[2], Where: "header " + h.Key, Token: true, spot: spotBearer, key: m[1]})
	}
}

func (f *typedFinder) body(text, spot string) {
	for i, m := range bodyField.FindAllStringSubmatch(text, -1) {
		name, literal, converted, ok := typedIn(m[3], true)
		if !ok {
			continue
		}
		if !converted {
			name = camelName(m[1])
		}
		f.add(typedValue{Name: name, Literal: literal, Where: spot + " " + m[1], Thing: thingOfKey(m[1]), Converted: converted, spot: spot, index: i, key: m[1]})
	}
}

// params reads the typed ids a query is given: "WHERE order_id = $1" with the value ord_5001.
func (f *typedFinder) params(q model.Dataset) {
	columns := map[int]string{}
	next := 0
	for _, m := range queryColumn.FindAllStringSubmatch(q.Query, -1) {
		n := next
		if m[2] == "?" {
			next++
		} else if at, err := strconv.Atoi(m[2][1:]); err == nil {
			n = at - 1
		}
		columns[n] = m[1][strings.LastIndex(m[1], ".")+1:]
	}
	table := ""
	if m := fromTable.FindStringSubmatch(q.Query); m != nil {
		table = singularWord(m[1][strings.LastIndex(m[1], ".")+1:])
	}
	for i, p := range q.Params {
		name, literal, converted, ok := typedIn(p, true)
		if !ok {
			continue
		}
		column := columns[i]
		thing := thingOfKey(column)
		if strings.EqualFold(column, "id") || column == "" {
			thing = table
		}
		if thing == "" {
			continue
		}
		if !converted {
			name = idName(thing)
			if column != "" && !strings.EqualFold(column, "id") {
				name = camelName(column)
			}
		}
		f.add(typedValue{Name: name, Literal: literal, Where: "param " + strconv.Itoa(i+1), Thing: thing, Converted: converted, spot: spotParam, index: i})
	}
}

// channel reads an id in a channel name: orders/ord_5001/events, orders.ord_5001.
func (f *typedFinder) channel(channel string) {
	sep := "/"
	if !strings.Contains(channel, "/") {
		sep = "."
		if strings.Contains(channel, ":") {
			sep = ":"
		}
	}
	parts, thing := strings.Split(channel, sep), ""
	for i, p := range parts {
		name, literal, converted, ok := typedIn(p, true)
		switch {
		case ok && (converted || thing != ""):
			if converted {
				thing = thingOfKey(name)
			} else {
				name = idName(thing)
			}
			f.add(typedValue{Name: name, Literal: literal, Where: "channel", Thing: thing, Converted: converted, spot: spotChannel, index: i, key: sep})
		case !ok && !strings.Contains(p, "{{") && !isVersionWord(strings.ToLower(p)) && p != "":
			thing = singularWord(p)
		}
	}
}

// fallbackFor writes a typed value so it is read by name and still sent as it was when nothing gives the name a value.
func fallbackFor(name, literal string) string { return "{{" + name + " ?? '" + literal + "'}}" }

// chainEditLine is one line of a request as it reads now and as it will read.
type chainEditLine struct {
	Before string
	After  string
}

// readByName writes the typed values of a version so each is read by name. It answers the new version and, for each
// change, the line as it was and as it will be. Tokens and values already converted are left alone.
func readByName(v model.RequestVersion, values []typedValue) (model.RequestVersion, []chainEditLine) {
	var lines []chainEditLine
	todo := slices.DeleteFunc(slices.Clone(values), func(t typedValue) bool { return t.Token || t.Converted })
	if len(todo) == 0 {
		return v, nil
	}
	changed := func(label, before, after string) {
		if before != after {
			lines = append(lines, chainEditLine{Before: label + before, After: label + after})
		}
	}
	if v.Async != nil {
		a := *v.Async
		before := a.Channel
		for _, t := range todo {
			if t.spot != spotChannel {
				continue
			}
			parts := strings.Split(a.Channel, t.key)
			if t.index < len(parts) && parts[t.index] == t.Literal {
				parts[t.index] = fallbackFor(t.Name, t.Literal)
				a.Channel = strings.Join(parts, t.key)
			}
		}
		changed("channel: ", before, a.Channel)
		if a.Send != nil {
			send := *a.Send
			send.Body.JSON = bodyByName(send.Body.JSON, todo, spotMessage, changed)
			a.Send = &send
		}
		v.Async = &a
		return v, lines
	}
	if v.Dataset != nil {
		d := *v.Dataset
		d.Params = paramsByName(d.Params, todo, changed)
		v.Dataset = &d
		return v, lines
	}
	if v.File != nil {
		file := *v.File
		file.Params = paramsByName(file.Params, todo, changed)
		v.File = &file
		return v, lines
	}
	before := v.URL
	v.URL = urlByName(v.URL, todo)
	changed("url: ", before, v.URL)
	v.Query = slices.Clone(v.Query)
	for i, kv := range v.Query {
		for _, t := range todo {
			if t.spot == spotQuery && t.key == kv.Key && kv.Value == t.Literal {
				v.Query[i].Value = fallbackFor(t.Name, t.Literal)
				changed("query "+kv.Key+": ", kv.Value, v.Query[i].Value)
			}
		}
	}
	v.Body.JSON = bodyByName(v.Body.JSON, todo, spotBody, changed)
	return v, lines
}

func urlByName(raw string, todo []typedValue) string {
	parts, rest := pathParts(raw)
	for _, t := range todo {
		if t.spot == spotPath && t.index < len(parts) && parts[t.index] == t.Literal {
			parts[t.index] = fallbackFor(t.Name, t.Literal)
		}
	}
	if after, ok := strings.CutPrefix(rest, "?"); ok {
		query, fragment, hasFragment := strings.Cut(after, "#")
		pairs := strings.Split(query, "&")
		for i, pair := range pairs {
			key, value, _ := strings.Cut(pair, "=")
			for _, t := range todo {
				if t.spot == spotQuery && t.key == key && value == t.Literal {
					pairs[i] = key + "=" + fallbackFor(t.Name, t.Literal)
				}
			}
		}
		rest = "?" + strings.Join(pairs, "&")
		if hasFragment {
			rest += "#" + fragment
		}
	}
	return strings.Join(parts, "/") + rest
}

func bodyByName(text string, todo []typedValue, spot string, changed func(label, before, after string)) string {
	n := -1
	return bodyField.ReplaceAllStringFunc(text, func(match string) string {
		n++
		m := bodyField.FindStringSubmatch(match)
		for _, t := range todo {
			if t.spot == spot && t.index == n && m[3] == t.Literal {
				after := `"` + m[1] + `"` + m[2] + `"` + fallbackFor(t.Name, t.Literal) + `"`
				changed("", match, after)
				return after
			}
		}
		return match
	})
}

func paramsByName(params []string, todo []typedValue, changed func(label, before, after string)) []string {
	out := slices.Clone(params)
	for _, t := range todo {
		if t.spot == spotParam && t.index < len(out) && out[t.index] == t.Literal {
			out[t.index] = fallbackFor(t.Name, t.Literal)
			changed("param "+strconv.Itoa(t.index+1)+": ", t.Literal, out[t.index])
		}
	}
	return out
}
