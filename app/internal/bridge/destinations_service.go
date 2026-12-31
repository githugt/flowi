// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// Destinations is the library's places a run's report is sent, kept in a collection's flowi.yaml.
type Destinations interface {
	SetDestinations(collection model.ID, dests []model.Destination, o flowi.SaveOptions) error
	TestDestination(ctx context.Context, collection model.ID, name, env string) (flowi.DestinationTest, error)
}

// WithDestinations lets the window change the destinations of a collection and test them.
func WithDestinations(d Destinations) Option {
	return func(o *appOptions) { o.destinations = d }
}

var errNoDestinations = errors.New("destinations cannot be changed here")

// testTimeout is how long a test send may take: a receiver that does not answer must not hold the screen.
const testTimeout = 30 * time.Second

// DestinationView is one place a report is sent. The address and key are templates that read a secret, so what the
// screen shows and writes is the reference, never the value.
type DestinationView struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Kind        string   `json:"kind"`
	URL         string   `json:"url"`
	Key         string   `json:"key"`
	Request     string   `json:"request"`
	Severity    string   `json:"severity"`
	Uses        []string `json:"uses"` // the flows with a Report step for it; filled in by State, ignored by Save
	// Note is a warning about the row as it stands ("" for none); filled in by State, ignored by Save.
	Note string `json:"note"`
	// Flows counts the flows that report to it, and LastTest is how the last test sent from this window went (nil
	// before one, or when the destination was changed since). Both are filled in by State, ignored by Save.
	Flows    int                  `json:"flows"`
	LastTest *DestinationLastTest `json:"lastTest"`
}

// DestinationLastTest is how the last test of a destination ended.
type DestinationLastTest struct {
	Sent    bool   `json:"sent"`
	Problem string `json:"problem"`
}

// DestinationScopeView is the destinations of one collection.
type DestinationScopeView struct {
	Scope        string            `json:"scope"` // the collection's id
	Label        string            `json:"label"`
	Destinations []DestinationView `json:"destinations"`
	// Requests are the requests a destination of kind request can send.
	Requests []string `json:"requests"`
}

// DestinationsView is the Destinations screen.
type DestinationsView struct {
	Scopes []DestinationScopeView `json:"scopes"`
	Kinds  []vm.DestinationKind   `json:"kinds"`
	// Severities are the severities a kind that ranks failures offers.
	Severities []string `json:"severities"`
}

// DestinationTestView is how a test send ended.
type DestinationTestView struct {
	Sent    bool   `json:"sent"`
	Problem string `json:"problem"`
}

// DestinationsService adds, edits, deletes and tests the destinations of the collections.
type DestinationsService struct {
	app *App
	// tested keeps how the last test of each destination went, for as long as the window is open. It is read while a
	// view is built and written when a test ends, which are different goroutines.
	mu     sync.Mutex
	tested map[string]testedDestination
}

// testedDestination is a test's outcome with what was tested: a destination changed since has not been tested.
type testedDestination struct {
	of   model.Destination
	went DestinationLastTest
}

func newDestinationsService(a *App) *DestinationsService {
	s := &DestinationsService{app: a, tested: map[string]testedDestination{}}
	a.workspace.OnChange(func() { a.emit("destinations", s.view()) })
	return s
}

// State is every destination; it arrives again as the "destinations" event when the workspace reloads.
func (s *DestinationsService) State() DestinationsView {
	var v DestinationsView
	s.app.actor.Do(func() { v = s.view() })
	return v
}

