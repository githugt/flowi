// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"
)

// ImportKind names a document kind Flowi imports.
type ImportKind string

// Import kinds.
const (
	ImportOpenAPI ImportKind = "openapi"
	// ImportAsyncAPI is an AsyncAPI 3.x (or 2.x) document: async requests.
	ImportAsyncAPI ImportKind = "asyncapi"
	// ImportProto is a .proto file: one gRPC request per unary or
	// server-streaming method of its services.
	ImportProto   ImportKind = "proto"
	ImportArazzo  ImportKind = "arazzo"
	ImportCurl    ImportKind = "curl"
	ImportHAR     ImportKind = "har"
	ImportHTTP    ImportKind = "http"    // a .http / .rest file (REST Client, JetBrains)
	ImportPostman ImportKind = "postman" // a collection or an environment file
	ImportBruno   ImportKind = "bruno"   // a collection folder: ImportSource.Dir
	// ImportInsomnia is an Insomnia export (JSON format 4 or the YAML of Insomnia 10).
	ImportInsomnia ImportKind = "insomnia"
	// ImportThunderClient is a Thunder Client collection or environment export.
	ImportThunderClient ImportKind = "thunderclient"
	// ImportHoppscotch is a Hoppscotch collection or environment export.
	ImportHoppscotch ImportKind = "hoppscotch"
	// ImportOpenRPC is an OpenRPC document: one JSON-RPC request per method.
	ImportOpenRPC ImportKind = "openrpc"
	ImportMermaid ImportKind = "mermaid" // a flowchart sketch, resolved against the collection
)

// ImportSource is a document to import: its kind, a name for reports (a
// file name, or "stdin"), and its bytes — or, for a folder format such as
// Bruno, the folder.
type ImportSource struct {
	Kind ImportKind
	Name string
	Data []byte
	Dir  string
	// RefDir is the folder the files that an OpenAPI document refers to
	// ("$ref: ./schemas/pet.yaml") are read from: the folder of a local source
	// file. Empty for a document from a URL or standard input: its references
	// to files are reported and left out.
	RefDir string
	// Overlays are OpenAPI Overlay documents applied, in order, to an OpenAPI
	// or AsyncAPI document before it is imported. The document itself is kept
	// as it was, with the overlays beside it in descriptions/.
	Overlays [][]byte
	// Into is the folder of the collection the requests and flows are put in
	// ("demo/websocket", nested as deep as you like; made when it is not there). Empty
	// means where the importer puts them: its own folders, or the top. Kept
	// documents, environments and authentications are not moved.
	Into string
}

// ImportPlan is what an import would write. Files are in path order;
// Diags are the import's lossy reports (FLW-IMPORT-001).
type ImportPlan struct {
	Collection model.ID
	// Into is the folder the requests and flows were put in, as cleaned (see ImportSource.Into).
	Into  string
	Files []PlannedFile
	// Duplicates are the requests among Files that the collection already has, for choosing what to do with each.
	Duplicates []Duplicate
	Diags      diag.List
	// Items is the per-item report of importers other than OpenAPI and
	// Arazzo; skipped items contribute no files.
	Items []importers.Item
	// SetUp is what the import sets up besides requests and flows, for a preview to say.
	SetUp []ImportSetUp
	data  map[string][]byte // by File; nil for a file to remove
}

// ImportSetUp is one thing an import sets up so that what it brings can be sent: an environment, an authentication or
// a value one request passes to another.
type ImportSetUp struct {
	Label string // "Environment", "Auth" or "" for a value
	Name  string // the environment's, the authentication's or the value's
	Text  string // what it holds, reads or does, to follow the name
	// Secret and Environment name a secret the import declares that has no value yet, "" when there is none.
	Secret, Environment string
}

// PlannedFile is one file an import writes.
type PlannedFile struct {
	File   string // absolute
	Rel    string // slash-separated, relative to the collection root
	Exists bool   // the file is already there (at preview time)
	// Same marks an existing file the import would write back unchanged, so
	// a preview can leave it out of what changes.
	Same bool
	// Remove marks a tool-owned file the import replaces by removing it:
	// a response schema the document no longer has. It is removed only
	// when existing files are overwritten.
	Remove bool
	// Workspace marks an environment, which belongs to the workspace and is
	// written to its environments directory, not to the collection.
	Workspace bool
	// Kind says what the file is (a PlannedKind) and Name what people call it:
	// the title of a request or flow, the name of an environment. Both are set by the
	// preview functions, for a screen to list what an import makes instead of paths.
	Kind PlannedKind
	Name string
	// Verb is what a request shows where an HTTP request shows its method (GET, MQTT, SQS, GRPC …), for a preview to
	// show the same pill as the request tree. "" for a file that is not a request, or whose protocol has no verb.
	Verb string
	// ExistingName is the title of the request or flow that is already at this path and differs from what the import
	// would write, so a preview can say which one is in the way: two operations can share a file name and still be
	// different requests. "" when nothing is there, or it is the same, or it has no title.
	ExistingName string
}

// PlannedKind is what a planned file is.
type PlannedKind string

// Kinds of planned files.
const (
	PlannedRequest     PlannedKind = "request"
	PlannedFlow        PlannedKind = "flow"
	PlannedEnvironment PlannedKind = "environment"
	PlannedAuth        PlannedKind = "auth"
	PlannedExample     PlannedKind = "example"  // a pinned response of a request
	PlannedSchema      PlannedKind = "schema"   // a response schema a request checks against
	PlannedDocument    PlannedKind = "document" // the imported description, kept in descriptions/ (not a request)
	PlannedProto       PlannedKind = "proto"
	PlannedOther       PlannedKind = "other"
)

// ApplyOptions decide what happens to files that already exist. Without
// either, Imports.Apply refuses (FLW-IMPORT-003) and writes nothing.
type ApplyOptions struct {
	Overwrite    bool // replace them (requests and flows keep their ids)
	SkipExisting bool // leave them and write only the new files
	// Actions say what to do with a request of ImportPlan.Duplicates, by its planned file (Rel): one of the actions of
	// serve/recording ("leave", "separate", "version", "scenario", "overwrite"). "leave" also leaves out any other
	// planned request or flow. A request without one is written as it
	// was planned, and one at the file that exists follows Overwrite and SkipExisting. "overwrite" replaces what the
	// request the collection has sends and keeps what you wrote (MergeIncoming); Overwrite replaces the whole file.
	Actions map[string]string
}

// PastedSourceName is the name of a document whose text was pasted, not read from a file.
const PastedSourceName = "pasted text"

// importer is a transform that produces an importers.Result; Mermaid
// resolves labels against the target collection.
type importer func(ImportSource, model.Collection) (importers.Result, diag.List)
