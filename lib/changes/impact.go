// SPDX-License-Identifier: Apache-2.0

package changes

// Impact: what each change does to the rest of the collection.
//
// It reuses what the library already knows. analysis.Callers and analysis.FlowCallers say who runs a request or a
// flow. analysis.Analyze judges every flow step that reads a request's response (the extraction it names, the body
// path it reads) against what the request still gives; running it on the collection as committed and as it is now,
// and keeping what is broken only now, is the same "newly broken" rule the save-time warning uses
// (BreakingChanges). Schedules are matched by the flow they run.

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// noContracts judges nothing: what a flow reads is then checked only against the extraction names a request has.
type noContracts struct{}

func (noContracts) Contract(model.Collection, model.Request, string) (analysis.Contract, diag.List) {
	return analysis.Contract{}, nil
}

// pinned gives the committed requests the contracts of the same requests as they are now. The saved examples and the
// last responses belong to the working folder, not to a commit, so without this a request would look different
// before and after for a reason that is no change of its own.
type pinned struct {
	base analysis.Contracts
	now  model.Collection
}

func (p pinned) Contract(c model.Collection, r model.Request, version string) (analysis.Contract, diag.List) {
	if i := slices.IndexFunc(p.now.Requests, func(x model.Request) bool { return x.ID == r.ID }); i >= 0 && c.Manifest.ID == p.now.Manifest.ID {
		return p.base.Contract(p.now, p.now.Requests[i], version)
	}
	return p.base.Contract(c, r, version)
}

// brokenUse is a flow step that reads what a changed request no longer gives.
type brokenUse struct {
	request model.ID
	flow    string // the flow's path; "" for a hook or the request's own check
	flowID  model.ID
	collect model.ID
	who     string // "flow Checkout, step Get order"
	reason  string
}

type impactor struct {
	b       *builder
	newCols []model.Collection
	oldCols []model.Collection
	broken  []brokenUse
}

// with returns the workspace's collections with the reviewed one replaced by c; an empty c leaves it out.
func (b *builder) with(c model.Collection) []model.Collection {
	out := slices.DeleteFunc(slices.Clone(b.o.Others), func(x model.Collection) bool { return x.Manifest.ID == b.now.Manifest.ID })
	if c.Manifest.ID != "" {
		out = append(out, c)
	}
	return out
}

// addImpact fills in the impact of every item.
func (b *builder) addImpact(items []Item) {
	im := &impactor{b: b, newCols: b.with(b.now), oldCols: b.with(b.before)}
	im.broken = im.newlyBroken()
	for i := range items {
		it := &items[i]
		switch it.Kind {
		case KindRequest:
			im.request(it)
		case KindFlow:
			im.flow(it)
		case KindEnvironment:
			im.environment(it)
		case KindCollection:
			im.collection(it)
		case KindAuth:
			im.auth(it)
		}
	}
}

// newlyBroken lists the flow steps that fail now and did not fail at the last commit.
func (im *impactor) newlyBroken() []brokenUse {
	if im.b.before.Manifest.ID == "" {
		return nil // nothing was committed, so nothing can have stopped working
	}
	base := im.b.o.Contracts
	if base == nil {
		base = noContracts{}
	}
	type key struct {
		request, collection             model.ID
		version, kind, flow, node, hook string
	}
	keyOf := func(rep analysis.Report, v analysis.VersionUsage, c analysis.Consumer) key {
		return key{rep.RequestID, c.CollectionID, v.Version, c.Kind, c.Flow, c.Node, c.Hook}
	}
	before, _ := analysis.Analyze(im.oldCols, pinned{base: base, now: im.b.now})
	was := map[key]bool{}
	for _, rep := range before {
		for _, v := range rep.Versions {
			for _, c := range v.Consumers {
				if c.Status == analysis.Broken {
					was[keyOf(rep, v, c)] = true
				}
			}
		}
	}
	after, _ := analysis.Analyze(im.newCols, base)
	var out []brokenUse
	for _, rep := range after {
		for _, v := range rep.Versions {
			for _, c := range v.Consumers {
				if c.Status != analysis.Broken || was[keyOf(rep, v, c)] {
					continue
				}
				out = append(out, im.describe(rep, v, c))
			}
		}
	}
	return out
}

