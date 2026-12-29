// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/dataset"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.RequestsBackend = (*Workspace)(nil)

func (b *Workspace) SaveRequest(t flowi.RequestTarget, r model.Request, dropComments bool) error {
	b.guard.Check("SaveRequest")
	return b.w().Requests().Save(t, r, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) StoreEdit(t flowi.RequestTarget, base, overlay string, v model.RequestVersion) error {
	b.guard.Check("StoreEdit")
	return b.w().Requests().StoreEditUnder(t, base, overlay, v, flowi.SaveOptions{}) // autosave never drops comments
}

func (b *Workspace) DiscardEdit(t flowi.RequestTarget) error {
	b.guard.Check("DiscardEdit")
	return b.w().Requests().DiscardEdit(t, flowi.SaveOptions{DropComments: true}) // clearing the slot is the user's explicit choice
}

func (b *Workspace) PreviewRequest(t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions, includeSecrets bool) (engine.Preview, error) {
	b.guard.Check("PreviewRequest")
	return b.w().Sending().Preview(t, v, o, includeSecrets)
}

func (b *Workspace) MoveRequest(t flowi.RequestTarget, to model.ID, path string) (flowi.RequestTarget, error) {
	b.guard.Check("MoveRequest")
	return b.w().Requests().Move(t, to, path)
}

func (b *Workspace) DuplicateRequest(t flowi.RequestTarget, path string) (flowi.RequestTarget, error) {
	b.guard.Check("DuplicateRequest")
	return b.w().Requests().Duplicate(t, path)
}

func (b *Workspace) DuplicateRequestTo(t flowi.RequestTarget, to model.ID, path string) (flowi.RequestTarget, error) {
	b.guard.Check("DuplicateRequestTo")
	return b.w().Requests().DuplicateTo(t, to, path)
}

func (b *Workspace) DeleteRequest(t flowi.RequestTarget) error {
	b.guard.Check("DeleteRequest")
	return b.w().Requests().Delete(t)
}

// DeleteRequestToTrash and DeleteFlowToTrash take the item out of its collection into the trash, where
// RestoreFromTrash puts it back.
func (b *Workspace) DeleteRequestToTrash(t flowi.RequestTarget) (flowi.TrashedItem, error) {
	b.guard.Check("DeleteRequestToTrash")
	return b.w().Trash().DeleteRequest(t)
}

func (b *Workspace) NewRequest(collection model.ID, path string) (flowi.RequestTarget, error) {
	b.guard.Check("NewRequest")
	return b.w().Requests().New(collection, path)
}

// NewAsyncRequest creates an async request of the given protocol.
func (b *Workspace) NewAsyncRequest(collection model.ID, path, protocol string) (flowi.RequestTarget, error) {
	b.guard.Check("NewAsyncRequest")
	return b.w().Requests().NewAsync(collection, path, protocol)
}

// NewGraphQLRequest creates a GraphQL request.
func (b *Workspace) NewGraphQLRequest(collection model.ID, path string) (flowi.RequestTarget, error) {
	b.guard.Check("NewGraphQLRequest")
	return b.w().Requests().NewGraphQL(collection, path)
}

// NewGRPCRequest creates a gRPC request.
func (b *Workspace) NewGRPCRequest(collection model.ID, path string) (flowi.RequestTarget, error) {
	b.guard.Check("NewGRPCRequest")
	return b.w().Requests().NewGRPC(collection, path)
}

// NewFileRequest creates a data file request of the given format.
func (b *Workspace) NewFileRequest(collection model.ID, path, format string) (flowi.RequestTarget, error) {
	b.guard.Check("NewFileRequest")
	return b.w().Requests().NewFile(collection, path, format)
}

// NewFileRequestOver creates a data file request of the given format that reads file.
func (b *Workspace) NewFileRequestOver(ctx context.Context, collection model.ID, path, format, file string) (flowi.RequestTarget, error) {
	b.guard.Check("NewFileRequestOver")
	return b.w().Requests().NewFileOver(ctx, collection, path, format, file)
}

// NewDatasetRequest creates a dataset request of the given driver.
func (b *Workspace) NewDatasetRequest(collection model.ID, path, driver string) (flowi.RequestTarget, error) {
	b.guard.Check("NewDatasetRequest")
	return b.w().Requests().NewDataset(collection, path, driver)
}

func (b *Workspace) SeedRequestHooks(t flowi.RequestTarget) error {
	b.guard.Check("SeedRequestHooks")
	return b.w().Requests().SeedHooks(t)
}

func (b *Workspace) Send(ctx context.Context, t flowi.RequestTarget, o flowi.SendOptions) (vm.Sending, error) {
	b.guard.Check("SendRequest")
	s, err := b.w().Sending().Send(ctx, t, o)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (b *Workspace) DataFileTables(ctx context.Context, collection model.ID, driver, server string) ([]dataset.TableInfo, error) {
	b.guard.Check("DataFileTables")
	return b.w().Sending().DataFileTables(ctx, collection, driver, server)
}

func (b *Workspace) LastResponse(t flowi.RequestTarget, version string) (engine.Record, bool) {
	b.guard.Check("LastResponse")
	return b.w().Responses().Last(t, version)
}

// SetRequestLabels sets the tags and status of a request.
func (b *Workspace) SetRequestLabels(t flowi.RequestTarget, tags []string, status string, dropComments bool) error {
	b.guard.Check("SetRequestLabels")
	return b.w().Requests().SetLabels(t, tags, status, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) ResponseFields(t flowi.RequestTarget, version string) ([]flowi.Completion, error) {
	b.guard.Check("ResponseFields")
	return b.w().Requests().ResponseFields(t, version)
}

func (b *Workspace) KeptNames(t flowi.RequestTarget) []flowi.KeptName {
	b.guard.Check("KeptNames")
	return b.w().Saved().Names(t)
}

func (b *Workspace) SavedValues(t flowi.RequestTarget) []flowi.SavedValue {
	b.guard.Check("SavedValues")
	return b.w().Saved().Values(t)
}

func (b *Workspace) ForgetSaved(scope string, t flowi.RequestTarget, name string) bool {
	b.guard.Check("ForgetSaved")
	return b.w().Saved().Forget(scope, t, name)
}

func (b *Workspace) ClearSaved(collection model.ID) int {
	b.guard.Check("ClearSaved")
	return b.w().Saved().Clear(collection)
}

// RequestActivity is where request t came from and how its sends went.
func (b *Workspace) RequestActivity(t flowi.RequestTarget) (flowi.Activity, error) {
	b.guard.Check("RequestActivity")
	return b.w().Requests().Activity(t)
}
