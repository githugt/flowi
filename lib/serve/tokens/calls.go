// SPDX-License-Identifier: Apache-2.0

package tokens

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Call is one call to the HTTP trigger: who made it and what it started. It holds no secret and no input.
type Call struct {
	At       time.Time `json:"at"`
	Token    string    `json:"token"` // the token's name
	Flow     string    `json:"flow,omitempty"`
	Notebook string    `json:"notebook,omitempty"`
	Env      string    `json:"env,omitempty"`
	RunID    string    `json:"run_id,omitempty"`
	Refused  string    `json:"refused,omitempty"` // why nothing was started; "" when a run was
}

// MaxCalls bounds the record: it is for seeing who called lately, not an audit trail.
const MaxCalls = 100

// callsFile is kept beside the tokens, so that writing it never touches them.
func (s *Store) callsFile() string { return filepath.Join(filepath.Dir(s.path), "trigger_calls.json") }

type calls struct {
	Calls []Call `json:"calls"` // oldest first
}

func (s *Store) readCalls() (calls, error) {
	var c calls
	data, err := os.ReadFile(s.callsFile())
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, fmt.Errorf("reading the trigger calls: %w", err)
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return calls{}, fmt.Errorf("reading the trigger calls: %w", err)
	}
	return c, nil
}

// Record adds a call to the record.
func (s *Store) Record(c Call) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept, err := s.readCalls()
	if err != nil {
		kept = calls{} // a damaged record is started again: it must not end the recording
	}
	kept.Calls = append(kept.Calls, c)
	kept.Calls = kept.Calls[max(0, len(kept.Calls)-MaxCalls):]
	return writeJSON(s.callsFile(), kept)
}

// Calls are the recorded calls, newest first.
func (s *Store) Calls() ([]Call, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.readCalls()
	slices.Reverse(c.Calls)
	return c.Calls, err
}
