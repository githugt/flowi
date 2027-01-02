// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/internal/sendscope"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/secprobe"
)

// A security check sends a saved request as it is, then changed copies of it, and reads what comes back.

// SecurityRequest is a request that can be checked.
type SecurityRequest struct {
	ID     model.ID
	Path   string
	Method string
	URL    string // as written
	Writes bool   // it changes data, so checking it does too
}

// SecurityOptions are what to check a request with.
type SecurityOptions struct {
	Collection model.ID
	Env        string
	Checks     []secprobe.Check
	// OtherSecret names the secret variable of Env that holds another user's token.
	OtherSecret string
	// Writes lets a request that changes data be checked.
	Writes bool
}

// SecurityResult is what the checks of one request found.
type SecurityResult struct {
	Cells []secprobe.Cell
	// Problem says why the request could not be checked, "" when it was.
	Problem string
}

// SecurityRequests lists the HTTP requests of a collection.
func (fa Sending) SecurityRequests(collection model.ID) []SecurityRequest {
	out := []SecurityRequest{}
	for _, c := range fa.w.Collections().List() {
		if c.Manifest.ID != collection {
			continue
		}
		for _, r := range c.Requests {
			v, ok := httpVersion(r)
			if !ok {
				continue
			}
			method := strings.ToUpper(v.Method)
			if method == "" {
				method = http.MethodGet
			}
			out = append(out, SecurityRequest{ID: r.ID, Path: r.Path, Method: method, URL: v.URL, Writes: writes(method)})
		}
	}
	return out
}

func httpVersion(r model.Request) (model.RequestVersion, bool) {
	if len(r.Versions) == 0 {
		return model.RequestVersion{}, false
	}
	v := r.Versions[len(r.Versions)-1]
	if i := slices.IndexFunc(r.Versions, func(x model.RequestVersion) bool { return x.Label == r.Default }); i >= 0 {
		v = r.Versions[i]
	}
	return v, v.Async == nil && v.GRPC == nil && v.Dataset == nil && v.File == nil
}

func writes(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return true
}

// CheckSecurity sends one request with its hooks and sign-in as a send would, then the changed copies. An environment
// marked protected is refused.
func (fa Sending) CheckSecurity(ctx context.Context, o SecurityOptions, request model.ID) (SecurityResult, error) {
	w := fa.w
	if err := w.refuseInReplay(o.Collection); err != nil {
		return SecurityResult{}, err
	}
	w.mu.RLock()
	c, ok := w.collection(o.Collection)
	w.mu.RUnlock()
	if !ok {
		return SecurityResult{}, errors.New("that collection is no longer open")
	}
	// The environment a send would use, so that a protected default is refused too.
	if o.Env == "" {
		v, _ := w.Settings().Resolved(Scope{Collection: c.Manifest.ID}).Get("defaults.environment")
		o.Env, _ = v.Value.(string)
	}
	if slices.ContainsFunc(c.Environments, func(e model.Environment) bool { return e.Name == o.Env && e.Protected }) {
		return SecurityResult{}, fmt.Errorf("the environment %s is protected: a security check does not run there", o.Env)
	}
	i := slices.IndexFunc(c.Requests, func(r model.Request) bool { return r.ID == request })
	if i < 0 {
		return SecurityResult{}, errors.New("that request is no longer there")
	}
	r := c.Requests[i]
	listed := fa.SecurityRequests(o.Collection)
	if j := slices.IndexFunc(listed, func(x SecurityRequest) bool { return x.ID == request }); j < 0 || listed[j].Writes && !o.Writes {
		return SecurityResult{}, fmt.Errorf("%s changes data, or is not an HTTP request: tick it to check it", r.Path)
	}
	options := secprobe.Options{Checks: o.Checks, OtherName: o.OtherSecret}
	kept, err := fa.Cookies(string(o.Collection))
	if err != nil {
		return SecurityResult{}, err
	}
	for _, cookie := range kept {
		options.KeptCookies = append(options.KeptCookies, cookie.Name)
	}
	if o.OtherSecret != "" && slices.Contains(o.Checks, secprobe.Other) {
		_, value, err := fa.signing(WebhookTarget{Collection: o.Collection, Env: o.Env, Address: "http://127.0.0.1/", Secret: o.OtherSecret})
		if err != nil {
			return SecurityResult{}, err
		}
		options.OtherToken = value
	}
	if err := w.sendable(c, o.Env, sendscope.OfSend(w.Collections().List(), c, r)); err != nil {
		return SecurityResult{}, err
	}
	if err := w.unlockFor(c, o.Env); err != nil {
		return SecurityResult{}, err
	}
	in, err := sendInput(c, r, SendOptions{Env: o.Env, Save: "none"})
	if err != nil {
		return SecurityResult{}, err
	}
	prober := secprobe.New(options)
	in.Wrap = prober.Wrap
	ro := w.asReplay(o.Collection, RunOptions{Env: o.Env})
	deps := w.confine(w.engineDeps(), ro, w.runEnviron(c, ro))
	deps.OnSend = nil // a check is not a send to remember
	send := engine.StartSend(ctx, deps, in)
	for range send.Events() {
	}
	res := send.Wait()
	cells, ran := prober.Cells()
	if ran {
		return SecurityResult{Cells: cells}, nil
	}
	return SecurityResult{Problem: whyNotSent(res, o.Env)}, nil
}

func whyNotSent(res engine.SendResult, env string) string {
	for _, d := range res.Diags {
		if d.Severity == diag.SeverityError {
			if d.Code == diag.CodeTemplateUndefined && d.Args["name"] != "" {
				where := ""
				if env != "" {
					where = " in " + env
				}
				return "Not checked: {{" + d.Args["name"] + "}} has no value" + where + ". Set it in the environment, then run again."
			}
			return diag.Text(d)
		}
	}
	if res.Record != nil && len(res.Record.Attempts) > 0 {
		if msg := res.Record.Attempts[len(res.Record.Attempts)-1].Error; msg != "" {
			return msg
		}
	}
	return "the request got no answer"
}

// KeepSecurityTest writes a finding as an untitled request in Scratch that expects to be refused: run it again once
// the API is fixed.
func (fa Sending) KeepSecurityTest(f secprobe.Finding) (RequestTarget, error) {
	if len(f.Remove) == 0 && len(f.Set) == 0 {
		return RequestTarget{}, errors.New("this finding has no test to keep: only a check that should be refused does")
	}
	if !utf8.ValidString(f.Body) || strings.Contains(f.URL+f.Body, "{{") {
		return RequestTarget{}, errors.New("this request cannot be kept: it is not text, or it holds {{")
	}
	v := model.RequestVersion{Method: f.Method, URL: f.URL, Expect: "401, 403, 404"}
	headers := maps.Clone(f.Header)
	if headers == nil {
		headers = http.Header{}
	}
	for _, name := range f.Remove {
		headers.Del(name)
	}
	for name, value := range f.Set {
		headers.Set(name, value)
	}
	for _, name := range slices.Sorted(maps.Keys(headers)) {
		for _, value := range headers[name] {
			v.Headers = append(v.Headers, model.KeyValue{Key: name, Value: value})
		}
	}
	if f.Body != "" {
		v.Body.Text = f.Body
	}
	return fa.w.Drafts().NewScratchRequestWith(v)
}
