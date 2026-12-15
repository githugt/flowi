// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// AuthView is the Authorization header as the Auth section shows it.
type AuthView struct {
	Kind  string `json:"kind"` // none, bearer, basic or other; "scheme:<type>" when the version has an auth block; "use" when it uses a named authentication
	Value string `json:"value"`
	// Fields are the parameters of the auth block's scheme, in the order a form shows them.
	Fields []AuthFieldView `json:"fields"`
	// Schemes are the schemes an auth block can have.
	Schemes []Choice `json:"schemes"`
	// Use is the named authentication the version uses, when Kind is "use".
	Use string `json:"use"`
	// Named are the named authentications of the request's collection (id is the name, label says the scheme).
	Named []Choice `json:"named"`
	// UseMissing says the collection has no authentication called Use: the request cannot be sent until one is picked.
	UseMissing bool `json:"useMissing"`
	// Default is the collection's (or folder's) default authentication, when the version has no auth of its own: the
	// request is sent with it, so the tab says so. DefaultNote says in a sentence whether it is used and, when it is
	// not, why. Both are "" when no default applies.
	Default     string `json:"default"`
	DefaultNote string `json:"defaultNote"`
	// Preview is what the auth block adds to the request, as an example; empty for none or a named authentication.
	Preview AuthPreviewView `json:"preview"`
}

// AuthPreviewView is vm.AuthPreview for the window: the lines the authentication puts on the request, and a sentence.
type AuthPreviewView struct {
	Lines []string `json:"lines"`
	Note  string   `json:"note"`
}

// previewView is the preview of an auth block, whose parameters are fields.
func previewView(kind, value string, fields []AuthFieldView) AuthPreviewView {
	params := make(map[string]string, len(fields))
	for _, f := range fields {
		params[f.Name] = f.Value
	}
	p := vm.PreviewAuth(kind, value, params)
	return AuthPreviewView{Lines: nonNil(p.Lines), Note: p.Note}
}

// AuthFieldView is one parameter of an auth block's scheme.
type AuthFieldView struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Secret bool   `json:"secret"` // a credential: written as {{secret.name}}, not typed into the file
	Known  bool   `json:"known"`  // the scheme has this parameter (an unknown one is a typo)
	// The help the form shows with the parameter (vm.AuthFieldHelp); empty for one that has none.
	Label     string   `json:"label"`
	Help      string   `json:"help"`
	Options   []string `json:"options"`   // the allowed values, when they are a fixed list
	Default   string   `json:"default"`   // what the engine uses when it is left empty
	EmptyNote string   `json:"emptyNote"` // what an empty value means
	// Suggest is a {{secret.name}} to offer for a credential, made from the authentication's name; "" when none.
	Suggest string `json:"suggest"`
}

// authSchemeLabels names each scheme of an auth block as the forms show it.
func authSchemeLabels() map[string]string {
	return map[string]string{
		model.AuthAPIKey: "API key", model.AuthBasic: "Basic (user name and password)", model.AuthDigest: "Digest", model.AuthOAuth2: "OAuth 2.0", model.AuthOAuth1: "OAuth 1.0a",
		model.AuthAWSSigV4: "AWS Signature v4", model.AuthJWT: "JWT bearer", model.AuthHawk: "Hawk", model.AuthMutualTLS: "Client certificate (mTLS)", model.AuthNTLM: "Windows (NTLM)",
		model.AuthHTTPSig: "HTTP message signature (RFC 9421)", model.AuthDPoP: "DPoP proof (RFC 9449)", model.AuthFlow: "Flow (sign in by running a flow)",
	}
}

// authSchemeChoices lists the schemes a form offers: all of them, or only the allowed ones when allowed is not nil
// (a WebSocket or SSE request cannot use the ones that sign the request or answer a 401).
func authSchemeChoices(allowed []string) []Choice {
	labels := authSchemeLabels()
	out := make([]Choice, 0, len(labels))
	for _, t := range model.AuthTypes() {
		if allowed == nil || slices.Contains(allowed, t) {
			out = append(out, Choice{ID: "scheme:" + t, Label: labels[t]})
		}
	}
	return out
}

// allowedAuthTypes are the schemes the request can use when it is a connection (a message request or a GraphQL
// subscription), nil when it does not (HTTP and gRPC show every scheme).
func allowedAuthTypes(r *vm.Request) []string {
	allowed, limited := model.AuthTypeLimit(r.Current())
	if !limited {
		return nil
	}
	return allowed
}

