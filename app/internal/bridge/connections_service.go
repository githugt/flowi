// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"errors"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// Connections is the library's named services, kept apart as the collection variables are: the ones of the workspace
// file, and the ones a collection's flowi.yaml holds.
type Connections interface {
	WorkspaceConnections() []model.Connection
	SetWorkspaceConnections(conns []model.Connection, o flowi.SaveOptions) error
	SetCollectionConnections(collection model.ID, conns []model.Connection, o flowi.SaveOptions) error
}

// WithConnections lets the window change the connections of a collection and of the workspace.
func WithConnections(c Connections) Option {
	return func(o *appOptions) { o.connections = c }
}

var errNoConnections = errors.New("connections cannot be changed here")

// WorkspaceScope is the scope of the connections every collection can use.
const WorkspaceScope = "workspace"

// NamedConnectionView is a service that requests start their address with. A request holds the address itself and
// notes the name; the connection's address is what it was written from.
type NamedConnectionView struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	URL         string   `json:"url"`
	Auth        string   `json:"auth"`
	Uses        []string `json:"uses"` // the requests that use it; filled in by State, ignored by Save
	// Kind and Protocol are what the address speaks ("postgres", "PostgreSQL"), with the chosen environment's values in
	// it; filled in by State, ignored by Save.
	Kind     string `json:"kind"`
	Protocol string `json:"protocol"`
}

// ConnectionScopeView is the connections of one place: the workspace, or a collection.
type ConnectionScopeView struct {
	Scope       string                `json:"scope"` // WorkspaceScope or the collection's id
	Label       string                `json:"label"`
	Connections []NamedConnectionView `json:"connections"`
	// Auths are the named authentications a connection of this scope can name (a workspace connection names the one a
	// collection has under that name, so it lists every collection's).
	Auths []string `json:"auths"`
}

// ConnectionsView is the Connections screen.
type ConnectionsView struct {
	Scopes []ConnectionScopeView `json:"scopes"`
}

// ConnectionChoice is a connection offered where an address is typed.
type ConnectionChoice struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// URL is the address, as it is written (it may read {{env.…}}).
	URL string `json:"url"`
	// Where is the collection it belongs to ("" for the workspace's).
	Where string `json:"where"`
}

// ConnectionsService adds, edits and deletes the named connections of the workspace and of its collections.
type ConnectionsService struct{ app *App }

func newConnectionsService(a *App) *ConnectionsService {
	s := &ConnectionsService{app: a}
	a.workspace.OnChange(func() { a.emit("connections", s.view()) })
	return s
}

// State is every connection; it arrives again as the "connections" event when the workspace reloads.
func (s *ConnectionsService) State() ConnectionsView {
	var v ConnectionsView
	s.app.actor.Do(func() { v = s.view() })
	return v
}

func (s *ConnectionsService) shared() []model.Connection {
	if s.app.connections == nil {
		return nil
	}
	return s.app.connections.WorkspaceConnections()
}

func (s *ConnectionsService) view() ConnectionsView {
	cols := s.app.workspace.Collections()
	shared := s.shared()
	v := ConnectionsView{Scopes: []ConnectionScopeView{}}
	env := s.envVars()
	everywhere := ConnectionScopeView{Scope: WorkspaceScope, Label: "Every collection", Connections: []NamedConnectionView{}, Auths: []string{}}
	for _, c := range shared {
		everywhere.Connections = append(everywhere.Connections, namedConnectionView(c, vm.ConnectionUses(cols, "", c), env))
	}
	v.Scopes = append(v.Scopes, everywhere)
	for _, c := range cols {
		if c.Manifest.Name == "" || strings.HasPrefix(string(c.Manifest.ID), "scratch") {
			continue
		}
		scope := ConnectionScopeView{Scope: string(c.Manifest.ID), Label: c.Manifest.Name, Connections: []NamedConnectionView{}, Auths: []string{}}
		for _, a := range c.Auths {
			scope.Auths = append(scope.Auths, a.Name)
			if !slices.Contains(everywhere.Auths, a.Name) {
				everywhere.Auths = append(everywhere.Auths, a.Name)
			}
		}
		for _, x := range c.Manifest.Connections {
			scope.Connections = append(scope.Connections, namedConnectionView(x, vm.ConnectionUses(cols, c.Manifest.ID, x), env))
		}
		v.Scopes = append(v.Scopes, scope)
	}
	v.Scopes[0] = everywhere
	return v
}

func namedConnectionView(c model.Connection, uses []string, env []model.EnvVar) NamedConnectionView {
	kind := vm.KindOfAddress(vm.ExpandEnv(c.URL, env))
	return NamedConnectionView{Name: c.Name, Description: c.Description, URL: c.URL, Auth: c.Auth, Uses: nonNil(uses), Kind: kind.ID, Protocol: kind.Label}
}

// envVars are the variables of the chosen environment, from the first collection that has one of that name.
func (s *ConnectionsService) envVars() []model.EnvVar {
	selected := s.app.workspace.SelectedEnv()
	for _, c := range s.app.workspace.Collections() {
		for _, e := range c.Environments {
			if e.Name == selected {
				return e.Vars
			}
		}
	}
	return nil
}

