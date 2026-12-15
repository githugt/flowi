// SPDX-License-Identifier: Apache-2.0

package insomnia

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"
)

// request imports one request into folders.
func (im *importer) request(r map[string]any, folders []string) {
	name := str(r["name"])
	path := strings.Join(append(slices.Clone(folders), cmp.Or(importers.FileName(name), "request")), "/")
	rep := importers.Item{Name: path, Source: im.at()}
	if str(r["url"]) == "" {
		rep.Skip("the request has no URL")
		im.result.Items = append(im.result.Items, rep)
		return
	}
	path = im.taken.Unique(path)
	rep.Name = path
	t := &translator{Translator: importers.Translator{Item: &rep}}
	v := t.version(r)
	im.result.Requests = append(im.result.Requests, model.Request{Meta: model.Meta{Name: name}, Path: path, Versions: []model.RequestVersion{v}})
	reportScripts(&rep, r)
	im.result.Items = append(im.result.Items, rep)
}

func reportScripts(rep *importers.Item, r map[string]any) {
	for _, key := range []string{"preRequestScript", "afterResponseScript"} {
		if strings.TrimSpace(str(r[key])) != "" {
			rep.Unmapped("script "+key, "left out", "scripts are JavaScript; use hooks and extract or assert nodes instead")
		}
	}
}

type translator struct {
	importers.Translator
}

// templateRef is Insomnia's environment reference, {{ _.name }}.
var templateRef = regexp.MustCompile(`\{\{\s*_\.([A-Za-z0-9_]+)\s*\}\}`)

// tag is a Nunjucks tag ({% … %}) or one of Insomnia's response/faker
// helpers written as an expression; neither has a Flowi equivalent.
var tag = regexp.MustCompile(`\{%.*?%\}`)

// text translates Insomnia's references to Flowi's and reports what it cannot.
func (t *translator) text(s string) string {
	for _, m := range tag.FindAllString(s, -1) {
		t.Item.Unmapped("template tag "+m, "kept as text", "Insomnia's tags have no Flowi equivalent; use a generator or an extract")
	}
	return t.Text(templateRef.ReplaceAllString(s, "{{$1}}"))
}

func (t *translator) credential(where, name, value string) string {
	if importers.SensitiveHeader(name) && value != "" && !importers.HasVar(value) {
		return t.Item.Redact(where, name)
	}
	return t.text(value)
}

func (t *translator) version(r map[string]any) model.RequestVersion {
	v := model.RequestVersion{Label: "1", Method: strings.ToUpper(cmp.Or(str(r["method"]), "GET"))}
	raw, hadUserinfo := importers.StripUserinfo(str(r["url"]))
	if hadUserinfo {
		v.Headers = append(v.Headers, model.KeyValue{Key: "Authorization", Value: t.Item.Redact("credentials in the URL", "Authorization")})
	}
	base, inline, _ := strings.Cut(raw, "?")
	v.URL = t.text(base)
	for _, part := range strings.Split(inline, "&") {
		if k, val, _ := strings.Cut(part, "="); k != "" {
			v.Query = append(v.Query, model.KeyValue{Key: t.text(k), Value: t.credential("query parameter "+k, k, val)})
		}
	}
	for _, p := range list(r["parameters"]) {
		if !flag(p["disabled"]) && str(p["name"]) != "" {
			v.Query = append(v.Query, model.KeyValue{Key: t.text(str(p["name"])), Value: t.credential("query parameter "+str(p["name"]), str(p["name"]), str(p["value"]))})
		}
	}
	for _, h := range list(r["headers"]) {
		if !flag(h["disabled"]) && str(h["name"]) != "" {
			v.Headers = append(v.Headers, model.KeyValue{Key: str(h["name"]), Value: t.credential("header "+str(h["name"]), str(h["name"]), str(h["value"]))})
		}
	}
	t.auth(asMap(r["authentication"]), &v)
	v.Body = t.body(asMap(r["body"]), &v)
	t.ReportUnknown()
	return v
}

