// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/recording"
)

// RecorderState is where the recorder is.
type RecorderState int

// States. After Stop the session is still there, to be reviewed: RecorderReview.
const (
	RecorderIdle RecorderState = iota
	RecorderStarting
	RecorderRecording
	RecorderStopping
	RecorderReview
)

// DefaultRecorderAddr is where the recorder listens when the form does not say. The replayer listens on 8525.
const DefaultRecorderAddr = "127.0.0.1:8787"

// RecorderForm is what the person chooses before starting.
type RecorderForm struct {
	Addr       string // host:port to listen on; this machine only. Blank is DefaultRecorderAddr
	Upstream   string // the real API: its base URL
	Place      string // the tree row the requests are kept in, as the window chose it; the bridge turns it into Collection and Folder
	Collection string // the collection id to keep into
	Folder     string // the folder in it, from the collection's requests; blank is its top
	Examples   bool   // pin the answers as examples
	BaseURL    string // "{{env.base_url}}" to write it instead of the upstream's address in the requests; blank keeps the address
}

// KeepChoice is what the person chose in the review.
type KeepChoice struct {
	Keys []string // the requests to keep; nil keeps them all
	Flow string   // the name of a flow of the session; blank makes none
	// Environment is where the credentials the requests read ({{secret.authorization}}) are stored, as secrets with the
	// values the calls carried. Blank stores none: the requests read secrets that nothing holds yet.
	Environment string
}

// KeptSecrets is what a keep did with the credentials.
type KeptSecrets struct {
	Environment string
	Saved       []string // the secrets declared and stored
	Err         string   // why the others were not; the requests are written either way
}

// Recorder runs a recording inside the app: a proxy on its own port, and the session it holds. It is not the replayer
// and runs beside it. State changes happen on the UI goroutine.
type Recorder struct {
	b  RecordingBackend
	w  *Worker
	wg tracker

	state    RecorderState
	form     RecorderForm
	addr     string
	listen   string // where the last recording listened, so Resume listens there again
	err      string
	session  *recording.Session
	kept     *flowi.KeptRecording
	keptSec  *KeptSecrets
	keptColl model.ID // the collection the last keep wrote into, for undoing it
	notice   string   // what the last undo said
	rules    []recording.Rule

	srvMu    sync.Mutex
	srv      *http.Server
	closed   atomic.Bool
	onChange []func()
}

// NewRecorder returns an idle recorder.
func NewRecorder(b RecordingBackend, w *Worker) *Recorder {
	return &Recorder{b: b, w: w, rules: recording.DefaultRules(), form: RecorderForm{Examples: true}}
}

// OnChange registers f to run (on the UI goroutine) after anything changes.
func (r *Recorder) OnChange(f func()) { r.onChange = append(r.onChange, f) }

func (r *Recorder) changed() {
	for _, f := range r.onChange {
		f()
	}
}

// State is the recorder's state.
func (r *Recorder) State() RecorderState { return r.state }

// Addr is where the running recorder listens.
func (r *Recorder) Addr() string { return r.addr }

// Err is the last problem, or "".
func (r *Recorder) Err() string { return r.err }

// Form is the form's current values.
func (r *Recorder) Form() RecorderForm { return r.form }

// SetForm remembers what the person has typed while the recorder is idle, so it is there when they come back.
func (r *Recorder) SetForm(f RecorderForm) {
	if r.state == RecorderIdle {
		r.form = f
	}
}

// Session is the recording being made or reviewed; nil when there is none.
func (r *Recorder) Session() *recording.Session { return r.session }

// Kept is what the last Keep wrote, until the next recording starts.
func (r *Recorder) Kept() *flowi.KeptRecording { return r.kept }

// KeptSecretsOf is what the last Keep did with the credentials, or nil when it kept none.
func (r *Recorder) KeptSecretsOf() *KeptSecrets { return r.keptSec }

// Rules are the ignore rules: the session's while there is one, else the ones the next recording starts with.
func (r *Recorder) Rules() []recording.Rule { return r.rules }

// SetRules changes the ignore rules, for the session if there is one and for the next. A rule that cannot be used is
// returned as a message and nothing changes.
func (r *Recorder) SetRules(rules []recording.Rule) string {
	for _, rule := range rules {
		if err := rule.Validate(); err != nil {
			return sentence(err.Error())
		}
	}
	r.rules = rules
	if r.session != nil {
		if err := r.session.SetRules(rules); err != nil {
			return sentence(err.Error())
		}
	}
	r.changed()
	return ""
}

