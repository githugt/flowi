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
	return b.w().SaveRequest(t, r, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) StoreEdit(t flowi.RequestTarget, base, overlay string, v model.RequestVersion) error {
	b.guard.Check("StoreEdit")
	return b.w().StoreEditUnder(t, base, overlay, v, flowi.SaveOptions{}) // autosave never drops comments
}

func (b *Workspace) DiscardEdit(t flowi.RequestTarget) error {
	b.guard.Check("DiscardEdit")
	return b.w().DiscardEdit(t, flowi.SaveOptions{DropComments: true}) // clearing the slot is the user's explicit choice
}

func (b *Workspace) PreviewRequest(t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions, includeSecrets bool) (engine.Preview, error) {
	b.guard.Check("PreviewRequest")
	return b.w().PreviewRequest(t, v, o, includeSecrets)
}

func (b *Workspace) MoveRequest(t flowi.RequestTarget, to model.ID, path string) (flowi.RequestTarget, error) {
	b.guard.Check("MoveRequest")
	return b.w().MoveRequest(t, to, path)
}

func (b *Workspace) DuplicateRequest(t flowi.RequestTarget, path string) (flowi.RequestTarget, error) {
	b.guard.Check("DuplicateRequest")
	return b.w().DuplicateRequest(t, path)
}

func (b *Workspace) DuplicateRequestTo(t flowi.RequestTarget, to model.ID, path string) (flowi.RequestTarget, error) {
	b.guard.Check("DuplicateRequestTo")
	return b.w().DuplicateRequestTo(t, to, path)
}

func (b *Workspace) DeleteRequest(t flowi.RequestTarget) error {
	b.guard.Check("DeleteRequest")
	return b.w().DeleteRequest(t)
}

// DeleteRequestToTrash and DeleteFlowToTrash take the item out of its collection into the trash, where
// RestoreFromTrash puts it back.
func (b *Workspace) DeleteRequestToTrash(t flowi.RequestTarget) (flowi.TrashedItem, error) {
	b.guard.Check("DeleteRequestToTrash")
	return b.w().DeleteRequestToTrash(t)
}

func (b *Workspace) NewRequest(collection model.ID, path string) (flowi.RequestTarget, error) {
	b.guard.Check("NewRequest")
	return b.w().NewRequest(collection, path)
}

// NewAsyncRequest creates an async request of the given protocol.
func (b *Workspace) NewAsyncRequest(collection model.ID, path, protocol string) (flowi.RequestTarget, error) {
	b.guard.Check("NewAsyncRequest")
	return b.w().NewAsyncRequest(collection, path, protocol)
}

// NewGraphQLRequest creates a GraphQL request.
func (b *Workspace) NewGraphQLRequest(collection model.ID, path string) (flowi.RequestTarget, error) {
	b.guard.Check("NewGraphQLRequest")
	return b.w().NewGraphQLRequest(collection, path)
}

// NewGRPCRequest creates a gRPC request.
func (b *Workspace) NewGRPCRequest(collection model.ID, path string) (flowi.RequestTarget, error) {
	b.guard.Check("NewGRPCRequest")
	return b.w().NewGRPCRequest(collection, path)
}

// NewFileRequest creates a data file request of the given format.
func (b *Workspace) NewFileRequest(collection model.ID, path, format string) (flowi.RequestTarget, error) {
	b.guard.Check("NewFileRequest")
	return b.w().NewFileRequest(collection, path, format)
}

// NewDatasetRequest creates a dataset request of the given driver.
func (b *Workspace) NewDatasetRequest(collection model.ID, path, driver string) (flowi.RequestTarget, error) {
	b.guard.Check("NewDatasetRequest")
	return b.w().NewDatasetRequest(collection, path, driver)
}

func (b *Workspace) SeedRequestHooks(t flowi.RequestTarget) error {
	b.guard.Check("SeedRequestHooks")
	return b.w().SeedRequestHooks(t)
}

func (b *Workspace) Send(ctx context.Context, t flowi.RequestTarget, o flowi.SendOptions) (vm.Sending, error) {
	b.guard.Check("SendRequest")
	s, err := b.w().SendRequest(ctx, t, o)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (b *Workspace) DataFileTables(ctx context.Context, collection model.ID, driver, server string) ([]dataset.TableInfo, error) {
	b.guard.Check("DataFileTables")
	return b.w().DataFileTables(ctx, collection, driver, server)
}

func (b *Workspace) LastResponse(t flowi.RequestTarget, version string) (engine.Record, bool) {
	b.guard.Check("LastResponse")
	return b.w().LastResponse(t, version)
}

// SetRequestLabels sets the tags and status of a request.
func (b *Workspace) SetRequestLabels(t flowi.RequestTarget, tags []string, status string, dropComments bool) error {
	b.guard.Check("SetRequestLabels")
	return b.w().SetRequestLabels(t, tags, status, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) ResponseFields(t flowi.RequestTarget, version string) ([]flowi.Completion, error) {
	b.guard.Check("ResponseFields")
	return b.w().ResponseFields(t, version)
}

func (b *Workspace) KeptNames(t flowi.RequestTarget) []flowi.KeptName {
	b.guard.Check("KeptNames")
	return b.w().KeptNames(t)
}

func (b *Workspace) SavedValues(t flowi.RequestTarget) []flowi.SavedValue {
	b.guard.Check("SavedValues")
	return b.w().SavedValues(t)
}

func (b *Workspace) ForgetSaved(scope string, t flowi.RequestTarget, name string) bool {
	b.guard.Check("ForgetSaved")
	return b.w().ForgetSaved(scope, t, name)
}

func (b *Workspace) ClearSaved(collection model.ID) int {
	b.guard.Check("ClearSaved")
	return b.w().ClearSaved(collection)
}

// RequestActivity is where request t came from and how its sends went.
func (b *Workspace) RequestActivity(t flowi.RequestTarget) (flowi.Activity, error) {
	b.guard.Check("RequestActivity")
	return b.w().RequestActivity(t)
}
