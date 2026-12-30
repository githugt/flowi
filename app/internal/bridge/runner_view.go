// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

// What the Run window shows. Go works out every word and number; the window draws them and sends back what the person
// did.

// RunnerRow is one step of the list.
type RunnerRow struct {
	ID    string `json:"id"`
	Node  string `json:"node"` // its id in the flow that runs: what a load test limit names ("create:p95<300ms")
	Name  string `json:"name"`
	Verb  string `json:"verb"`
	On    bool   `json:"on"`
	Pos   int    `json:"pos"`  // its place in the run, 0 when it is not ticked
	Warn  string `json:"warn"` // why the order may be wrong here, "" when it is fine
	Write bool   `json:"write"`
	// Result is how it got on, nil before the run reaches it.
	Result *RunnerRowResult `json:"result"`
}

// RunnerRowResult is how a step got on.
type RunnerRowResult struct {
	State   string `json:"state"` // running, passed, failed or skipped
	Millis  int64  `json:"millis"`
	Passed  int    `json:"passed"` // times it passed, when the list runs more than once
	Failed  int    `json:"failed"`
	Problem string `json:"problem"` // why the first failure failed
	Code    string `json:"code"`
	Lane    string `json:"lane"`  // "2 of 5" for the second time round, "" when the list ran once
	Calls   int    `json:"calls"` // how many times it ran, each of which RunnerService.Calls lists
	Since   int64  `json:"since"` // while it runs: when its call started, in milliseconds since 1970
	// Was says how the step differs from the run before ("was passed", "was 200", "was 20 ms"), "" when it does not.
	Was string `json:"was"`
}

// RunnerGroup is a run of steps from one folder, or one group of a flow.
type RunnerGroup struct {
	Name   string      `json:"name"`  // "" for the steps that are in none
	First  string      `json:"first"` // the id of its first step: what ticks all of it
	Ticked int         `json:"ticked"`
	Steps  []RunnerRow `json:"steps"`
}

// RunnerWarningView says a step reads a value that is not set before it, and what puts it right.
type RunnerWarningView struct {
	Step   string `json:"step"`
	Setter string `json:"setter"`
	Text   string `json:"text"`
	Fix    string `json:"fix"` // the fix button's words
}

// RunnerInput is a value the flow asks for.
type RunnerInput struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Required bool   `json:"required"` // the flow has no default for it
}

// RunnerKept is whether the run is kept as a flow, and which.
type RunnerKept struct {
	Saved bool   `json:"saved"`
	Name  string `json:"name"`  // what the name box holds, or the saved flow's name
	Path  string `json:"path"`  // the saved flow's path, as `flowi run` takes it
	Node  string `json:"node"`  // its row in the tree
	Own   bool   `json:"own"`   // the run is of this flow already: the window can update it, not make another
	Dirty bool   `json:"dirty"` // the list has changed since it was kept
}

// RunnerSchedule is what the schedule form holds.
type RunnerSchedule struct {
	Name  string `json:"name"`
	Every string `json:"every"` // hourly, daily, weekdays or weekly
	At    string `json:"at"`    // 09:00
	Days  []int  `json:"days"`  // 0 is Sunday; for weekly
	Cron  string `json:"cron"`  // as cron, "" while the form is not valid
	Words string `json:"words"` // the same in words
	Error string `json:"error"`
}

// RunnerResultView is how the run is going or went.
type RunnerResultView struct {
	Status  string   `json:"status"` // "" while it goes, then passed, failed, error, cancelled or aborted
	Done    int      `json:"done"`   // steps that have ended
	Total   int      `json:"total"`
	Passed  int      `json:"passed"`
	Failed  int      `json:"failed"`
	Skipped int      `json:"skipped"`
	Millis  int64    `json:"millis"`
	Since   int64    `json:"since"`   // while it goes: when the run started, in milliseconds since 1970
	Problem string   `json:"problem"` // what stopped the run when no step is to blame
	Saved   []string `json:"saved"`   // servers whose answers came from saved responses
	Rounds  int      `json:"rounds"`  // how many times the list ran
	// Stopped names the first failed step and says what it did to the rest: "It stopped at “Charge”, so 2 steps were not run."
	Stopped string `json:"stopped"`
	// Compared says in one sentence how this run differs from the one before it in this window; "" for the first.
	Compared string `json:"compared"`
}

// RunnerOffer is a way to run again against saved answers, with the reason it is offered.
type RunnerOffer struct {
	Host   string `json:"host"`
	Reason string `json:"reason"`
}

// RunnerAction is the window's main button.
type RunnerAction struct {
	Kind    string `json:"kind"` // start, stop, next, rerun, schedule, copy
	Label   string `json:"label"`
	Enabled bool   `json:"enabled"`
	Reason  string `json:"reason"` // why it cannot be pressed
}

