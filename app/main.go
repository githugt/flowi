// SPDX-License-Identifier: AGPL-3.0-or-later

// Command flowi is the web-view front end of Flowi.
package main

import (
	"context"
	"embed"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/vault"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/githugt/flowi/app/internal/backend"
	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/buildinfo"
	"github.com/githugt/flowi/app/internal/tracing"
	"github.com/githugt/flowi/app/internal/uithread"
	"github.com/githugt/flowi/app/internal/vm"
)

//go:embed all:frontend/dist
var assets embed.FS

// appIcon is the window icon on Linux. macOS and Windows take theirs from the app bundle and the executable.
//
//go:embed build/appicon.png
var appIcon []byte

// changelog is what the welcome screen shows the latest entry of.
//
//go:embed CHANGELOG.md
var changelog string

func main() {
	// WebKitGTK kills the program with a signal when its helpers are missing; say what to install instead.
	if !systemReady() {
		os.Exit(1)
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	var quitting atomic.Bool // the user confirmed quitting with unsaved edits
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var wails *application.App
	var app *bridge.App
	var mayQuit func() bool
	// The vault asks for its passphrase only when a secret is first used,
	// by which time app is set and the window shows.
	ask := func() (string, error) { return app.Passphrase().Ask() }
	askNew := func() (string, error) { return app.Passphrase().AskNew() }
	tracer := tracing.NewHolder(slog.Default())
	paths, err := settings.DiscoverPaths(os.Environ())
	if err != nil {
		return fmt.Errorf("finding the config folder: %w", err)
	}
	// The workspace to open: FLOWI_WORKSPACE, or the one chosen in the window or with `flowi workspaces use`, or the default.
	catalog := flowi.NewWorkspaces(paths)
	workspaceName, err := catalog.Selected("", os.Environ())
	if err != nil {
		return fmt.Errorf("choosing the workspace: %w", err)
	}
	// The workspace is read on a goroutine of its own, after the window is up (see below): its first calls wait for it.
	// Before: the window was created only once every collection was read, so a big workspace meant a wait with no window.
	opening := backend.NewOpening(backend.SessionDirOf(paths, workspaceName))
	emit := bridge.DedupeEmit(func(name string, data any) { wails.Event.Emit(name, data) })
	// The guard learns which goroutine is the UI actor, so a library call made on it is caught: it panics when
	// FLOWI_DEBUG_UITHREAD is set (development), and is logged once per call otherwise.
	// Before: the guard was never marked, so it checked nothing.
	guard := uithread.NewGuard(os.Getenv("FLOWI_DEBUG_UITHREAD") != "")
	actor := bridge.NewActor(ctx)
	actor.MarkGuard(guard)
	app = bridge.NewApp(backend.NewOver(opening, guard), actor, emit,
		bridge.WithLogger(slog.Default()), bridge.WithTracer(tracer), bridge.WithChangelog(changelog), bridge.WithOpening(opening.Done()), bridge.WithWorkspaceFile(opening), bridge.WithSpecOverlays(opening), bridge.WithCollectionVariables(opening), bridge.WithConnections(opening), bridge.WithDestinations(opening), bridge.WithLedger(opening), bridge.WithWorkbench(opening), bridge.WithNotebooks(opening), bridge.WithWorkspaces(bridge.WorkspaceList{Catalog: catalog, Environ: os.Environ()}))

	wails = application.New(application.Options{
		Name:        "Flowi",
		Description: "Flowi",
		OnShutdown: func() {
			app.Shutdown()
			if ws, _, err := opening.Result(); err == nil && ws != nil {
				_ = ws.Close() // stops the example's demo server and removes its folder; Close never fails today
			}
			closeTracing(tracer)
			// Switching workspace quits and starts again: the new process opens the workspace that was chosen.
			if app.Relaunching() {
				startAgain()
			}
		},
		// Cmd+Q and the Quit menu item do not close the window first, so the
		// guard sits here too.
		ShouldQuit: func() bool { return mayQuit() },
		Services: []application.Service{
			application.NewService(app.Workspace()),
			application.NewService(app.Flows()),
			application.NewService(app.Requests()),
			application.NewService(app.Environments()),
			application.NewService(app.Panels()),
			application.NewService(app.Settings()),
			application.NewService(app.Secrets()),
			application.NewService(app.Manager()),
			application.NewService(app.System()),
			application.NewService(app.Import()),
			application.NewService(app.Schedules()),
			application.NewService(app.Replayer()),
			application.NewService(app.Recorder()),
			application.NewService(app.Examples()),
			application.NewService(app.Blueprints()),
			application.NewService(app.Auths()),
			application.NewService(app.Connections()),
			application.NewService(app.Destinations()),
			application.NewService(app.Ledger()),
			application.NewService(app.Workbench()),
			application.NewService(app.Notebooks()),
			application.NewService(app.Docs()),
			application.NewService(app.Trash()),
			application.NewService(app.Checks()),
			application.NewService(app.CI()),
			application.NewService(app.Git()),
			application.NewService(app.Collection()),
			application.NewService(app.Hooks()),
			application.NewService(app.Session()),
			application.NewService(app.Passphrase()),
			application.NewService(app.Welcome()),
			application.NewService(app.Tracing()),
			application.NewService(app.Run()),
			application.NewService(app.WorkspaceList()),
			application.NewService(app.Decoder()),
			application.NewService(app.HAR()),
			application.NewService(app.Compare()),
			application.NewService(app.Database()),
			application.NewService(app.Webhooks()),
			application.NewService(app.Security()),
		},
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Mac:    application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	// On Linux the window has no native menu: its button sits beside the window buttons and cannot be moved. The page
	// draws its own menu button at the left (MainMenuButton) and handles the shortcuts (lib/mainmenu.ts).
	if runtime.GOOS != "linux" {
		wails.Menu.Set(buildMenu(wails, emit))
	}
	app.SetPickers(bridge.Pickers{
		Folder: func(title string) (string, error) {
			return wails.Dialog.OpenFile().SetTitle(title).CanChooseDirectories(true).CanChooseFiles(false).CanCreateDirectories(true).PromptForSingleSelection()
		},
		File: func(title string) (string, error) {
			return wails.Dialog.OpenFile().SetTitle(title).PromptForSingleSelection()
		},
		Save: func(title, name string) (string, error) {
			return wails.Dialog.SaveFile().SetMessage(title).SetFilename(name).CanCreateDirectories(true).PromptForSingleSelection()
		},
		Reveal:   func(folder string) error { return wails.Env.OpenFileManager(folder, false) },
		OpenFile: func(path string) error { return wails.Browser.OpenFile(path) },
	})
	ownFrame := drawsOwnFrame(runtime.GOOS, os.Getenv)
	round := ownFrame && canRoundFrameless
	background, backgroundType := application.NewRGB(15, 17, 22), application.BackgroundTypeSolid
	if round {
		// The window behind the page is clear, so the page's rounded corners show what is behind the window.
		background, backgroundType = application.NewRGBA(0, 0, 0, 0), application.BackgroundTypeTransparent
	}
	window := wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Flowi",
		Width:  1360,
		Height: 860,
		// Below this the tab bar, the sidebar and the editor panes cannot all keep their controls on screen.
		MinWidth:  900,
		MinHeight: 600,
		// The page says where the window can be dragged from (--wails-draggable: the sidebar's
		// head and the tab bar, but not its tabs). An InvisibleTitleBarHeight was dropped: AppKit
		// dragged the window from anywhere in that strip, tabs included, before the page saw the
		// press, so a tab could not be dragged to a new place.
		Mac: application.MacWindow{
			TitleBar: application.MacTitleBarHiddenInset,
		},
		Linux:            application.LinuxWindow{Icon: appIcon},
		BackgroundColour: background,
		BackgroundType:   backgroundType,
		// Linux and Windows get no title bar: the page draws the window's buttons in its tab strip and the strip drags the window
		// (frame.go says when, and how to keep the system's own).
		Frameless: ownFrame,
		URL:       startURL(ownFrame, round),
	})

	if round {
		window.RegisterHook(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { application.InvokeSync(clearFramelessBackground) })
	}
	if runtime.GOOS == "windows" && !ownFrame {
		hideMenuBarUntilAlt(wails, window)
	}

	app.SetQuit(func() {
		quitting.Store(true)
		wails.Quit()
	})
	// Quitting keeps what a request's edit slot can hold and asks only about
	// the rest; the window answers through System.Quit.
	gate := bridge.NewQuitGate(3 * time.Second)
	mayQuit = func() bool {
		if quitting.Load() || !app.KeepEdits() {
			return true
		}
		switch gate.Request() {
		case bridge.QuitForce:
			// The page never answered (it crashed or hangs): keep what can be kept and let the window close.
			if err := app.KeepFlowEdits(); err != nil {
				slog.Warn("the unsaved flows were not kept", "Event", "QuitKeepFailed", "Error", err)
			}
			quitting.Store(true)
			return true
		case bridge.QuitWait:
			return false
		}
		emit("quit-requested", map[string]int{"environments": app.DirtyEnvironments()})
		return false
	}
	wails.Event.On("quit-ack", func(*application.CustomEvent) { gate.Ack() })
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !mayQuit() {
			e.Cancel()
		}
	})
	app.Start(ctx)
	go openInBackground(opening, paths, workspaceName, ask, askNew, tracer, app, func(err error) {
		slog.Error("the workspace could not be opened", "Event", "WorkspaceOpenFailed", "Error", err)
		quit := func() { quitting.Store(true); wails.Quit() }
		dialog := wails.Dialog.Error().SetTitle("Flowi could not open your workspace").SetMessage(vm.ErrorText(err))
		dialog.AddButton("Quit").OnClick(quit)
		dialog.Show()
	})
	return wails.Run()
}

