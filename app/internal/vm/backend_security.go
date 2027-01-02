// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/secprobe"
)

// SecurityBackend is what the security check page uses.
type SecurityBackend interface {
	// SecurityRequests lists the HTTP requests of a collection.
	SecurityRequests(collection model.ID) []flowi.SecurityRequest
	// CheckSecurity sends a request and changed copies of it (blocking).
	CheckSecurity(ctx context.Context, o flowi.SecurityOptions, request model.ID) (flowi.SecurityResult, error)
	// KeepSecurityTest writes a finding as a request in Scratch.
	KeepSecurityTest(f secprobe.Finding) (flowi.RequestTarget, error)
}
