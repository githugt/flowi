// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"path"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
)

// NamedAuth is an authentication a collection keeps under a name, with the
// request versions that use it.
type NamedAuth struct {
	Collection     model.ID
	CollectionName string
	ID             model.ID
	Name           string
	Description    string
	Auth           model.Auth
	Uses           []string // "path" or "path (version)" of each request version that uses it
}

// Target is the library's handle for the authentication.
func (a NamedAuth) Target() flowi.AuthTarget {
	return flowi.AuthTarget{Collection: a.Collection, Auth: a.ID}
}

// NamedAuths lists the named authentications of the mounted collections, as
// of the last load.
func (ws *Workspace) NamedAuths() []NamedAuth {
	var out []NamedAuth
	for _, c := range ws.Collections() {
		for _, a := range c.Auths {
			out = append(out, NamedAuth{
				Collection: c.Manifest.ID, CollectionName: c.Manifest.Name, ID: a.ID, Name: a.Name,
				Description: a.Description, Auth: a.Auth, Uses: authUses(c, a.Name),
			})
		}
	}
	return out
}

// authUses names the request versions of c that use the authentication
// called name; the version is said only when the request has several.
func authUses(c model.Collection, name string) []string {
	var out []string
	for _, r := range c.Requests {
		for _, v := range r.Versions {
			if v.Auth == nil || v.Auth.Use != name {
				continue
			}
			use := r.Path
			if len(r.Versions) > 1 {
				use += " (" + v.Label + ")"
			}
			out = append(out, use)
		}
	}
	return out
}

// CreateNamedAuth adds an authentication called name to collection, then
// refreshes the lists.
func (ws *Workspace) CreateNamedAuth(collection model.ID, name, description string, auth model.Auth, done func(), fail func(error)) {
	ws.changeAuths(func() error {
		_, err := ws.b.NewNamedAuth(collection, name, description, auth)
		return err
	}, done, fail)
}

// SaveNamedAuth writes a's description, scheme and parameters, then
// refreshes the lists. Its name stays: requests use it by name.
func (ws *Workspace) SaveNamedAuth(a NamedAuth, done func(), fail func(error)) {
	ws.changeAuths(func() error {
		return ws.b.SaveNamedAuth(a.Target(), model.NamedAuth{Meta: model.Meta{Description: a.Description}, Auth: a.Auth})
	}, done, fail)
}

// RenameNamedAuth gives a another name, then refreshes the lists. The requests that use it are changed to the new
// name, so none is left detached.
func (ws *Workspace) RenameNamedAuth(a NamedAuth, name string, done func(), fail func(error)) {
	ws.changeAuths(func() error { return ws.b.RenameNamedAuth(a.Target(), strings.TrimSpace(name)) }, done, fail)
}

// DeleteNamedAuth deletes a, then refreshes the lists. The requests in
// a.Uses keep naming it and stop validating until they pick another.
func (ws *Workspace) DeleteNamedAuth(a NamedAuth, done func(), fail func(error)) {
	ws.changeAuths(func() error { return ws.b.DeleteNamedAuth(a.Target()) }, done, fail)
}

func (ws *Workspace) changeAuths(change func() error, done func(), fail func(error)) {
	ws.create(func() (string, error) { return "", change() }, func(string) {
		if done != nil {
			done()
		}
	}, fail)
}

// authLabel is what a card shows for an auth block: the named authentication
// it uses, or its scheme.
func authLabel(a *model.Auth) string {
	if a.Use != "" {
		return a.Use
	}
	return a.Type
}

// OrderedAuthParams puts values in the order a file keeps them: the scheme's
// own parameters first, in form order, then any others by name. Empty values
// are left out.
func OrderedAuthParams(scheme string, values map[string]string) []model.KeyValue {
	var out []model.KeyValue
	known := model.AuthParams(scheme)
	for _, name := range known {
		if values[name] != "" {
			out = append(out, model.KeyValue{Key: name, Value: values[name]})
		}
	}
	var others []string
	for name, value := range values {
		if value != "" && !slices.Contains(known, name) {
			others = append(others, name)
		}
	}
	slices.Sort(others)
	for _, name := range others {
		out = append(out, model.KeyValue{Key: name, Value: values[name]})
	}
	return out
}

const authDefaultKey = "auth.default"

// DefaultAuthName is the named authentication the selected version is sent with when it has no auth of its own:
// auth.default of the request's own settings, else of the innermost folder that sets it, else of the collection ("" for none,
// and when a closer layer sets it empty to switch it off), else of the workspace or user settings.
// Before: the Auth tab said "No auth" for a request that was sent with the collection's default.
func (r *Request) DefaultAuthName() string {
	if len(r.draft.Versions) == 0 {
		return ""
	}
	if name, set := authSettingText(r.Current().Settings, authDefaultKey); set {
		return name
	}
	dir := path.Join("requests", path.Dir(r.draft.Path))
	for d := dir; d != "." && d != "/" && d != ""; d = path.Dir(d) {
		for _, f := range r.coll.Folders {
			if f.Dir != d {
				continue
			}
			if name, set := authSettingText(f.Settings, authDefaultKey); set {
				return name
			}
		}
	}
	if name, set := authSettingText(r.coll.Manifest.Settings, authDefaultKey); set {
		return name
	}
	// Then the workspace and the user settings: the closer of them that sets it.
	// Before: only the collection's was read, so a default set in the workspace or the user file showed as "No auth".
	return outerAuthDefault(r.resolved)
}

// Settings are the collection's settings as LoadSettings last read them: what a render of the request reads.
func (r *Request) Settings() settings.Resolved { return r.resolved }

// LoadSettings reads the collection's settings through the worker, and tells the listeners when what the request
// shows of them changed. NewRequest calls it; call it again after the settings change.
// Before: a render of the request read the settings from the library, on the UI goroutine.
func (r *Request) LoadSettings() {
	c := r.target.Collection
	Run(r.w, func() settings.Resolved { return r.b.Settings(c) }, func(s settings.Resolved) {
		before := r.resolved
		r.resolved = s
		if outerAuthDefault(before) != outerAuthDefault(s) || SchemasInferred(before) != SchemasInferred(s) {
			r.changed()
		}
	})
}

// SchemasInferred is schemas.infer as resolved; unset or unreadable means the default, which is on.
func SchemasInferred(s settings.Resolved) bool {
	got, ok := s.Get("schemas.infer")
	on, isBool := got.Value.(bool)
	return !ok || !isBool || on
}

// outerAuthDefault is auth.default as the closer of the workspace and the user settings sets it.
func outerAuthDefault(s settings.Resolved) string {
	for _, v := range s.Explain(authDefaultKey) {
		if v.Layer != settings.LayerWorkspace && v.Layer != settings.LayerUser {
			continue
		}
		text, _ := v.Value.(string)
		return strings.TrimSpace(text)
	}
	return ""
}

func authSettingText(s model.Settings, key string) (string, bool) {
	v, set := s[key]
	if !set {
		return "", false
	}
	text, _ := v.(string)
	return strings.TrimSpace(text), true
}
