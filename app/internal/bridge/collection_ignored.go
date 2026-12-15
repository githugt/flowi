// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// IgnoredProblemView is a problem a collection chose not to be told about: every one with Code, or only in File, or
// only about Host.
type IgnoredProblemView struct {
	Code string `json:"code"`
	File string `json:"file"`
	Host string `json:"host"`
}

// IgnoredProblems lists what the collection chose not to be told about, for its page.
func (s *CollectionService) IgnoredProblems(collection string) ([]IgnoredProblemView, error) {
	rules, err := s.app.backend.IgnoredProblems(model.ID(collection))
	if err != nil {
		return nil, errors.New(vm.ErrorText(err))
	}
	out := make([]IgnoredProblemView, 0, len(rules))
	for _, r := range rules {
		out = append(out, IgnoredProblemView{Code: string(r.Code), File: r.File, Host: r.Host})
	}
	return out, nil
}

// StopIgnoring makes the collection tell about a problem again. The workspace is read again so the lists follow at once.
func (s *CollectionService) StopIgnoring(collection, code, file, host string) error {
	if err := s.app.backend.StopIgnoringProblem(model.ID(collection), flowi.IgnoreRule{Code: diag.Code(code), File: file, Host: host}); err != nil {
		return errors.New(vm.ErrorText(err))
	}
	s.app.actor.Do(func() {
		s.app.problems.InvalidateIgnored()
		s.app.workspace.Load()
	})
	return nil
}