func (im *impactor) describe(rep analysis.Report, v analysis.VersionUsage, c analysis.Consumer) brokenUse {
	u := brokenUse{request: rep.RequestID, flow: c.Flow, collect: c.CollectionID, who: im.whoIs(c)}
	if f, ok := im.flowByPath(c.CollectionID, c.Flow); ok {
		u.flowID = f.ID
	}
	u.reason = c.Reason
	for _, r := range c.Reads {
		if r.Status == analysis.Broken && r.Reason != "" {
			u.reason = r.Reason
			break
		}
	}
	if u.reason == "" {
		u.reason = "it relies on something version " + v.Version + " no longer has"
	}
	return u
}

// whoIs names a consumer as a person would: the flow and its step, or the hook.
func (im *impactor) whoIs(c analysis.Consumer) string {
	switch {
	case c.Kind == analysis.KindNode && c.Flow != "":
		name := c.Flow
		step := c.Node
		if f, ok := im.flowByPath(c.CollectionID, c.Flow); ok {
			name = flowName(f)
			if n, ok := findNode(f.Nodes, c.Node); ok {
				step = n.Label()
			}
		}
		return fmt.Sprintf("flow %s, step %s", name, step)
	case c.Hook != "":
		return "the hook " + c.Hook
	case c.Kind == analysis.KindRequest:
		return "the request's own checks"
	}
	return "a step"
}

func flowName(f model.Flow) string {
	if f.Name != "" {
		return f.Name
	}
	return f.Path
}

func (im *impactor) flowByPath(collection model.ID, path string) (model.Flow, bool) {
	for _, c := range im.newCols {
		if c.Manifest.ID != collection {
			continue
		}
		if i := slices.IndexFunc(c.Flows, func(f model.Flow) bool { return f.Path == path }); i >= 0 {
			return c.Flows[i], true
		}
	}
	return model.Flow{}, false
}

func findNode(nodes []model.Node, id string) (model.Node, bool) {
	for _, n := range nodes {
		if n.ID == id {
			return n, true
		}
		for _, list := range n.Children() {
			if m, ok := findNode(list, id); ok {
				return m, true
			}
		}
	}
	return model.Node{}, false
}

// walkNodes calls fn for every node of nodes, containers included.
func walkNodes(nodes []model.Node, fn func(model.Node)) {
	for _, n := range nodes {
		fn(n)
		for _, list := range n.Children() {
			walkNodes(list, fn)
		}
	}
}

// request fills in the impact of a request that was added, changed, moved or deleted.
func (im *impactor) request(it *Item) {
	target := analysis.Target{Collection: im.b.now.Manifest.ID, Request: it.ID}
	switch it.State {
	case Deleted:
		im.deletedRequest(it, target)
		return
	case Added:
		if len(analysis.Callers(im.newCols, []analysis.Target{target})[target]) == 0 {
			it.Impact = append(it.Impact, Impact{Level: LevelInfo, Text: "No flow runs this request yet."})
		}
	}
	callers := analysis.Callers(im.newCols, []analysis.Target{target})[target]
	if len(callers) > 0 {
		it.Impact = append(it.Impact, usedBy(callers))
		it.Impact = append(it.Impact, im.sendsDifferently(it, callers)...)
	}
	for _, u := range im.broken {
		if u.request == it.ID {
			it.Impact = append(it.Impact, brokenImpact(u))
			it.Impact = append(it.Impact, im.scheduleBreaks(u)...)
		}
	}
	it.Impact = append(it.Impact, im.schedulesOf(callers, "uses")...)
}

// usedBy says which flows run a request.
func usedBy(callers []analysis.Caller) Impact {
	var users []User
	var names []string
	for _, c := range callers {
		u := User{Kind: "flow", Name: c.Flow, Step: stepName(c)}
		if c.Flow == "" {
			u = User{Kind: "hook", Name: c.Hook}
		}
		if !slices.ContainsFunc(users, func(x User) bool { return x.Kind == u.Kind && x.Name == u.Name }) {
			names = append(names, cmp.Or(c.FlowName, u.Name))
		}
		users = append(users, u)
	}
	return Impact{Level: LevelInfo, Text: fmt.Sprintf("Used by %s.", nameList(names)), Users: users}
}

func stepName(c analysis.Caller) string { return cmp.Or(c.StepName, c.Node) }

