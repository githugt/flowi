// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"cmp"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"
)

// serverURL is the first absolute http or https address the document gives, with its variables filled with their
// defaults and without a user name or password; "" when it gives none.
func serverURL(root map[string]any) string {
	list, _ := root["servers"].([]any)
	for _, s := range list {
		m, _ := s.(map[string]any)
		raw, _ := m["url"].(string)
		vars, _ := m["variables"].(map[string]any)
		for name, v := range vars {
			vm, _ := v.(map[string]any)
			if def, ok := vm["default"].(string); ok {
				raw = strings.ReplaceAll(raw, "{"+name+"}", def)
			}
		}
		raw, _ = importers.StripUserinfo(raw)
		u, err := url.Parse(raw)
		if err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && !strings.ContainsAny(raw, "{}") {
			return strings.TrimRight(raw, "/")
		}
	}
	return ""
}

// scheme is a security scheme a request can be set up with: the named authentication and the secret it reads.
type scheme struct {
	auth   model.NamedAuth
	secret string
}

// schemes reads components.securitySchemes. The ones that cannot be set up are reported, once each.
func schemes(root map[string]any, res *resolver) (map[string]scheme, diag.List) {
	components, _ := root["components"].(map[string]any)
	declared, _ := components["securitySchemes"].(map[string]any)
	out := map[string]scheme{}
	var diags diag.List
	for _, name := range slices.Sorted(maps.Keys(declared)) {
		m, _ := res.resolve(declared[name]).(map[string]any)
		typ, _ := m["type"].(string)
		httpScheme, _ := m["scheme"].(string)
		in, _ := m["in"].(string)
		param, _ := m["name"].(string)
		var s scheme
		switch {
		case typ == "apiKey" && (in == "header" || in == "query") && param != "":
			s.secret = cmp.Or(importers.SecretName(strings.TrimPrefix(strings.ToLower(param), "x-")), "api_key")
			s.auth.Auth = apiKey(param, "{{secret."+s.secret+"}}", in)
		case typ == "http" && strings.EqualFold(httpScheme, "bearer"):
			s.secret = "token"
			s.auth.Auth = apiKey("Authorization", "Bearer {{secret.token}}", "header")
		case typ == "http" && strings.EqualFold(httpScheme, "basic"):
			s.secret = "password"
			s.auth.Auth = model.Auth{Type: model.AuthBasic, Params: []model.KeyValue{{Key: "username", Value: "{{env.username}}"}, {Key: "password", Value: "{{secret.password}}"}}}
		default:
			diags = append(diags, diag.New(diag.CodeImportUnmapped, diag.Location{}, map[string]string{
				"what": "the " + strings.TrimSpace(typ+" "+httpScheme) + " security scheme " + name, "how": "left out",
				"detail": "give the requests that need it an authentication of their own"}))
			continue
		}
		s.auth.Name = cmp.Or(importers.FileName(name), "auth")
		out[name] = s
	}
	return out, diags
}

func apiKey(name, value, in string) model.Auth {
	return model.Auth{Type: model.AuthAPIKey, Params: []model.KeyValue{{Key: "name", Value: name}, {Key: "value", Value: value}, {Key: "in", Value: in}}}
}

// schemeOf is the scheme an operation's requests use: the first requirement, of the operation or else of the document,
// that names one that can be set up. An empty list of requirements means none.
func schemeOf(root, op map[string]any, known map[string]scheme) (scheme, bool) {
	required, own := op["security"].([]any)
	if !own {
		required, _ = root["security"].([]any)
	}
	for _, r := range required {
		m, _ := r.(map[string]any)
		for _, name := range slices.Sorted(maps.Keys(m)) {
			if s, ok := known[name]; ok {
				return s, true
			}
		}
	}
	return scheme{}, false
}

// authorize gives each version the authentication its operation requires, and returns the ones that are used.
func authorize(root map[string]any, r model.Request, g []operation, known map[string]scheme, used map[string]scheme) {
	for i := range r.Versions {
		j := slices.IndexFunc(g, func(op operation) bool { return op.label == r.Versions[i].Label })
		if j < 0 {
			continue
		}
		if s, ok := schemeOf(root, g[j].op, known); ok {
			r.Versions[i].Auth = &model.Auth{Use: s.auth.Name}
			used[s.auth.Name] = s
		}
	}
}
