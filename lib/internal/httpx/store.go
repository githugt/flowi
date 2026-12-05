// SPDX-License-Identifier: Apache-2.0

package httpx

import (
	"errors"
	"io/fs"
	"net/url"
	"os"
	"slices"
	"sync"
	"time"
)

// Store is where a collection's saved cookie jar lives. Where that is, is the person's choice (the setting
// cookies.storage): a file, the encrypted vault, or memory only.
type Store interface {
	// Read returns the saved cookies that have not expired. Nothing saved is no cookies and no error.
	Read(now time.Time) ([]StoredCookie, error)
	// Write replaces the saved cookies.
	Write(cookies []StoredCookie) error
	// Clear forgets every saved cookie. Nothing saved is not an error.
	Clear() error
}

// FileStore keeps the jar in a file readable by its owner only.
type FileStore struct{ File string }

// Read implements Store.
func (s FileStore) Read(now time.Time) ([]StoredCookie, error) { return ReadStored(s.File, now) }

// Write implements Store.
func (s FileStore) Write(cookies []StoredCookie) error { return WriteStored(s.File, cookies) }

// Clear implements Store.
func (s FileStore) Clear() error {
	if err := os.Remove(s.File); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// MemoryStore keeps the jar for as long as the process runs and writes nothing to disk. Share one value between the
// sends of a process (it is safe for concurrent use).
type MemoryStore struct {
	mu      sync.Mutex
	cookies []StoredCookie
}

// Read implements Store.
func (s *MemoryStore) Read(now time.Time) ([]StoredCookie, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(s.cookies), func(c StoredCookie) bool { return expired(c.Cookie, now) }), nil
}

// Write implements Store.
func (s *MemoryStore) Write(cookies []StoredCookie) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cookies = slices.Clone(cookies)
	return nil
}

// Clear implements Store.
func (s *MemoryStore) Clear() error { return s.Write(nil) }

// LoadJarFrom reads a saved jar from a store, dropping cookies expired at now.
func LoadJarFrom(s Store, now time.Time) (*Jar, error) {
	saved, err := s.Read(now)
	if err != nil {
		return nil, err
	}
	return jarOf(saved), nil
}

// SaveTo writes the jar to a store, dropping cookies that have expired. Session cookies (no expiry) are kept, as Save
// keeps them.
func (j *Jar) SaveTo(s Store) error {
	now := j.now()
	return s.Write(slices.DeleteFunc(j.All(), func(c StoredCookie) bool { return expired(c.Cookie, now) }))
}

// Unexpired is the cookies that have not expired at now, dropping damaged entries too.
func Unexpired(cookies []StoredCookie, now time.Time) []StoredCookie {
	return slices.DeleteFunc(slices.Clone(cookies), func(c StoredCookie) bool {
		_, err := url.Parse(c.URL)
		return err != nil || expired(c.Cookie, now)
	})
}
