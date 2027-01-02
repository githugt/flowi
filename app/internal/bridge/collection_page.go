// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// CollectionService backs the page of one collection: what it is about, its state, what it uses and how it is set up.
// It only gathers what the library already knows; the page edits nothing but the collection's variables, which go
// through ManagerService.SetVariables. The reads touch files and may take a moment, so they run on the caller.
type CollectionService struct {
	app   *App
	drift driftMemory
	tries tryMemory
	// learned are the responses seen by sending a request from the chain builder (see LookChain).
	learned learnedBodies
	// replays are the capture files open for sending from the page (see ReplayOpen).
	replays replayMemory
}

// PageCount is a number the About tab shows.
type PageCount struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

// PageAbout answers "what is this collection about?".
type PageAbout struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Documents   []PageDocument `json:"documents"` // every API document it holds or can write, in one list
	Counts      []PageCount    `json:"counts"`
	// NotIncluded is what no document holds: the kinds of request that have no standard description to write, with how
	// many there are, so the page says what a saved description leaves out.
	NotIncluded []PageNotIncluded `json:"notIncluded"`
}

// PageNotIncluded is a kind of request the generated descriptions leave out.
type PageNotIncluded struct {
	What  string `json:"what"`  // "3 gRPC calls", counted and worded for the number
	Count int    `json:"count"` // how many
	Why   string `json:"why"`   // what to use instead, or that there is nothing
}

// The origins of a document: where it came from decides what can be done with it.
const (
	OriginImported  = "imported"  // an OpenAPI, AsyncAPI or OpenRPC document kept at import: its wording can be edited, it can be updated and removed
	OriginProtobuf  = "protobuf"  // a .proto file the collection has: saved as it is
	OriginGenerated = "generated" // written by Flowi from the requests and rewritten when they change
)

