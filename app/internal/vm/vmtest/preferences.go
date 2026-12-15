// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
)

// The calls of vm.PreferencesBackend, over the state in Backend.

func (f *Backend) Settings(model.ID) settings.Resolved {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return settings.Resolve(settings.Schema(), settings.LayerValues{Layer: settings.LayerUser, Source: "settings.yaml", Values: f.Values})
}

func (f *Backend) SetUserSetting(key, raw string) error {
	f.record("SetUserSetting " + key + "=" + raw)
	if f.SetErr != nil {
		return f.SetErr
	}
	k, _ := settings.Lookup(settings.Schema(), key)
	v, err := settings.ParseValue(k, raw)
	if err != nil {
		return err
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.Values == nil {
		f.Values = map[string]any{}
	}
	f.Values[key] = v
	return nil
}

func (f *Backend) ResetUserSetting(key string) error {
	f.record("ResetUserSetting " + key)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.ResetErr != nil {
		return f.ResetErr
	}
	delete(f.Values, key)
	return nil
}

func (f *Backend) AllowSecretHost(host string) error {
	f.record("AllowSecretHost " + host)
	return f.Check.Err
}
