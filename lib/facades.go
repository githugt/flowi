// SPDX-License-Identifier: Apache-2.0

package flowi

// The Workspace's methods are grouped by area into small facade types, each reached by an accessor of the same name
// (w.Requests().Save(...)). A facade is a value that holds only the workspace: it adds no state and no lock of its
// own. Every write keeps the one discipline of the workspace: take lockCollection of the collection, read what the
// write is built from, write through the store (compare-and-swap on SaveOptions.Expect, then fsync) and reload the
// result before releasing it. Each facade type says which locks its methods use.

// Collections groups the methods of Workspace that deal with the mounted collections and their folders: list, mount, relocate, collection-level variables and details, folder moves and ordering, and statuses.
//
// Locks: the per-collection write lock (lockCollection) for every write, then w.mu to publish the reloaded state.
type Collections struct{ w *Workspace }

// Collections returns the Collections facade of the workspace.
func (w *Workspace) Collections() Collections { return Collections{w} }

// Requests groups the methods of Workspace that deal with requests: find, create in each protocol, save, duplicate, move, delete, labels, hooks and edits kept for a request.
//
// Locks: the per-collection write lock (lockCollection, or lockCollections for a move between two collections), then w.mu.
type Requests struct{ w *Workspace }

// Requests returns the Requests facade of the workspace.
func (w *Workspace) Requests() Requests { return Requests{w} }

// Sending groups the methods of Workspace that deal with sending a request and the probes made with it (connection tests, gRPC and GraphQL discovery), cookies, and schema drift of a sent response.
//
// Locks: no write lock of its own: a send reads a snapshot under w.mu; the cookie jars and the HTTP pool carry their own locks.
type Sending struct{ w *Workspace }

// Sending returns the Sending facade of the workspace.
func (w *Workspace) Sending() Sending { return Sending{w} }

// Responses groups the methods of Workspace that deal with the stored responses and records of a request.
//
// Locks: w.mu for the read of the snapshot; the files are written by the store, one atomic write at a time.
type Responses struct{ w *Workspace }

// Responses returns the Responses facade of the workspace.
func (w *Workspace) Responses() Responses { return Responses{w} }

// Schemas groups the methods of Workspace that deal with the body schemas learnt from or stored for a request.
//
// Locks: the schema memo and compiled-schema caches carry their own mutexes; files are written by the store.
type Schemas struct{ w *Workspace }

// Schemas returns the Schemas facade of the workspace.
func (w *Workspace) Schemas() Schemas { return Schemas{w} }

// Flows groups the methods of Workspace that deal with flows: find, create, save, layout, duplicate, move, delete, labels, previews, runs, preflight, access checks and completions.
//
// Locks: the per-collection write lock (lockCollection) for a write, then w.mu.
type Flows struct{ w *Workspace }

// Flows returns the Flows facade of the workspace.
func (w *Workspace) Flows() Flows { return Flows{w} }

// Runs groups the methods of Workspace that deal with the recorded runs of a flow, and the run bundles and Arazzo documents that open as replays.
//
// Locks: w.mu for the replay tables; the run files are written by the store.
type Runs struct{ w *Workspace }

// Runs returns the Runs facade of the workspace.
func (w *Workspace) Runs() Runs { return Runs{w} }

// Environments groups the methods of Workspace that deal with environments and their groups, shared environments and the variables in them.
//
// Locks: w.mu; secrets in an environment go through the Secrets facade's vault.
type Environments struct{ w *Workspace }

// Environments returns the Environments facade of the workspace.
func (w *Workspace) Environments() Environments { return Environments{w} }

// Secrets groups the methods of Workspace that deal with the secrets of the vault, the hosts they may be sent to, the vault's lock state and the Valkey password.
//
// Locks: the vault's own lock (w.secrets()); it takes no collection lock.
type Secrets struct{ w *Workspace }

// Secrets returns the Secrets facade of the workspace.
func (w *Workspace) Secrets() Secrets { return Secrets{w} }

// Auth groups the methods of Workspace that deal with named authentications, cached OAuth tokens and the trigger tokens.
//
// Locks: the per-collection write lock (lockCollection) for named authentications; the token caches and the vault carry their own locks.
type Auth struct{ w *Workspace }

// Auth returns the Auth facade of the workspace.
func (w *Workspace) Auth() Auth { return Auth{w} }

// Imports groups the methods of Workspace that deal with importing sources into a collection: preview and apply.
//
// Locks: w.mu to read the snapshot; the apply goes through the collection write path.
type Imports struct{ w *Workspace }

// Imports returns the Imports facade of the workspace.
func (w *Workspace) Imports() Imports { return Imports{w} }

