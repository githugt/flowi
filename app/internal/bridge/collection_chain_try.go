// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// "Try on staging" sends the draft chain for real, with an environment the person picks, before any file is written. It
// runs the draft through the library's TryFlow, which keeps no flow, no saved run and no activity of it (see
// flowi.Workspace.TryFlow), and reads the answer back as one line per step: how it ended, how long it took, and the
// value each mapping gave to the step that reads it.

// maxTryValue is how many characters of a value the dialog shows: a token or a body field can be long.
const maxTryValue = 160

// maskedValue stands for a value the dialog does not show.
const maskedValue = "••••••"

// ChainTryValue is the value one input of a step took from the run.
type ChainTryValue struct {
	Input  string `json:"input"`
	From   string `json:"from"`   // where it was read: nodes.create.body.id, inputs.email
	Value  string `json:"value"`  // as the run worked it out, cut when long; masked when it looks like a credential
	Masked bool   `json:"masked"` // the value is hidden: a secret the run knows, or a name that says credential
	Seen   bool   `json:"seen"`   // false when the run never worked it out (it stopped first, or the field is not there)
}

// ChainTryStep is how one step of the chain got on.
type ChainTryStep struct {
	ID      string          `json:"id"`
	Request string          `json:"request"`
	Name    string          `json:"name"`
	Status  string          `json:"status"`  // "" for a step the run did not reach, then running, passed, failed, error, skipped or cancelled
	Millis  int64           `json:"millis"`  // how long it took; 0 when it did not run
	Sent    string          `json:"sent"`    // "POST https://staging.example.test/orders"; "" when it sent nothing
	HTTP    int             `json:"http"`    // the response's status; 0 when none came back
	Problem string          `json:"problem"` // why it did not pass
	Code    string          `json:"code"`    // the diagnostic behind the problem, when there is one
	Values  []ChainTryValue `json:"values"`  // what each mapping gave this step
	Writes  string          `json:"writes"`  // how it changes data, as the plan says ("" for a read)
	Cleanup bool            `json:"cleanup"` // a cleanup step the person added
}

// ChainTry is what trying the draft did.
type ChainTry struct {
	Key         string         `json:"key"`
	Environment string         `json:"environment"` // where it ran; "" when the library's default was used
	Status      string         `json:"status"`      // passed, failed, error or cancelled
	Millis      int64          `json:"millis"`
	Steps       []ChainTryStep `json:"steps"`
	// Stopped says why the run did not reach the end, naming the first step that failed: "Stopped at step 2, Create,
	// because …". "" for a run that passed.
	Stopped string `json:"stopped"`
	// Note says what the run did to the server that is still there: a write that went through, and whether a cleanup
	// step undid it.
	Note string `json:"note"`
}

// ChainTryProgress is the "chaintry" event: one step of the try that started or ended. It carries no value: values
// are only in the answer of TryChain, never in an event.
type ChainTryProgress struct {
	Key    string `json:"key"`
	ID     string `json:"id"`
	Status string `json:"status"`
	Millis int64  `json:"millis"`
}

// tryWire is one value a step reads from earlier steps or from the flow's inputs, and the output declared to read it
// back after the run.
type tryWire struct {
	step   string // the step's id
	input  string
	expr   string // {{nodes.create.body.id}}
	output string // the name of the output that carries it
}

func chainTryKey(collection, request string) string { return "chain:" + collection + ":" + request }

// chainTryFlow is the flow the chain stands for, with an output declared for each value a step takes from another (the
// run reports them as it ends, masked, whether or not it got to the end). The outputs exist only in this run: the
// flow Create writes has none.
func chainTryFlow(c model.Collection, chain Chain, name string) (model.Flow, []tryWire) {
	f := buildChain(c, chain, name, false)
	var wires []tryWire
	for _, step := range chain.Steps {
		for _, in := range step.Inputs {
			if in.Chosen.Kind != chainFromStep && in.Chosen.Kind != chainFromFlow {
				continue
			}
			w := tryWire{step: step.ID, input: in.Name, expr: in.Expr, output: "wire" + strconv.Itoa(len(wires)+1)}
			wires = append(wires, w)
			f.Outputs = append(f.Outputs, model.Output{Name: w.output, Value: w.expr})
		}
	}
	return f, wires
}

