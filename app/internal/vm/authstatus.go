// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// The states of an authentication's status, which the screen colours by.
const (
	AuthReady    = "ok"
	AuthBad      = "bad"
	AuthWarn     = "warn"
	AuthUntested = "idle"
)

// AuthStatus says in a few words whether the authentication would work in env now, from what can be known without sending
// anything: the secrets it reads, the values filled in, and the last test of it (nil when it was not tested).
func AuthStatus(a model.Auth, env string, infos []flowi.SecretInfo, trial *engine.FlowAuthTrial, now time.Time) (state, text string) {
	values := map[string]string{}
	filled := false
	for _, p := range a.Params {
		values[p.Key] = p.Value
		filled = filled || strings.TrimSpace(p.Value) != ""
	}
	if missing := MissingAuthSecrets(a.Type, values, env, infos); len(missing) > 0 {
		if len(missing) > 1 {
			return AuthBad, fmt.Sprintf("%s and %d more are missing", missing[0].Secret, len(missing)-1)
		}
		return AuthBad, missing[0].Secret + " is missing"
	}
	switch {
	case trial != nil && !trial.OK:
		return AuthBad, "sign-in failed"
	case trial != nil && trial.Expires.IsZero():
		return AuthReady, "ready"
	case trial != nil && !trial.Expires.After(now):
		return AuthWarn, "token has expired"
	case trial != nil:
		return AuthReady, "token good for " + shortSpan(trial.Expires.Sub(now))
	case !filled:
		return AuthWarn, "not filled in"
	case a.Type == model.AuthOAuth2 || a.Type == model.AuthFlow:
		return AuthUntested, "not tested"
	}
	return AuthReady, "ready"
}

// shortSpan is a duration in its largest whole unit: "42 min", "3 h", "5 days".
func shortSpan(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "under a minute"
	case d < 2*time.Hour:
		return fmt.Sprintf("%d min", int(d.Round(time.Minute).Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()))
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}