// Exports groups the methods of Workspace that deal with exporting flows and collections: Mermaid, Arazzo, k6 and descriptions.
//
// Locks: w.mu for the read of the snapshot; it writes nothing.
type Exports struct{ w *Workspace }

// Exports returns the Exports facade of the workspace.
func (w *Workspace) Exports() Exports { return Exports{w} }

// Drafts groups the methods of Workspace that deal with the unsaved drafts and the scratch collection of a session.
//
// Locks: draftsMu (taken before w.mu, never while holding it).
type Drafts struct{ w *Workspace }

// Drafts returns the Drafts facade of the workspace.
func (w *Workspace) Drafts() Drafts { return Drafts{w} }

// Trash groups the methods of Workspace that deal with the trash: deleting to it, restoring, emptying and clearing stale drafts.
//
// Locks: draftsMu for the drafts it clears, then w.mu.
type Trash struct{ w *Workspace }

// Trash returns the Trash facade of the workspace.
func (w *Workspace) Trash() Trash { return Trash{w} }

// Specs groups the methods of Workspace that deal with the specs a collection keeps: their texts, lint rules, origin, overlays on a request and what updating them would change.
//
// Locks: w.mu to read the snapshot; the lint memo has its own mutex (lintMu).
type Specs struct{ w *Workspace }

// Specs returns the Specs facade of the workspace.
func (w *Workspace) Specs() Specs { return Specs{w} }

// Overlays groups the methods of Workspace that deal with the named overlays of a collection.
//
// Locks: the per-collection write lock (lockCollection) for a write, then w.mu.
type Overlays struct{ w *Workspace }

// Overlays returns the Overlays facade of the workspace.
func (w *Workspace) Overlays() Overlays { return Overlays{w} }

// Examples groups the methods of Workspace that deal with the examples saved with a request, the bundled example collection and pinned responses.
//
// Locks: exampleMu for the bundled example, then w.mu.
type Examples struct{ w *Workspace }

// Examples returns the Examples facade of the workspace.
func (w *Workspace) Examples() Examples { return Examples{w} }

// Saved groups the methods of Workspace that deal with the values that keep: steps save for as long as the workspace is open, and the variables a collection reads.
//
// Locks: the engine's own saved-values lock; it takes no workspace lock beyond w.mu.
type Saved struct{ w *Workspace }

// Saved returns the Saved facade of the workspace.
func (w *Workspace) Saved() Saved { return Saved{w} }

// Settings groups the methods of Workspace that deal with the resolved settings, setting and resetting a key, and the workspace and collection connections.
//
// Locks: w.mu.
type Settings struct{ w *Workspace }

// Settings returns the Settings facade of the workspace.
func (w *Workspace) Settings() Settings { return Settings{w} }

// Schedules groups the methods of Workspace that deal with the schedules of the workspace.
//
// Locks: w.mu.
type Schedules struct{ w *Workspace }

// Schedules returns the Schedules facade of the workspace.
func (w *Workspace) Schedules() Schedules { return Schedules{w} }

// Changes groups the methods of Workspace that deal with the changes a collection has in git.
//
// Locks: w.mu to read the snapshot; it writes nothing.
type Changes struct{ w *Workspace }

// Changes returns the Changes facade of the workspace.
func (w *Workspace) Changes() Changes { return Changes{w} }

// Analysis groups the methods of Workspace that deal with what analysis can say about requests and flows: impact, callers, coverage, link decisions and ignored problems.
//
// Locks: w.mu to read the snapshot; the link decisions and ignored problems are written through the collection write path.
type Analysis struct{ w *Workspace }

// Analysis returns the Analysis facade of the workspace.
func (w *Workspace) Analysis() Analysis { return Analysis{w} }

// Blueprints groups the methods of Workspace that deal with blueprints: find, create, edit, delete and make a flow from one.
//
// Locks: the per-collection write lock (lockCollection) for a write, then w.mu.
type Blueprints struct{ w *Workspace }

// Blueprints returns the Blueprints facade of the workspace.
func (w *Workspace) Blueprints() Blueprints { return Blueprints{w} }

// Serving groups the methods of Workspace that deal with serving a collection as mock or forwarding servers, and the MCP tools.
//
// Locks: w.mu to read the snapshot; a running Server keeps its own state.
type Serving struct{ w *Workspace }

// Serving returns the Serving facade of the workspace.
func (w *Workspace) Serving() Serving { return Serving{w} }

// Maintenance groups the methods of Workspace that deal with checks and tidying of the workspace's files: validate, format, migrations and announcements.
//
// Locks: w.mu to read the snapshot; it holds no write lock.
type Maintenance struct{ w *Workspace }

// Maintenance returns the Maintenance facade of the workspace.
func (w *Workspace) Maintenance() Maintenance { return Maintenance{w} }
