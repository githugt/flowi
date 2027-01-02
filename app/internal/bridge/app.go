// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"log/slog"
	"slices"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"

	"github.com/githugt/flowi/app/internal/vm"
)

// Emit publishes an event to the front end.
type Emit func(name string, data any)

// App is the view-models behind the window, owned by one Actor, and the
// services the window calls. Every service is built once, in NewApp: the
// window registers them from the main goroutine while the actor already
// reaches them, so none may be created on first use.
type App struct {
	actor               *Actor
	backend             vm.Backend
	worker              *vm.Worker
	workspace           *vm.Workspace
	send                *vm.Send
	pasted              *vm.Pasted // passwords pasted with a command, not saved yet
	log                 *vm.RunLog
	history             *vm.History
	problems            *vm.Problems
	scheduler           vm.Scheduler // autosave timers
	pickers             Pickers
	wsFile              WorkspaceFile       // nil when the app was built without one (tests)
	specs               SpecOverlays        // nil when the app was built without them (tests)
	variables           CollectionVariables // nil when the app was built without them (tests)
	connections         Connections         // nil when the app was built without them (tests)
	connectionsService  *ConnectionsService
	dial                Dial         // how a connection is tried; nil for a plain TCP connection
	destinations        Destinations // nil when the app was built without them (tests)
	ledger              Ledger       // likewise
	ledgerService       *LedgerService
	workbench           Workbench // likewise
	workbenchService    *WorkbenchService
	notebooks           Notebooks // likewise
	notebooksService    *NotebooksService
	docsService         *DocsService
	destinationsService *DestinationsService
	quit                func()
	treeReady           *firstLoad // the workspace tree has loaded once
	emit                Emit
	logger              *slog.Logger // for what the app cannot report in the window
	changelog           string       // CHANGELOG.md as it was when the app was built, for the welcome screen
	// openProblems is what opening the workspace reported, for the
	// Problems panel's notice; set in NewApp, or by SetOpenProblems once a workspace that was opened in the background is.
	openProblems diag.List
	opened       <-chan struct{} // closed when the workspace is open; nil when it was open from the start (WithOpening)
	// matrices are the matrix runs in progress, which a Cancel reaches by node.
	matrices matrixRuns
	// approvals are the questions of approve steps that are waiting for an answer (approvals.go).
	approvals *approvals
	// loadRun is the load test of the Run window (runner_load.go).
	loadRun *loadRun
	// fuzzRun is the fuzz of the Run window (runner_fuzz.go).
	fuzzRun *fuzzRun

	tree          *WorkspaceService
	flows         *FlowService
	requests      *RequestService
	envService    *EnvironmentService
	panels        *PanelsService
	settings      *SettingsService
	secrets       *SecretsService
	manager       *ManagerService
	system        *SystemService
	importer      *ImportService
	schedules     *SchedulesService
	replayer      *ReplayerService
	recorder      *RecorderService
	examples      *ExamplesService
	blueprints    *BlueprintsService
	auths         *AuthsService
	trash         *TrashService
	checks        *ChecksService
	ci            *CIService
	git           *GitService
	collection    *CollectionService
	hooks         *HooksService
	session       *SessionService
	welcome       *WelcomeService
	tracing       *TracingService
	runner        *RunnerService
	passphrase    *PassphraseService
	workspaceList *WorkspaceListService
	workspaces    *WorkspaceList // nil when the app was built without it (tests)
	toolServices
}

// Option changes how NewApp builds the app.
type Option func(*appOptions)

type appOptions struct {
	logger       *slog.Logger
	openProblems diag.List
	opened       <-chan struct{}
	wsFile       WorkspaceFile
	workspaces   *WorkspaceList
	specs        SpecOverlays
	variables    CollectionVariables
	connections  Connections
	destinations Destinations
	ledger       Ledger
	workbench    Workbench
	notebooks    Notebooks
	changelog    string
	tracer       vm.Tracer
	dial         Dial
}

// WithLogger sets the logger for what the app cannot report in the window
// (a session that could not be kept). The default is slog.Default().
func WithLogger(l *slog.Logger) Option {
	return func(o *appOptions) { o.logger = l }
}

