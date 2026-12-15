// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.PreferencesBackend = (*Workspace)(nil)

func (b *Workspace) Settings(collection model.ID) settings.Resolved {
	b.guard.Check("Settings")
	return b.w().Settings().Resolved(flowi.Scope{Collection: collection})
}

func (b *Workspace) SetUserSetting(key, raw string) error {
	b.guard.Check("SetSetting")
	return b.w().Settings().Set(settings.LayerUser, key, raw)
}

func (b *Workspace) ResetUserSetting(key string) error {
	b.guard.Check("ResetSetting")
	return b.w().Settings().Reset(settings.LayerUser, key)
}

// AllowSecretHost lets secrets be sent to host, in the person's own settings.
func (b *Workspace) AllowSecretHost(host string) error {
	b.guard.Check("AllowSecretHost")
	_, err := b.w().Secrets().AllowHost(host)
	return err
}
