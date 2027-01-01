// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/workspace"
)

// Limits of a tool server: what one call may take and how often the API may be called.
const (
	// DefaultMCPMaxOutput is the most text one tool result holds before it becomes a handle and an outline.
	DefaultMCPMaxOutput = 12 << 10
	// DefaultMCPCallTimeout stops a call that does not end.
	DefaultMCPCallTimeout = 60 * time.Second
	// mcpCallsPerMinute is how many sends and runs a minute a model may make: a loop that went wrong is not a load test.
	mcpCallsPerMinute = 60
	// mcpAuditFile is the audit log in the workspace's folder.
	mcpAuditFile = "mcp-audit.jsonl"
	// AllEnvs, in MCPOptions.AllowEnvs, lets the tools send to every environment.
	AllEnvs = "*"
)

// mcpScope is what the person allowed this server to touch: one collection, some environments, reading or writing.
// Every tool asks it before it acts, so the rules are in one place.
type mcpScope struct {
	w          *Workspace
	collection string // name or id the server was pinned to; "" is allowed when one collection is mounted
	allowEnvs  []string
	writes     bool
	now        func() time.Time

	mu    sync.Mutex
	calls []time.Time // when the last sends and runs were made
}

// pinned returns the collection every tool works in. The model never chooses one: a model that can name a collection
// can name any on the computer.
func (s *mcpScope) pinned() (model.Collection, *mcp.Failure) {
	s.w.mu.RLock()
	defer s.w.mu.RUnlock()
	cs, err := s.w.collectionsNamed(s.collection)
	if err != nil {
		return model.Collection{}, mcp.Fail(mcp.CodeOutOfScope, "the collection this server was started for (%q) is not mounted", s.collection).
			Suggesting(collectionNames(s.w.collections)...)
	}
	if len(cs) != 1 {
		return model.Collection{}, mcp.Fail(mcp.CodeOutOfScope, "%d collections are mounted and the server was not told which one to use: start it with --collection", len(cs)).
			Suggesting(collectionNames(cs)...)
	}
	return cs[0], nil
}

func collectionNames(cs []model.Collection) []string {
	names := make([]string, 0, len(cs))
	for _, c := range cs {
		names = append(names, c.Manifest.Name)
	}
	return names
}

// defaultEnv is the environment a call with no env uses.
func (s *mcpScope) defaultEnv(c model.Collection) string {
	v, _ := s.w.Settings().Resolved(Scope{Collection: c.Manifest.ID}).Get("defaults.environment")
	name, _ := v.Value.(string)
	return name
}

// env returns the environment a call may send to: the one it named or the default, when the person allowed it. With no
// --allow-env only the default is allowed, so a server started for "local" cannot be asked to hit production.
func (s *mcpScope) env(c model.Collection, asked string) (string, *mcp.Failure) {
	def := s.defaultEnv(c)
	name := asked
	if name == "" {
		name = def
	}
	if name == "" { // no environment at all: nothing to be allowed
		return "", nil
	}
	allowed := s.allowedEnvs(c, def)
	if slices.Contains(s.allowEnvs, AllEnvs) || slices.Contains(allowed, name) {
		if !slices.Contains(s.knownEnvs(c), name) {
			return "", mcp.Fail(mcp.CodeNotFound, "there is no environment %q", name).Suggesting(mcp.Closest(name, s.knownEnvs(c), 3)...).
				With("environments", s.knownEnvs(c))
		}
		return name, nil
	}
	f := mcp.Fail(mcp.CodeOutOfScope, "the environment %q is not allowed for this server; only the person can allow it, by starting the server with --allow-env %s", name, name).
		With("allowed", allowed)
	return "", f.Suggesting(allowed...)
}

func (s *mcpScope) allowedEnvs(c model.Collection, def string) []string {
	if len(s.allowEnvs) == 0 {
		if def == "" {
			return nil
		}
		return []string{def}
	}
	if slices.Contains(s.allowEnvs, AllEnvs) {
		return s.knownEnvs(c)
	}
	return s.allowEnvs
}

func (s *mcpScope) knownEnvs(c model.Collection) []string {
	var names []string
	for _, e := range c.Environments {
		names = append(names, e.Name)
	}
	for _, e := range s.w.Environments().List() {
		names = append(names, e.Name)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// needWrites is the failure of a change the server was not started to make.
func (s *mcpScope) needWrites(what string) *mcp.Failure {
	if s.writes {
		return nil
	}
	return mcp.Fail(mcp.CodeReadOnly, "%s changes files, and this server is read-only; only the person can allow it, by starting the server with --allow-writes", what)
}

// allowCall counts a send or a run against the minute's allowance.
func (s *mcpScope) allowCall() *mcp.Failure {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.calls = slices.DeleteFunc(s.calls, func(t time.Time) bool { return now.Sub(t) >= time.Minute })
	if len(s.calls) >= mcpCallsPerMinute {
		wait := time.Minute - now.Sub(s.calls[0])
		return mcp.Fail(mcp.CodeRateLimited, "%d sends and runs in the last minute is the most this server allows; try again in %d seconds",
			mcpCallsPerMinute, int(wait.Seconds())+1)
	}
	s.calls = append(s.calls, now)
	return nil
}

// auditEntry is one line of the audit log: what was called, never what it returned.
type auditEntry struct {
	Time   string `json:"time"`
	Tool   string `json:"tool"`
	Target string `json:"target,omitempty"`
	Env    string `json:"env,omitempty"`
	OK     bool   `json:"ok"`
	Code   string `json:"code,omitempty"`
	MS     int64  `json:"ms"`
	Bytes  int    `json:"bytes"`
}

// audit appends e to the log in the workspace's folder. A log that cannot be written is not a reason to fail the call.
func (s *mcpScope) audit(e auditEntry) {
	dir := workspace.Dir(s.w.opts.Paths, s.w.opts.Name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	line, err := json.Marshal(e)
	if err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, mcpAuditFile), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }() // the line is written; a failed close loses nothing the caller needs
	_, _ = f.Write(append(line, '\n'))
}

// targetOf names what a call acted on, for the audit log: the request or flow, never an argument that may be a value.
func targetOf(raw json.RawMessage) (target, env string) {
	var a struct {
		Request, Flow, Notebook, Env string
	}
	_ = json.Unmarshal(raw, &a) // a call that does not parse was refused before it got here
	return strings.TrimSpace(a.Request + a.Flow + a.Notebook), a.Env
}

// envVisible says whether what a stored run or response of environment env holds may be shown: the same allowlist as a send,
// and a record with no environment is shown.
func (s *mcpScope) envVisible(c model.Collection, env string) bool {
	if env == "" {
		return true
	}
	_, f := s.env(c, env)
	return f == nil
}