// WithChangelog gives the text of CHANGELOG.md, which the welcome screen shows the latest entry of.
func WithChangelog(text string) Option {
	return func(o *appOptions) { o.changelog = text }
}

// WithTracer gives the exporter the Tracing page controls. Without one, tracing is never on.
func WithTracer(t vm.Tracer) Option {
	return func(o *appOptions) { o.tracer = t }
}

// WithOpening says the workspace is still being opened, and that opened is closed when it is: the first answers wait
// for it (without the time limit they have after it), and what opening reported comes with SetOpenProblems.
func WithOpening(opened <-chan struct{}) Option {
	return func(o *appOptions) { o.opened = opened }
}

// WithOpenProblems passes on what flowi.OpenWorkspace reported. The Problems
// panel then says so, and lists them, as soon as the window shows.
func WithOpenProblems(l diag.List) Option {
	return func(o *appOptions) { o.openProblems = l }
}

// NewApp builds the app over a backend. Call Start to load it.
func NewApp(b vm.Backend, actor *Actor, emit Emit, opts ...Option) *App {
	o := appOptions{logger: slog.Default()}
	for _, opt := range opts {
		opt(&o)
	}
	w := vm.NewWorker(actor.Post)
	if actor.inline {
		w = vm.NewInlineWorkerPosting(actor.Post)
	}
	if actor.OnPanic == nil {
		actor.OnPanic = func(any) { // the stack is in the log; the person gets a plain line
			emit("notice", Notice{Level: "error", Text: "Something went wrong inside Flowi. Your open edits are kept. Check the log for details."})
		}
	}
	ws := vm.NewWorkspace(b, w)
	log, history := vm.NewRunLog(), vm.NewHistory()
	a := &App{actor: actor, backend: b, worker: w, workspace: ws, emit: emit, log: log, history: history,
		send: vm.NewSend(b, w, ws, log, history), problems: vm.NewProblems(b, w, ws), openProblems: o.openProblems, opened: o.opened, logger: o.logger, changelog: o.changelog, wsFile: o.wsFile, workspaces: o.workspaces, specs: o.specs, variables: o.variables, connections: o.connections, destinations: o.destinations, ledger: o.ledger, workbench: o.workbench, dial: o.dial, notebooks: o.notebooks}
	a.approvals = &approvals{}
	a.loadRun = &loadRun{}
	a.fuzzRun = &fuzzRun{}
	if s, ok := b.(interface {
		SetApprover(func(context.Context, engine.Approval) (bool, string))
	}); ok {
		s.SetApprover(a.ask) // every flow the window runs asks here at an approve step
	}
	a.send.OnResult(a.problems.SetRun)
	a.send.OnPrompt(a.promptPerson)
	a.pasted = vm.NewPasted(b, w, ws)
	a.scheduler = vm.NewTimerScheduler(actor.Post)
	a.treeReady = newFirstLoad(a.opened)
	a.buildServices(o.logger, o.tracer)
	return a
}

