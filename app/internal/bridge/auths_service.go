// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// NamedAuthView is an authentication a collection keeps under a name.
type NamedAuthView struct {
	Key            string          `json:"key"` // collection id and authentication id
	Collection     string          `json:"collection"`
	CollectionName string          `json:"collectionName"`
	Name           string          `json:"name"` // what a request writes to use it
	Description    string          `json:"description"`
	Scheme         string          `json:"scheme"` // "scheme:<type>", as the request editor's Auth section names it
	SchemeLabel    string          `json:"schemeLabel"`
	Fields         []AuthFieldView `json:"fields"` // the scheme's parameters with their values
	Uses           []string        `json:"uses"`   // the requests that use it
}

// AuthsView is the Authentications screen.
type AuthsView struct {
	Auths       []NamedAuthView `json:"auths"`
	Collections []Choice        `json:"collections"` // where a new one can go
	Schemes     []Choice        `json:"schemes"`
	// Forms are the empty fields of each scheme, by "scheme:<type>": what the
	// form shows when the scheme is changed.
	Forms map[string][]AuthFieldView `json:"forms"`
}

// AuthsService adds, edits and deletes the named authentications of the
// mounted collections.
type AuthsService struct {
	app *App
	mu  sync.Mutex
	// tested is the last test of each authentication this session, by key, kept only while what it tested is unchanged.
	tested map[string]testedAuth
}

type testedAuth struct {
	of    string // the block and environment that were tested
	trial engine.FlowAuthTrial
}

func testedOf(a model.Auth, env string) string { return fmt.Sprintf("%v in %s", a, env) }

func newAuthsService(a *App) *AuthsService {
	s := &AuthsService{app: a, tested: map[string]testedAuth{}}
	a.workspace.OnChange(func() { a.emit("auths", s.view()) })
	return s
}

// State is the named authentications of every mounted collection; they
// arrive again as the "auths" event when the workspace reloads.
func (s *AuthsService) State() AuthsView {
	var v AuthsView
	s.app.actor.Do(func() { v = s.view() })
	return v
}

// settle runs start on the actor and waits for the outcome it reports, as an error with a message for people.
// Before: the screen sent each of these and moved on at once, so a refusal came as a notice somewhere else and the form
// had already been closed or cleared.
func (s *AuthsService) settle(start func(done func(error))) error {
	w := s.app.watch()
	out := make(chan error, 1)
	s.app.actor.Do(func() {
		start(func(err error) {
			if err != nil {
				err = errors.New(vm.ErrorText(err))
			}
			out <- err
		})
	})
	return awaitErr(w, out)
}

var errNoAuthName = errors.New("give the authentication a name: requests use it by that name")

var errAuthGone = errors.New("that authentication is gone")

// TokenView is an OAuth token the app holds. It never carries the token.
type TokenView struct {
	ID      string `json:"id"`
	Label   string `json:"label"`   // what it is for: the grant, the token endpoint's host, the client id and the scope
	Status  string `json:"status"`  // "Signed in until 14:32", "Expired: renews by itself" or "Expired: sign in again"
	Expired bool   `json:"expired"` // for the colour
	Stored  bool   `json:"stored"`  // kept across restarts
	Expires string `json:"expires"` // RFC 3339
}

// Tokens lists the OAuth tokens the app holds: the sign-ins a person approved (kept in the vault) and the ones got
// since it opened. It reads the vault, so it runs off the actor and may wait for the passphrase.
func (s *AuthsService) Tokens() []TokenView {
	out := []TokenView{}
	for _, t := range s.app.backend.AuthTokens() {
		out = append(out, TokenView{ID: t.ID, Label: t.Label, Status: vm.TokenStatus(t), Expired: t.Expired, Stored: t.Stored, Expires: t.Expires.Format(time.RFC3339)})
	}
	return out
}

// ForgetToken drops a token, so the next send that needs it signs in again. A refusal comes back as the error.
func (s *AuthsService) ForgetToken(id string) error {
	if err := s.app.backend.ForgetAuthToken(id); err != nil {
		return errors.New(vm.ErrorText(err))
	}
	return nil
}

