// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// The "Why it failed" collection of the made-up workspace: requests that fail the way real ones do, so the card that says why can
// be looked at and its fixes tried. Each answers for the request as it stands (the edit the window stored), so a fix
// that changes the request changes the answer. Nothing is sent anywhere.

// whyFailed holds what the made-up servers remember between sends.
type whyFailed struct {
	mu        sync.Mutex
	limitedAt map[model.ID]time.Time // when each rate limit ends
}

// whyFailedCollection is the collection that holds them: a collection of its own, so the shop's tree stays as it was.
func whyFailedCollection() model.Collection {
	return model.Collection{
		Root:     "/why-failed",
		Manifest: model.Manifest{Meta: model.Meta{ID: "C-why", Name: "Why it failed", Description: "Requests that fail in the common ways, to look at the card that explains each."}, File: "/why-failed/flowi.yaml"},
		Requests: whyFailedRequests(),
	}
}

// whyFailedRequests are the requests of the collection.
func whyFailedRequests() []model.Request {
	hdr := func(kv ...string) []model.KeyValue {
		var out []model.KeyValue
		for i := 0; i+1 < len(kv); i += 2 {
			out = append(out, model.KeyValue{Key: kv[i], Value: kv[i+1]})
		}
		return out
	}
	build := func(id, name, method, url string, headers []model.KeyValue, body string, settings model.Settings) model.Request {
		v := model.RequestVersion{Label: "1", Method: method, URL: url, Headers: headers, Body: model.Body{JSON: body}, Settings: settings}
		path := "failures/" + strings.TrimPrefix(id, "R-why-")
		return model.Request{Meta: model.Meta{ID: model.ID(id), Name: name}, Path: path, File: "/why-failed/requests/" + path + ".req.yaml", Versions: []model.RequestVersion{v}}
	}
	order := "{\n  \"customer_id\": \"cus_1042\",\n  \"items\": [\n    { \"sku\": \"MUG-01\", \"qty\": 0 }\n  ]\n}"
	return []model.Request{
		build("R-why-422", "Order with a bad quantity", "POST", "https://staging.shop.example/orders", hdr("Content-Type", "application/json"), order, nil),
		build("R-why-401", "Orders with an old token", "GET", "https://staging.shop.example/orders", hdr("Authorization", "Bearer {{token}}", "Accept", "application/json"), "", nil),
		build("R-why-429", "Orders, too fast", "GET", "https://staging.shop.example/orders?limit=100", hdr("Accept", "application/json"), "", nil),
		build("R-why-415", "Order sent as plain text", "POST", "https://staging.shop.example/orders", hdr("Content-Type", "text/plain"), strings.Replace(order, `"qty": 0`, `"qty": 2`, 1), nil),
		build("R-why-tls", "Legacy host, old certificate", "GET", "https://legacy.shop.example/orders", hdr("Accept", "application/json"), "", nil),
		build("R-why-timeout", "Slow export", "POST", "https://staging.shop.example/reports/export", hdr("Content-Type", "application/json"), "{ \"range\": \"last_90_days\", \"format\": \"csv\" }", nil),
	}
}

func isWhyFailed(id model.ID) bool { return strings.HasPrefix(string(id), "R-why-") }

// editedVersion is the version the window would send: the stored edit, else the saved version.
func (b *Backend) editedVersion(t flowi.RequestTarget) model.RequestVersion {
	b.Mu.Lock()
	defer b.Mu.Unlock()
	for _, c := range b.Cols {
		for _, r := range c.Requests {
			if r.ID != t.Request {
				continue
			}
			if r.Edit != nil {
				return *r.Edit
			}
			return r.Versions[0]
		}
	}
	return model.RequestVersion{}
}

func headerOf(v model.RequestVersion, name string) string {
	for _, h := range v.Headers {
		if strings.EqualFold(h.Key, name) && !h.Disabled {
			return h.Value
		}
	}
	return ""
}

