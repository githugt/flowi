// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// AuthPreview is what an authentication adds to a request, as an example to read: the lines it puts on the wire, with
// the values as the form holds them, and a sentence on what happens.
type AuthPreview struct {
	Lines []string // "X-Api-Key: {{secret.partner}}"; empty when the scheme adds no line (a client certificate)
	Note  string   // what else happens: a token is fetched, the request is sent twice; "" when nothing needs saying
}

var templateSpan = regexp.MustCompile(`\{\{.*?\}\}`)

// previewValue is a parameter as the preview shows it: empty is <name>, a {{template}} as written, and any text typed
// outside a template in a credential parameter is hidden, so the preview never shows a secret that was typed in.
func previewValue(name, value string, credential bool) string {
	value = strings.TrimSpace(value)
	switch {
	case value == "":
		return "<" + name + ">"
	case !credential:
		return value
	case !strings.Contains(value, "{{"):
		return "•••"
	}
	var out strings.Builder
	last := 0
	for _, m := range templateSpan.FindAllStringIndex(value, -1) {
		if m[0] > last {
			out.WriteString("•••")
		}
		out.WriteString(value[m[0]:m[1]])
		last = m[1]
	}
	if last < len(value) {
		out.WriteString("•••")
	}
	return out.String()
}

// PreviewAuth is the preview of an auth block. kind is what the Auth section calls it: "bearer", "basic" or "other"
// (value is then the header's value), or "scheme:<type>" (params are the scheme's parameters, by name). It is an
// example: a token, a signature or a time the engine only has at send time is shown as <…>. The defaults are the
// engine's own: an API key's empty "in" is the header, an OAuth 2.0 grant is client_credentials, and so on.
// Before: the Auth section had one sentence, written in the front end, that named the header and not what was in it.
func PreviewAuth(kind, value string, params map[string]string) AuthPreview {
	p := authParams{kind: kind, params: params}
	switch kind {
	case "bearer":
		return AuthPreview{Lines: []string{"Authorization: Bearer " + previewValue("token", value, true)}}
	case "basic":
		return AuthPreview{Lines: []string{"Authorization: Basic " + previewValue("base64 of user:password", value, true)}}
	case "other":
		return AuthPreview{Lines: []string{"Authorization: " + previewValue("value", value, true)}}
	}
	scheme, ok := strings.CutPrefix(kind, "scheme:")
	if !ok {
		return AuthPreview{}
	}
	return previewScheme(scheme, p)
}

// previewScheme previews a named auth scheme.
func previewScheme(scheme string, p authParams) AuthPreview {
	cred, plain, or := p.cred, p.plain, p.or
	switch scheme {
	case model.AuthAPIKey:
		return previewAPIKey(plain("name"), cred("value"), strings.ToLower(or("in", model.APIKeyDefaultLocation)))
	case model.AuthBasic:
		return AuthPreview{Lines: []string{"Authorization: Basic base64(" + plain("username") + ":" + cred("password") + ")"}}
	case model.AuthDigest:
		return AuthPreview{
			Lines: []string{fmt.Sprintf(`Authorization: Digest username="%s", realm=<from the server>, nonce=<from the server>, response=<hash>`, plain("username"))},
			Note:  "The request goes out once without it. When the server answers 401 with a Digest challenge, it is sent again with this header.",
		}
	case model.AuthOAuth2:
		return previewOAuth2(p)
	case model.AuthOAuth1:
		return AuthPreview{Lines: []string{fmt.Sprintf(`Authorization: OAuth oauth_consumer_key="%s", oauth_signature_method="%s", oauth_nonce=<random>, oauth_timestamp=<now>, oauth_signature=<signature>`,
			plain("consumer_key"), strings.ToUpper(or("signature_method", "HMAC-SHA1")))}}
	case model.AuthAWSSigV4:
		return previewAWS(p)
	case model.AuthJWT:
		return previewJWT(p)
	case model.AuthHawk:
		return AuthPreview{Lines: []string{fmt.Sprintf(`Authorization: Hawk id="%s", ts=<now>, nonce=<random>, mac=<signature>`, plain("id"))}}
	case model.AuthMutualTLS:
		return AuthPreview{Note: "No header is added. The client certificate is presented when Flowi connects."}
	case model.AuthNTLM:
		return AuthPreview{
			Lines: []string{"Authorization: NTLM <negotiate message>", "Authorization: NTLM <answer to the server's challenge>"},
			Note:  "The server and Flowi agree over several round trips on the same connection; the second line is the one that carries " + plain("username") + "'s proof.",
		}
	case model.AuthHTTPSig:
		label := or("label", "sig1")
		return AuthPreview{Lines: []string{
			fmt.Sprintf("Signature-Input: %s=(%s);created=<now>;keyid=\"%s\"", label, signatureComponents(or("components", "@method @authority @path")), plain("key_id")),
			fmt.Sprintf("Signature: %s=:<signature>:", label),
		}, Note: "Signs the parts of the request named in components, so it is made as the request is sent."}
	case model.AuthDPoP:
		lines := []string{"DPoP: <proof signed with " + strings.ToUpper(or("algorithm", "ES256")) + ", tied to this method and URL>"}
		if strings.TrimSpace(p.params["access_token"]) != "" {
			lines = append(lines, "Authorization: DPoP "+cred("access_token"))
		}
		return AuthPreview{Lines: lines}
	case model.AuthFlow:
		var lines []string
		if strings.TrimSpace(p.params["value"]) != "" || strings.TrimSpace(p.params["cookie"]) == "" {
			lines = append(lines, or("header", "Authorization")+": "+plain("value"))
		}
		if c := strings.TrimSpace(p.params["cookie"]); c != "" {
			lines = append(lines, "Cookie: "+c)
		}
		note := "The first send runs the flow " + plain("flow") + " and keeps what it returns; the next sends reuse it."
		if strings.TrimSpace(p.params["expires"]) != "" {
			note += " It is used for " + plain("expires") + ", then the flow runs again."
		}
		return AuthPreview{Lines: lines, Note: note + " When the server answers " + or("recover_on", "401") + " the flow runs again and the request is sent once more."}
	}
	return AuthPreview{}
}

