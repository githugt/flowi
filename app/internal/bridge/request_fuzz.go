// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// planTimeout is how long a plan may take: it sends nothing, it only renders the request.
const planTimeout = 30 * time.Second

// Fuzz sends the open request, as it is now, with at most count bad bodies in all (0: the step's own default; not a
// number for each field), made from its good one and steered by places (none: every field gets the built-in values), and says which of them broke what expect asks for (see vm.FuzzNoServerError and vm.FuzzRejected). It sends
// to the environment selected in the window. In a protected environment it asks first: without confirmed it sends nothing
// and answers with the question (Ask), since a bad body can change data on a server that matters.
// One fuzz runs per request at a time; CancelFuzz stops it.
func (s *RequestService) Fuzz(node string, count int, expect string, places []vm.FuzzPlace, confirmed bool) (vm.FuzzResult, error) {
	return s.fuzz(node, count, expect, places, "", confirmed)
}

// FuzzAgain sends one bad body again, by the name a failure gave it, and says whether it still breaks. It asks first
// in a protected environment, as Fuzz does.
func (s *RequestService) FuzzAgain(node, name, expect string, places []vm.FuzzPlace, confirmed bool) (vm.FuzzResult, error) {
	return s.fuzz(node, 0, expect, places, name, confirmed)
}

func (s *RequestService) fuzz(node string, count int, expect string, places []vm.FuzzPlace, only string, confirmed bool) (vm.FuzzResult, error) {
	var (
		draft     model.Request
		target    flowi.RequestTarget
		env       string
		protected bool
		found     bool
	)
	s.app.actor.Do(func() {
		if o, ok := s.reqs[node]; ok {
			draft, target, found = o.req.Draft(), o.req.Target(), true
		}
		env = s.app.workspace.SelectedEnv()
		protected = slices.Contains(s.app.workspace.ProtectedEnvs(), env)
	})
	if !found {
		return vm.FuzzResult{}, errors.New("the request is not open")
	}
	if protected && !confirmed {
		return vm.FuzzResult{Ask: fmt.Sprintf("%s is a protected environment. Bad bodies can break or change what is there, so this asks first. Send them to %s anyway?", cmp.Or(env, "This environment"), cmp.Or(env, "it"))}, nil
	}
	key := "fuzz:" + node
	ctx, finish, err := s.app.matrices.begin(key)
	if err != nil {
		return vm.FuzzResult{}, errors.New("this request is already being fuzzed: cancel it or wait for it to end")
	}
	defer finish()
	return vm.RunFuzz(ctx, s.app.backend, target.Collection, draft, count, expect, places, only, flowi.RunOptions{Env: env, Trigger: "app"})
}

// FuzzPlan says what Fuzz would send for the open request and these places, without sending anything: the places of the
// body that can be tried, and each bad body in the order it would be sent. A request with no JSON body, or a place that
// cannot be used, comes back with the reason in Problem.
func (s *RequestService) FuzzPlan(node string, places []vm.FuzzPlace) (vm.FuzzPlan, error) {
	var (
		draft  model.Request
		target flowi.RequestTarget
		env    string
		found  bool
	)
	s.app.actor.Do(func() {
		if o, ok := s.reqs[node]; ok {
			draft, target, found = o.req.Draft(), o.req.Target(), true
		}
		env = s.app.workspace.SelectedEnv()
	})
	if !found {
		return vm.FuzzPlan{}, errors.New("the request is not open")
	}
	ctx, cancel := context.WithTimeout(context.Background(), planTimeout)
	defer cancel()
	return vm.PlanFuzz(ctx, s.app.backend, target.Collection, draft, places, flowi.RunOptions{Env: env, Trigger: "app"})
}

// CancelFuzz stops the fuzz of the request, if one is running. The case in flight is aborted and no other is sent.
func (s *RequestService) CancelFuzz(node string) { s.app.matrices.cancel("fuzz:" + node) }
