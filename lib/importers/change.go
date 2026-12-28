// SPDX-License-Identifier: Apache-2.0

package importers

import "github.com/githugt/flowi/lib/model"

// What a Change does to a request that is already there.
const (
	ChangeOverwrite = "overwrite" // what the request sends is replaced by what came in
	ChangeVersion   = "version"   // what came in is added as another version
	ChangeScenario  = "scenario"  // what came in changes is saved as a scenario of the request
)

// Where a Change comes from, for the words said about it afterwards.
const (
	SourceRecording = "Recorded"
	SourceImport    = "Imported"
	SourceSave      = "Saved"
)

// Change is something that arrives (a recorded call, an imported request, a request saved a second time) and is done to
// a request of the collection, or to one the same write makes, instead of making a request of its own. What is new is
// a Result, and what is not is a list of these.
type Change struct {
	Action string // one of the Change constants
	// Base is the path of the request it changes, as the collection has it (requests/<Base>.req.yaml).
	Base string
	// Name is the incoming request's name, for what is said about it afterwards.
	Name string
	// Title names the version or the scenario: "priority vip".
	Title string
	// Version is what came in as a version: what it sends, with credentials as placeholders.
	Version model.RequestVersion
	// Source says where it came from (SourceRecording, SourceImport); blank reads as SourceImport.
	Source string
	// TakesDocs makes the incoming documentation replace the base's when a replacement is made. A recording has none
	// to bring; an imported description (an OpenAPI summary) is the document's to update.
	TakesDocs bool
}