func previewAPIKey(name, value, where string) AuthPreview {
	switch where {
	case "query":
		return AuthPreview{Lines: []string{"?" + name + "=" + value}, Note: "Added to the URL's query string. It shows in the URL, so a header is the safer place."}
	case "cookie":
		return AuthPreview{Lines: []string{"Cookie: " + name + "=" + value}}
	case "header":
		return AuthPreview{Lines: []string{name + ": " + value}}
	}
	return AuthPreview{Note: fmt.Sprintf("“in” must be %s: a send refuses %q.", strings.Join(model.APIKeyLocations(), ", "), where)}
}

// signatureComponents writes the space separated component names as the signature input lists them: "@method" "@path".
func signatureComponents(components string) string {
	parts := strings.Fields(components)
	for i, p := range parts {
		parts[i] = `"` + p + `"`
	}
	return strings.Join(parts, " ")
}

// secretParamsOf are the credential parameters of a "scheme:<type>" kind; none for the plain kinds.
func secretParamsOf(kind string) []string {
	scheme, _ := strings.CutPrefix(kind, "scheme:")
	return model.AuthSecretParams(scheme)
}

// authParams reads the fields of an auth setup for its preview.
type authParams struct {
	kind   string
	params map[string]string
}

// cred is the field as a credential: shown as a placeholder when it is secret.
func (p authParams) cred(name string) string {
	return previewValue(name, p.params[name], slices.Contains(secretParamsOf(p.kind), name))
}

func (p authParams) plain(name string) string { return previewValue(name, p.params[name], false) }

// or is the field trimmed, or def when it is empty.
func (p authParams) or(name, def string) string {
	if v := strings.TrimSpace(p.params[name]); v != "" {
		return v
	}
	return def
}

func previewOAuth2(p authParams) AuthPreview {
	grant := p.or("grant", "client_credentials")
	note := "Flowi gets a token with the " + grant + " grant"
	if u := strings.TrimSpace(p.params["token_url"]); u != "" {
		note += " from " + u
	}
	return AuthPreview{Lines: []string{"Authorization: " + p.or("prefix", "Bearer") + " <access token>"}, Note: note + ", keeps it until it runs out and renews it by itself."}
}

func previewAWS(p authParams) AuthPreview {
	lines := []string{
		fmt.Sprintf("Authorization: AWS4-HMAC-SHA256 Credential=%s/<date>/%s/%s/aws4_request, SignedHeaders=<headers>, Signature=<signature>", p.plain("access_key_id"), p.plain("region"), p.plain("service")),
		"X-Amz-Date: <now>",
		"X-Amz-Content-Sha256: <hash of the body>",
	}
	if strings.TrimSpace(p.params["session_token"]) != "" {
		lines = append(lines, "X-Amz-Security-Token: "+p.cred("session_token"))
	}
	return AuthPreview{Lines: lines, Note: "The signature covers the method, the URL, the signed headers and the body, so it is made as the request is sent."}
}

func previewJWT(p authParams) AuthPreview {
	header, prefix := p.or("header", "Authorization"), p.or("prefix", "Bearer")
	token := "<JWT signed with " + strings.ToUpper(p.or("algorithm", "HS256")) + ">"
	if strings.EqualFold(header, "Authorization") && prefix != "" {
		token = prefix + " " + token
	}
	return AuthPreview{Lines: []string{header + ": " + token}, Note: "A new token is signed for each send, with the claims and expiry set here."}
}