// defaultAuthNote says what the default authentication called name means for r: that it is sent with it, that it is
// missing, or that r cannot use it and sends without.
func defaultAuthNote(r *vm.Request, named []vm.NamedAuth, name string) string {
	labels := authSchemeLabels()
	var found *vm.NamedAuth
	for i := range named {
		if named[i].Collection == r.Target().Collection && named[i].Name == name {
			found = &named[i]
		}
	}
	if found == nil {
		return fmt.Sprintf("The default authentication %q is not defined in this collection, so the request cannot be sent until it is added or this request has an authentication of its own.", name)
	}
	label := labels[found.Auth.Type]
	allowed, limited := model.AuthTypeLimit(r.Current())
	if limited && !slices.Contains(allowed, found.Auth.Type) {
		what := "GraphQL subscription"
		switch {
		case r.IsAsync():
			what = r.Async().Protocol + " request"
		case r.IsGRPC():
			what = "gRPC call"
		}
		if len(allowed) == 0 {
			return fmt.Sprintf("The default authentication %q (%s) is not used: a %s sets its credentials in its connection settings. The request is sent without it.", name, label, what)
		}
		names := make([]string, len(allowed))
		for i, t := range allowed {
			names[i] = labels[t]
		}
		return fmt.Sprintf("The default authentication %q (%s) is not used: a %s can use %s. The request is sent without it; give it an authentication of its own to sign in.", name, label, what, strings.Join(names, ", "))
	}
	return fmt.Sprintf("Sent with the default authentication %q (%s). Pick a type above to give this request its own.", name, label)
}

func authKinds() map[string]vm.AuthKind {
	return map[string]vm.AuthKind{"none": vm.AuthNone, "bearer": vm.AuthBearer, "basic": vm.AuthBasic, "other": vm.AuthOther}
}

// authViewOf is the Auth section of r; named are the named authentications
// of every mounted collection, of which the request's own are offered.
func authViewOf(r *vm.Request, named []vm.NamedAuth) AuthView {
	allowed := allowedAuthTypes(r)
	v := AuthView{Kind: "none", Fields: []AuthFieldView{}, Schemes: authSchemeChoices(allowed), Named: []Choice{}, Preview: AuthPreviewView{Lines: []string{}}}
	labels := authSchemeLabels()
	use := r.AuthUse()
	if r.Current().Auth == nil {
		if name := r.DefaultAuthName(); name != "" {
			v.Default, v.DefaultNote = name, defaultAuthNote(r, named, name)
		}
	}
	found := false
	for _, a := range named {
		if a.Collection != r.Target().Collection {
			continue
		}
		found = found || a.Name == use
		// Only the authentications the request can use are offered, and the one it uses already, so it can be seen and changed.
		if allowed == nil || slices.Contains(allowed, a.Auth.Type) || a.Name == use {
			v.Named = append(v.Named, Choice{ID: a.Name, Label: a.Name + " (" + labels[a.Auth.Type] + ")"})
		}
	}
	if use != "" {
		v.Kind, v.Use = "use", use
		v.UseMissing = !found
		return v
	}
	if scheme, params := r.AuthScheme(); scheme != "" {
		v.Kind, v.Fields = "scheme:"+scheme, authFields(scheme, params)
		v.Preview = previewView(v.Kind, "", v.Fields)
		return v
	}
	kind, value := r.Auth()
	for name, k := range authKinds() {
		if k == kind && kind != vm.AuthNone {
			v.Kind, v.Value = name, value
			v.Preview = previewView(name, value, nil)
		}
	}
	return v
}

// authFields lists a scheme's parameters with their values, then any other
// parameter the block has.
func authFields(scheme string, params []model.KeyValue) []AuthFieldView {
	secret := model.AuthSecretParams(scheme)
	out := []AuthFieldView{}
	have := map[string]string{}
	for _, kv := range params {
		have[kv.Key] = kv.Value
	}
	for _, name := range model.AuthParams(scheme) {
		h := vm.AuthFieldHelpOf(scheme, name)
		if h.Options == nil {
			h.Options = []string{}
		}
		out = append(out, AuthFieldView{Name: name, Value: have[name], Secret: slices.Contains(secret, name), Known: true,
			Label: h.Label, Help: h.Help, Options: h.Options, Default: h.Default, EmptyNote: h.EmptyNote})
		delete(have, name)
	}
	for _, kv := range params {
		if v, ok := have[kv.Key]; ok {
			out = append(out, AuthFieldView{Name: kv.Key, Value: v, Options: []string{}})
		}
	}
	return out
}

