// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"
)

// Pasted looks after the passwords and tokens a pasted command brought. They are not written to the request: it reads
// {{secret.name}}, the value stays in memory, and the person is offered to save it. A send made before that asks.
//
// Before: a pasted password became the text "(redacted)", which was sent as the password.
type Pasted struct {
	b  pastedBackend
	w  *Worker
	ws *Workspace

	notNow   map[pastedKey]bool   // the offer was closed
	anyway   map[pastedKey]bool   // "Send without saving" was chosen
	was      map[pastedKey]string // the saved secret whose name a value could not take
	onChange listeners
}

// pastedBackend is what keeping and saving a pasted value needs.
type pastedBackend interface {
	VaultBackend
	NewEnvironment(name string) (string, error)
}

type pastedKey struct{ env, name string }

// NewPasted returns the keeper of pasted secrets.
func NewPasted(b pastedBackend, w *Worker, ws *Workspace) *Pasted {
	return &Pasted{b: b, w: w, ws: ws, notNow: map[pastedKey]bool{}, anyway: map[pastedKey]bool{}, was: map[pastedKey]string{}}
}

// OnChange calls f when what is held or offered changes.
func (p *Pasted) OnChange(f func()) (remove func()) { return p.onChange.add(f) }

var secretUse = regexp.MustCompile(`\{\{\s*secret\.([A-Za-z0-9_]+)\s*\}\}`)

// Keep holds the values a paste did not write, for the selected environment, and calls done with v, the request they
// came from. A value whose name already has a different one saved is kept under another name, which v then reads: a
// saved secret is never replaced without being asked.
func (p *Pasted) Keep(held []importers.Held, v model.RequestVersion, done func(model.RequestVersion)) {
	if len(held) == 0 {
		done(v)
		return
	}
	env := p.ws.SelectedEnv()
	type outcome struct{ renamed map[string]string }
	Run(p.w, func() outcome {
		list, err := p.b.Secrets()
		if err != nil {
			list = nil // nothing is known to be saved: the values are held under their own names
		}
		open := p.b.VaultState().Unlocked
		renamed := map[string]string{}
		taken := func(name string) bool {
			_, holds := p.b.HeldSecret(env, name)
			return holds || slices.ContainsFunc(list, func(s flowi.SecretInfo) bool { return s.Environment == env && s.Name == name })
		}
		for _, h := range held {
			name := h.Name
			if env != "" && slices.ContainsFunc(list, func(s flowi.SecretInfo) bool { return s.Environment == env && s.Name == name && (s.Set || s.Override) }) {
				// An open vault can say it is the value already saved, which needs nothing. A locked one is not
				// opened for this: a paste must not ask for a passphrase.
				if open {
					if saved, err := p.b.RevealSecret(env, name); err == nil && saved == h.Value {
						continue
					}
				}
				for n := 2; taken(name); n++ {
					name = fmt.Sprintf("%s_%d", h.Name, n)
				}
				renamed[h.Name] = name
			}
			p.b.HoldSecret(env, name, h.Value)
		}
		return outcome{renamed}
	}, func(out outcome) {
		for old, name := range out.renamed {
			p.was[pastedKey{env, name}] = old
			v = renameSecret(v, old, name)
		}
		for _, h := range held { // pasted again: ask again
			delete(p.notNow, pastedKey{env, h.Name})
			delete(p.anyway, pastedKey{env, h.Name})
		}
		done(v)
		p.onChange.fire()
	})
}

// renameSecret makes every {{secret.old}} of v read {{secret.name}}.
func renameSecret(v model.RequestVersion, old, name string) model.RequestVersion {
	data, err := json.Marshal(v)
	if err != nil {
		return v
	}
	ref := regexp.MustCompile(`\{\{secret\.` + regexp.QuoteMeta(old) + `\}\}`)
	var out model.RequestVersion
	if err := json.Unmarshal(ref.ReplaceAll(data, []byte("{{secret."+name+"}}")), &out); err != nil {
		return v
	}
	return out
}