// buildServices creates every service once. Several subscribe to view-model
// changes, so building one twice would publish its events twice.
func (a *App) buildServices(logger *slog.Logger, tracer vm.Tracer) {
	a.tree = &WorkspaceService{app: a}
	a.flows = &FlowService{app: a, docs: map[string]*openFlow{}}
	a.requests = newRequestService(a)
	a.envService = &EnvironmentService{app: a, envs: map[string]*vm.Environment{}}
	// Open flows and environments follow their files too: a rename, an edit outside the app or a git checkout
	// reloads them, and an open tab without unsaved edits shows the new file; one with edits keeps them and is
	// flagged.
	a.workspace.OnChange(func() {
		for _, o := range a.flows.docs {
			if o.fileless {
				continue // a request's hooks are not a flow of the collection: looking them up would say "removed"
			}
			c, f, found := a.workspace.Flow(o.doc.Target())
			o.doc.Reloaded(c, f, found)
		}
		for _, e := range a.envService.envs {
			e.Reloaded(a.workspace.Environment())
		}
	})
	a.panels = newPanelsService(a)
	a.settings = newSettingsService(a)
	a.secrets = newSecretsService(a)
	a.manager = newManagerService(a)
	a.system = &SystemService{app: a}
	a.importer = newImportService(a)
	a.schedules = newSchedulesService(a)
	a.replayer = newReplayerService(a)
	a.recorder = newRecorderService(a)
	a.examples = newExamplesService(a)
	a.blueprints = newBlueprintsService(a)
	a.auths = newAuthsService(a)
	a.connectionsService = newConnectionsService(a)
	a.destinationsService = newDestinationsService(a)
	a.ledgerService = newLedgerService(a)
	a.workbenchService = newWorkbenchService(a)
	a.notebooksService = newNotebooksService(a)
	a.docsService = newDocsService(a)
	a.trash = &TrashService{app: a}
	a.checks = &ChecksService{app: a}
	a.ci = &CIService{app: a}
	a.git = &GitService{app: a}
	a.collection = &CollectionService{app: a}
	a.hooks = newHooksService(a)
	a.session = newSessionService(a, logger)
	a.welcome = newWelcomeService(a)
	a.passphrase = newPassphraseService(a)
	a.workspaceList = &WorkspaceListService{app: a}
	a.tracing = newTracingService(a, tracer) // after settings: it follows their changes
	a.runner = newRunnerService(a)
	a.buildTools()
}

// SetOpenProblems tells the Problems panel what opening the workspace reported, for a workspace that was opened in the
// background (WithOpening). Call it once the workspace is open; it may be called from any goroutine.
func (a *App) SetOpenProblems(l diag.List) {
	a.actor.Do(func() {
		a.openProblems = l
		a.panels.whole = true
		a.panels.flush()
	})
}

// Start loads the workspace and watches its files until ctx ends. Every
// change publishes the "workspace" event with the new Tree. The Problems
// panel is filled at once, so what is wrong shows without asking.
func (a *App) Start(ctx context.Context) {
	a.tree.loadSidebar() // reads the disk: not on the UI goroutine
	a.actor.Do(func() {
		a.workspace.OnChange(func() {
			a.treeReady.mark()
			a.emit("workspace", a.tree.tree())
		})
		a.workspace.OnLabelChange(func() { a.emit("workspace", a.tree.tree()) })
		a.workspace.OnChange(func() { a.emit("sidebar", a.tree.sidebarView()) }) // a row that is gone leaves Recent
		a.workspace.OnChange(a.requests.reloadSettings)                          // workspace.yaml may change them
		a.settings.vm.OnChange(a.requests.reloadSettings)                        // so may the settings page
		a.workspace.OnWatchProblem(func(err error) {
			a.emit("notice", Notice{Level: "error", Text: "Changes made outside Flowi may not show up: the file watcher failed (" + vm.ErrorText(err) + "). Flowi tries again."})
		})
		a.workspace.Load()
		a.workspace.Watch(ctx)
		a.tracing.vm.Reload() // traces flow from the first send, without the Tracing page being opened
	})
	go a.lockVaultWhenIdle(ctx)
}

// vaultTick is how often the vault is checked against vault.auto_lock.
const vaultTick = 30 * time.Second

// lockVaultWhenIdle locks the secrets vault once vault.auto_lock says it has been idle long enough, until ctx ends.
func (a *App) lockVaultWhenIdle(ctx context.Context) {
	t := time.NewTicker(vaultTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			a.actor.Do(func() { a.secrets.vm.Tick() })
		}
	}
}

// Workspace is the service for the workspace tree and its context menu.
func (a *App) Workspace() *WorkspaceService { return a.tree }

// Flows is the service for open flow documents.
func (a *App) Flows() *FlowService { return a.flows }

// Requests is the service for open requests.
func (a *App) Requests() *RequestService { return a.requests }

// Environments is the service for open environments.
func (a *App) Environments() *EnvironmentService { return a.envService }

// Panels is the service for the footer panels.
func (a *App) Panels() *PanelsService { return a.panels }

// Settings is the service for the settings screen.
func (a *App) Settings() *SettingsService { return a.settings }

// Secrets is the service for the secrets screen.
func (a *App) Secrets() *SecretsService { return a.secrets }

// Manager is the service for the collections manager.
func (a *App) Manager() *ManagerService { return a.manager }