func (t *translator) body(b map[string]any, v *model.RequestVersion) model.Body {
	if b == nil {
		return model.Body{}
	}
	mime, text := str(b["mimeType"]), str(b["text"])
	switch {
	case mime == "application/x-www-form-urlencoded":
		return model.Body{Form: t.formFields(list(b["params"]))}
	case strings.HasPrefix(mime, "multipart/form-data"):
		return model.Body{Multipart: t.parts(list(b["params"]))}
	case mime == "application/octet-stream" || str(b["fileName"]) != "":
		if file := str(b["fileName"]); file != "" {
			t.Item.Unmapped("file body "+file, "kept with its path", "the path is on the machine that exported the collection")
			return model.Body{File: importers.Literal(file)}
		}
		return model.Body{}
	case text == "":
		return model.Body{}
	case mime == "application/graphql" && t.graphQL(text) != nil:
		return *t.graphQL(text)
	case mime == "application/json" || strings.HasSuffix(mime, "+json") || mime == "application/graphql":
		return model.Body{JSON: t.Item.RedactBodyText(t.text(text), "the request body")}
	}
	if mime != "" && !slices.ContainsFunc(v.Headers, func(h model.KeyValue) bool { return strings.EqualFold(h.Key, "Content-Type") }) {
		v.Headers = append(v.Headers, model.KeyValue{Key: "Content-Type", Value: mime})
	}
	return model.Body{Text: t.Item.RedactBodyText(t.text(text), "the request body")}
}

func (t *translator) formFields(params []map[string]any) []model.KeyValue {
	var out []model.KeyValue
	for _, p := range params {
		if !flag(p["disabled"]) && str(p["name"]) != "" {
			out = append(out, model.KeyValue{Key: t.text(str(p["name"])), Value: t.credential("form field "+str(p["name"]), str(p["name"]), str(p["value"]))})
		}
	}
	return out
}

func (t *translator) parts(params []map[string]any) []model.Field {
	var out []model.Field
	for _, p := range params {
		name := str(p["name"])
		if flag(p["disabled"]) || name == "" {
			continue
		}
		if str(p["type"]) == "file" {
			t.Item.Unmapped("file part "+name, "kept with its path", "the path is on the machine that exported the collection")
			out = append(out, model.Field{Key: name, Value: []model.Field{{Key: "file", Value: importers.Literal(str(p["fileName"]))}}})
			continue
		}
		out = append(out, model.Field{Key: name, Value: t.credential("form field "+name, name, str(p["value"]))})
	}
	return out
}

// auth maps Insomnia's authentication to a header or an auth block.
func (t *translator) auth(a map[string]any, v *model.RequestVersion) {
	if a == nil || flag(a["disabled"]) {
		return
	}
	switch typ := str(a["type"]); typ {
	case "", "none":
	case "bearer":
		t.SetBearer(v, t.unref(str(a["token"])))
	case "basic":
		t.SetBasic(v, t.unref(str(a["username"])), t.unref(str(a["password"])))
	case "apikey":
		t.SetAPIKey(v, str(a["key"]), t.unref(str(a["value"])), str(a["addTo"]) == "queryParams")
	case "oauth2":
		t.oauth2(a, v)
	case "digest", "hawk", "oauth1", "iam":
		t.SetAuthBlock(v, insomniaAuthRules()[typ], func(src string, plain bool) string {
			if plain {
				return str(a[src])
			}
			return t.unref(str(a[src]))
		})
	default:
		t.Item.Unmapped("auth type "+typ, "left out", "set the credentials up with headers or a pre-hook")
	}
}