// RunWindow is the whole window.
type RunWindow struct {
	Rev            int                 `json:"rev"`
	RunNo          int                 `json:"runNo"` // which run of this window the result is of; a new run starts the sequence over
	Scope          string              `json:"scope"`
	Title          string              `json:"title"`
	Collection     string              `json:"collection"`
	CollectionName string              `json:"collectionName"`
	Phase          string              `json:"phase"`  // setup, running or finished
	Method         string              `json:"method"` // here, schedule or cli
	Groups         []RunnerGroup       `json:"groups"`
	Ticked         int                 `json:"ticked"`
	Total          int                 `json:"total"`
	CanMove        bool                `json:"canMove"`
	Warnings       []RunnerWarningView `json:"warnings"`
	Inputs         []RunnerInput       `json:"inputs"`
	Env            string              `json:"env"`
	Envs           []string            `json:"envs"`
	Protected      bool                `json:"protected"` // the environment asks before steps that change data
	Fail           string              `json:"fail"`
	Retries        int                 `json:"retries"`
	Iterations     int                 `json:"iterations"`
	Timeout        int                 `json:"timeout"`
	Wait           int                 `json:"wait"`
	Writes         int                 `json:"writes"` // ticked steps that change data
	Summary        string              `json:"summary"`
	Kept           RunnerKept          `json:"kept"`
	Schedule       RunnerSchedule      `json:"schedule"`
	Result         *RunnerResultView   `json:"result"`
	Offer          *RunnerOffer        `json:"offer"`
	// Stepping says the run that is going stops before each step; Held is the step it is waiting before ("" while one
	// is being sent) and HeldText says so in words.
	Stepping bool   `json:"stepping"`
	Held     string `json:"held"`
	HeldText string `json:"heldText"`
	// Goal is the request Suggestions starts from, and Offers how many things it has to show: the steps a warning
	// asks for and the flows that already reach the goal.
	Goal   string       `json:"goal"`
	Offers int          `json:"offers"`
	Notice string       `json:"notice"` // why the last thing asked was refused
	Info   string       `json:"info"`   // what the last thing asked did, when it is not plain to see
	Action RunnerAction `json:"action"`
}

// RunnerGoal is a request Suggestions can start from.
type RunnerGoal struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Verb string `json:"verb"`
}

// RunnerNeed is a step the goal needs, in the order they run.
type RunnerNeed struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Verb string `json:"verb"`
	Role string `json:"role"` // what it is for: "Sign in", "the one you want"
	In   bool   `json:"in"`   // the list has it already
}

// RunnerFlowOffer is a flow that already reaches the goal.
type RunnerFlowOffer struct {
	Node  string `json:"node"`
	Name  string `json:"name"`
	Steps int    `json:"steps"`
}

// RunnerSuggestions is the Suggestions panel: what the goal needs, and the flows that reach it.
type RunnerSuggestions struct {
	Goal  string            `json:"goal"`
	Goals []RunnerGoal      `json:"goals"`
	Needs []RunnerNeed      `json:"needs"`
	Done  bool              `json:"done"` // the list has all of them, in this order, already
	Flows []RunnerFlowOffer `json:"flows"`
	Note  string            `json:"note"` // why there are no steps to show
}

// RunnerCallRow is one time a step ran, in the list under the step.
type RunnerCallRow struct {
	Index   int    `json:"index"`
	Label   string `json:"label"` // "Time 2 of 5", or the lane's name; "Once" when the list ran once
	State   string `json:"state"` // passed, failed or skipped
	Millis  int64  `json:"millis"`
	Code    string `json:"code"`    // the HTTP status, gRPC code or the engine's word for how it ended; "" when it sent nothing
	Problem string `json:"problem"` // why it failed
	Tries   int    `json:"tries"`   // more than 1 for a step that was tried again
	Sent    bool   `json:"sent"`    // its request and response were kept, so RunnerService.Call can show them
}

// RunnerCallView is one time a step ran: what it sent and what came back.
type RunnerCallView struct {
	Row RunnerCallRow `json:"row"`
	// Response is the exchange as the Response tab of a request shows it; nil when the step sent nothing or the run was
	// too long to keep it (then Note says which).
	Response *ResponseView `json:"response"`
	Note     string        `json:"note"`
	Reason   string        `json:"reason"` // why a skipped call was skipped
}

// RunnerSeqRow is one call in the order things happened: which step, which time round, and how it went.
type RunnerSeqRow struct {
	Seq   int    `json:"seq"`
	Step  string `json:"step"` // the row's id, as RunnerService.Call takes it
	Name  string `json:"name"`
	Verb  string `json:"verb"`
	Round string `json:"round"` // "Time 2 of 3" for a list run more than once, "" when it ran once
	RunnerCallRow
}

// RunnerSequence is the calls from one place on.
type RunnerSequence struct {
	Run   int            `json:"run"`
	Total int            `json:"total"` // how many calls the run has made so far
	Rows  []RunnerSeqRow `json:"rows"`
}