// openInBackground opens the workspace, tells the Problems panel what that found, and reports a failure with fail.
func openInBackground(opening *backend.Opening, paths settings.Paths, workspaceName string, passphrase, newPassphrase func() (string, error), tracer *tracing.Holder, app *bridge.App, fail func(error)) {
	opening.Run(func() (*flowi.Workspace, diag.List, error) {
		return openWorkspace(paths, workspaceName, os.Environ(), userHome(), passphrase, newPassphrase, tracer)
	})
	_, problems, err := opening.Result()
	if err != nil {
		fail(err)
		return
	}
	if len(problems) > 0 {
		slog.Warn("the workspace opened with problems", "Event", "WorkspaceOpenProblems", "Count", len(problems))
	}
	app.SetOpenProblems(problems)
}

// userHome is the folder "~" stands for in mount paths: HOME on Unix, USERPROFILE
// on Windows. Without one, "~" paths stay unexpanded.
func userHome() string {
	home, err := os.UserHomeDir()
	if err != nil {
		slog.Warn("the home folder is unknown; ~ in paths will not expand", "Event", "HomeUnknown", "Error", err)
		return ""
	}
	return home
}

// openWorkspace opens the named workspace of the user; FLOWI_CONFIG_DIR points it at
// another config folder. The problems it returns are what the files got wrong: the
// window lists them in the Problems panel. passphrase asks for the vault's
// passphrase where no OS keychain holds its key.
func openWorkspace(paths settings.Paths, name string, environ []string, home string, passphrase, newPassphrase func() (string, error), tracer *tracing.Holder) (*flowi.Workspace, diag.List, error) {
	ws, problems, err := flowi.OpenWorkspace(context.Background(), flowi.WorkspaceOptions{
		Paths: paths, Name: name, Environ: environ, Home: home, Keys: vault.OSKeyStore(), Passphrase: passphrase, NewPassphrase: newPassphrase,
		UserAgent: "Flowi-UI/" + buildinfo.Version(), Version: buildinfo.Version(),
		// The holder forwards to whichever exporter the Tracing page has switched on, if any.
		Observe: tracer.Observe, Traceparent: tracer.Traceparent,
		// The send line along the address bar shows where the time goes while a request is in flight.
		Phases: true,
	})
	return ws, problems, err
}