// System is the service for the operating system's dialogs.
func (a *App) System() *SystemService { return a.system }

// Import is the service for the import wizard.
func (a *App) Import() *ImportService { return a.importer }

// Schedules is the service for the schedules screen.
func (a *App) Schedules() *SchedulesService { return a.schedules }

// Replayer is the service for the replayer screen.
func (a *App) Replayer() *ReplayerService { return a.replayer }

// Recorder is the service for the Record tool.
func (a *App) Recorder() *RecorderService { return a.recorder }

// Examples is the service for the Examples tab of a request and the replayer feed.
func (a *App) Examples() *ExamplesService { return a.examples }

// Blueprints is the service for the blueprints library.
func (a *App) Blueprints() *BlueprintsService { return a.blueprints }

// Auths is the service for the Authentications screen.
func (a *App) Auths() *AuthsService { return a.auths }

// Connections is the service for the Connections screen.
func (a *App) Connections() *ConnectionsService { return a.connectionsService }

// Destinations is the service for the Destinations screen.
func (a *App) Destinations() *DestinationsService { return a.destinationsService }

// Ledger is the service for the Ledger screen.
func (a *App) Ledger() *LedgerService { return a.ledgerService }

// Notebooks is the service for the notebook screens and the Notebooks section of the sidebar.
func (a *App) Notebooks() *NotebooksService { return a.notebooksService }

// Docs is the service for the Publish docs dialog.
func (a *App) Docs() *DocsService { return a.docsService }

// Workbench is the service for the Workbench screen.
func (a *App) Workbench() *WorkbenchService { return a.workbenchService }

// Trash is the service for the trash.
func (a *App) Trash() *TrashService { return a.trash }

// Checks is the service for the Checks screen.
func (a *App) Checks() *ChecksService { return a.checks }

// Git is the service for conflicted files and the repository chores.
func (a *App) Git() *GitService { return a.git }

// CI is the service for the "Run in CI…" dialog.
func (a *App) CI() *CIService { return a.ci }

// Collection is the service for the page of one collection.
func (a *App) Collection() *CollectionService { return a.collection }

// Hooks is the service for the hook editor.
func (a *App) Hooks() *HooksService { return a.hooks }

// Session is the service for what carries over between sessions.
func (a *App) Session() *SessionService { return a.session }

// Welcome is the service for the welcome screen and usage reporting.
func (a *App) Welcome() *WelcomeService { return a.welcome }

// Tracing is the service for the Tracing page.
func (a *App) Tracing() *TracingService { return a.tracing }

// Run is the service for the Run window.
func (a *App) Run() *RunnerService { return a.runner }

// Passphrase is the service for the vault's passphrase question.
func (a *App) Passphrase() *PassphraseService { return a.passphrase }

// newRequestService builds the service for open requests.
func newRequestService(a *App) *RequestService {
	s := &RequestService{app: a, reqs: map[string]*openRequest{}}
	// A send starts and ends outside the request's own changes: tell every open request.
	// Before: every open request was sent to the page on every change, and a live stream changes with each message.
	// Only a request that holds send state needs it: the ones involved now, and the ones involved before (they lose it).
	var before []flowi.RequestTarget
	a.send.OnChange(func() {
		now := a.send.Involved()
		for node, o := range s.reqs {
			if t := o.req.Target(); slices.Contains(now, t) || slices.Contains(before, t) {
				s.publish(node, o)
			}
		}
		before = now
	})
	a.pasted.OnChange(func() {
		for node, o := range s.reqs {
			s.publish(node, o)
		}
	})
	// An open request was never told its file was reloaded: after a rename its tab kept the old name, and an
	// untitled draft kept showing its address as its name.
	a.workspace.OnChange(func() {
		for node, o := range s.reqs {
			c, r, found := a.workspace.Request(o.req.Target())
			o.req.Reloaded(c, r, found)
			a.workspace.SetLabel(node, untitledName(a.workspace, node, o.req))
		}
	})
	return s
}

