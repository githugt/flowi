// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// AuthFieldHelp explains one parameter of an auth scheme in a form: what it is called, what it does, the values it
// takes when they are a short list, and what happens when it is left empty.
type AuthFieldHelp struct {
	Label     string   // plain words for the parameter; "" shows its name
	Help      string   // what it is for
	Options   []string // the allowed values, when they are a fixed list; "" otherwise
	Default   string   // the value the engine uses when it is left empty
	EmptyNote string   // what an empty one means, shown while it is empty
}

// AuthFieldHelpOf is the help of a scheme's parameter; the zero value for one that has none yet.
// Before: an API key's "in" showed as an empty box named "in", and nothing said it is where the key is sent.
func AuthFieldHelpOf(scheme, field string) AuthFieldHelp {
	if scheme == model.AuthFlow {
		return flowFieldHelp(field)
	}
	if scheme != model.AuthAPIKey {
		return AuthFieldHelp{}
	}
	switch field {
	case "name":
		return AuthFieldHelp{
			Label: "name of the header, query parameter or cookie",
			Help:  "What the key is called when it is sent, such as X-API-Key. It is not the name of this authentication.",
		}
	case "value":
		return AuthFieldHelp{Label: "value (the key itself)"}
	case "in":
		return AuthFieldHelp{
			Label:     "in (where the key is sent)",
			Help:      "Where the key goes: " + strings.Join(model.APIKeyLocations(), ", ") + ". A query parameter shows in the URL, so a header is the safer place.",
			Options:   model.APIKeyLocations(),
			Default:   model.APIKeyDefaultLocation,
			EmptyNote: "Left empty, the key is sent in a " + model.APIKeyDefaultLocation + ".",
		}
	}
	return AuthFieldHelp{}
}

// flowFieldHelp is the help of a flow authentication's parameter.
func flowFieldHelp(field string) AuthFieldHelp {
	switch field {
	case "flow":
		return AuthFieldHelp{
			Label: "flow (signs in)",
			Help:  "The flow that signs in, by its path in this collection, such as auth/sign-in. What it returns (its outputs) is read below as {{outputs.name}}.",
		}
	case "refresh":
		return AuthFieldHelp{
			Label: "refresh flow (optional)",
			Help:  "Runs instead of the flow when the sign-in has run out and there is one to renew. It reads what the last sign-in returned as its inputs of the same names (a refresh_token input, for example). If it fails, the flow above runs.",
		}
	case "header":
		return AuthFieldHelp{Label: "header", Default: "Authorization", EmptyNote: "Left empty, it is sent as the Authorization header."}
	case "value":
		return AuthFieldHelp{
			Label: "value (what is sent)",
			Help:  "For example Bearer {{outputs.token}}. It can read the flow's outputs as {{outputs.name}}, and the environment and secrets as any template does.",
		}
	case "cookie":
		return AuthFieldHelp{Label: "cookie (optional)", Help: "Sent as a cookie, as name=value: session={{outputs.session}}."}
	case "expires":
		return AuthFieldHelp{
			Label:     "valid for",
			Help:      "How long the sign-in is used: a time such as 50m, a number of seconds, or {{outputs.expires_in}}. A little less is used, so a request is not sent with one that runs out on the way.",
			EmptyNote: "Left empty, it is used until the server refuses it.",
		}
	case "recover_on":
		return AuthFieldHelp{
			Label:     "run again when the server answers",
			Help:      "Statuses that mean the sign-in is no longer good, separated by commas (401, 419). The flow runs again and the request is sent once more. A sign-in that was just made is not run again.",
			Default:   "401",
			EmptyNote: "Left empty, 401.",
		}
	}
	return AuthFieldHelp{}
}