// tracingFlushTimeout is how long quitting waits for queued traces to reach the collector.
const tracingFlushTimeout = 2 * time.Second

// closeTracing sends what the exporter still holds; a collector that does not answer in time loses it,
// since quitting must not hang on someone else's server.
func closeTracing(t *tracing.Holder) {
	ctx, cancel := context.WithTimeout(context.Background(), tracingFlushTimeout)
	defer cancel()
	if err := t.Close(ctx); err != nil {
		slog.Warn("traces were not all sent", "Event", "TraceFlushIncomplete", "Error", err)
	}
}

// startAgain starts Flowi again with the arguments and environment of this run, detached from it, for a switch of
// workspace. It is called as the app shuts down, so a failure is only logged: the window is already gone, and the choice
// is kept, so the next start opens the new workspace.
func startAgain() {
	exe, err := os.Executable()
	if err != nil {
		slog.Warn("Flowi could not start again; start it to open the other workspace", "Event", "RelaunchFailed", "Error", err)
		return
	}
	cmd := exec.CommandContext(context.Background(), exe, os.Args[1:]...) //nolint:gosec // this very program, with the arguments it was started with
	cmd.Env = os.Environ()
	if err := cmd.Start(); err != nil {
		slog.Warn("Flowi could not start again; start it to open the other workspace", "Event", "RelaunchFailed", "Error", err)
		return
	}
	_ = cmd.Process.Release()
}