// TryChainWrites says which steps trying the draft would send that change data, one plain line each, none when it only
// reads. The window asks before it runs them in a protected environment, as it does before a flow's run.
func (s *CollectionService) TryChainWrites(collection, request string, choices ChainChoices) ([]string, error) {
	w, goal, err := s.chainWorldOf(collection, request)
	if err != nil {
		return nil, err
	}
	flow, _, err := s.tryDraftOf(w, goal, choices)
	if err != nil {
		return nil, err
	}
	writes, err := s.app.backend.DraftFlowWrites(w.Collection.Manifest.ID, flow)
	if err != nil {
		return nil, err
	}
	return append([]string{}, vm.WriteLines(writes)...), nil
}

// tryDraftOf works out the chain from the choices and the flow to try, or says why there is nothing to try yet.
func (s *CollectionService) tryDraftOf(w chainWorld, goal model.Request, choices ChainChoices) (model.Flow, tryChain, error) {
	name := strings.TrimSpace(choices.Name)
	if name == "" {
		name = suggestedChainName(w.Collection, goal)
	}
	chain := firstRowOnly(chainOf(w, goal, choices))
	switch {
	case chain.Choices > 0:
		return model.Flow{}, tryChain{}, tryRefusal(choicesLeft(chain))
	case len(chain.Steps) == 0:
		return model.Flow{}, tryChain{}, tryRefusal("There is nothing to try: that request is not in the collection.")
	}
	f, wires := chainTryFlow(w.Collection, chain, name)
	return f, tryChain{chain: chain, wires: wires, drafts: draftRequests(chainEdits(w, chain))}, nil
}

// tryRefusal is a reason shown to the person as it is: a sentence, not a Go error string.
func tryRefusal(sentence string) error { return errors.New(sentence) }

// tryChain is the chain being tried and how its values are read back.
type tryChain struct {
	chain Chain
	wires []tryWire
	// drafts are the requests as Create would rewrite them: a try sends these, so the values the steps pass on are
	// really sent, and nothing is written.
	drafts []model.Request
}

// TryChain sends the draft chain for real against environment env ("" is the one selected in the window) and answers
// when it has ended: each step's status, time and values, and where it stopped. It writes no flow, keeps no run and
// leaves no activity. One try runs per request at a time; CancelTryChain stops it.
//
// The window asks first when env is protected and a step changes data (TryChainWrites gives the lines) and then passes
// confirmed. Without it a protected environment with a writing step is refused here too, so a caller that forgot to ask
// cannot send. A flow input with no value, a missing environment or a step that does not validate is refused with the
// reason before anything is sent.
func (s *CollectionService) TryChain(collection, request string, choices ChainChoices, env string, confirmed bool) (ChainTry, error) {
	w, goal, err := s.chainWorldOf(collection, request)
	if err != nil {
		return ChainTry{}, err
	}
	flow, tc, err := s.tryDraftOf(w, goal, choices)
	if err != nil {
		return ChainTry{}, err
	}
	var protected bool
	s.app.actor.Do(func() {
		env = cmp.Or(env, s.app.workspace.SelectedEnv())
		protected = slices.Contains(s.app.workspace.ProtectedEnvs(), env)
	})
	if err := s.refuseUnconfirmed(w.Collection.Manifest.ID, flow, env, protected, confirmed); err != nil {
		return ChainTry{}, err
	}
	key := chainTryKey(collection, request)
	ctx, finish, err := s.app.matrices.begin(key)
	if err != nil {
		return ChainTry{}, errors.New("this chain is already running: cancel it or wait for it to end")
	}
	defer finish()
	progress := func(st vm.TryStep) {
		s.app.emit("chaintry", ChainTryProgress{Key: key, ID: st.Node, Status: st.Status, Millis: st.Duration.Milliseconds()})
	}
	res, err := vm.RunTry(ctx, s.app.backend, w.Collection.Manifest.ID, flow, flowi.RunOptions{Env: env, Trigger: "app", DraftRequests: tc.drafts}, progress)
	if err != nil {
		return ChainTry{}, err
	}
	s.tries.put(key, tryMemo{res: res, env: env, steps: chainStepIDs(tc.chain)})
	return chainTryView(key, env, tc, res), nil
}