// Held are the names v reads whose value is held for the selected environment and not saved.
func (p *Pasted) Held(v model.RequestVersion) []string {
	data, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	env := p.ws.SelectedEnv()
	var names []string
	for _, m := range secretUse.FindAllStringSubmatch(string(data), -1) {
		if _, ok := p.b.HeldSecret(env, m[1]); ok && !slices.Contains(names, m[1]) {
			names = append(names, m[1])
		}
	}
	slices.Sort(names)
	return names
}

// Offer are the held names v reads that the person has not said "Not now" to.
func (p *Pasted) Offer(v model.RequestVersion) []string { return p.without(v, p.notNow) }

// Unasked are the held names v reads for which "Send without saving" has not been chosen: a send asks about them.
func (p *Pasted) Unasked(v model.RequestVersion) []string { return p.without(v, p.anyway) }

func (p *Pasted) without(v model.RequestVersion, done map[pastedKey]bool) []string {
	env := p.ws.SelectedEnv()
	return slices.DeleteFunc(p.Held(v), func(name string) bool { return done[pastedKey{env, name}] })
}

// NotNow closes the offer for names. A send still asks.
func (p *Pasted) NotNow(names []string) { p.mark(p.notNow, names) }

// SendAnyway keeps names unsaved until the window closes, without asking again.
func (p *Pasted) SendAnyway(names []string) {
	p.mark(p.anyway, names)
	p.mark(p.notNow, names)
}

func (p *Pasted) mark(in map[pastedKey]bool, names []string) {
	env := p.ws.SelectedEnv()
	for _, name := range names {
		in[pastedKey{env, name}] = true
	}
	p.onChange.fire()
}

// Value is the held value of name, for the person who asks to see it.
func (p *Pasted) Value(name string) string {
	value, _ := p.b.HeldSecret(p.ws.SelectedEnv(), name)
	return value
}

// Saved is the saved secret whose value the held name could have taken ("" when there is none).
func (p *Pasted) Saved(name string) string { return p.was[pastedKey{p.ws.SelectedEnv(), name}] }

// UseSaved drops the held value of name and returns v reading the saved secret in its place.
func (p *Pasted) UseSaved(name string, v model.RequestVersion) model.RequestVersion {
	env := p.ws.SelectedEnv()
	old := p.was[pastedKey{env, name}]
	if old == "" {
		return v
	}
	p.b.ReleaseSecret(env, name)
	delete(p.was, pastedKey{env, name})
	v = renameSecret(v, name, old)
	p.onChange.fire()
	return v
}

// Save stores names as secrets of the selected environment. When none is selected, newEnv is made and selected: a
// secret belongs to an environment. done gets the environment they were saved in.
func (p *Pasted) Save(names []string, newEnv string, done func(env string, err error)) {
	env := p.ws.SelectedEnv()
	into := env
	if into == "" {
		into = strings.TrimSpace(newEnv)
	}
	if into == "" {
		done("", fmt.Errorf("name the environment to keep the secret in"))
		return
	}
	create := env == "" && !slices.Contains(p.ws.Environments(), into)
	Run(p.w, func() error {
		if create {
			if _, err := p.b.NewEnvironment(into); err != nil {
				return err
			}
		}
		for _, name := range names {
			if err := p.b.SaveHeldSecret(env, name, into, name); err != nil {
				return err
			}
		}
		return nil
	}, func(err error) {
		if err == nil && env == "" {
			p.ws.SelectEnv(into)
		}
		p.onChange.fire()
		done(into, err)
	})
}

// PastedWords names the kind of value a secret name says it is.
func PastedWords(name string) string {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "pass") || strings.Contains(n, "pwd"):
		return "password"
	case strings.Contains(n, "token"):
		return "token"
	case strings.Contains(n, "api_key") || strings.Contains(n, "apikey"):
		return "API key"
	}
	return "credential"
}