// ConnectionGuess is what an address being typed looks like.
type ConnectionGuess struct {
	Kind     string `json:"kind"`
	Protocol string `json:"protocol"`
	Name     string `json:"name"` // a name to start with, "" when the address has no host yet
}

// Guess reads the protocol of an address as it is typed, and suggests a name for it.
func (s *ConnectionsService) Guess(url string) ConnectionGuess {
	kind := vm.KindOfAddress(url)
	return ConnectionGuess{Kind: kind.ID, Protocol: kind.Label, Name: vm.SuggestConnectionName(url)}
}

// Dial opens a network connection, as net.Dialer.DialContext does.
type Dial func(ctx context.Context, network, address string) (net.Conn, error)

// WithDial sets how Check tries a connection. The default is a plain TCP connection.
func WithDial(d Dial) Option {
	return func(o *appOptions) { o.dial = d }
}

// ConnectionReach is whether the service of one connection answered.
type ConnectionReach struct {
	Scope string `json:"scope"`
	Name  string `json:"name"`
	State string `json:"state"` // up, down or unknown
	// Detail says what was tried, or why nothing could be.
	Detail string `json:"detail"`
}

// reachTimeout bounds how long one service is waited for.
const reachTimeout = 3 * time.Second

// Check opens a TCP connection to the host and port of every connection, with the chosen environment's values in its
// address, and closes it at once. Nothing is sent and nothing signs in. A proxy is not used.
func (s *ConnectionsService) Check() []ConnectionReach {
	targets := []ConnectionReach{}
	var urls []string
	var env []model.EnvVar
	s.app.actor.Do(func() {
		env = s.envVars()
		for _, scope := range s.view().Scopes {
			for _, c := range scope.Connections {
				targets = append(targets, ConnectionReach{Scope: scope.Scope, Name: c.Name, State: "unknown"})
				urls = append(urls, c.URL)
			}
		}
	})
	dial := s.app.dial
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	var wg sync.WaitGroup
	for i := range targets {
		address, err := vm.DialAddress(vm.ExpandEnv(urls[i], env))
		if err != nil {
			targets[i].Detail = "Not tried: " + err.Error() + "."
			continue
		}
		wg.Go(func() { reach(&targets[i], dial, address) })
	}
	wg.Wait()
	return targets
}

// reach opens and closes one connection and writes what happened into r.
func reach(r *ConnectionReach, dial Dial, address string) {
	ctx, cancel := context.WithTimeout(context.Background(), reachTimeout)
	defer cancel()
	conn, err := dial(ctx, "tcp", address)
	if err != nil {
		r.State, r.Detail = "down", "No connection to "+address+"."
		return
	}
	_ = conn.Close() // only whether it opened matters
	r.State, r.Detail = "up", address+" accepted a connection."
}

func namedConnectionOf(v NamedConnectionView) model.Connection {
	return model.Connection{Name: strings.TrimSpace(v.Name), Description: v.Description, URL: strings.TrimSpace(v.URL), Auth: v.Auth}
}

// Save replaces the connections of a scope (WorkspaceScope, or a collection's id) with rows, and carries a changed address
// into the requests that use the connection. A connection that cannot be used is refused with the reason. needsConfirm is
// true when a file that would be written has comments that writing would drop: ask, then call again with dropComments.
func (s *ConnectionsService) Save(scope string, rows []NamedConnectionView, dropComments bool) (needsConfirm bool, err error) {
	if s.app.connections == nil {
		return false, errNoConnections
	}
	conns := make([]model.Connection, 0, len(rows))
	for _, r := range rows {
		conns = append(conns, namedConnectionOf(r))
	}
	if scope == WorkspaceScope {
		err = s.app.connections.SetWorkspaceConnections(conns, flowi.SaveOptions{DropComments: dropComments})
	} else {
		err = s.app.connections.SetCollectionConnections(model.ID(scope), conns, flowi.SaveOptions{DropComments: dropComments})
	}
	if vm.IsDropsComments(err) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("saving the connections: %s", vm.ErrorText(err))
	}
	return false, nil
}

var requestRow = regexp.MustCompile(`^[rf]:([^:]+):`)

// ForRequest lists the connections the request (or flow) of a tab can use: its collection's, then the workspace's. They
// are what the address box offers while it is empty.
func (s *ConnectionsService) ForRequest(node string) []ConnectionChoice {
	out := []ConnectionChoice{}
	s.app.actor.Do(func() {
		m := requestRow.FindStringSubmatch(node)
		if m == nil {
			return
		}
		for _, c := range s.app.workspace.Collections() {
			if string(c.Manifest.ID) != m[1] {
				continue
			}
			for _, x := range vm.ConnectionChoices(c, s.shared()) {
				where := ""
				if slices.ContainsFunc(c.Manifest.Connections, func(y model.Connection) bool { return y.Name == x.Name }) {
					where = c.Manifest.Name
				}
				out = append(out, ConnectionChoice{Name: x.Name, Description: x.Description, URL: x.URL, Where: where})
			}
		}
	})
	return out
}
