// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// LastRun is the newest run of a flow, as the Schedules screen and the Home page say it.
type LastRun struct {
	ID       string
	Status   string
	Trigger  string // what started it: "app", "cli", "trigger", "trigger:<token>", "schedule:<name>"; "" when the report does not say
	Env      string
	At       time.Time
	Duration time.Duration
	Note     string // what did not pass, for a notebook's run
}

// The two statuses a run has that its report does not carry. A report is written when a run ends, so one that says
// nothing about an ending was cut off (the app or the machine went down), or is a run still going.
const (
	StatusUnfinished = "unfinished" // the report never recorded an ending, and it is too old for the run to be going still
	StatusRunning    = "running"    // the report records no ending yet and is recent
)

// staleRunAfter is how long a report without an ending is given before it reads as cut off and not as still going. A
// flow run that is not over after this long is rare, and a run that is lost should not be hidden for longer.
const staleRunAfter = 6 * time.Hour

// settledStatus is the status of a run as the screens say it: the report's own when it records an ending, "running" for
// a recent report that records none, and "unfinished" for an old one.
//
// Before: only a run that was aborted (stuck past its grace period) counted as not finished. A report with no ending at
// all read as a status the screens had no word for, and a flow that was cut off at night looked like it had never run.
func settledStatus(status string, started, now time.Time) string {
	switch status {
	case "passed", "failed", "error", "cancelled", "aborted", "skipped":
		return status
	}
	if started.IsZero() || now.Sub(started) > staleRunAfter {
		return StatusUnfinished
	}
	return StatusRunning
}

// Bad says the run went wrong: it failed, ended with an error, was aborted because it would not stop, or never recorded
// an ending. A cancelled run was stopped on purpose, so it is not one.
func (r LastRun) Bad() bool {
	return slices.Contains([]string{"failed", "error", "aborted", StatusUnfinished}, r.Status)
}

// Unfinished says the run did not reach its end: it was aborted, or it was cut off without an ending.
func (r LastRun) Unfinished() bool { return r.Status == "aborted" || r.Status == StatusUnfinished }

// Going says the run has not ended yet, as far as its report says.
func (r LastRun) Going() bool { return r.Status == StatusRunning }

// historyLen is how many runs the strip on a Schedules row shows.
const historyLen = 14

// RunMark is one run on a schedule's strip: how it ended, and which run to open.
type RunMark struct {
	ID     string
	Status string
	At     time.Time
}

// ScheduleStanding is where one schedule stands: the flow or notebook it runs, how the newest run of that went, and what
// the schedule's environment lacks for the next one.
//
// Before: the Schedules screen listed when a schedule fires and nothing about what happened, so the only way to learn
// whether last night's run passed was a webhook (if one was set) or the run history of each flow.
type ScheduleStanding struct {
	Name     string
	Disabled bool
	Env      string
	Flow     FlowOption
	// Notebook is set, at least its Name, for a schedule that runs a notebook; Flow is empty then.
	Notebook NotebookOption
	Found    bool // a flow or notebook matches the schedule
	// Last is the newest run of the flow itself (not a part of it, not a check) in the schedule's environment, whoever
	// started it: a run you make by hand and that passes does fix what the schedule's run broke. Nil when there is none.
	Last *LastRun
	// History is the newest runs of the same kind as Last, oldest first, at most 14: the strip on the row.
	History []RunMark
	// Runs is every run of that kind, newest first: what the lanes and the pass rate are read from.
	Runs []RunMark
	// CheckEnv is the environment Needs was worked out for: the schedule's own, or when it names none, the one the run would
	// use (the defaults.environment setting). CheckNote says why nothing was checked when it is empty, and CheckEnvDefault
	// says CheckEnv is the default and was not named by the schedule.
	CheckEnv        string
	CheckEnvDefault bool
	CheckNote       string
	// Needs is what the flow reads that CheckEnv does not provide. Only for an enabled schedule with an environment to check.
	Needs []flowi.Need
}

// FlowOptionsOf lists the flows of the collections, as Schedules.Flows does for the mounted ones.
func FlowOptionsOf(cols []model.Collection) []FlowOption {
	var out []FlowOption
	for _, c := range cols {
		for _, f := range c.Flows {
			out = append(out, FlowOption{Collection: c.Manifest.Name, CollectionID: c.Manifest.ID, ID: f.ID, Path: f.Path, Skipped: model.SkippedSteps(f.Nodes)})
		}
	}
	return out
}

// ScheduleStandings reads where each schedule stands. It reads run reports, so call it off the UI goroutine. Two
// schedules of one flow share one read of its runs.
func ScheduleStandings(b ScheduleStandingBackend, schedules []model.Schedule, cols []model.Collection) []ScheduleStanding {
	return ScheduleStandingsAt(b, schedules, cols, time.Now())
}