// Start listens and begins holding calls. Starting while it is not idle does nothing.
func (r *Recorder) Start(form RecorderForm) {
	if r.state != RecorderIdle || r.closed.Load() {
		return
	}
	r.form, r.err, r.kept = form, "", nil
	upstream, err := checkUpstream(form.Upstream)
	if err != nil {
		r.fail(err)
		return
	}
	if strings.TrimSpace(form.Collection) == "" {
		r.fail(errors.New("choose where the requests are saved"))
		return
	}
	addr := strings.TrimSpace(form.Addr)
	if addr == "" {
		addr = DefaultRecorderAddr
	}
	if err := checkLoopback(addr); err != nil {
		r.fail(err)
		return
	}
	r.listen = addr
	r.state = RecorderStarting
	r.changed()

	type started struct {
		srv     *http.Server
		ln      net.Listener
		session *recording.Session
		err     error
	}
	r.wg.Add(1)
	RunFail(r.w, func() started {
		defer r.wg.Done()
		ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
		if err != nil {
			return started{err: fmt.Errorf("cannot listen on %s: %w", addr, err)}
		}
		s := recording.New(recording.Options{
			Upstream: upstream, Rules: r.rules, Known: r.b.KnownEndpoints(model.ID(form.Collection)), Saved: r.b.SavedEndpoints(model.ID(form.Collection)),
			OnChange: func() { r.w.Post(r.changed) },
		})
		srv := &http.Server{Handler: onlyLocalHosts(s), ReadHeaderTimeout: 10 * time.Second}
		if r.closed.Load() {
			_ = ln.Close()
			return started{err: errRecorderClosed}
		}
		return started{srv: srv, ln: ln, session: s}
	}, func(s started) {
		if s.err != nil {
			r.state = RecorderIdle
			if !errors.Is(s.err, errRecorderClosed) {
				r.err = ErrorText(s.err)
			}
			r.changed()
			return
		}
		r.srvMu.Lock()
		r.srv = s.srv
		r.srvMu.Unlock()
		r.session, r.state, r.addr = s.session, RecorderRecording, s.ln.Addr().String()
		r.listen = r.addr // the port it really got, for a form that asked for any
		r.wg.Go(func() {
			if err := s.srv.Serve(s.ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				r.w.Post(func() { r.err = ErrorText(err); r.changed() })
			}
		})
		r.changed()
	}, func(err error) {
		r.state, r.err = RecorderIdle, ErrorText(err)
		r.changed()
	})
}

var errRecorderClosed = errors.New("the recorder was closed")

func (r *Recorder) fail(err error) {
	r.err = sentence(err.Error())
	r.changed()
}

// checkUpstream reads the real API's address: http or https, a host, no query.
func checkUpstream(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if raw == "" || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("the real API must be an address starting with http:// or https://, not %q", raw)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("the real API's address cannot have a query or a fragment")
	}
	return u, nil
}

// checkLoopback refuses an address that is not this machine: the recorder passes calls on with whatever credentials
// they carry, so it must not be reachable from the network.
func checkLoopback(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("the recorder's address must be host:port, like 127.0.0.1:8787, not %q", addr)
	}
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return fmt.Errorf("the recorder listens on this machine only: use 127.0.0.1 or localhost, not %q", host)
	}
	return nil
}

// onlyLocalHosts refuses a call whose Host header is not a loopback name, so a web page cannot reach the recorder through
// a name DNS points at 127.0.0.1.
func onlyLocalHosts(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		host := req.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.Trim(host, "[]")
		if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			http.Error(w, "the recorder answers calls to localhost only", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, req)
	})
}

// Stop stops listening. The session stays for review.
func (r *Recorder) Stop() {
	if r.state != RecorderRecording {
		return
	}
	r.state = RecorderStopping
	r.changed()
	r.srvMu.Lock()
	srv := r.srv
	r.srvMu.Unlock()
	r.wg.Go(func() {
		shutdown(srv)
		r.w.Post(func() {
			r.state, r.addr = RecorderReview, ""
			// Nothing passed through: there is nothing to review, so it is back at the start. Before: an empty review stayed
			// until it was discarded, and closing its tab did not end it.
			if r.session != nil && r.session.Counts().Calls == 0 {
				r.session, r.state = nil, RecorderIdle
			}
			r.srvMu.Lock()
			r.srv = nil
			r.srvMu.Unlock()
			r.changed()
		})
	})
}

// Resume goes on recording into the session being reviewed: the proxy listens again where it did, and what comes through
// is added to the calls already held. Nothing is lost or kept by going back; Stop comes to the review again.
func (r *Recorder) Resume() {
	if r.state != RecorderReview || r.session == nil || r.closed.Load() {
		return
	}
	r.err = ""
	r.state = RecorderStarting
	r.changed()
	session, addr := r.session, r.listen
	type resumed struct {
		srv *http.Server
		ln  net.Listener
		err error
	}
	r.wg.Add(1)
	RunFail(r.w, func() resumed {
		defer r.wg.Done()
		ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
		if err != nil {
			return resumed{err: fmt.Errorf("cannot listen on %s again: %w", addr, err)}
		}
		return resumed{srv: &http.Server{Handler: onlyLocalHosts(session), ReadHeaderTimeout: 10 * time.Second}, ln: ln}
	}, func(s resumed) {
		if s.err != nil {
			r.state, r.err = RecorderReview, ErrorText(s.err)
			r.changed()
			return
		}
		if r.closed.Load() {
			_ = s.ln.Close()
			return
		}
		r.srvMu.Lock()
		r.srv = s.srv
		r.srvMu.Unlock()
		r.state, r.addr = RecorderRecording, s.ln.Addr().String()
		r.wg.Go(func() {
			if err := s.srv.Serve(s.ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				r.w.Post(func() { r.err = ErrorText(err); r.changed() })
			}
		})
		r.changed()
	}, func(err error) {
		r.state, r.err = RecorderReview, ErrorText(err)
		r.changed()
	})
}

