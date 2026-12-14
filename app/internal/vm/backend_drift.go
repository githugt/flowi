// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
)

// DriftBackend is the access and drift checks. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type DriftBackend interface {
	CheckAccess(ctx context.Context, t flowi.FlowTarget, o flowi.AccessOptions) (flowi.AccessReport, error)
	// LastAccess is the access check last run for the flow, kept in the data folder, if there is one.
	LastAccess(t flowi.FlowTarget) (flowi.SavedAccess, bool)
	CheckDrift(ctx context.Context, t flowi.FlowTarget, o flowi.DriftOptions) (flowi.DriftReport, error)
	// CheckRequestDrift sends one request for real, storing nothing, and compares its response with the stored
	// schema: the drift check for a request no flow calls.
	CheckRequestDrift(ctx context.Context, t flowi.RequestTarget, o flowi.SendOptions) (flowi.DriftReport, error)
	// AcceptDrift makes the stored schemas agree with the responses a drift report saw (requests: the paths to
	// accept, none for all) and returns what it changed in schemas that existed.
	AcceptDrift(rep flowi.DriftReport, requests []string) ([]flowi.SchemaChange, error)
}