// tryMemo is the last try of a chain, kept so a cleanup can run after it: what each step that passed produced, and which
// steps the chain had, so a cleanup is only run for the chain that was tried. It never leaves the app.
type tryMemo struct {
	res   vm.TryResult
	env   string
	steps []string
}

// tryMemory holds the newest try of each chain, by chainTryKey, for as long as the app runs.
type tryMemory struct {
	mu    sync.Mutex
	tries map[string]tryMemo
}

func (m *tryMemory) put(key string, t tryMemo) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.tries == nil {
		m.tries = map[string]tryMemo{}
	}
	m.tries[key] = t
}

func (m *tryMemory) get(key string) (tryMemo, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tries[key]
	return t, ok
}

func chainStepIDs(c Chain) []string {
	ids := make([]string, len(c.Steps))
	for i, st := range c.Steps {
		ids[i] = st.ID
	}
	return ids
}

// cleanupIDs are the steps of the chain the person added as cleanup.
func cleanupIDs(c Chain) []string {
	var ids []string
	for _, st := range c.Steps {
		if st.Cleanup {
			ids = append(ids, st.ID)
		}
	}
	return ids
}

// RunChainCleanup runs the cleanup steps of a chain whose try stopped before them, with what the steps that went
// through produced (the id a create gave, say), so data the try wrote is not left on the server. It runs only the cleanup
// steps: nothing else is sent again. It answers as TryChain does, the first try's steps with the cleanup's result in place
// of "not reached".
//
// It is refused when there was no try of this chain, when the chain has changed since, when it has no cleanup step or
// when the try went all the way (the cleanup ran then). Like a try, it asks first in a protected environment, naming
// the cleanup steps' writes; without confirmed it is refused there too.
//
// Before: a try that failed halfway left what it had created on the server, and the note said "nothing was undone" with
// no way to undo it from the dialog.
func (s *CollectionService) RunChainCleanup(collection, request string, choices ChainChoices, env string, confirmed bool) (ChainTry, error) {
	w, goal, err := s.chainWorldOf(collection, request)
	if err != nil {
		return ChainTry{}, err
	}
	flow, tc, err := s.tryDraftOf(w, goal, choices)
	if err != nil {
		return ChainTry{}, err
	}
	key := chainTryKey(collection, request)
	memo, ok := s.tries.get(key)
	ids := cleanupIDs(tc.chain)
	switch {
	case !ok || !slices.Equal(memo.steps, chainStepIDs(tc.chain)):
		return ChainTry{}, tryRefusal("The chain changed since it was tried, so there is nothing to clean up from. Try it again.")
	case len(ids) == 0:
		return ChainTry{}, tryRefusal("This chain has no cleanup step.")
	case memo.res.Status == string(engine.StatusPassed):
		return ChainTry{}, tryRefusal("The try went all the way, so its cleanup step already ran.")
	}
	env = cmp.Or(env, memo.env)
	if err := s.refuseUnconfirmedCleanup(w.Collection.Manifest.ID, flow, ids, env, confirmed); err != nil {
		return ChainTry{}, err
	}
	ctx, finish, err := s.app.matrices.begin(key)
	if err != nil {
		return ChainTry{}, errors.New("this chain is already running: cancel it or wait for it to end")
	}
	defer finish()
	progress := func(st vm.TryStep) {
		s.app.emit("chaintry", ChainTryProgress{Key: key, ID: st.Node, Status: st.Status, Millis: st.Duration.Milliseconds()})
	}
	prior, vars := memo.res.CleanupSeed(ids)
	opts := flowi.RunOptions{Env: env, Trigger: "app", Only: ids, Prior: prior, PriorVars: vars, Purpose: engine.PurposeStep, DraftRequests: tc.drafts}
	later, err := vm.RunTry(ctx, s.app.backend, w.Collection.Manifest.ID, flow, opts, progress)
	if err != nil {
		return ChainTry{}, err
	}
	merged := memo.res.WithStepsFrom(later)
	s.tries.put(key, tryMemo{res: merged, env: env, steps: memo.steps})
	return chainTryView(key, env, tc, merged), nil
}

