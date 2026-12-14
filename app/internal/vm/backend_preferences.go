// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
)

// PreferencesBackend is the settings layers and the one allow-list setting. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type PreferencesBackend interface {
	Settings(collection model.ID) settings.Resolved
	SetUserSetting(key, raw string) error
	ResetUserSetting(key string) error
	// AllowSecretHost adds host to the person's own list of hosts that may receive secrets (secrets.allowed_hosts).
	AllowSecretHost(host string) error
}