// SetMethod sets the HTTP verb: any method name is accepted, so QUERY and the ones nobody has registered work. A known
// method is stored in its registered spelling ("query" becomes QUERY); any other name is a case-sensitive token and is
// kept as typed, so one that could not go on the wire is refused here rather than at the first send.
// A WebDAV or CalDAV method also fills in the headers and example body it usually needs (vm.ApplyMethodPreset); what
// the request already has stays as it is.
func (s *RequestService) SetMethod(node, method string) error {
	method = strings.TrimSpace(method)
	if !model.ValidMethod(method) {
		return fmt.Errorf("%q is not a method name: use letters, digits and ! # $ %% & ' * + - . ^ _ ` | ~ only, no spaces", method)
	}
	if spelling, known := model.KnownMethod(method); known {
		method = spelling
	}
	s.with(node, func(o *openRequest) {
		o.req.Edit(func(v *model.RequestVersion) {
			v.Method = method
			vm.ApplyMethodPreset(v)
		})
	})
	return nil
}

// SetURL sets the URL; a query string typed into it moves to the query rows.
func (s *RequestService) SetURL(node, url string) {
	s.with(node, func(o *openRequest) {
		o.req.Edit(func(v *model.RequestVersion) { v.URL, v.Query = vm.SplitURL(url, v.Query) })
	})
}

// SetRows replaces the rows of a table: query, headers or variables.
func (s *RequestService) SetRows(node, table string, rows []model.KeyValue) error {
	var err error
	s.with(node, func(o *openRequest) {
		o.req.Edit(func(v *model.RequestVersion) {
			switch table {
			case "query":
				// The rows hold what the URL itself carried (vm.WithOwnQuery), so it leaves the URL.
				v.URL, _ = vm.OwnQuery(v.URL)
				v.Query = rows
			case "headers":
				if a := v.Async; a != nil && !vm.AsyncHeadersAreConnection(a.Protocol) {
					if a.Send == nil {
						a.Send = &model.AsyncSend{}
					}
					a.Send.Headers = rows // a message carries its own headers; only ws and sse have connection headers
					return
				}
				v.Headers = rows
			case "variables":
				v.Variables = rows
			default:
				err = fmt.Errorf("unknown table %q", table)
			}
		})
	})
	return err
}

// SetGraphQL changes one part of a GraphQL body: field is query, variables or operation.
func (s *RequestService) SetGraphQL(node, field, text string) {
	s.with(node, func(o *openRequest) { o.req.SetGraphQL(vm.GraphQLField(field), text) })
}

// SetGraphQLReceive sets what a subscription waits for; nil goes back to the default (the first event).
func (s *RequestService) SetGraphQLReceive(node string, receive *model.AsyncReceive) {
	s.with(node, func(o *openRequest) { o.req.SetGraphQLReceive(receive) })
}

// SetBodyKind chooses none, text, form, file or graphql.
func (s *RequestService) SetBodyKind(node, kind string) {
	s.with(node, func(o *openRequest) { o.req.SetBodyKind(vm.BodyKind(kind)) })
}

// SetBodyFormat chooses json, xml, yaml or raw for a text body.
func (s *RequestService) SetBodyFormat(node, format string) {
	s.with(node, func(o *openRequest) { o.req.SetBodyFormat(vm.BodyFormat(format)) })
}

// SetMultipart sends a form as multipart/form-data (on) or urlencoded (off).
func (s *RequestService) SetMultipart(node string, on bool) {
	s.with(node, func(o *openRequest) { o.req.SetMultipart(on) })
}

// SetBodyText sets the text of a text body, in the chosen format's field.
//
// The view that follows leaves the text out (BodyKept): the window sent it and holds it. Before: every keystroke sent
// the whole body to Go and the whole body back, about 3 to 4 MB of JSON for a 1 MB body.
func (s *RequestService) SetBodyText(node, text string) {
	s.with(node, func(o *openRequest) {
		json := o.req.BodyFormat() == vm.FormatJSON
		o.echoBody = "text"
		if json {
			o.echoBody = "json"
		}
		defer func() { o.echoBody = "" }()
		o.req.Edit(func(v *model.RequestVersion) {
			v.Body.JSON, v.Body.Text = "", ""
			if json {
				v.Body.JSON = text
			} else {
				v.Body.Text = text
			}
		})
	})
}

// SetJSONRPC changes the method or the id of the JSON-RPC call the JSON body holds.
func (s *RequestService) SetJSONRPC(node, field, value string) {
	s.with(node, func(o *openRequest) { o.req.SetJSONRPCField(field, value) })
}