// PageDocument is one API document of the collection, named the way a person calls it: "Kafka", not
// "descriptions/Kafka.asyncapi.yaml". Imported, protobuf and generated documents share this one shape, so the page lists
// them together.
//
// Before: the kept documents and the generated ones were two lists with different words and different buttons.
type PageDocument struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`   // OpenAPI, AsyncAPI, OpenRPC, Protobuf or GraphQL
	Origin string `json:"origin"` // see the Origin constants
	// File is, for an imported or protobuf document, its path relative to the collection: what the kept-spec actions
	// are keyed by. For a generated one it is the name the save dialog starts with.
	File string `json:"file"`
	// Covers says what the document holds, from this collection's requests: "12 HTTP requests".
	Covers string `json:"covers"`
	// Requests is how many of the collection's requests an imported document makes, -1 when that is not known for it
	// (OpenRPC, Protobuf, a document that cannot be read). 0 is a document left over from an import.
	Requests int `json:"requests"`
	// Orphan says no request of the collection has a path an imported document makes: they were deleted, or renamed.
	Orphan bool `json:"orphan"`
	// Export is what SaveExport takes to save it as a file, "" when it cannot be saved from here.
	Export string `json:"export"`
	// Removable says the document can be deleted from the collection folder (an imported one).
	Removable bool `json:"removable"`
}

var describedFile = regexp.MustCompile(`^(.+)\.(openapi|asyncapi|openrpc)\.(?:yaml|yml|json)$`)

// describeFile names a document by its file, relative to the collection: the name without the folder and the
// ".openapi.yaml" ending, and the kind that ending says. A .proto file keeps its path below protos/, which is what
// tells two apart.
func describeFile(rel string) PageDocument {
	d := PageDocument{File: rel, Origin: OriginImported, Requests: -1}
	base := rel[strings.LastIndex(rel, "/")+1:]
	if m := describedFile.FindStringSubmatch(base); m != nil {
		d.Name = m[1]
		d.Kind = map[string]string{"openapi": "OpenAPI", "asyncapi": "AsyncAPI", "openrpc": "OpenRPC"}[m[2]]
		return d
	}
	d.Name = strings.TrimPrefix(rel, "protos/")
	if strings.HasSuffix(rel, ".proto") {
		d.Kind, d.Origin = "Protobuf", OriginProtobuf
	}
	return d
}

// exportOf words an export item that Flowi writes from the requests, named for what it holds. A kept document is
// listed from its own file, so it has none (ok false).
func exportOf(e flowi.ExportItem) (PageDocument, bool) {
	d := PageDocument{Origin: OriginGenerated, File: e.File, Export: e.ID, Requests: -1}
	switch e.ID {
	case flowi.ExportGenerated:
		d.Name, d.Kind = "HTTP requests", "OpenAPI"
	case flowi.ExportGeneratedAsync:
		d.Name, d.Kind = "Message requests", "AsyncAPI"
	case flowi.ExportGraphQL:
		d.Name, d.Kind = "GraphQL operations", "GraphQL"
	default:
		return PageDocument{}, false
	}
	return d, true
}

// PageFlow is one flow with its newest saved run.
type PageFlow struct {
	Name   string `json:"name"`
	Node   string `json:"node"`
	Status string `json:"status"` // the last run's status; "" when it never ran
	Env    string `json:"env"`
	Ran    string `json:"ran"` // when, in local time as "2006-01-02 15:04"; "" when it never ran
}

// PageEndpoint is one request of the collection as the Endpoints tab lists it.
type PageEndpoint struct {
	Node      string       `json:"node"`
	Path      string       `json:"path"` // the request's path in the collection
	Name      string       `json:"name"`
	Summary   string       `json:"summary"`
	Verb      string       `json:"verb"`  // the method, or the protocol of a message, gRPC or data request
	Where     string       `json:"where"` // the URL's path; a channel or the request's own path for what has no URL
	Folder    string       `json:"folder"`
	Tags      []string     `json:"tags"` // its own and its folders'
	Status    *StatusMark  `json:"status,omitempty"`
	Operation string       `json:"operation"` // the operationId it came from
	Versions  []string     `json:"versions"`
	Used      []string     `json:"used"`     // the flows that call it
	Statuses  []StatusView `json:"statuses"` // what its description documents, and whether a saved run ever got it
	Unread    int          `json:"unread"`
	Impact    PageImpact   `json:"impact"`
	Drift     PageDrift    `json:"drift"`
	// Writes is how sending the request changes data ("POST", "GraphQL mutation", "gRPC call"), "" when it only reads.
	// The page asks before it sends anything for a check, and asks more strictly for a request that writes.
	Writes string `json:"writes"`
	// Checkable says a drift check can send it and compare the response: an HTTP or GraphQL request that is not a
	// subscription. Messages, gRPC calls and queries of data have no response schema to compare with.
	Checkable bool `json:"checkable"`
	// Assertions are the lines its default version asserts of the response, as written.
	Assertions []string `json:"assertions"`
}

// PageState answers "is it healthy?".
type PageState struct {
	// StatusesSeen of StatusesTotal: the statuses the imported documents list that a saved run ever returned.
	StatusesSeen  int `json:"statusesSeen"`
	StatusesTotal int `json:"statusesTotal"`
	// RequestsTotal and RequestsUncalled count the collection's requests and those no flow calls; with no flow at all,
	// none is uncalled, since a collection of requests sent by hand is not neglecting its flows.
	RequestsTotal    int `json:"requestsTotal"`
	RequestsUncalled int `json:"requestsUncalled"`
	// Problems are what needs attention, worst first; NotExercised is what no run or flow has put to the test, which
	// is a fact about coverage and not a problem.
	Problems     []PageItem `json:"problems"`
	NotExercised []PageItem `json:"notExercised"`
	Flows        []PageFlow `json:"flows"`
	NeverRan     int        `json:"neverRan"`
	Failing      int        `json:"failing"`
	Broken       []string   `json:"broken"` // files that could not be read
	// Spec are the findings of the spec linter on the kept descriptions, grouped by rule, worst first;
	// SpecTotal is how many findings are problems (errors and warnings), SpecErrors how many are errors and SpecNotes how
	// many are suggestions, which come last and count for nothing else on the page.
	Spec       []PageFindingGroup `json:"spec"`
	SpecTotal  int                `json:"specTotal"`
	SpecErrors int                `json:"specErrors"`
	SpecNotes  int                `json:"specNotes"`
	// ImpactBroken counts the requests something reads that no longer fits their contract; DriftMoved the requests
	// whose responses moved in the last drift check on the page.
	ImpactBroken int `json:"impactBroken"`
	DriftMoved   int `json:"driftMoved"`
}

// PageEnvValue is what an environment says about a collection variable.
type PageEnvValue struct {
	Env    string `json:"env"`
	Value  string `json:"value"`  // "" for an environment that does not set it; hidden for a secret
	Secret bool   `json:"secret"` // the value is not shown
}

// PageVariable is a collection variable with the value each environment gives it.
type PageVariable struct {
	Name        string         `json:"name"`
	Value       string         `json:"value"`
	Description string         `json:"description"`
	PerEnv      []PageEnvValue `json:"perEnv"` // only the environments that override it
}

// PageEnvironment is a workspace environment and how many of the collection's variables it overrides.
type PageEnvironment struct {
	Name      string `json:"name"`
	Overrides int    `json:"overrides"`
}

// PageOwnEnvironment is an environment shipped in the collection's own folder.
type PageOwnEnvironment struct {
	Name string `json:"name"`
	// Have is true when the workspace has one of that name already, so "use it" would overwrite.
	Have bool `json:"have"`
}

// PageSetup answers "how is it configured?".
type PageSetup struct {
	Variables    []PageVariable       `json:"variables"`
	Environments []PageEnvironment    `json:"environments"`
	Own          []PageOwnEnvironment `json:"own"`
}

// PageRule is one rule of the spec linter, as the collection has it set.
type PageRule struct {
	Name    string `json:"name"`
	About   string `json:"about"`
	Default string `json:"default"` // off, warning or error
	Level   string `json:"level"`
	Chosen  bool   `json:"chosen"` // the collection's lint file sets it
}

// CollectionPage is everything the collection page shows.
type CollectionPage struct {
	ID        string         `json:"id"`
	About     PageAbout      `json:"about"`
	Endpoints []PageEndpoint `json:"endpoints"`
	State     PageState      `json:"state"`
	Uses      PageUses       `json:"uses"`
	Setup     PageSetup      `json:"setup"`
	Schemas   PageSchemas    `json:"schemas"`
}

// pageInput is what the page is built from: all of it read from the library by Page, so the build is plain data.
type pageInput struct {
	Collection   model.Collection
	Specs        []string       // the kept descriptions' files, relative to the collection
	Counts       map[string]int // how many requests each kept description makes, by file
	Exports      []flowi.ExportItem
	Impact       []analysis.Report // one for each request something uses
	Drift        []flowDrift       // the newest drift check of each flow
	Coverage     analysis.Coverage
	LastRun      map[model.ID]*flowi.RunSummary // a flow's newest saved run; absent when it never ran
	Workspace    []model.Environment            // the workspace's environments
	Own          []model.Environment            // the ones in the collection's own folder
	Mounted      map[model.ID]bool
	SpecFindings diag.List               // what the spec linter finds in this collection's kept descriptions, notes included
	Schemas      []analysis.StoredSchema // the schemas stored for the default version of each request
	Decisions    []flowi.LinkDecision    // what the collection's people decided about where inputs come from
	Records      []engine.Record         // the responses stored for the collection's requests, with the requests as sent
}

// Page gathers the page of a collection. A part that cannot be read is left empty; the rest still shows.
func (s *CollectionService) Page(collection string) (CollectionPage, error) {
	id := model.ID(collection)
	var found *model.Collection
	for _, c := range s.app.backend.Collections() {
		if c.Manifest.ID == id {
			c := c
			found = &c
			break
		}
	}
	if found == nil {
		return CollectionPage{}, fmt.Errorf("collection %q is not in the workspace", collection)
	}
	in := pageInput{Collection: *found, LastRun: map[model.ID]*flowi.RunSummary{}, Mounted: map[model.ID]bool{}}
	in.Specs = s.app.backend.DescriptionFiles(id)
	in.Counts = s.app.backend.DescriptionRequests(id)
	if reports, err := s.app.backend.CollectionImpact(id); err == nil {
		in.Impact = reports
	}
	if items, err := s.app.backend.ExportItems(id); err == nil {
		in.Exports = items
	}
	in.Drift = s.drift.of(collection)
	if cov, err := s.app.backend.Coverage(id); err == nil {
		in.Coverage = cov
	}
	for _, f := range found.Flows {
		// The newest run of the flow itself: a run of one step or a check made for something else is not its state.
		for _, run := range s.app.backend.FlowRuns(flowi.FlowTarget{Collection: id, Flow: f.ID}, 0) {
			if run.Counted() {
				in.LastRun[f.ID] = &run
				break
			}
		}
	}
	if found, err := s.app.backend.LintSpecs(id); err == nil {
		in.SpecFindings = found
	}
	in.Schemas = s.storedSchemas(*found)
	if records, err := s.app.backend.StoredRecords(id); err == nil {
		in.Records = records
	}
	if decisions, err := s.app.backend.LinkDecisions(id); err == nil {
		in.Decisions = decisions
	}
	in.Workspace = s.app.backend.Environments()
	if own, _, err := s.app.backend.CollectionEnvironments(id); err == nil {
		in.Own = own
	}
	for _, c := range s.app.backend.Collections() {
		in.Mounted[c.Manifest.ID] = true
	}
	return emptyCollections(pageOf(in)), nil
}

// pageOf builds the page from what was read.
func pageOf(in pageInput) CollectionPage {
	c := in.Collection
	endpoints := pageEndpointsOf(in)
	return CollectionPage{
		ID:        string(c.Manifest.ID),
		About:     pageAboutOf(in),
		Endpoints: endpoints,
		State:     pageStateOf(in, endpoints),
		Uses:      pageUsesOf(in),
		Setup:     pageSetupOf(in),
		Schemas:   schemasWithLinks(in),
	}
}

// documentsOf lists every document of the collection in one list: the ones kept at import, then the .proto files, then
// the ones Flowi writes from the requests. An imported one says how many requests it makes, and is an orphan when that
// is none; each says which export saves it.
func documentsOf(in pageInput) []PageDocument {
	exportIDs := map[string]bool{}
	for _, e := range in.Exports {
		exportIDs[e.ID] = true
	}
	var imported, protos, generated []PageDocument
	for _, f := range in.Specs {
		d := describeFile(f)
		if n, ok := in.Counts[f]; ok && d.Origin == OriginImported {
			d.Requests = n
			d.Orphan = n == 0
		}
		switch d.Origin {
		case OriginProtobuf:
			if id := "proto:" + d.Name; exportIDs[id] {
				d.Export = id
			}
			protos = append(protos, d)
		default:
			if base, ok := strings.CutPrefix(f, "descriptions/"); ok && !strings.Contains(base, "/") {
				if id := "kept:" + base; exportIDs[id] {
					d.Export = id
				}
				d.Removable = true
			}
			imported = append(imported, d)
		}
	}
	versions := versionsByFamily(in.Collection)
	for _, e := range in.Exports {
		if d, ok := exportOf(e); ok {
			d.Covers = exportCovers(e.ID, versions)
			if e.ID == flowi.ExportGraphQL {
				d.Covers = countWords(graphqlRequestCount(in.Collection), "GraphQL request", "GraphQL requests") + ", the document of each, as written"
			}
			generated = append(generated, d)
		}
	}
	return slices.Concat(imported, protos, generated)
}

// graphqlRequestCount is how many requests send a GraphQL document, by the version each opens on: the ones the
// operations document is written from.
func graphqlRequestCount(c model.Collection) int {
	n := 0
	for _, r := range c.Requests {
		if len(r.Versions) == 0 {
			continue
		}
		if g := r.Versions[analysis.DefaultVersion(r)].Body.GraphQL; g != nil && strings.TrimSpace(g.Query) != "" {
			n++
		}
	}
	return n
}

// requestsWithAssertions counts the requests whose default version asserts something of its response.
//
// Before: nothing listed which requests are checked, short of opening each.
func requestsWithAssertions(c model.Collection) int {
	n := 0
	for _, r := range c.Requests {
		if len(r.Versions) > 0 && len(r.Versions[analysis.DefaultVersion(r)].Assert) > 0 {
			n++
		}
	}
	return n
}

func pageAboutOf(in pageInput) PageAbout {
	c := in.Collection
	a := PageAbout{Name: c.Manifest.Name, Description: c.Manifest.Description, Documents: documentsOf(in)}
	a.Counts = []PageCount{
		{"Requests", len(c.Requests)},
		{"Flows", len(c.Flows)},
		{"Documented operations", len(in.Coverage.Operations)},
		{"Folders", vm.FolderCount(c)},
		{"Environments", len(c.Environments)},
		{"Requests with assertions", requestsWithAssertions(c)},
	}
	a.NotIncluded = notIncluded(versionsByFamily(c))
	return a
}

func pageStateOf(in pageInput, endpoints []PageEndpoint) PageState {
	c := in.Collection
	st := PageState{Flows: []PageFlow{}, Broken: []string{}}
	impact, drift := impactByPath(in), pageDriftOf(c, in.Drift)
	t := in.Coverage.Totals()
	st.StatusesSeen, st.StatusesTotal = t.SeenStatuses, t.Statuses
	st.RequestsTotal = len(endpoints)
	if len(c.Flows) > 0 {
		for _, e := range endpoints {
			if len(e.Used) == 0 {
				st.RequestsUncalled++
			}
		}
	}
	for _, f := range c.Flows {
		pf := PageFlow{Name: pageFlowLabel(f), Node: "f:" + string(c.Manifest.ID) + ":" + string(f.ID)}
		if r := in.LastRun[f.ID]; r != nil {
			pf.Status, pf.Env = r.Status, r.Env
			pf.Ran = r.Started.Local().Format("2006-01-02 15:04")
			if r.Status != "passed" {
				st.Failing++
			}
		} else {
			st.NeverRan++
		}
		st.Flows = append(st.Flows, pf)
	}
	slices.SortStableFunc(st.Flows, func(a, b PageFlow) int { return strings.Compare(a.Name, b.Name) })
	for _, b := range c.Broken {
		st.Broken = append(st.Broken, b.Path)
	}
	st.Spec, st.SpecTotal, st.SpecErrors, st.SpecNotes = specFindingsOf(in, endpoints)
	for _, i := range impact {
		if i.Broken > 0 {
			st.ImpactBroken++
		}
	}
	for _, d := range drift {
		if d.Moved() > 0 {
			st.DriftMoved++
		}
	}
	st.Problems, st.NotExercised = healthItemsOf(len(c.Flows) > 0, st, endpoints)
	return st
}

func pageFlowLabel(f model.Flow) string {
	if f.Path != "" {
		return f.Path
	}
	return f.Name
}

func pageSetupOf(in pageInput) PageSetup {
	c := in.Collection
	s := PageSetup{Variables: []PageVariable{}, Environments: []PageEnvironment{}, Own: []PageOwnEnvironment{}}
	names := map[string]bool{}
	for _, v := range c.Manifest.Variables {
		pv := PageVariable{Name: v.Key, Value: v.Value, Description: v.Description, PerEnv: []PageEnvValue{}}
		names[v.Key] = true
		for _, e := range in.Workspace {
			for _, ev := range e.Vars {
				if ev.Name != v.Key {
					continue
				}
				val := PageEnvValue{Env: e.Name, Value: ev.Value, Secret: ev.Secret}
				if ev.Secret {
					val.Value = ""
				}
				pv.PerEnv = append(pv.PerEnv, val)
			}
		}
		s.Variables = append(s.Variables, pv)
	}
	have := map[string]bool{}
	for _, e := range in.Workspace {
		have[e.Name] = true
		n := 0
		for _, ev := range e.Vars {
			if names[ev.Name] {
				n++
			}
		}
		s.Environments = append(s.Environments, PageEnvironment{Name: e.Name, Overrides: n})
	}
	for _, e := range in.Own {
		s.Own = append(s.Own, PageOwnEnvironment{Name: e.Name, Have: have[e.Name]})
	}
	return s
}

// SpecRules lists the spec linter's rules with the level this collection gives each.
func (s *CollectionService) SpecRules(collection string) ([]PageRule, error) {
	rules, err := s.app.backend.SpecLintRules(model.ID(collection))
	if err != nil {
		return nil, errors.New(vm.ErrorText(err))
	}
	out := make([]PageRule, 0, len(rules))
	for _, r := range rules {
		out = append(out, PageRule{Name: r.Name, About: r.About, Default: r.Default, Level: r.Level, Chosen: r.Chosen})
	}
	return out, nil
}

// SetSpecRule sets how seriously a rule is taken in this collection: "off", "warning", "error", or "" for the rule's
// default. The workspace is read again so the findings follow at once.
func (s *CollectionService) SetSpecRule(collection, rule, level string) error {
	if err := s.app.backend.SetSpecLintRule(model.ID(collection), rule, level); err != nil {
		return errors.New(vm.ErrorText(err))
	}
	s.app.actor.Do(s.app.workspace.Load)
	return nil
}

// pageEndpointsOf lists the collection's requests, by where they are called, with what the descriptions and runs say
// about each.
func pageEndpointsOf(in pageInput) []PageEndpoint {
	c := in.Collection
	ops := map[string]analysis.OperationCoverage{}
	for _, op := range in.Coverage.Operations {
		if _, seen := ops[op.Request]; !seen {
			ops[op.Request] = op
		}
	}
	callers := flowsCalling(c)
	impact, drift := impactByPath(in), pageDriftOf(c, in.Drift)
	out := []PageEndpoint{}
	for _, r := range c.Requests {
		e := PageEndpoint{
			Node: "r:" + string(c.Manifest.ID) + ":" + string(r.ID), Path: r.Path, Name: r.Name, Summary: r.Description,
			Tags: nonNil(c.RequestTags(r)), Operation: r.Operation, Versions: []string{}, Used: []string{}, Statuses: []StatusView{}, Assertions: []string{},
			Folder: pageFolder(r.Path), Where: r.Path, Impact: impact[r.Path], Drift: drift[r.Path],
		}
		for _, v := range r.Versions {
			e.Versions = append(e.Versions, v.Label)
		}
		if len(r.Versions) > 0 {
			v := r.Versions[analysis.DefaultVersion(r)]
			e.Verb = vm.Verb(v)
			e.Writes, _ = flowi.WritesOf(v)
			e.Assertions = append(e.Assertions, v.Assert...)
			e.Checkable = v.Family().OverHTTP() && !v.IsSubscription()
			if e.Summary == "" {
				e.Summary = firstLine(v.Docs)
			}
			switch {
			case v.Async != nil:
				e.Where = v.Async.Channel
			case v.GRPC == nil && v.SQL() == nil && v.URL != "":
				e.Where = pageURLPath(v.URL)
			}
		}
		e.Used = callers[r.ID]
		if op, ok := ops[r.Path]; ok {
			for _, f := range op.Used { // the description's own count also knows hooks
				if !slices.Contains(e.Used, f) {
					e.Used = append(e.Used, f)
				}
			}
			slices.Sort(e.Used)
			e.Unread = len(op.Unread)
			for _, st := range op.Statuses {
				e.Statuses = append(e.Statuses, StatusView{Status: st.Status, Seen: st.Seen})
			}
		}
		e.Status = pageStatusMark(c, c.RequestStatus(r))
		out = append(out, e)
	}
	slices.SortStableFunc(out, func(a, b PageEndpoint) int {
		if d := strings.Compare(a.Where, b.Where); d != 0 {
			return d
		}
		return strings.Compare(a.Verb, b.Verb)
	})
	return out
}

// pageFolder is the folder a request path is in, "" for the top.
func pageFolder(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[:i]
	}
	return ""
}

// pageURLPath is the path of a request's URL without its host, its template base ({{env.base_url}}) or its query.
func pageURLPath(u string) string { return analysis.URLPath(u) }

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}

// pageStatusMark is the development status of an item as the window draws it; nil when it has none.
func pageStatusMark(c model.Collection, st model.StatusOf) *StatusMark {
	if st.Name == "" {
		return nil
	}
	mark := StatusMark{Name: st.Name, From: st.From, Inherited: st.From != ""}
	if def, ok := c.StatusNamed(st.Name); ok {
		mark.Color, mark.Icon = def.Color, def.Icon
	} else {
		mark.Unknown = true
	}
	return &mark
}

// flowsCalling lists, for each request, the flows of the collection that send it from a step at any depth.
func flowsCalling(c model.Collection) map[model.ID][]string {
	byPath := map[string]model.ID{}
	for _, r := range c.Requests {
		byPath[r.Path] = r.ID
	}
	out := map[model.ID][]string{}
	for _, f := range c.Flows {
		flow := pageFlowLabel(f)
		for n := range model.Walk(f.Nodes) {
			if n.Request == nil {
				continue
			}
			ref := n.Request.Request
			id := ref.ID
			if id == "" {
				id = byPath[ref.Path]
			}
			if id != "" && !slices.Contains(out[id], flow) {
				out[id] = append(out[id], flow)
			}
		}
	}
	return out
}

// impactByPath sums each request's report, by the request's path. A request nothing uses is not in it, and the
// zero value says "no consumers".
func impactByPath(in pageInput) map[string]PageImpact {
	out := map[string]PageImpact{}
	for _, rep := range in.Impact {
		out[rep.Request] = pageImpactOf(rep)
	}
	return out
}

// SaveExport asks where to save one of the descriptions the page lists (see PageExport) and writes it there. It
// returns the file, "" when the person cancelled. The description is read when the dialog is answered, so what is
// saved is what the collection says then.
func (s *CollectionService) SaveExport(collection, id string) (string, error) {
	if s.app.pickers.Save == nil {
		return "", errNoDialogs
	}
	items, err := s.app.backend.ExportItems(model.ID(collection))
	if err != nil {
		return "", errors.New(vm.ErrorText(err))
	}
	i := slices.IndexFunc(items, func(e flowi.ExportItem) bool { return e.ID == id })
	if i < 0 {
		return "", flowi.ErrNoExport
	}
	path, err := s.app.pickers.Save("Save the API description", items[i].File)
	if err != nil || path == "" {
		return "", err
	}
	data, err := s.app.backend.ExportDescription(model.ID(collection), id)
	if err != nil {
		return "", errors.New(vm.ErrorText(err))
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", fmt.Errorf("saving the description: %w", err)
	}
	return path, nil
}

// RemoveDescription deletes a kept description (its file as the page lists it, relative to the collection) with its
// overlays, the overlay of Flowi's own edits and the files kept beside it. Nothing goes to the trash, so the page
// asks first. The requests it made stay. The workspace is read again so the page follows at once.
//
// Before: a description an import kept could not be removed from the window, so one left over from an import of
// requests that were later deleted stayed in the lists for good.
func (s *CollectionService) RemoveDescription(collection, file string) error {
	if err := s.app.backend.RemoveDescription(model.ID(collection), file); err != nil {
		return errors.New(vm.ErrorText(err))
	}
	s.app.actor.Do(s.app.workspace.Load)
	return nil
}

// versionsByFamily counts the request versions of each family: the generated descriptions have one operation per
// version, and a request with versions of two families is described for one and left out for the other.
func versionsByFamily(c model.Collection) map[model.Family]int {
	n := map[model.Family]int{}
	for _, r := range c.Requests {
		for _, v := range r.Versions {
			n[v.Family()]++
		}
	}
	return n
}

// exportCovers says what a generated description holds. A GraphQL operation is described as the HTTP request it is,
// and the schema of the API behind it is not written.
func exportCovers(id string, n map[model.Family]int) string {
	switch id {
	case flowi.ExportGenerated:
		out := countWords(n[model.FamilyHTTP]+n[model.FamilyGraphQL], "request", "requests")
		if g := n[model.FamilyGraphQL]; g > 0 {
			out += fmt.Sprintf(", %d of them GraphQL (as plain HTTP calls: the GraphQL schema is not included)", g)
		}
		return out
	case flowi.ExportGeneratedAsync:
		return countWords(n[model.FamilyMessaging], "request", "requests")
	}
	return ""
}

// notIncluded lists the kinds of request no generated description holds, in a stable order.
func notIncluded(n map[model.Family]int) []PageNotIncluded {
	out := []PageNotIncluded{}
	for _, k := range []struct {
		family         model.Family
		one, many, why string
	}{
		{model.FamilyRPC, "gRPC call", "gRPC calls", "Their description is the .proto files, listed above when the collection has them."},
		{model.FamilyDataset, "database query", "database queries", "They have no standard description. Each query is a SQL text in its request."},
		{model.FamilyFile, "file query", "file queries", "They have no standard description. Each query is a SQL text in its request."},
	} {
		if n[k.family] > 0 {
			out = append(out, PageNotIncluded{What: countWords(n[k.family], k.one, k.many), Count: n[k.family], Why: k.why})
		}
	}
	return out
}

func countWords(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// storedSchemas reads the schemas stored for the default version of every request of c.
func (s *CollectionService) storedSchemas(c model.Collection) []analysis.StoredSchema {
	var out []analysis.StoredSchema
	for _, r := range c.Requests {
		if len(r.Versions) == 0 {
			continue
		}
		version := r.Versions[analysis.DefaultVersion(r)].Label
		target := flowi.RequestTarget{Collection: c.Manifest.ID, Request: r.ID}
		for _, part := range s.app.backend.ListSchemas(target, version) {
			if schema, source, ok := s.app.backend.SchemaFor(target, version, part); ok {
				out = append(out, analysis.StoredSchema{Request: r.Path, Node: analysis.RequestNode(c, r), Kind: part.Kind, Status: part.Status, Source: string(source), Schema: schema})
			}
		}
	}
	return out
}