// ScheduleStandingsAt is ScheduleStandings with the clock given, which decides whether a run without an ending is still
// going or was cut off.
func ScheduleStandingsAt(b ScheduleStandingBackend, schedules []model.Schedule, cols []model.Collection, now time.Time) []ScheduleStanding {
	flows := FlowOptionsOf(cols)
	runs := map[model.ID][]flowi.RunSummary{}
	var notebooks []NotebookOption
	if slices.ContainsFunc(schedules, func(sc model.Schedule) bool { return sc.Notebook != "" }) {
		notebooks = NotebookOptionsOf(b, cols)
	}
	secretsKnown, secretsRead := false, false
	out := make([]ScheduleStanding, 0, len(schedules))
	for _, sc := range schedules {
		st := ScheduleStanding{Name: sc.Name, Disabled: sc.Disabled, Env: sc.Env}
		if sc.Notebook != "" {
			out = append(out, notebookStanding(b, sc, notebooks, now))
			continue
		}
		i := MatchFlowIn(flows, sc)
		if i < 0 {
			out = append(out, st)
			continue
		}
		st.Flow, st.Found = flows[i], true
		target := flowi.FlowTarget{Collection: st.Flow.CollectionID, Flow: st.Flow.ID}
		if _, ok := runs[st.Flow.ID]; !ok {
			runs[st.Flow.ID] = b.FlowRuns(target, 0)
		}
		st.Last = newestRun(runs[st.Flow.ID], sc.Env, now)
		st.History = runHistory(runs[st.Flow.ID], sc.Env, now)
		st.Runs = runMarks(runs[st.Flow.ID], sc.Env, now)
		if sc.Disabled {
			out = append(out, st)
			continue
		}
		st.CheckEnv, st.CheckEnvDefault, st.CheckNote = checkEnvOf(b, sc, st.Flow)
		if st.CheckEnv != "" {
			needs, err := b.PreflightFlow(target, st.CheckEnv, nil)
			if err == nil && slices.ContainsFunc(needs, func(n flowi.Need) bool { return n.Kind == flowi.NeedSecretValue }) && !secretsRead {
				// Without the vault the library counts every declared secret as having no value: that is the vault's
				// problem, not the environment's, and it is not worth a warning on the Home page.
				_, serr := b.Secrets()
				secretsKnown, secretsRead = serr == nil, true
			}
			if err == nil {
				st.Needs = slices.DeleteFunc(needs, func(n flowi.Need) bool { return n.Kind == flowi.NeedSecretValue && !secretsKnown })
			}
		}
		out = append(out, st)
	}
	return out
}

// checkEnvOf is the environment to check a schedule's flow against. A schedule that names one gets that one. One that names
// none runs in the defaults.environment setting; when there is none the run uses no environment at all, and the engine does
// not pick "the only one" for it, so guessing one here would report values a real run never looks in. The note says which.
func checkEnvOf(b ScheduleStandingBackend, sc model.Schedule, f FlowOption) (env string, fromDefault bool, note string) {
	if sc.Env != "" {
		return sc.Env, false, ""
	}
	v, _ := b.Settings(f.CollectionID).Get("defaults.environment")
	name, _ := v.Value.(string)
	switch {
	case name == "":
		return "", false, "No environment is named and no default is set, so the run uses none: its variables are not checked."
	case !slices.ContainsFunc(b.Environments(), func(e model.Environment) bool { return e.Name == name }):
		return "", false, "The default environment " + name + " does not exist, so its variables are not checked."
	}
	return name, true, ""
}

// newestRun is the newest run of the flow itself, in env when env is named. runs are newest first.
func newestRun(runs []flowi.RunSummary, env string, now time.Time) *LastRun {
	for _, r := range runs {
		if r.Counted() && (env == "" || r.Env == env) {
			return &LastRun{ID: r.ID, Status: settledStatus(r.Status, r.Started, now), Trigger: r.Trigger, Env: r.Env, At: r.Started, Duration: r.Duration, Note: r.Note}
		}
	}
	return nil
}

// runHistory is the newest runs of the flow itself, in env when env is named, as the strip shows them: oldest first, so the
// newest is at the right. runs are newest first.
func runHistory(runs []flowi.RunSummary, env string, now time.Time) []RunMark {
	out := runMarks(runs, env, now)
	out = out[:min(historyLen, len(out))]
	slices.Reverse(out)
	return out
}

// runMarks is every run of the flow itself, in env when env is named, newest first.
func runMarks(runs []flowi.RunSummary, env string, now time.Time) []RunMark {
	var out []RunMark
	for _, r := range runs {
		if r.Counted() && (env == "" || r.Env == env) {
			out = append(out, RunMark{ID: r.ID, Status: settledStatus(r.Status, r.Started, now), At: r.Started})
		}
	}
	return out
}

