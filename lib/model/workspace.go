// SPDX-License-Identifier: Apache-2.0

package model

// Mount is a collection loaded into a workspace from a directory.
type Mount struct {
	ID   ID
	Path string // as the user gave it; may start with "~"
}

// Schedule runs a flow or a notebook on a cron schedule while `flowi serve` is running.
// Schedules are personal, so they live in workspace.yaml, not in a
// collection.
type Schedule struct {
	Name       string // unique within the workspace; names the schedule in logs and commands
	Flow       string // a flow path or id; "" for a schedule that runs a notebook
	Notebook   string // a notebook's name, run in place of a flow: exactly one of the two is set
	Collection string // optional: a collection name or id when Flow or Notebook is ambiguous
	Cron       string // five fields, or @hourly, @daily, …
	Env        string // environment name; "" uses defaults.environment
	Inputs     []KeyValue
	TZ         string // IANA zone name; "" is the machine's zone
	Disabled   bool
	// OnFailure and OnSuccess are where to tell when a run ends: an http(s) address that gets a Slack-compatible
	// {"text": …} POST, or env:NAME to read the address from that environment variable (a webhook address is a
	// credential, so a shared file can name it without holding it). Empty sends nothing.
	OnFailure string
	OnSuccess string
}

// Workspace is the content of workspace.yaml.
type Workspace struct {
	Meta
	// Avatar is the id of the character the person chose for this workspace (for the window to draw: "frog", "wizard").
	// Empty means automatic: the window picks one from the folder's name. The library does not know the characters.
	Avatar      string
	Collections []Mount
	Schedules   []Schedule
	// EnvironmentGroups are the environment groups the person made, so that a group can exist with no environment in
	// it. A group an environment names exists as well, whether it is listed here or not (see flowi.Environments.Groups).
	EnvironmentGroups []string
	// Connections are the services of this machine's workspace, shared by every collection in it: a local database, a
	// proxy. A connection of the same name in a collection wins.
	Connections []Connection
	Settings    Settings
	File        string
}