// insomniaAuthRules are the auth types that become an auth block, with the Insomnia field each parameter comes from.
func insomniaAuthRules() map[string]importers.AuthRule {
	return map[string]importers.AuthRule{
		"digest": {Scheme: model.AuthDigest, Fields: []importers.AuthField{{Key: "username", Src: "username"}, {Key: "password", Src: "password"}}},
		"hawk": {Scheme: model.AuthHawk, Fields: []importers.AuthField{{Key: "id", Src: "id"}, {Key: "key", Src: "key"},
			{Key: "algorithm", Src: "algorithm", Plain: true, Algorithm: true}, {Key: "ext", Src: "ext", Plain: true}}},
		"oauth1": {Scheme: model.AuthOAuth1, Fields: []importers.AuthField{{Key: "consumer_key", Src: "consumerKey"}, {Key: "consumer_secret", Src: "consumerSecret"},
			{Key: "token", Src: "tokenKey"}, {Key: "token_secret", Src: "tokenSecret"}, {Key: "signature_method", Src: "signatureMethod", Plain: true},
			{Key: "realm", Src: "realm", Plain: true}, {Key: "verifier", Src: "verifier", Plain: true}, {Key: "callback", Src: "callback", Plain: true}}},
		"iam": {Scheme: model.AuthAWSSigV4, Fields: []importers.AuthField{{Key: "access_key_id", Src: "accessKeyId"}, {Key: "secret_access_key", Src: "secretAccessKey"},
			{Key: "session_token", Src: "sessionToken"}, {Key: "region", Src: "region", Plain: true}, {Key: "service", Src: "service", Plain: true}}},
	}
}

// unref turns {{ _.name }} into {{name}} before the helpers look for a
// variable reference (so a token that is a reference is not taken for a literal).
func (t *translator) unref(s string) string { return templateRef.ReplaceAllString(s, "{{$1}}") }

func (t *translator) oauth2(a map[string]any, v *model.RequestVersion) {
	grant := cmp.Or(str(a["grantType"]), "authorization_code")
	switch grant {
	case "client_credentials", "password":
		clientAuth := "basic"
		if flag(a["credentialsInBody"]) || str(a["credentialsInBody"]) == "true" {
			clientAuth = "body"
		}
		v.Auth = t.AuthBlock(model.AuthOAuth2, "grant", grant, "token_url", t.unref(str(a["accessTokenUrl"])), "client_id", t.unref(str(a["clientId"])),
			"client_secret", t.unref(str(a["clientSecret"])), "scope", str(a["scope"]), "audience", str(a["audience"]),
			"username", t.unref(str(a["username"])), "password", t.unref(str(a["password"])), "client_auth", clientAuth)
	case "authorization_code":
		pkce := "off"
		if flag(a["usePkce"]) {
			pkce = "on"
		}
		v.Auth = t.AuthBlock(model.AuthOAuth2, "grant", grant, "authorization_url", t.unref(str(a["authorizationUrl"])), "token_url", t.unref(str(a["accessTokenUrl"])),
			"client_id", t.unref(str(a["clientId"])), "client_secret", t.unref(str(a["clientSecret"])), "scope", str(a["scope"]), "pkce", pkce)
		if redirect := str(a["redirectUrl"]); redirect != "" {
			t.Item.Unmapped("OAuth 2.0 redirect address "+redirect, "not used", "Flowi redirects to http://127.0.0.1:<port>/callback; register that address with the provider and set redirect_port to its port")
		}
	default:
		t.Item.Unmapped("OAuth 2.0 grant "+grant, "left out", "Flowi has client credentials, password and authorization code; fetch the token another way and send it as a Bearer header")
	}
}

// graphQL reads an Insomnia GraphQL body, which is the JSON {"query", "variables", "operationName"}; nil when the
// text is not that, or its query holds {{ (a document is sent as written), so it stays a JSON body.
func (t *translator) graphQL(text string) *model.Body {
	var doc struct {
		Query         string          `json:"query"`
		Variables     json.RawMessage `json:"variables"`
		OperationName string          `json:"operationName"`
	}
	if json.Unmarshal([]byte(text), &doc) != nil || strings.TrimSpace(doc.Query) == "" {
		return nil
	}
	vars := string(doc.Variables)
	if vars == "null" {
		vars = ""
	}
	body, ok := importers.GraphQLBody(doc.Query, vars, doc.OperationName, t.text, func(s string) string { return t.Item.RedactBodyText(s, "the request body") })
	if !ok {
		return nil
	}
	return &body
}