// nameList is "a, b and 2 more".
func nameList(names []string) string {
	const most = 4
	if len(names) <= most {
		return joinNames(names)
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:most], ", "), len(names)-most)
}

func joinNames(names []string) string {
	switch len(names) {
	case 0:
		return "nothing"
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// sendsDifferently says that what the callers send is not what they sent: the method, the address, the headers…
func (im *impactor) sendsDifferently(it *Item, callers []analysis.Caller) []Impact {
	words := map[string]string{"method": "the method", "url": "the URL", "headers": "the headers", "query": "the query", "auth": "the authentication", "body": "the body"}
	var parts []string
	for _, s := range []string{"method", "url", "query", "headers", "auth", "body"} {
		if slices.ContainsFunc(it.Changes, func(c Change) bool { return c.Section == s }) {
			parts = append(parts, words[s])
		}
	}
	if len(parts) == 0 {
		return nil
	}
	flows := map[string]bool{}
	for _, c := range callers {
		flows[cmp.Or(c.Flow, c.Hook)] = true
	}
	return []Impact{{Level: LevelChanges, Text: fmt.Sprintf("Changes what %s send%s: %s.", plural(len(flows), "flow"), pluralS(len(flows)), joinNames(parts))}}
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// pluralS is "s" for a verb after a plural subject that is a count: "1 flow sends", "2 flows send".
func pluralS(n int) string {
	if n == 1 {
		return "s"
	}
	return ""
}

func brokenImpact(u brokenUse) Impact {
	im := Impact{Level: LevelBreaks, Text: fmt.Sprintf("Breaks %s: %s.", u.who, strings.TrimSuffix(u.reason, "."))}
	if u.flow != "" {
		im.Users = []User{{Kind: "flow", Name: u.flow, ID: u.flowID}}
	}
	return im
}

// scheduleBreaks says which schedules would start to fail because a flow breaks.
func (im *impactor) scheduleBreaks(u brokenUse) []Impact {
	if u.flowID == "" {
		return nil
	}
	var out []Impact
	for _, s := range im.b.o.Schedules {
		if s.Flow == u.flowID && s.Collection == u.collect {
			out = append(out, Impact{Level: LevelBreaks, Text: fmt.Sprintf("Schedule %s (%s) runs %s and would start to fail.", s.Name, s.Cron, u.flow), Users: []User{{Kind: "schedule", Name: s.Name}}})
		}
	}
	return out
}

// schedulesOf lists the schedules that run any of the flows the callers are in.
func (im *impactor) schedulesOf(callers []analysis.Caller, verb string) []Impact {
	var out []Impact
	done := map[string]bool{}
	for _, c := range callers {
		f, ok := im.flowByPath(c.CollectionID, c.Flow)
		if !ok {
			continue
		}
		for _, s := range im.b.o.Schedules {
			if s.Flow != f.ID || s.Collection != c.CollectionID || done[s.Name] {
				continue
			}
			done[s.Name] = true
			text := fmt.Sprintf("Schedule %s (%s) runs %s, which %s this request.", s.Name, s.Cron, flowName(f), verb)
			if s.Disabled {
				text = strings.TrimSuffix(text, ".") + "; the schedule is switched off."
			}
			out = append(out, Impact{Level: LevelInfo, Text: text, Users: []User{{Kind: "schedule", Name: s.Name}}})
		}
	}
	return out
}

// deletedRequest finds the flows that still run a request that is gone: the ones the commit had and the working
// folder has not edited to drop the step.
func (im *impactor) deletedRequest(it *Item, t analysis.Target) {
	old := analysis.Callers(im.oldCols, []analysis.Target{t})[t]
	for _, c := range old {
		if !im.stillRuns(c, it.ID) {
			continue
		}
		who := fmt.Sprintf("flow %s, step %s", cmp.Or(c.FlowName, c.Flow), stepName(c))
		if c.Flow == "" {
			who = "the hook " + c.Hook
		}
		u := User{Kind: "flow", Name: c.Flow, Step: stepName(c)}
		if f, ok := im.flowByPath(c.CollectionID, c.Flow); ok {
			u.ID = f.ID
		}
		it.Impact = append(it.Impact, Impact{Level: LevelBreaks, Text: fmt.Sprintf("Breaks %s: it runs this request, which is deleted.", who), Users: []User{u}})
	}
}

// stillRuns reports whether, in the collections as they are now, the caller still has a step running request id.
func (im *impactor) stillRuns(c analysis.Caller, id model.ID) bool {
	if c.Flow == "" {
		return true // a hook step: kept as breaking, the hook is in a file this review does not compare step by step
	}
	f, ok := im.flowByPath(c.CollectionID, c.Flow)
	if !ok {
		return false // the flow went too
	}
	found := false
	walkNodes(f.Nodes, func(n model.Node) {
		if n.Request != nil && n.Request.Request.ID == id {
			found = true
		}
	})
	return found
}

// flow fills in the impact of a flow: what runs it, and what its change does to a schedule.
func (im *impactor) flow(it *Item) {
	target := analysis.FlowTarget{Collection: im.b.now.Manifest.ID, Flow: it.ID}
	if it.State == Deleted {
		for _, c := range analysis.FlowCallers(im.oldCols, []analysis.FlowTarget{target})[target] {
			it.Impact = append(it.Impact, Impact{Level: LevelBreaks, Text: fmt.Sprintf("Breaks %s: it runs this flow, which is deleted.", cmp.Or(c.FlowName, c.Flow, c.Hook)), Users: []User{{Kind: "flow", Name: c.Flow}}})
		}
	} else if callers := analysis.FlowCallers(im.newCols, []analysis.FlowTarget{target})[target]; len(callers) > 0 {
		var names []string
		var users []User
		for _, c := range callers {
			names = append(names, cmp.Or(c.FlowName, c.Flow, c.Hook))
			users = append(users, User{Kind: "flow", Name: c.Flow, Step: stepName(c)})
		}
		it.Impact = append(it.Impact, Impact{Level: LevelInfo, Text: fmt.Sprintf("Run as a subflow by %s.", nameList(names)), Users: users})
	}
	for _, s := range im.b.o.Schedules {
		if s.Flow != it.ID || s.Collection != im.b.now.Manifest.ID {
			continue
		}
		it.Impact = append(it.Impact, scheduleOfFlow(it, s))
	}
	for _, u := range im.broken {
		if u.flowID == it.ID && u.flow == it.Name {
			it.Impact = append(it.Impact, brokenImpact(u))
		}
	}
}

func scheduleOfFlow(it *Item, s Schedule) Impact {
	u := []User{{Kind: "schedule", Name: s.Name}}
	switch {
	case it.State == Deleted:
		return Impact{Level: LevelBreaks, Text: fmt.Sprintf("Schedule %s (%s) runs this flow, which is deleted.", s.Name, s.Cron), Users: u}
	case s.Disabled:
		return Impact{Level: LevelInfo, Text: fmt.Sprintf("Schedule %s (%s) runs this flow; it is switched off.", s.Name, s.Cron), Users: u}
	case it.State == Added:
		return Impact{Level: LevelInfo, Text: fmt.Sprintf("Schedule %s (%s) runs this flow.", s.Name, s.Cron), Users: u}
	}
	return Impact{Level: LevelChanges, Text: fmt.Sprintf("Schedule %s (%s) runs this flow: its next run uses the changed steps.", s.Name, s.Cron), Users: u}
}

// environment says what a changed variable does to the files that read it.
func (im *impactor) environment(it *Item) {
	old, okOld := im.environmentNamed(im.b.before, it.ID)
	now, okNow := im.environmentNamed(im.b.now, it.ID)
	if !okOld || !okNow {
		return
	}
	im.variableImpact(it, "env", old.Vars, now.Vars)
}

func (im *impactor) environmentNamed(c model.Collection, id model.ID) (model.Environment, bool) {
	i := slices.IndexFunc(c.Environments, func(e model.Environment) bool { return e.ID == id })
	if i < 0 {
		return model.Environment{}, false
	}
	return c.Environments[i], true
}

// collection does the same for the variables of the collection's own file.
func (im *impactor) collection(it *Item) {
	asVars := func(kvs []model.KeyValue) []model.EnvVar {
		out := make([]model.EnvVar, len(kvs))
		for i, kv := range kvs {
			out[i] = model.EnvVar{Name: kv.Key, Value: kv.Value}
		}
		return out
	}
	im.variableImpact(it, "collection_var", asVars(im.b.before.Manifest.Variables), asVars(im.b.now.Manifest.Variables))
}

// variableImpact looks at variables removed or changed and says who reads them.
func (im *impactor) variableImpact(it *Item, namespace string, old, now []model.EnvVar) {
	if im.b.o.Reads == nil {
		return
	}
	readers := map[string][]Reader{}
	for _, r := range im.b.o.Reads(im.b.now) {
		if r.Namespace == namespace {
			readers[r.Name] = append(readers[r.Name], r)
		}
	}
	for _, x := range old {
		rs := readers[x.Name]
		if len(rs) == 0 {
			continue
		}
		i := slices.IndexFunc(now, func(y model.EnvVar) bool { return y.Name == x.Name })
		switch {
		case i < 0 && slices.ContainsFunc(rs, func(r Reader) bool { return !r.Guarded }):
			it.Impact = append(it.Impact, Impact{Level: LevelBreaks, Text: fmt.Sprintf("Breaks what reads %s: %s. Without the variable they fail when this is the one in use.", x.Name, readerList(rs)), Users: readerUsers(rs)})
		case i >= 0 && (now[i].Value != x.Value || now[i].Secret != x.Secret):
			it.Impact = append(it.Impact, Impact{Level: LevelChanges, Text: fmt.Sprintf("%s read %s: they use its new value.", capitalNames(readerList(rs)), x.Name), Users: readerUsers(rs)})
		}
	}
}

func readerList(rs []Reader) string {
	names := make([]string, len(rs))
	for i, r := range rs {
		names[i] = r.Owner
	}
	return nameList(names)
}

func capitalNames(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func readerUsers(rs []Reader) []User {
	out := make([]User, len(rs))
	for i, r := range rs {
		out[i] = User{Kind: r.Kind, Name: r.Owner}
	}
	return out
}

// auth finds the requests that sign with a named authentication that was changed, renamed or deleted.
func (im *impactor) auth(it *Item) {
	was, okOld := authNamed(im.b.before, it.ID)
	now, okNow := authNamed(im.b.now, it.ID)
	if !okOld {
		return
	}
	users := requestsUsingAuth(im.b.now, was.Name)
	if len(users) == 0 {
		return
	}
	names := make([]string, len(users))
	us := make([]User, len(users))
	for i, r := range users {
		names[i], us[i] = r.Path, User{Kind: "request", Name: r.Path}
	}
	switch {
	case !okNow:
		it.Impact = append(it.Impact, Impact{Level: LevelBreaks, Text: fmt.Sprintf("Breaks %s: they sign with %s, which is deleted.", nameList(names), was.Name), Users: us})
	case now.Name != was.Name:
		it.Impact = append(it.Impact, Impact{Level: LevelBreaks, Text: fmt.Sprintf("Breaks %s: they still name the authentication %s.", nameList(names), was.Name), Users: us})
	default:
		it.Impact = append(it.Impact, Impact{Level: LevelChanges, Text: fmt.Sprintf("%s sign with this authentication: they use the changed settings.", capitalNames(nameList(names))), Users: us})
	}
}

func authNamed(c model.Collection, id model.ID) (model.NamedAuth, bool) {
	i := slices.IndexFunc(c.Auths, func(a model.NamedAuth) bool { return a.ID == id })
	if i < 0 {
		return model.NamedAuth{}, false
	}
	return c.Auths[i], true
}

func requestsUsingAuth(c model.Collection, name string) []model.Request {
	var out []model.Request
	for _, r := range c.Requests {
		if slices.ContainsFunc(r.Versions, func(v model.RequestVersion) bool { return v.Auth != nil && v.Auth.Use == name }) {
			out = append(out, r)
		}
	}
	return out
}

// addSecrets runs the secrets check on the files that are new or changed.
func (b *builder) addSecrets(items []Item) {
	oldBy := map[string]any{}
	for _, e := range entitiesOf(b.before) {
		oldBy[string(e.kind)+"\x00"+e.key] = e.value
	}
	for _, e := range entitiesOf(b.now) {
		k := string(e.kind) + "\x00" + e.key
		i := slices.IndexFunc(items, func(it Item) bool { return it.Kind == e.kind && it.File == e.rel })
		if i < 0 || items[i].State == Deleted {
			continue
		}
		items[i].Secrets = findings(e.value, oldBy[k])
	}
}