func (s *DestinationsService) view() DestinationsView {
	v := DestinationsView{Scopes: []DestinationScopeView{}, Kinds: vm.DestinationKinds(), Severities: model.Severities()}
	for _, c := range s.app.workspace.Collections() {
		if c.Manifest.Name == "" || strings.HasPrefix(string(c.Manifest.ID), "scratch") {
			continue
		}
		scope := DestinationScopeView{Scope: string(c.Manifest.ID), Label: c.Manifest.Name, Destinations: []DestinationView{}, Requests: vm.DestinationRequests(c)}
		for _, d := range c.Manifest.Destinations {
			row := destinationView(d, vm.DestinationUses(c, d.Name))
			row.Flows, row.LastTest = vm.DestinationFlows(c, d.Name), s.lastTest(c.Manifest.ID, d)
			scope.Destinations = append(scope.Destinations, row)
		}
		v.Scopes = append(v.Scopes, scope)
	}
	return v
}

func destinationView(d model.Destination, uses []string) DestinationView {
	return DestinationView{
		Name: d.Name, Description: d.Description, Kind: d.Kind, URL: d.URL, Key: d.Key, Request: d.Request, Severity: d.Severity,
		Uses: nonNil(uses), Note: vm.DestinationNote(d),
	}
}

func destinationOf(v DestinationView) model.Destination {
	return model.Destination{
		Name: strings.TrimSpace(v.Name), Description: v.Description, Kind: v.Kind, URL: strings.TrimSpace(v.URL),
		Key: strings.TrimSpace(v.Key), Request: strings.TrimSpace(v.Request), Severity: v.Severity,
	}
}

// Save replaces the destinations of a collection with rows. One that cannot be used is refused with the reason.
// needsConfirm is true when flowi.yaml has comments that writing would drop: ask, then call again with dropComments.
func (s *DestinationsService) Save(scope string, rows []DestinationView, dropComments bool) (needsConfirm bool, err error) {
	if s.app.destinations == nil {
		return false, errNoDestinations
	}
	dests := make([]model.Destination, 0, len(rows))
	for _, r := range rows {
		dests = append(dests, destinationOf(r))
	}
	err = s.app.destinations.SetDestinations(model.ID(scope), dests, flowi.SaveOptions{DropComments: dropComments})
	if vm.IsDropsComments(err) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("saving the destinations: %s", vm.ErrorText(err))
	}
	return false, nil
}

// Test sends one sample message to the destination called name, reading its address and key as a run would. The sample
// says a run passed, so an incident service closes an incident and never opens one: a test pages nobody.
func (s *DestinationsService) Test(scope, name string) DestinationTestView {
	if s.app.destinations == nil {
		return DestinationTestView{Problem: errNoDestinations.Error()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()
	got, err := s.app.destinations.TestDestination(ctx, model.ID(scope), name, "")
	out := DestinationTestView{Sent: got.Sent, Problem: got.Problem}
	if err != nil {
		out = DestinationTestView{Problem: vm.ErrorText(err)}
	}
	s.remember(model.ID(scope), name, out)
	return out
}

// SecretState says how the secret a typed address or key reads stands: "found", "unset", "unknown", or "" when it reads
// none or the secrets cannot be listed.
func (s *DestinationsService) SecretState(value string) string {
	secrets, err := s.app.backend.Secrets()
	if err != nil {
		return ""
	}
	return vm.SecretRefState(value, secrets)
}

// remember keeps how a test went against the destination as it was tested, and sends the screen the result.
func (s *DestinationsService) remember(collection model.ID, name string, got DestinationTestView) {
	s.app.actor.Do(func() {
		for _, c := range s.app.workspace.Collections() {
			if c.Manifest.ID != collection {
				continue
			}
			if d, ok := c.Manifest.Destination(name); ok {
				s.mu.Lock()
				s.tested[string(collection)+"/"+name] = testedDestination{of: d, went: DestinationLastTest(got)}
				s.mu.Unlock()
				s.app.emit("destinations", s.view())
			}
		}
	})
}

func (s *DestinationsService) lastTest(collection model.ID, d model.Destination) *DestinationLastTest {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tested[string(collection)+"/"+d.Name]
	if !ok || t.of != d {
		return nil
	}
	went := t.went
	return &went
}
