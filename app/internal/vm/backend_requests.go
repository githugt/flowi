// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/dataset"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"
)

// RequestsBackend is requests: saving, editing, creating, moving, sending and what a send keeps. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type RequestsBackend interface {
	SaveRequest(t flowi.RequestTarget, r model.Request, dropComments bool) error
	// StoreEdit keeps v as the request's dirty edit of version base; overlay names the flowi overlay it was made with ("" for none).
	StoreEdit(t flowi.RequestTarget, base, overlay string, v model.RequestVersion) error
	DiscardEdit(t flowi.RequestTarget) error
	PreviewRequest(t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions, includeSecrets bool) (engine.Preview, error)
	NewRequest(collection model.ID, path string) (flowi.RequestTarget, error)
	// NewAsyncRequest is NewRequest for an async request of a protocol.
	NewAsyncRequest(collection model.ID, path, protocol string) (flowi.RequestTarget, error)
	// NewGraphQLRequest is NewRequest for a GraphQL request.
	NewGraphQLRequest(collection model.ID, path string) (flowi.RequestTarget, error)
	// NewGRPCRequest is NewRequest for a gRPC request.
	NewGRPCRequest(collection model.ID, path string) (flowi.RequestTarget, error)
	// NewDatasetRequest is NewRequest for a dataset request of the given driver.
	NewDatasetRequest(collection model.ID, path, driver string) (flowi.RequestTarget, error)
	// NewFileRequest is NewRequest for a data file request of the given format.
	NewFileRequest(collection model.ID, path, format string) (flowi.RequestTarget, error)
	// NewFileRequestOver is NewFileRequest for a request that reads file (relative to the collection) of the format.
	NewFileRequestOver(ctx context.Context, collection model.ID, path, format, file string) (flowi.RequestTarget, error)
	SeedRequestHooks(t flowi.RequestTarget) error
	MoveRequest(t flowi.RequestTarget, to model.ID, path string) (flowi.RequestTarget, error)
	DuplicateRequest(t flowi.RequestTarget, path string) (flowi.RequestTarget, error)
	// DuplicateRequestTo copies a request to path in another (or the same) collection.
	DuplicateRequestTo(t flowi.RequestTarget, to model.ID, path string) (flowi.RequestTarget, error)
	DeleteRequest(t flowi.RequestTarget) error
	// DuplicateOf says whether the collection has a request that does what req does, for one about to be saved at path.
	DuplicateOf(collection model.ID, req model.Request, path string) (flowi.Duplicate, bool)
	// ApplyChange does one change to a request the collection has, and says what it did and the id of that request.
	ApplyChange(collection model.ID, ch importers.Change) (flowi.AppliedChanges, model.ID)
	// DeleteRequestToTrash and DeleteFlowToTrash remove an item the way the tree does: into the trash, from where
	// RestoreFromTrash puts it back where it was.
	DeleteRequestToTrash(t flowi.RequestTarget) (flowi.TrashedItem, error)
	// SetRequestLabels, SetFlowLabels and SetFolderLabels set the tags and the development status ("" for none of its
	// own) of a request, a flow or a folder (dir under tree) in its file.
	SetRequestLabels(t flowi.RequestTarget, tags []string, status string, dropComments bool) error
	Send(ctx context.Context, t flowi.RequestTarget, o flowi.SendOptions) (Sending, error)
	// LastResponse is the response the last send of version saved on disk.
	LastResponse(t flowi.RequestTarget, version string) (engine.Record, bool)
	// RequestActivity and FlowActivity say where a request or flow came from and how its runs went, as this client
	// knows it (started on first look for what arrived with the files).
	RequestActivity(t flowi.RequestTarget) (flowi.Activity, error)
	// KeptNames lists the names other sends and runs keep for this request to read (extract and set steps with keep:).
	KeptNames(t flowi.RequestTarget) []flowi.KeptName
	// ResponseFields lists the body fields a request version is known to return (body.user.id).
	ResponseFields(t flowi.RequestTarget, version string) ([]flowi.Completion, error)
	// SavedValues lists the values kept so far that this request can read; ForgetSaved drops one and ClearSaved drops
	// a collection's (every one when the collection is empty).
	SavedValues(t flowi.RequestTarget) []flowi.SavedValue
	ForgetSaved(scope string, t flowi.RequestTarget, name string) bool
	ClearSaved(collection model.ID) int
	// DataFileTables lists the tables of the data files a request over files would read (blocking: it reads them).
	DataFileTables(ctx context.Context, collection model.ID, driver, server string) ([]dataset.TableInfo, error)
}
