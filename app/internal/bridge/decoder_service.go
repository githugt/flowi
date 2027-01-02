// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"time"

	"github.com/githugt/flowi/app/internal/vm"
)

// DecoderService is the page that reads a pasted value. It keeps, writes and sends nothing: what is pasted is often a
// token.
type DecoderService struct{}

// Read says what a value is and undoes its encodings.
func (s *DecoderService) Read(value string) vm.Decoded { return vm.Decode(value, time.Now()) }

// Examples are values to try.
func (s *DecoderService) Examples() []vm.DecodeExample { return vm.DecodeExamples(time.Now()) }
