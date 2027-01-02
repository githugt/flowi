// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"context"
	"errors"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/secprobe"
)

// SecurityRequests answers with SecurityList.
func (f *Backend) SecurityRequests(model.ID) []flowi.SecurityRequest {
	f.record("SecurityRequests")
	return f.SecurityList
}

// CheckSecurity answers with SecurityFound, else that nothing was checked.
func (f *Backend) CheckSecurity(context.Context, flowi.SecurityOptions, model.ID) (flowi.SecurityResult, error) {
	f.record("CheckSecurity")
	if f.SecurityFound != nil {
		return *f.SecurityFound, nil
	}
	return flowi.SecurityResult{}, errors.New("no check")
}

// KeepSecurityTest answers that nothing was kept.
func (f *Backend) KeepSecurityTest(secprobe.Finding) (flowi.RequestTarget, error) {
	f.record("KeepSecurityTest")
	return flowi.RequestTarget{}, errors.New("no test")
}
