// SPDX-License-Identifier: Apache-2.0

// Package recording is the recorder: an HTTP proxy that passes each call to one upstream, answers with the real
// response and holds the call until the person has looked at what it makes. Nothing is written to a collection while a
// session runs; Keep turns what was chosen into requests, examples and, if wanted, a flow, through the HAR importer.
//
// Credentials never stay in memory: a call is held with its credential headers as {{secret.name}} placeholders and the
// credential-looking values of a JSON body replaced, as the importers do. See docs/adr/0027-recording-sessions.md.
package recording

import (
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"
)

// State says what becomes of a held call.
type State string

// The states of a call.
const (
	StateKept        State = "kept"        // it makes a request, unless that request is removed
	StateIgnored     State = "ignored"     // a rule or the person left it out; it can be added back
	StateUnsupported State = "unsupported" // not an HTTP exchange Flowi can record (a WebSocket upgrade, an event stream)
	StateFailed      State = "failed"      // the upstream did not answer
)

// RemovedReason is the reason of a call whose request the person removed.
const RemovedReason = "removed by you"

// Call is one call the proxy passed on and held. Credentials are already replaced.
type Call struct {
	Seq    int
	At     time.Time
	Took   time.Duration
	Method string
	Path   string // the path of the call as it came in
	Query  string
	URL    string // where it went: the upstream's address with the path and query

	ReqHeader http.Header
	ReqBody   []byte
	Status    int
	Proto     string
	ResHeader http.Header
	ResBody   []byte

	Secrets []string // names of the secrets the call carried (authorization, x_api_key…)

	// secretVals are the credentials the call carried, by the name their placeholder has. They live in memory only, for
	// Keep to store in an environment's vault; nothing that is exported or listed reads them.
	secretVals map[string]string

	state  State  // StateUnsupported or StateFailed when it is so by itself; else empty
	reason string // why, for those
}

// Options configure a Session.
type Options struct {
	Upstream *url.URL     // scheme, host and an optional path prefix
	Client   *http.Client // nil: a 30 second timeout, no redirects followed
	MaxBody  int64        // the largest body passed on and held (default 16 MiB)
	MaxCalls int          // the most calls held (default 5000); later ones are passed on, counted, and not held
	Now      func() time.Time
	Rules    []Rule // nil: DefaultRules
	// Describe names an endpoint from the API description of the collection, when it has one.
	Describe func(method, host, template string) (name string, ok bool)
	// Known says whether the collection already has a request for the endpoint.
	Known func(method, host, template string) bool
	// Saved says which request the collection has for the endpoint, when it has one: where a recording of it is compared.
	Saved func(method, host, template string) (SavedRef, bool)
	// OnChange is called, without the session locked, after a call is held or anything is edited. It must not block.
	OnChange func()
}

// Session is one recording. It is safe for concurrent use.
type Session struct {
	opts Options

	mu      sync.Mutex
	calls   []*Call
	next    int
	rules   []Rule
	allowed map[int]bool      // calls the person added back from Ignored
	removed map[string]bool   // endpoint keys the person removed
	bases   map[string]string // the request key the person made the base of a set, by set
	edits   map[string]Edit
	paused  bool
	dropped int // calls passed on but not held, because MaxCalls was reached
	started time.Time
}

// New starts a session.
func New(opts Options) *Session {
	if opts.MaxBody <= 0 {
		opts.MaxBody = 16 << 20
	}
	if opts.MaxCalls <= 0 {
		opts.MaxCalls = 5000
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	rules := opts.Rules
	if rules == nil {
		rules = DefaultRules()
	}
	return &Session{
		opts: opts, rules: slices.Clone(rules), started: opts.Now(),
		allowed: map[int]bool{}, removed: map[string]bool{}, bases: map[string]string{}, edits: map[string]Edit{},
	}
}

func (s *Session) changed() {
	if s.opts.OnChange != nil {
		s.opts.OnChange()
	}
}

// hold keeps a finished call, unless the session is paused or full.
func (s *Session) hold(c *Call) {
	s.mu.Lock()
	switch {
	case s.paused:
		s.mu.Unlock()
		return
	case len(s.calls) >= s.opts.MaxCalls:
		s.dropped++
		s.mu.Unlock()
		s.changed()
		return
	}
	c.Seq = s.next
	s.next++
	s.calls = append(s.calls, c)
	s.mu.Unlock()
	s.changed()
}

// Pause stops holding calls: they are still passed on. Pause(false) holds again.
func (s *Session) Pause(on bool) {
	s.mu.Lock()
	s.paused = on
	s.mu.Unlock()
	s.changed()
}

// Paused reports whether calls are passed on without being held.
func (s *Session) Paused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused
}

// Dropped is how many calls were passed on without being held because the session was full.
func (s *Session) Dropped() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dropped
}

// Started is when the session began.
func (s *Session) Started() time.Time { return s.started }

// Rules are the rules in force, in order.
func (s *Session) Rules() []Rule {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.rules)
}

// SetRules replaces the rules. It applies to the calls already held as well. A rule that cannot be used is an error
// and nothing changes.
func (s *Session) SetRules(rules []Rule) error {
	for _, r := range rules {
		if err := r.Validate(); err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.rules = slices.Clone(rules)
	s.mu.Unlock()
	s.changed()
	return nil
}

// Allow adds ignored calls back, so they make requests like the others. A call that is not an HTTP exchange or that
// failed cannot be added.
func (s *Session) Allow(seqs ...int) {
	s.mu.Lock()
	for _, seq := range seqs {
		s.allowed[seq] = true
	}
	s.mu.Unlock()
	s.changed()
}

// Disallow undoes Allow.
func (s *Session) Disallow(seqs ...int) {
	s.mu.Lock()
	for _, seq := range seqs {
		delete(s.allowed, seq)
	}
	s.mu.Unlock()
	s.changed()
}

// stateOf is what becomes of a call, and why. s.mu is held.
func (s *Session) stateOf(c *Call) (State, string) {
	if c.state != "" {
		return c.state, c.reason
	}
	if s.allowed[c.Seq] {
		return StateKept, ""
	}
	for _, r := range s.rules {
		if r.matches(c) {
			return StateIgnored, r.Label()
		}
	}
	if key, ok := endpointKey(c); ok && s.removed[key] {
		return StateIgnored, RemovedReason
	}
	return StateKept, ""
}

// Preview says how many of the calls held a rule would ignore, out of how many it could: those that are HTTP exchanges
// that did not fail. A rule that cannot be used is an error. Nothing changes.
func (s *Session) Preview(r Rule) (matching, total int, err error) {
	if err := r.Validate(); err != nil {
		return 0, 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.calls {
		if c.state != "" {
			continue
		}
		total++
		if !r.Off && r.matches(c) {
			matching++
		}
	}
	return matching, total, nil
}