// RecentRun is a run of a scheduled flow or notebook, under the schedule it is listed with.
type RecentRun struct {
	Schedule string
	Flow     FlowOption
	Notebook NotebookOption
	Mark     RunMark
}

// RecentRuns are the newest n runs across the flows that have a schedule, newest first. A run stands once: under the
// first schedule that names its environment, or else the first that shows it.
func RecentRuns(standings []ScheduleStanding, n int) []RecentRun {
	named := slices.Clone(standings)
	slices.SortStableFunc(named, func(a, b ScheduleStanding) int { return cmp.Compare(min(len(b.Env), 1), min(len(a.Env), 1)) })
	seen := map[string]bool{}
	var out []RecentRun
	for _, st := range named {
		for _, m := range st.History {
			key := string(st.Flow.ID) + st.Notebook.Name + "/" + m.ID
			if !seen[key] {
				seen[key] = true
				out = append(out, RecentRun{Schedule: st.Name, Flow: st.Flow, Notebook: st.Notebook, Mark: m})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b RecentRun) int { return b.Mark.At.Compare(a.Mark.At) })
	return out[:min(n, len(out))]
}

// UnattendedRun is a flow no schedule runs whose newest run was not made at the window.
type UnattendedRun struct {
	Flow FlowOption
	Last LastRun
}

// unattendedLooks is how many of a flow's newest reports are read to find its newest run of the flow itself.
const unattendedLooks = 3

// UnattendedFailures lists the flows that no schedule runs, whose newest run of the flow itself was started by
// something other than this window (a trigger call, the command line, a schedule that was removed) and went wrong
// within the last `within`. The limit keeps a failure from last quarter from sitting on the Home page for ever. It
// reads run reports, so call it off the UI goroutine.
func UnattendedFailures(b ScheduleStandingBackend, cols []model.Collection, schedules []model.Schedule, now time.Time, within time.Duration) []UnattendedRun {
	flows := FlowOptionsOf(cols)
	covered := map[int]bool{}
	for _, sc := range schedules {
		// A disabled schedule still covers its flow: it was switched off on purpose, and what it ran before is not news.
		if i := MatchFlowIn(flows, sc); i >= 0 {
			covered[i] = true
		}
	}
	var out []UnattendedRun
	for i, f := range flows {
		if covered[i] {
			continue
		}
		last := newestRun(b.FlowRuns(flowi.FlowTarget{Collection: f.CollectionID, Flow: f.ID}, unattendedLooks), "", now)
		if last == nil || !last.Bad() || last.Trigger == "" || last.Trigger == "app" || now.Sub(last.At) > within {
			continue
		}
		out = append(out, UnattendedRun{Flow: f, Last: *last})
	}
	return out
}

// The kinds of AttentionItem.
const (
	AttentionFailed     = "failed"     // the newest run went wrong
	AttentionUnfinished = "unfinished" // the newest run did not finish: it was aborted, or its report never recorded an ending
	AttentionMissing    = "missing"    // the schedule's environment lacks values the flow reads
	AttentionNoFlow     = "no-flow"    // the schedule names a flow or notebook that cannot be found
)

// MissingValue is a value a flow reads that its environment lacks.
type MissingValue struct {
	Name   string
	Secret bool // a secret, so the row to add is a secret row
	// Declared says the environment already has the row and only its value is missing: there is nothing to add, only to type.
	Declared bool
}

// AttentionItem is one thing that needs the person, with the words to say it and where to go to fix or open it.
type AttentionItem struct {
	// ID is the same for as long as the same thing is wrong (the kind, the subject and the run), so a dismissal holds until
	// something new happens.
	ID    string
	Kind  string
	Level string // "fail" or "warn"
	// Subject is the schedule, or for a flow nobody schedules, the flow.
	Subject  string
	Title    string
	Detail   string
	At       time.Time // when the run ended up as it did; zero for what is not a run
	Schedule string    // the schedule, "" for a flow with none
	Flow     FlowOption
	Notebook NotebookOption // set for a schedule of a notebook
	Run      string         // the run to open, "" when there is none (a notebook's run is not opened)
	Env      string
	Missing  []MissingValue
}

// NeedsYou is what to show first: what failed, what did not finish, what the schedules are missing. Worst first, newest
// first within that. It is empty when there is nothing to say, which is what the page shows as nothing at all.
func NeedsYou(standings []ScheduleStanding, unattended []UnattendedRun) []AttentionItem {
	var out []AttentionItem
	for _, st := range standings {
		if st.Disabled {
			continue
		}
		out = append(out, standingItems(st)...)
	}
	for _, u := range unattended {
		out = append(out, runItem(u.Flow.Path, u.Flow.Path, "", u.Last))
		out[len(out)-1].Flow = u.Flow
	}
	slices.SortStableFunc(out, func(a, b AttentionItem) int {
		if a.Level != b.Level {
			return strings.Compare(a.Level, b.Level) // "fail" before "warn"
		}
		if c := b.At.Compare(a.At); c != 0 {
			return c
		}
		return strings.Compare(a.Subject, b.Subject)
	})
	return out
}

func standingItems(st ScheduleStanding) []AttentionItem {
	if !st.Found {
		what := "flow"
		if st.Notebook.Name != "" {
			what = "notebook"
		}
		return []AttentionItem{{ID: "no-flow:" + st.Name, Kind: AttentionNoFlow, Level: "warn", Subject: st.Name, Schedule: st.Name,
			Title: st.Name + " runs a " + what + " that cannot be found", Detail: "It does not run until it names a " + what + " that exists."}}
	}
	var out []AttentionItem
	if st.Last != nil && st.Last.Bad() {
		ran := st.Flow.Path
		if st.Notebook.Name != "" {
			ran = "notebook " + st.Notebook.Name
		}
		item := runItem(ran, st.Name, st.Name, *st.Last)
		item.Flow, item.Notebook = st.Flow, st.Notebook
		if st.Notebook.Name != "" {
			item.Run = ""
		}
		out = append(out, item)
	}
	if len(st.Needs) > 0 {
		out = append(out, missingItem(st))
	}
	return out
}

func runItem(ran, subject, schedule string, last LastRun) AttentionItem {
	kind, what := AttentionFailed, "failed"
	switch last.Status {
	case "aborted", StatusUnfinished:
		kind, what = AttentionUnfinished, "did not finish"
	case "error":
		what = "ended with an error"
	}
	detail := "Ran " + ran
	if last.Env != "" {
		detail += " in " + last.Env
	}
	if last.Trigger != "" {
		detail += ", started by " + triggerWords(last.Trigger)
	}
	if took := RunTookText(last.Duration); took != "" {
		detail += ", " + took
	}
	detail += "."
	if last.Note != "" {
		detail += " " + last.Note
	}
	if last.Status == StatusUnfinished {
		// An honest reason, not a guess at one: all that is known is that the report has no ending.
		detail += " Its report records no ending, so the run was cut off: the app or the machine probably stopped while it ran."
	}
	return AttentionItem{ID: kind + ":" + last.ID, Kind: kind, Level: "fail", Subject: subject, Schedule: schedule, Run: last.ID, Env: last.Env, At: last.At,
		Title: subject + " " + what, Detail: detail}
}

func missingItem(st ScheduleStanding) AttentionItem {
	words := NeedWords(st.Needs)
	missing := make([]MissingValue, len(st.Needs))
	for i, n := range st.Needs {
		missing[i] = MissingValue{Name: n.Name, Secret: n.Kind != flowi.NeedVariable, Declared: n.Kind == flowi.NeedSecretValue}
	}
	env := cmp.Or(st.CheckEnv, st.Env)
	detail := "Missing: " + strings.Join(words, " · ") + "."
	if st.CheckEnvDefault {
		detail += " " + env + " is the default environment: the schedule names none."
	}
	return AttentionItem{ID: fmt.Sprintf("missing:%s:%s:%s", st.Name, env, strings.Join(words, ",")), Kind: AttentionMissing, Level: "warn", Subject: st.Name, Schedule: st.Name,
		Flow: st.Flow, Env: env, Missing: missing, Title: st.Name + " will fail in " + env, Detail: detail}
}

// NeedWords says, one phrase each, what a flow reads that its environment lacks: "region (not defined)".
func NeedWords(needs []flowi.Need) []string {
	out := make([]string, len(needs))
	for i, n := range needs {
		out[i] = n.Name + needWords(n.Kind)
	}
	return out
}

// needWords says what is wrong with a name the flow reads: " (not defined)".
func needWords(kind string) string {
	switch kind {
	case flowi.NeedSecret:
		return " (not declared as a secret)"
	case flowi.NeedSecretValue:
		return " (no value)"
	}
	return " (not defined)"
}

// TriggerWords says who started a run in words: "schedule:nightly" is "schedule nightly".
func TriggerWords(t string) string { return triggerWords(t) }

// RunTookText is how long a run took, as "850 ms", "3.2 s" or "6 m 12 s"; "" for a run with no time.
func RunTookText(d time.Duration) string {
	if d < time.Minute {
		return TookText(d)
	}
	d = d.Round(time.Second)
	if d < time.Hour {
		return fmt.Sprintf("%d m %d s", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%d h %d m", int(d.Hours()), int(d.Minutes())%60)
}

// ScheduleStandingBackend is what ScheduleStanding uses of the workspace.
type ScheduleStandingBackend interface {
	EnvironmentsBackend
	FlowsBackend
	PreferencesBackend
	SavedRunsBackend
	ScheduledNotebooksBackend
	VaultBackend
}
