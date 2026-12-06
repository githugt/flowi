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
