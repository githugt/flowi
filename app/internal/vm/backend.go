// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/serve/replay"
	"github.com/githugt/flowi/lib/serve/scheduler"
)

// Backend is the whole flowi-lib workspace as the view-models see it: every role below in one. A view-model
// takes the roles it uses (its constructor says which), not Backend; only code that really needs all of them
// (the app, the workspace adapter) names Backend. Its methods block (disk, network, vault): call them only
// through a Worker.
type Backend interface {
	// ExamplesBackend is what the Examples tab and the replayer feed use.
	ExamplesBackend
	CollectionsBackend
	PreferencesBackend
	RequestsBackend
	ResponsesBackend
	ProtocolsBackend
	TreeBackend
	TrashBackend
	FlowsBackend
	RunnerBackend
	SavedRunsBackend
	BlueprintsBackend
	AuthBackend
	EnvironmentsBackend
	VaultBackend
	SchemaStoreBackend
	OverlaysBackend
	CookieJarBackend
	SpecsBackend
	ChangesBackend
	DriftBackend
	ImportBackend
	ServingBackend
	RecordingBackend
	StreamsBackend
	DatabaseBackend
	WebhookBackend
	SecurityBackend
	NewsBackend
}

// Sending is a send in progress (engine.Send).
type Sending interface {
	Events() <-chan engine.Event
	Wait() engine.SendResult
}

// Running is a flow run in progress (engine.Run).
type Running interface {
	Events() <-chan engine.Event
	Wait() engine.RunResult
}

// Serving is a running `flowi serve` (flowi.Server).
type Serving interface {
	ReplayAddr() string
	TriggerAddr() string
	// Upcoming is when each enabled schedule fires next, soonest first.
	Upcoming() []scheduler.Upcoming
	Notes() []string
	Traffic() *replay.Log
	// Wait returns once the context given to Serve has ended and the
	// server has shut down.
	Wait() error
}