// whyFailedAnswer is what the made-up server says to the request as it stands.
func (b *Backend) whyFailedAnswer(t flowi.RequestTarget) (engine.Record, engine.Status, diag.List) {
	v := b.editedVersion(t)
	now := time.Now()
	sent := engine.SentRequest{Method: v.Method, URL: v.URL}
	for _, h := range v.Headers {
		if !h.Disabled {
			sent.Header = append(sent.Header, engine.Header{Name: h.Key, Value: h.Value})
		}
	}
	text := v.Body.JSON
	if text == "" {
		text = v.Body.Text
	}
	var parsed any
	if text != "" {
		sent.Body = &engine.Body{Text: text, Size: int64(len(text))}
		if json.Unmarshal([]byte(text), &parsed) == nil {
			sent.Body.JSON = parsed
		}
	}
	rec := engine.Record{RequestID: t.Request, Version: "1", At: now, Request: sent, Proto: "HTTP/2.0", Timings: engine.Timings{TTFB: 80 * time.Millisecond, Total: 120 * time.Millisecond}}
	respond := func(status int, body any, header ...engine.Header) {
		rec.Status, rec.Header = status, header
		rec.Body = engine.Body{JSON: body, ContentType: "application/json", Size: 64}
	}
	switch t.Request {
	case "R-why-422":
		b.answerValidation(&rec, parsed, respond)
	case "R-why-401":
		// The token the made-up login handed out an hour ago: the request carries it already resolved.
		rec.Request.Header = []engine.Header{{Name: "Authorization", Value: "Bearer " + oldToken(now)}}
		respond(401, map[string]any{"error": "invalid_token", "error_description": "The access token expired"},
			engine.Header{Name: "WWW-Authenticate", Value: `Bearer error="invalid_token", error_description="The access token expired"`})
	case "R-why-429":
		b.answerRateLimit(&rec, t.Request, now, respond)
	case "R-why-415":
		if headerOf(v, "Content-Type") != "application/json" {
			respond(415, map[string]any{"error": "unsupported_media_type", "message": "Content-Type must be application/json"})
		} else {
			respond(201, map[string]any{"id": "o-8852", "status": "pending"})
		}
	case "R-why-tls":
		err := "tls: failed to verify certificate: x509: certificate has expired or is not yet valid: current time " +
			now.UTC().Format(time.RFC3339) + " is after " + now.UTC().AddDate(0, 0, -3).Format("2006-01-02") + "T23:59:59Z"
		rec.Timings = engine.Timings{}
		rec.Attempts = []engine.AttemptRecord{{Error: err, Duration: 74 * time.Millisecond}}
		return rec, engine.StatusError, diag.List{diag.New(diag.CodeHTTPFailed, diag.Location{}, map[string]string{"detail": err})}
	case "R-why-timeout":
		return b.answerSlow(rec, v)
	}
	status := engine.StatusPassed
	if rec.Status >= 400 {
		status = engine.StatusFailed
	}
	return rec, status, nil
}

func (b *Backend) answerValidation(rec *engine.Record, body any, respond func(int, any, ...engine.Header)) {
	errs := []any{}
	if obj, ok := body.(map[string]any); ok {
		if items, ok := obj["items"].([]any); ok {
			for i, it := range items {
				row, _ := it.(map[string]any)
				if qty, ok := row["qty"].(float64); ok && qty < 1 {
					errs = append(errs, map[string]any{"field": fmt.Sprintf("items[%d].qty", i), "message": "must be at least 1"})
				}
			}
		}
		if obj["customer_id"] == "cus_9999" {
			errs = append(errs, map[string]any{"field": "customer_id", "message": "no such customer"})
		}
	}
	if len(errs) > 0 {
		respond(422, map[string]any{"error": "validation_failed", "errors": errs})
		return
	}
	respond(201, map[string]any{"id": "o-8851", "status": "pending", "total": 59.9})
}

// answerRateLimit says 429 with Retry-After: 6 the first time, and the same wait counted down after it, then 200.
func (b *Backend) answerRateLimit(rec *engine.Record, id model.ID, now time.Time, respond func(int, any, ...engine.Header)) {
	b.why.mu.Lock()
	defer b.why.mu.Unlock()
	if b.why.limitedAt == nil {
		b.why.limitedAt = map[model.ID]time.Time{}
	}
	end, limited := b.why.limitedAt[id]
	switch {
	case !limited:
		end = now.Add(6 * time.Second)
		b.why.limitedAt[id] = end
	case now.After(end):
		delete(b.why.limitedAt, id)
		respond(200, map[string]any{"orders": []any{map[string]any{"id": "o-8801"}, map[string]any{"id": "o-8843"}}, "count": 100})
		return
	}
	secs := max(int((end.Sub(now)+time.Second-1)/time.Second), 1)
	respond(429, map[string]any{"error": "rate_limited", "limit": "60/min"}, engine.Header{Name: "Retry-After", Value: strconv.Itoa(secs)})
	rec.Attempts = []engine.AttemptRecord{{Status: 429, Duration: 71 * time.Millisecond}}
}

// answerSlow never answers within 30 s unless the request's own timeout setting is longer, then takes 41 s.
func (b *Backend) answerSlow(rec engine.Record, v model.RequestVersion) (engine.Record, engine.Status, diag.List) {
	limit := 30 * time.Second
	if raw, ok := v.Settings["timeout"]; ok {
		if d, err := time.ParseDuration(fmt.Sprint(raw)); err == nil {
			limit = d
		}
	}
	if limit > 41*time.Second {
		rec.Status = 200
		rec.Body = engine.Body{JSON: map[string]any{"file": "export_90d.csv", "rows": 18422}, ContentType: "application/json", Size: 48}
		rec.Timings = engine.Timings{Total: 41 * time.Second}
		return rec, engine.StatusPassed, nil
	}
	rec.Timings = engine.Timings{}
	rec.Attempts = []engine.AttemptRecord{{Error: "timed out after " + limit.String(), Duration: limit}}
	return rec, engine.StatusError, diag.List{diag.New(diag.CodeHTTPTimeout, diag.Location{}, map[string]string{"timeout": limit.String()})}
}

// oldToken is an unsigned JWT whose exp is five minutes ago. It is not a credential.
func oldToken(now time.Time) string {
	enc := base64.RawURLEncoding.EncodeToString
	claims := fmt.Sprintf(`{"sub":"u_42","exp":%d}`, now.Add(-5*time.Minute).Unix())
	return enc([]byte(`{"alg":"none","typ":"JWT"}`)) + "." + enc([]byte(claims)) + ".unsigned"
}