// Create adds an authentication called name to collection, with the scheme
// ("scheme:<type>") and no parameters yet. A refusal comes back as the error.
func (s *AuthsService) Create(collection, name, scheme string) error {
	return s.settle(func(done func(error)) {
		name = strings.TrimSpace(name)
		if name == "" {
			done(errNoAuthName)
			return
		}
		s.app.workspace.CreateNamedAuth(model.ID(collection), name, "", model.Auth{Type: schemeType(scheme)}, func() { done(nil) }, done)
	})
}

// FromRequest keeps the authentication of the open request (a scheme with its values) as a named authentication of
// the request's collection, and makes the request use it by name. The values are copied as they are: templates such
// as {{secret.name}} stay templates.
func (s *AuthsService) FromRequest(node, name string) {
	s.app.actor.Do(func() {
		name = strings.TrimSpace(name)
		o, ok := s.app.requests.reqs[node]
		switch {
		case !ok:
			return
		case name == "":
			s.fail(errNoAuthName)
			return
		}
		a := o.req.Current().Auth
		if a == nil || a.Use != "" || a.Type == "" {
			s.fail(fmt.Errorf("this request has no authentication scheme of its own to keep: pick a scheme in its Auth section first"))
			return
		}
		s.app.workspace.CreateNamedAuth(o.req.Target().Collection, name, "", *a, func() {
			o.req.SetAuthUse(name)
			s.app.emit("notice", Notice{Level: "info", Text: "Saved the authentication as " + name + "; this request now uses it."})
		}, s.fail)
	})
}

// Save writes the description, scheme and parameter values of an
// authentication; an empty value leaves the parameter out. A refusal comes back as the error.
func (s *AuthsService) Save(key, description, scheme string, values map[string]string) error {
	return s.settle(func(done func(error)) {
		a, ok := s.find(key)
		if !ok {
			done(errAuthGone)
			return
		}
		a.Description = description
		a.Auth = model.Auth{Type: schemeType(scheme), Params: vm.OrderedAuthParams(schemeType(scheme), values)}
		s.app.workspace.SaveNamedAuth(a, func() { done(nil) }, done)
	})
}

// AuthLiteralView is a credential typed as plain text, with the secret name to offer for it. It never carries the value.
type AuthLiteralView struct {
	Field     string `json:"field"`
	Suggested string `json:"suggested"`
}

// AuthMissingView is a {{secret.name}} the form reads that the environment has no value for.
type AuthMissingView struct {
	Field    string `json:"field"`
	Secret   string `json:"secret"`
	Declared bool   `json:"declared"` // the environment declares it; only the value is missing
}

// AuthReview is what a form holds that is worth a question before it is saved.
type AuthReview struct {
	// Literals are credentials typed in as text: saved as they are, they land in the collection's file.
	Literals []AuthLiteralView `json:"literals"`
	// Missing are the secrets the form reads that the environment does not hold. Empty when the vault could not be
	// read (the check is skipped, not failed) or when no environment is given.
	Missing []AuthMissingView `json:"missing"`
}

// Review looks at the values of a form before Save: which credentials are typed in as text, and which {{secret.name}}
// it reads that env has no value for. It changes nothing and does not return a value. Reading the vault may ask for
// its passphrase, so it runs off the actor.
func (s *AuthsService) Review(key, scheme string, values map[string]string, env string) AuthReview {
	out := AuthReview{Literals: []AuthLiteralView{}, Missing: []AuthMissingView{}}
	var a vm.NamedAuth
	var ok bool
	s.app.actor.Do(func() { a, ok = s.find(key) })
	if !ok {
		return out
	}
	for _, l := range vm.AuthLiterals(a.Name, schemeType(scheme), values) {
		out.Literals = append(out.Literals, AuthLiteralView{Field: l.Field, Suggested: l.Suggested})
	}
	if env == "" {
		return out
	}
	infos, err := s.app.backend.Secrets()
	if err != nil {
		return out
	}
	for _, m := range vm.MissingAuthSecrets(schemeType(scheme), values, env, infos) {
		out.Missing = append(out.Missing, AuthMissingView{Field: m.Field, Secret: m.Secret, Declared: m.Declared})
	}
	return out
}