// Shutdown stops what the app started (the replayer) and finishes the
// session writes. Call it once, off the actor.
func (a *App) Shutdown() {
	a.flows.cancelRuns()
	a.passphrase.Close()
	a.replayer.Close()
	a.recorder.Close()
	a.schedules.Close()
	a.webhooks.Stop()
	a.session.writer.Wait()
	if w := a.tree.memory.writer; w != nil {
		w.Wait()
	}
}

// SetQuit installs what ends the application.
func (a *App) SetQuit(quit func()) { a.quit = quit }

// Dirty reports whether any open document has unsaved edits. Call it off the actor.
func (a *App) Dirty() bool {
	dirty := false
	a.actor.Do(func() {
		for _, o := range a.flows.docs {
			dirty = dirty || o.doc.Dirty()
		}
		for _, o := range a.requests.reqs {
			dirty = dirty || o.req.Dirty()
		}
		for _, e := range a.envService.envs {
			dirty = dirty || e.Dirty()
		}
	})
	return dirty
}

// keepEditsTimeout bounds the wait for edit slots to be written on quit.
const keepEditsTimeout = 5 * time.Second

// KeepEdits is what runs before the app quits. A request's unsaved edits are
// written to its edit slot (the autosave would do so only ten seconds after
// the last change, which a quit does not wait for) and come back when the
// tab is opened again. It reports whether edits remain that would be lost:
// flows and environments have no slot, and a slot can refuse a change (a new
// version). Call it off the actor.
func (a *App) KeepEdits() (lost bool) {
	pending := a.flushRequests()
	a.actor.Do(func() {
		for _, o := range a.flows.docs {
			lost = lost || o.doc.Dirty()
		}
		for _, e := range a.envService.envs {
			lost = lost || e.Dirty()
		}
	})
	return waitKept(pending, keepEditsTimeout) || lost
}

// KeepFlowEdits stores the unsaved edits of every open flow, which have no edit
// slot, for the next start (FlowService.Open brings them back). It returns the
// first failure; the quit then stays cancelled. Call it off the actor.
func (a *App) KeepFlowEdits() error {
	// The copies are taken on the actor, the writes happen here, off it.
	var jobs []func() error
	a.actor.Do(func() {
		for _, o := range a.flows.docs {
			if job := o.doc.KeepEditsJob(); job != nil {
				jobs = append(jobs, job)
			}
		}
	})
	for _, job := range jobs {
		if err := job(); err != nil {
			return err
		}
	}
	return nil
}

// DirtyEnvironments counts the environments with unsaved edits: they cannot be
// kept for the next start, because their secrets must not be written aside.
// Call it off the actor.
func (a *App) DirtyEnvironments() (n int) {
	a.actor.Do(func() {
		for _, e := range a.envService.envs {
			if e.Dirty() {
				n++
			}
		}
	})
	return n
}

// waitKept reports whether any edit may be lost: one whose slot refused it,
// or one not answered within timeout. timeout bounds the whole wait, not
// each edit's, so a quit never waits longer than it however many tabs are open.
func waitKept(pending []chan bool, timeout time.Duration) (lost bool) {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for _, p := range pending {
		select {
		case kept := <-p:
			lost = lost || !kept
		case <-deadline.C:
			return true
		}
	}
	return lost
}

// flushRequests starts storing every open request's edit; each channel
// answers whether that request's edit is safe.
func (a *App) flushRequests() []chan bool {
	var pending []chan bool
	a.actor.Do(func() {
		for _, o := range a.requests.reqs {
			done := make(chan bool, 1)
			pending = append(pending, done)
			o.req.FlushResult(func(stored bool) { done <- stored })
		}
	})
	return pending
}

// PromptView is what a request waits for the person to do: the "authprompt" event.
type PromptView struct {
	Kind    string `json:"kind"` // "open": sign in at URL; "device": open URL and enter Code
	URL     string `json:"url"`
	Code    string `json:"code,omitempty"`
	Expires string `json:"expires,omitempty"` // RFC 3339
}

// promptPerson publishes what a waiting request asks of the person, so the window can open the page or show the code.
func (a *App) promptPerson(p engine.AuthPrompted) {
	a.emit("authprompt", PromptView{Kind: p.Kind, URL: p.URL, Code: p.Code, Expires: p.Expires.Format(time.RFC3339)})
}
