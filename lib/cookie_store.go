// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"time"

	"github.com/githugt/flowi/lib/internal/httpx"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/vault"
)

// Where saved cookies live (the setting cookies.storage).
const (
	cookiesInFile    = "file"
	cookiesEncrypted = "encrypted"
	cookiesInMemory  = "memory"
)

// cookieStorage is cookies.storage for the workspace. It takes the lock itself, so a caller must not hold it.
func (w *Workspace) cookieStorage() string {
	v, _ := w.Settings().Resolved(Scope{}).Get("cookies.storage")
	if s, ok := v.Value.(string); ok && s != "" {
		return s
	}
	return cookiesInFile
}

// cookieStore is where a collection's cookies are kept between sends, according to cookies.storage as it is when each
// read or write happens, so a change of the setting applies to the next send.
func (w *Workspace) cookieStore(collection model.ID) httpx.Store {
	return jarStore{w: w, id: collection}
}

type jarStore struct {
	w  *Workspace
	id model.ID
}

func (s jarStore) file() httpx.FileStore {
	return httpx.FileStore{File: filepath.Join(s.w.Collections().DataDir(s.id), "cookies", "jar.json")}
}

func (s jarStore) memory() *httpx.MemoryStore {
	m, _ := s.w.cookieMem.LoadOrStore(s.id, &httpx.MemoryStore{})
	return m.(*httpx.MemoryStore)
}

func (s jarStore) vault() vaultJar { return vaultJar{v: s.w.secrets(), id: s.id} }

// primary is the store the setting chooses.
func (s jarStore) primary() httpx.Store {
	switch s.w.cookieStorage() {
	case cookiesEncrypted:
		return s.vault()
	case cookiesInMemory:
		return s.memory()
	}
	return s.file()
}

// Read returns the saved cookies. When the setting asks for more protection than the plain file gives and nothing
// was saved there yet, the cookies the plain file still holds are used: they were saved before the setting changed,
// and the next write moves them.
func (s jarStore) Read(now time.Time) ([]httpx.StoredCookie, error) {
	p := s.primary()
	got, err := p.Read(now)
	if err != nil {
		return nil, err
	}
	if _, plain := p.(httpx.FileStore); plain || len(got) > 0 {
		return got, nil
	}
	return s.file().Read(now)
}

// Write saves the cookies where the setting says, and removes the plain file when that is somewhere else, so
// choosing a stricter place leaves no copy behind.
func (s jarStore) Write(cookies []httpx.StoredCookie) error {
	p := s.primary()
	if err := p.Write(cookies); err != nil {
		return err
	}
	if _, plain := p.(httpx.FileStore); !plain {
		return s.file().Clear()
	}
	return nil
}

// Clear forgets the cookies in every place they may be, but opens the vault only when the setting uses it: a person
// who never chose it is not asked for a passphrase to clear a jar.
func (s jarStore) Clear() error {
	err := s.file().Clear()
	_ = s.memory().Clear()
	if s.w.cookieStorage() == cookiesEncrypted {
		err = errors.Join(err, s.vault().Clear())
	}
	return err
}

// vaultJar keeps a collection's jar in the workspace vault, encrypted like a secret.
type vaultJar struct {
	v  *vault.Vault
	id model.ID
}

func (j vaultJar) entry() vault.Entry {
	return vault.Entry{Collection: vault.CookieScope, Name: string(j.id)}
}

func (j vaultJar) Read(now time.Time) ([]httpx.StoredCookie, error) {
	text, ok, err := j.v.Get(j.entry(), "")
	if err != nil || !ok {
		return nil, err
	}
	var saved []httpx.StoredCookie
	if err := json.Unmarshal([]byte(text), &saved); err != nil {
		return nil, err
	}
	return httpx.Unexpired(saved, now), nil
}

func (j vaultJar) Write(cookies []httpx.StoredCookie) error {
	data, err := json.Marshal(cookies)
	if err != nil {
		return err
	}
	return j.v.Set(j.entry(), string(data))
}

func (j vaultJar) Clear() error { return j.v.Unset(j.entry()) }
