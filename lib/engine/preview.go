// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
	"github.com/githugt/flowi/lib/transport/graphqlws"
	"github.com/githugt/flowi/lib/vault"
)

// PreviewPart is one multipart field of a previewed request.
type PreviewPart struct {
	Name, Value, File, ContentType string
}

// PreviewRequest is a request rendered but not sent. BodyKind is "" (no
// body), "text" (JSON or text; Body is its text), "form" (Body is the
// encoded form), "multipart" (Parts) or "file" (File).
type PreviewRequest struct {
	Method   string
	URL      string
	Headers  []Header
	BodyKind string
	Body     string
	File     string
	Parts    []PreviewPart
	// ConnectionParams is the payload a GraphQL subscription connects with (a JSON object), "" for any other request.
	ConnectionParams string
	// Added names the headers Flowi added by itself (http.default_headers and the User-Agent), which the request does
	// not name.
	Added []string
}

// Preview is a request rendered without sending: no hooks run. Masked
// shows values that read a secret as vault.Mask. Real holds the actual
// values and is set only when they were asked for.
type Preview struct {
	Masked PreviewRequest
	Real   *PreviewRequest
	Diags  diag.List
	// URL is an HTTP request's address with its query as pieces: the text and what each placeholder gave, in order, so a
	// screen can say where every part of it comes from. Pieces that read a secret hold vault.Mask, never the value.
	// A placeholder that cannot be worked out is a piece with no text and its Undefined or Err set (the Masked URL
	// keeps the whole template as written then). Empty for a request that is not HTTP.
	URL []template.Piece
	// auth is the request's auth block, rendered; PreviewSend adds what it can say without a network call.
	auth *model.Auth
}

// errPreviewLocked stops a preview from prompting for the vault: secrets
// stay unresolved (as written) unless exact values were asked for.
var errPreviewLocked = errors.New("previews do not unlock the vault")

// PreviewSend renders the request in in as a send would after its
// pre-hooks, without sending anything and without running hooks. Names
// that cannot be resolved (an unknown variable, an unknown generator, a
// secret while the vault is locked) stay as written rather than failing.
// Diags are problems that make the request unsendable, such as a body file
// outside the collection. includeSecrets reads the vault and the secret
// providers (either may prompt) and returns the real values in Real.
func PreviewSend(d Deps, in SendInput, includeSecrets bool) Preview {
	r := newRunState(d, in.Seed, nil)
	r.in, r.kind, r.env, r.prefer = in, "send", in.Env, in.PreferVersion
	if !includeSecrets {
		r.secrets.lockErr = errPreviewLocked
	}
	x, diags := r.prepare(sendCall(in))
	if diags.HasErrors() {
		return Preview{Diags: diags}
	}
	in2 := buildInput{
		version: x.version, scope: x.scope(false), empty: x.cfg.empty, label: x.c.request.Path,
		root: x.c.collection.Root, secretVars: x.env.secrets, envValues: x.env.values, missingSecret: x.r.secrets.isMissing(x.env.name),
		memo: x.memo, secret: x.r.secrets.derived, verbatim: true, pieces: true, defaults: x.r.defaultHeaders(x.cfg),
	}
	p := x.exchange().preview(in2, includeSecrets)
	x.previewAuth(&p, includeSecrets)
	return p
}

// previewHTTP is the preview of an HTTP request.
func previewHTTP(in buildInput, includeSecrets bool) Preview {
	b, diags := build(in)
	out := Preview{Masked: previewOf(in.version.Body, b, false), Diags: diags, auth: b.auth, URL: b.urlPieces}
	if includeSecrets {
		exact := previewOf(in.version.Body, b, true)
		out.Real = &exact
	}
	out.Masked.Added = addedHeaders(in)
	if out.Real != nil {
		out.Real.Added = out.Masked.Added
	}
	return out
}

func previewOf(body model.Body, b built, exact bool) PreviewRequest {
	p := PreviewRequest{Method: b.sent.Method, URL: b.sent.URL, Headers: b.sent.Header}
	if exact {
		p.URL, p.Headers = b.request.URL, realHeaders(b)
	}
	switch {
	case body.JSON != "" || body.Text != "" || (body.GraphQL != nil && b.bodyText != ""):
		p.BodyKind, p.Body = "text", maskedBody(b, exact)
	case len(body.Form) > 0:
		p.BodyKind, p.Body = "form", maskedBody(b, exact)
	case len(body.Multipart) > 0:
		p.BodyKind, p.Parts = "multipart", previewParts(b, exact)
	case body.File != "":
		p.BodyKind = "file"
		if b.sent.Body != nil {
			p.File = b.sent.Body.File
		}
	}
	return p
}

func maskedBody(b built, exact bool) string {
	if exact {
		return b.bodyText
	}
	if b.sent.Body == nil {
		return ""
	}
	return b.sent.Body.Text
}

func previewParts(b built, exact bool) []PreviewPart {
	out := make([]PreviewPart, len(b.parts))
	for i, p := range b.parts {
		out[i] = PreviewPart{Name: p.Name, Value: p.Value, File: p.File, ContentType: p.ContentType}
		if !exact && i < len(b.hiddenParts) && b.hiddenParts[i] {
			out[i].Value, out[i].File = maskIfSet(p.Value), maskIfSet(p.File)
		}
	}
	return out
}

func maskIfSet(s string) string {
	if s == "" {
		return ""
	}
	return vault.Mask
}

// realHeaders are the request's actual header values, in the order the
// masked form lists them.
func realHeaders(b built) []Header {
	seen := map[string]int{}
	out := make([]Header, 0, len(b.sent.Header))
	for _, h := range b.sent.Header {
		values := http.Header(b.request.Header).Values(h.Name)
		i := seen[h.Name]
		seen[h.Name]++
		if i < len(values) {
			out = append(out, Header{Name: h.Name, Value: values[i]})
		}
	}
	return out
}

// addedHeaders names the default headers the request does not name, which are the ones added to it.
func addedHeaders(in buildInput) []string {
	var out []string
	for _, d := range in.defaults {
		if !slices.ContainsFunc(in.version.Headers, func(kv model.KeyValue) bool {
			return !kv.Disabled && strings.EqualFold(kv.Key, d.Key)
		}) {
			out = append(out, d.Key)
		}
	}
	return out
}

// previewAsync renders an async version: the protocol stands in for the
// method, and the server and channel for the URL.
func previewAsync(in buildInput, includeSecrets bool) Preview {
	b, diags := buildAsync(in)
	return previewBuiltAsync(b, diags, includeSecrets)
}

// previewBuiltAsync is the preview of an operation already rendered.
func previewBuiltAsync(b builtAsync, diags diag.List, includeSecrets bool) Preview {
	masked := PreviewRequest{Method: b.sent.Method, URL: b.sent.URL, Headers: b.sent.Header}
	if b.sent.Body != nil {
		masked.BodyKind, masked.Body = "text", b.sent.Body.Text
	}
	masked.ConnectionParams = b.shownParams
	out := Preview{Masked: masked, Diags: diags, auth: b.auth}
	if includeSecrets {
		target := model.TargetURL(b.protocol, b.op.Server, b.op.Channel)
		if b.protocol == model.ProtocolGraphQLWS {
			target = b.op.Server
		}
		exact := PreviewRequest{Method: b.sent.Method, URL: target, Headers: b.sent.Header, ConnectionParams: b.op.Binding[graphqlws.ConnectionParams]}
		if b.op.Send != nil {
			exact.BodyKind, exact.Body = "text", string(b.op.Send.Body)
		}
		out.Real = &exact
	}
	return out
}