// refuseUnconfirmedCleanup is refuseUnconfirmed for a run of just the cleanup steps: it asks about, and lists, only
// their writes. When the writes cannot be told it asks as well.
func (s *CollectionService) refuseUnconfirmedCleanup(collection model.ID, flow model.Flow, ids []string, env string, confirmed bool) error {
	var protected bool
	s.app.actor.Do(func() { protected = slices.Contains(s.app.workspace.ProtectedEnvs(), env) })
	if !protected || confirmed {
		return nil
	}
	writes, err := s.app.backend.DraftFlowWrites(collection, flow)
	if err == nil && !slices.ContainsFunc(writes, func(w flowi.FlowWrite) bool { return slices.Contains(ids, w.Step) }) {
		return nil
	}
	return fmt.Errorf("%s is a protected environment and the cleanup changes data there, so it asks first: confirm to run it", env)
}

// TryChainCleanupWrites says which cleanup steps of the chain change data, one plain line each, for the question before
// running them in a protected environment.
func (s *CollectionService) TryChainCleanupWrites(collection, request string, choices ChainChoices) ([]string, error) {
	w, goal, err := s.chainWorldOf(collection, request)
	if err != nil {
		return nil, err
	}
	flow, tc, err := s.tryDraftOf(w, goal, choices)
	if err != nil {
		return nil, err
	}
	writes, err := s.app.backend.DraftFlowWrites(w.Collection.Manifest.ID, flow)
	if err != nil {
		return nil, err
	}
	ids := cleanupIDs(tc.chain)
	return append([]string{}, vm.WriteLines(slices.DeleteFunc(slices.Clone(writes), func(w flowi.FlowWrite) bool { return !slices.Contains(ids, w.Step) }))...), nil
}

// refuseUnconfirmed stops a try in a protected environment that has not been confirmed and would change data. When the
// steps that write cannot be told, it is refused too: an unchecked send never goes through unasked.
func (s *CollectionService) refuseUnconfirmed(collection model.ID, flow model.Flow, env string, protected, confirmed bool) error {
	if !protected || confirmed {
		return nil
	}
	writes, err := s.app.backend.DraftFlowWrites(collection, flow)
	if err == nil && len(writes) == 0 {
		return nil
	}
	return fmt.Errorf("%s is a protected environment and this chain changes data there, so it asks first: confirm to run it", env)
}

// CancelTryChain stops the try running for the request, if there is one. The step in flight is aborted and nothing after
// it is sent; the answer of TryChain then says it was cancelled.
func (s *CollectionService) CancelTryChain(collection, request string) {
	s.app.matrices.cancel(chainTryKey(collection, request))
}

// lookDraft is the flow that sends the request at path, with whatever it needs first, to see what it returns.
func (s *CollectionService) lookDraft(collection, request, path string, choices ChainChoices) (chainWorld, model.Flow, Chain, error) {
	w, _, err := s.chainWorldOf(collection, request)
	if err != nil {
		return w, model.Flow{}, Chain{}, err
	}
	source, ok := requestsByPath(w.Collection)[path]
	if !ok {
		return w, model.Flow{}, Chain{}, fmt.Errorf("request %q is not in %s", path, w.Collection.Manifest.Name)
	}
	chain := chainOf(w, source, ChainChoices{Picks: choices.Picks, Inputs: choices.Inputs, Check: chosenNone, Trigger: chosenNone})
	if chain.Choices > 0 {
		return w, model.Flow{}, chain, tryRefusal(choicesLeft(chain))
	}
	return w, chainFlow(w.Collection, chain, "look"), chain, nil
}