// AuthStatusView is whether one authentication would work now.
type AuthStatusView struct {
	Key   string `json:"key"`
	State string `json:"state"` // ok, bad, warn or idle
	Text  string `json:"text"`
}

// Status says for each authentication whether it would work in the chosen environment, without sending anything (see
// vm.AuthStatus). It reads the vault, so it runs off the actor and may wait for the passphrase.
func (s *AuthsService) Status() []AuthStatusView {
	var auths []vm.NamedAuth
	var env string
	s.app.actor.Do(func() { auths, env = s.app.workspace.NamedAuths(), s.app.workspace.SelectedEnv() })
	out := []AuthStatusView{}
	if len(auths) == 0 {
		return out
	}
	infos, err := s.app.backend.Secrets()
	known := err == nil
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range auths {
		key, in := namedAuthKey(a), env
		if !known {
			in = "" // the vault could not be read: say nothing about secrets rather than that they are missing
		}
		var trial *engine.FlowAuthTrial
		if t, ok := s.tested[key]; ok && t.of == testedOf(a.Auth, env) {
			trial = &t.trial
		}
		state, text := vm.AuthStatus(a.Auth, in, infos, trial, now)
		out = append(out, AuthStatusView{Key: key, State: state, Text: text})
	}
	return out
}

// Preview is what the authentication in the form would add to a request, as an example: the lines with the values as
// typed (a credential typed as text is hidden), so it follows the form before Save. It changes nothing.
func (s *AuthsService) Preview(scheme string, values map[string]string) AuthPreviewView {
	p := vm.PreviewAuth("scheme:"+schemeType(scheme), "", values)
	return AuthPreviewView{Lines: nonNil(p.Lines), Note: p.Note}
}

// Rename gives an authentication another name. The requests that use it are changed to the new name.
func (s *AuthsService) Rename(key, name string) error {
	return s.settle(func(done func(error)) {
		a, ok := s.find(key)
		switch {
		case !ok:
			done(errAuthGone)
		case strings.TrimSpace(name) == "":
			done(errNoAuthName)
		default:
			s.app.workspace.RenameNamedAuth(a, name, func() { done(nil) }, done)
		}
	})
}

// Delete removes an authentication. Requests that use it keep naming it.
func (s *AuthsService) Delete(key string) error {
	return s.settle(func(done func(error)) {
		a, ok := s.find(key)
		if !ok {
			done(nil) // already gone: nothing to do
			return
		}
		s.app.workspace.DeleteNamedAuth(a, func() { done(nil) }, done)
	})
}

func (s *AuthsService) fail(err error) {
	s.app.emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)})
}

func (s *AuthsService) find(key string) (vm.NamedAuth, bool) {
	for _, a := range s.app.workspace.NamedAuths() {
		if namedAuthKey(a) == key {
			return a, true
		}
	}
	return vm.NamedAuth{}, false
}

func namedAuthKey(a vm.NamedAuth) string { return fmt.Sprintf("%s/%s", a.Collection, a.ID) }

// schemeType is the auth type of a scheme choice ("scheme:apikey" → "apikey").
func schemeType(scheme string) string { return strings.TrimPrefix(scheme, "scheme:") }

func (s *AuthsService) view() AuthsView {
	v := AuthsView{Auths: []NamedAuthView{}, Collections: []Choice{}, Schemes: authSchemeChoices(nil), Forms: map[string][]AuthFieldView{}}
	for _, c := range s.app.workspace.Collections() {
		v.Collections = append(v.Collections, Choice{ID: string(c.Manifest.ID), Label: c.Manifest.Name, Path: c.Manifest.Name})
	}
	for _, t := range model.AuthTypes() {
		v.Forms["scheme:"+t] = authFields(t, nil)
	}
	labels := authSchemeLabels()
	for _, a := range s.app.workspace.NamedAuths() {
		v.Auths = append(v.Auths, NamedAuthView{
			Key: namedAuthKey(a), Collection: string(a.Collection), CollectionName: a.CollectionName, Name: a.Name,
			Description: a.Description, Scheme: "scheme:" + a.Auth.Type, SchemeLabel: labels[a.Auth.Type],
			Fields: suggestSecrets(a.Name, withFlowChoices(authFields(a.Auth.Type, a.Auth.Params), a.Auth.Type, flowPaths(s.app.workspace.Collections(), a.Collection))), Uses: nonNil(a.Uses),
		})
	}
	return v
}