// MakeJSONRPC turns the JSON body into a JSON-RPC call (an existing JSON body becomes its parameters).
func (s *RequestService) MakeJSONRPC(node string) {
	s.with(node, func(o *openRequest) { o.req.MakeJSONRPC() })
}

// SetParts replaces the parts of a multipart body.
func (s *RequestService) SetParts(node string, parts []MultipartPartView) {
	s.with(node, func(o *openRequest) {
		rows := make([]vm.MultipartPart, 0, len(parts))
		for _, p := range parts {
			rows = append(rows, vm.MultipartPart{Name: p.Name, File: p.File, Value: p.Value, ContentType: p.ContentType})
		}
		o.req.SetParts(rows)
	})
}

// SetFormRows sets the rows of a urlencoded form body.
func (s *RequestService) SetFormRows(node string, rows []model.KeyValue) {
	s.with(node, func(o *openRequest) { o.req.Edit(func(v *model.RequestVersion) { v.Body.Form = rows }) })
}

// SetBodyFile sets the file sent as the body.
func (s *RequestService) SetBodyFile(node, path string) {
	s.with(node, func(o *openRequest) { o.req.Edit(func(v *model.RequestVersion) { v.Body.File = path }) })
}

// SetAuth sets the Authorization header: kind is none, bearer, basic or other.
func (s *RequestService) SetAuth(node, kind, value string) {
	s.with(node, func(o *openRequest) { o.req.SetAuth(authKinds()[kind], value) })
}

// SetAuthScheme chooses the scheme of the version's auth block ("" removes the
// block): apikey, digest, oauth2, oauth1, aws_sigv4, jwt, hawk, mtls, ntlm, httpsig or dpop.
func (s *RequestService) SetAuthScheme(node, scheme string) {
	s.with(node, func(o *openRequest) { o.req.SetAuthScheme(scheme) })
}

// SetAuthUse makes the version use the named authentication `name` of its
// collection instead of an auth block of its own ("" removes the auth).
func (s *RequestService) SetAuthUse(node, name string) {
	s.with(node, func(o *openRequest) { o.req.SetAuthUse(name) })
}

// SetAuthParam sets one parameter of the auth block; "" removes it.
func (s *RequestService) SetAuthParam(node, name, value string) {
	s.with(node, func(o *openRequest) { o.req.SetAuthParam(name, value) })
}

// SetExtract replaces the values taken from the response.
func (s *RequestService) SetExtract(node string, rows []model.Extraction) {
	s.with(node, func(o *openRequest) { o.req.Edit(func(v *model.RequestVersion) { v.Extract = rows }) })
}

// SetOutcomes replaces the named ways the version can end, in order. An empty list (or nil) is the defaults,
// success and failure.
func (s *RequestService) SetOutcomes(node string, outcomes []model.Outcome) {
	s.with(node, func(o *openRequest) { o.req.Edit(func(v *model.RequestVersion) { v.Outcomes = outcomes }) })
}

// SetAssert replaces the assertions on the response.
func (s *RequestService) SetAssert(node string, lines []string) {
	s.with(node, func(o *openRequest) { o.req.Edit(func(v *model.RequestVersion) { v.Assert = lines }) })
}

// SetExpect sets the HTTP status the selected version is meant to answer with ("401", "400-499", "4xx", "200, 404";
// "" for none, which keeps the usual rule that a 2xx passes). It returns what is wrong with the text, "" when it
// was saved: a text that is not a status is not saved.
func (s *RequestService) SetExpect(node, expect string) string {
	expect = strings.TrimSpace(expect)
	if _, err := model.ParseExpect(expect); err != nil {
		return err.Error()
	}
	s.with(node, func(o *openRequest) { o.req.Edit(func(v *model.RequestVersion) { v.Expect = expect }) })
	return ""
}

// SetVersionDetails sets the title and the description (Markdown, the version's
// docs) of the selected version.
func (s *RequestService) SetVersionDetails(node, name, docs string) {
	s.with(node, func(o *openRequest) {
		o.req.Edit(func(v *model.RequestVersion) { v.Name, v.Docs = strings.TrimSpace(name), docs })
	})
}

// SetDocs sets the notes of the selected version.
func (s *RequestService) SetDocs(node, docs string) {
	s.with(node, func(o *openRequest) { o.req.Edit(func(v *model.RequestVersion) { v.Docs = docs }) })
}