// LookChainWrites says which steps LookChain would send that change data, for the question before it runs them in a
// protected environment.
func (s *CollectionService) LookChainWrites(collection, request, path string, choices ChainChoices) ([]string, error) {
	w, flow, _, err := s.lookDraft(collection, request, path, choices)
	if err != nil {
		return nil, err
	}
	writes, err := s.app.backend.DraftFlowWrites(w.Collection.Manifest.ID, flow)
	if err != nil {
		return nil, err
	}
	return append([]string{}, vm.WriteLines(writes)...), nil
}

// LookChain sends the request at path (a list, a query, a message to wait for) with what it needs first, and remembers
// what it returned, so the next plan of the chain can say which field holds a value. Like TryChain it keeps no flow
// and no run, asks first in a protected environment (confirmed), and CancelTryChain stops it.
//
// Before: a source that had never been sent could not be wired at all, and the dialog said to go and send it by hand.
func (s *CollectionService) LookChain(collection, request, path string, choices ChainChoices, env string, confirmed bool) (ChainLook, error) {
	w, flow, chain, err := s.lookDraft(collection, request, path, choices)
	if err != nil {
		return ChainLook{}, err
	}
	var protected bool
	s.app.actor.Do(func() {
		env = cmp.Or(env, s.app.workspace.SelectedEnv())
		protected = slices.Contains(s.app.workspace.ProtectedEnvs(), env)
	})
	if err := s.refuseUnconfirmed(w.Collection.Manifest.ID, flow, env, protected, confirmed); err != nil {
		return ChainLook{}, err
	}
	ctx, finish, err := s.app.matrices.begin(chainTryKey(collection, request))
	if err != nil {
		return ChainLook{}, errors.New("this chain is already running: cancel it or wait for it to end")
	}
	defer finish()
	res, err := vm.RunTry(ctx, s.app.backend, w.Collection.Manifest.ID, flow, flowi.RunOptions{Env: env, Trigger: "app", DraftRequests: draftRequests(chainEdits(w, chain))}, nil)
	if err != nil {
		return ChainLook{}, err
	}
	if res.Status != string(engine.StatusPassed) {
		steps := chainTryView("", env, tryChain{chain: chain}, res).Steps
		return ChainLook{Problem: stoppedText(res, steps)}, nil
	}
	i := slices.IndexFunc(chain.Steps, func(st ChainStep) bool { return st.Request == path })
	if i < 0 {
		return ChainLook{Problem: "It did not run."}, nil
	}
	body := res.Outputs[chain.Steps[i].ID]["body"]
	fields := 0
	analysis.WalkValues(body, "$", "", func(string, string, any) { fields++ })
	if fields == 0 {
		return ChainLook{Problem: chain.Steps[i].Name + " answered with nothing to take a value from."}, nil
	}
	s.learned.put(w.Collection.Manifest.ID, path, body)
	return ChainLook{Fields: fields}, nil
}

// chainTryView turns a finished try into what the dialog shows.
func chainTryView(key, env string, tc tryChain, res vm.TryResult) ChainTry {
	out := ChainTry{Key: key, Environment: env, Status: res.Status, Millis: res.Duration.Milliseconds(), Steps: make([]ChainTryStep, 0, len(tc.chain.Steps))}
	for i, st := range tc.chain.Steps {
		v := ChainTryStep{ID: st.ID, Request: st.Request, Name: st.Name, Writes: st.Writes, Cleanup: st.Cleanup, Values: tryValues(st.ID, tc.wires, res.Values)}
		if i < len(res.Steps) {
			r := res.Steps[i]
			v.Status, v.Millis, v.HTTP, v.Problem, v.Code = r.Status, r.Duration.Milliseconds(), r.HTTP, r.Problem, r.Code
			if r.Method != "" {
				v.Sent = r.Method + " " + r.URL
			}
		}
		out.Steps = append(out.Steps, v)
	}
	out.Stopped = stoppedText(res, out.Steps)
	out.Note = changedNote(env, out.Steps, res.Status == string(engine.StatusPassed))
	return out
}