// suggestSecrets gives each credential field the {{secret.name}} the form offers for it, made from the authentication's
// name: a name taken from the field alone ({{secret.value}}) would collide across authentications.
func suggestSecrets(authName string, fields []AuthFieldView) []AuthFieldView {
	for i, f := range fields {
		if f.Secret {
			fields[i].Suggest = "{{secret." + vm.SuggestSecretName(authName, f.Name) + "}}"
		}
	}
	return fields
}

// flowPaths are the flows of the collection, by path: what a flow authentication can run.
func flowPaths(collections []model.Collection, id model.ID) []string {
	out := []string{}
	for _, c := range collections {
		if c.Manifest.ID != id {
			continue
		}
		for _, f := range c.Flows {
			out = append(out, f.Path)
		}
	}
	return out
}

// withFlowChoices tells the fields that name a flow which flows the collection has, in their help, so a path is not typed
// from memory. Other schemes' fields are returned as they are.
func withFlowChoices(fields []AuthFieldView, scheme string, flows []string) []AuthFieldView {
	if scheme != model.AuthFlow {
		return fields
	}
	has := "The collection has no flows yet: make one that signs in (a request step, and the values to hand back as its outputs)."
	if len(flows) > 0 {
		has = "Flows of this collection: " + strings.Join(flows, ", ") + "."
	}
	for i, f := range fields {
		if f.Name == "flow" || f.Name == "refresh" {
			fields[i].Help += " " + has
		}
	}
	return fields
}

// FlowTrialItemView is one thing a flow authentication would put on a request.
type FlowTrialItemView struct {
	Where string `json:"where"` // header, cookie or query
	Name  string `json:"name"`
	Value string `json:"value"` // masked
}

// FlowTrialView is what trying a flow authentication found.
type FlowTrialView struct {
	OK      bool                `json:"ok"`
	Proof   string              `json:"proof"` // what an OK trial showed: engine.ProofSignedIn, ProofBuilt or ProofSendOnly
	Items   []FlowTrialItemView `json:"items"`
	Expires string              `json:"expires"` // RFC 3339; "" when it is used until the server refuses it
	Detail  string              `json:"detail"`  // what happened, in a sentence
	TookMs  int64               `json:"tookMs"`
}

// tryTimeout bounds a trial: a sign-in that waits longer than this is not going to finish.
const tryTimeout = 2 * time.Minute

// Try tests the saved authentication key in environment env ("" for the selected one) and says what it would put on a
// request, with the values masked. The request is not sent; an OAuth 2.0 block asks its token endpoint and a flow block
// runs its flow, making the calls it makes. It runs off the actor, and may wait for the vault's passphrase.
func (s *AuthsService) Try(key, env string) (FlowTrialView, error) {
	var a vm.NamedAuth
	var ok bool
	s.app.actor.Do(func() {
		a, ok = s.find(key)
		if env == "" {
			env = s.app.workspace.SelectedEnv()
		}
	})
	if !ok {
		return FlowTrialView{}, errAuthGone
	}
	ctx, cancel := context.WithTimeout(context.Background(), tryTimeout)
	defer cancel()
	t, err := s.app.backend.TryFlowAuth(ctx, a.Collection, a.Name, env)
	if err != nil {
		return FlowTrialView{}, errors.New(vm.ErrorText(err))
	}
	s.mu.Lock()
	s.tested[key] = testedAuth{of: testedOf(a.Auth, env), trial: t}
	s.mu.Unlock()
	out := FlowTrialView{OK: t.OK, Proof: t.Proof, Items: []FlowTrialItemView{}, Detail: t.Detail, TookMs: t.Took.Milliseconds()}
	if !t.Expires.IsZero() {
		out.Expires = t.Expires.Format(time.RFC3339)
	}
	for _, it := range t.Items {
		out.Items = append(out.Items, FlowTrialItemView{Where: it.Where, Name: it.Name, Value: it.Value})
	}
	return out, nil
}
