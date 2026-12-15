// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// ServingBackend is `flowi serve`: the replayer, the schedules and the trigger token. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type ServingBackend interface {
	ServeDefaults() flowi.ServeOptions
	// ForwardTargets lists the APIs the saved requests call in environment env, for the replayer's preview.
	ForwardTargets(env string) []flowi.ForwardTarget
	Schedules() []model.Schedule
	AddSchedule(s model.Schedule) error
	SaveSchedule(old string, s model.Schedule) error
	RemoveSchedule(name string) error
	HasTriggerToken() (bool, error)
	NewTriggerToken() (string, error)
	Serve(ctx context.Context, o flowi.ServeOptions) (Serving, error)
}