// tryValues are what the mappings that feed a step gave it. A mapping the run never worked out is not seen.
func tryValues(step string, wires []tryWire, values map[string]string) []ChainTryValue {
	out := []ChainTryValue{}
	for _, w := range wires {
		if w.step != step {
			continue
		}
		from := strings.TrimSuffix(strings.TrimPrefix(w.expr, "{{"), "}}")
		v := ChainTryValue{Input: w.input, From: from}
		if raw, ok := values[w.output]; ok {
			v.Seen = true
			v.Value, v.Masked = shownValue(w.input, from, raw)
		}
		out = append(out, v)
	}
	return out
}

// shownValue is a value as the dialog shows it. A value whose input or source field is named like a credential (token,
// secret, password, session, key…) is hidden whole, because a token from a response is not a secret the engine knows
// to mask; so is a value the engine already masked. The rest is cut when long.
func shownValue(input, from, raw string) (string, bool) {
	field := from[strings.LastIndex(from, ".")+1:]
	if engine.LooksLikeCredential(input) || engine.LooksLikeCredential(field) || strings.Contains(raw, "••") {
		return maskedValue, true
	}
	if utf8.RuneCountInString(raw) > maxTryValue {
		return string([]rune(raw)[:maxTryValue]) + "…", false
	}
	return raw, false
}

// stoppedText says where a run that did not pass stopped and why: "Stopped at step 2, Create, because …".
func stoppedText(res vm.TryResult, steps []ChainTryStep) string {
	switch res.Status {
	case string(engine.StatusPassed):
		return ""
	case string(engine.StatusCancelled), string(engine.StatusAborted):
		return cancelledText(steps)
	}
	i := vm.FirstFailedTry(res)
	if i < 0 {
		return "Stopped before the first step, because " + trimStop(res.Problem) + "."
	}
	st := steps[i]
	text := fmt.Sprintf("Stopped at step %d, %s, because %s.", i+1, st.Name, trimStop(st.Problem))
	if later := len(steps) - i - 1; later > 0 {
		text += fmt.Sprintf(" The %s after it did not run.", countWords(later, "step", "steps"))
	}
	return text
}

// cancelledText names the step the run was in when it was stopped.
func cancelledText(steps []ChainTryStep) string {
	for i, st := range steps {
		if st.Status == "running" || st.Status == "cancelled" {
			return fmt.Sprintf("Cancelled at step %d, %s. Nothing after it was sent.", i+1, st.Name)
		}
	}
	return "Cancelled before the next step. Nothing after it was sent."
}

func trimStop(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "the run did not pass"
	}
	return strings.TrimRight(s, ".")
}

// changedNote says what the run did to the server: the writing steps that went through, and whether a cleanup step undid
// them. A run that stops early does not reach its cleanup step, and the note says so.
func changedNote(env string, steps []ChainTryStep, passed bool) string {
	var wrote []string
	cleanup, cleaned, cleanupRan := false, false, false
	for _, st := range steps {
		if st.Cleanup {
			cleanup, cleaned, cleanupRan = true, st.Status == "passed", st.Status != ""
			continue
		}
		if st.Writes != "" && st.Status == "passed" {
			wrote = append(wrote, st.ID+" ("+st.Writes+")")
		}
	}
	if len(wrote) == 0 {
		return ""
	}
	where := "the server"
	if env != "" {
		where = env
	}
	text := fmt.Sprintf("It changed data on %s: %s.", where, strings.Join(wrote, ", "))
	switch {
	case cleaned:
		text += " The cleanup step ran after it."
	case cleanup && cleanupRan:
		text += " The cleanup step ran but did not pass, so some of it may still be there."
	case cleanup && !passed:
		text += " The cleanup step did not run, so nothing was undone."
	case !passed:
		text += " Nothing was undone."
	}
	return text
}