// Discard throws the session away.
func (r *Recorder) Discard() {
	if r.state != RecorderReview {
		return
	}
	r.session, r.state, r.err = nil, RecorderIdle, ""
	r.changed()
}

// Keep writes what the person chose into the collection. It works from review; a recording still running is stopped
// first by the caller.
func (r *Recorder) Keep(c KeepChoice) {
	if r.state != RecorderReview || r.session == nil {
		return
	}
	s, form := r.session, r.form
	r.err = ""
	r.state = RecorderStopping // busy: it is being written
	r.changed()
	Run(r.w, func() keepResult {
		plan, diags := s.Plan(recording.KeepOptions{Folder: form.Folder, Keys: c.Keys, Examples: form.Examples, Flow: strings.TrimSpace(c.Flow), BaseURL: form.BaseURL, Taken: r.b.RequestPaths(model.ID(form.Collection))})
		if diags.HasErrors() {
			return keepResult{err: errors.New("the recording could not be turned into requests")}
		}
		out := keepInto(r.b, model.ID(form.Collection), plan)
		if out.err == nil && c.Environment != "" {
			out.secrets = storeSecrets(r.b, c.Environment, s.SecretValues(plan.SecretNames()))
		}
		return out
	}, func(res keepResult) {
		if res.err != nil {
			r.state, r.err = RecorderReview, ErrorText(res.err)
			r.changed()
			return
		}
		r.state, r.session, r.kept, r.keptSec, r.keptColl, r.notice = RecorderIdle, nil, &res.kept, res.secrets, model.ID(form.Collection), ""
		r.changed()
	})
}

// keepResult is what writing a recording gave.
type keepResult struct {
	kept    flowi.KeptRecording
	secrets *KeptSecrets
	err     error
}

// storeSecrets declares each credential in the environment and stores its value, in name order. One that cannot be
// stored (a plain variable of that name, a locked vault) does not stop the rest; the first reason is kept.
func storeSecrets(b RecordingBackend, env string, values map[string]string) *KeptSecrets {
	out := &KeptSecrets{Environment: env}
	for _, name := range slices.Sorted(maps.Keys(values)) {
		if err := b.DeclareSecret(env, name, values[name]); err != nil {
			if out.Err == "" {
				out.Err = ErrorText(err)
			}
			continue
		}
		out.Saved = append(out.Saved, name)
	}
	return out
}

func keepInto(b RecordingBackend, collection model.ID, plan recording.Plan) keepResult {
	kept, err := b.KeepRecording(collection, plan.Result, plan.Changes...)
	return keepResult{kept: kept, err: err}
}

// PlanOf is what Keep would do with these requests, without doing it: the new requests and what is changed in the ones
// that exist. taken are the paths the collection has, which the caller reads off the UI goroutine.
func (r *Recorder) PlanOf(keys []string, flow string, taken []string) (recording.Plan, model.ID) {
	if r.session == nil {
		return recording.Plan{}, ""
	}
	form := r.form
	plan, _ := r.session.Plan(recording.KeepOptions{Folder: form.Folder, Keys: keys, Examples: form.Examples, Flow: flow, BaseURL: form.BaseURL, Taken: taken})
	return plan, model.ID(form.Collection)
}

// Collection is the collection the recording is kept into.
func (r *Recorder) Collection() model.ID { return model.ID(r.form.Collection) }

// Undo puts back what the last keep replaced and takes away the versions it added. It does nothing when there is nothing.
func (r *Recorder) Undo() {
	if r.kept == nil || len(r.kept.Overwritten)+len(r.kept.AddedVersions) == 0 {
		return
	}
	kept, coll := *r.kept, r.keptColl
	Run(r.w, func() error { return r.b.UndoChanges(coll, kept.AppliedChanges) }, func(err error) {
		if err != nil {
			r.err = ErrorText(err)
		} else {
			r.kept.Overwritten, r.kept.AddedVersions = nil, nil
			r.notice = "Put back what the recording replaced."
		}
		r.changed()
	})
}

// Notice is what the last undo said.
func (r *Recorder) Notice() string { return r.notice }

// Close stops listening and waits; the app calls it on shutdown, off the UI goroutine.
func (r *Recorder) Close() {
	r.closed.Store(true)
	r.srvMu.Lock()
	srv := r.srv
	r.srvMu.Unlock()
	if srv != nil {
		shutdown(srv)
	}
	r.wg.Wait()
}

// stopGrace is how long calls in flight are given to finish when a recording stops; what is still open after it is cut.
// Before: Stop waited for every connection, and a client that kept one busy left the recorder "Stopping…" for as long.
const stopGrace = 2 * time.Second

// shutdown stops the server: idle connections at once, calls in flight for stopGrace, then whatever is left.
func shutdown(srv *http.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), stopGrace)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		_ = srv.Close()
	}
}
