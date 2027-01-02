// SPDX-License-Identifier: Apache-2.0

package curl_test

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/importers/curl"
)

func TestImport_Given_credentials_in_the_command_When_imported_Then_they_are_held_and_not_written(t *testing.T) {
	// Before: a password in a JSON body was written as "(redacted)" and sent as the password; -u was dropped.
	tests := []struct {
		name, command string
		held          []importers.Held
	}{
		{"json body", `curl http://x/login --json '{"password":"fake-pw"}'`, []importers.Held{{Name: "password", Value: "fake-pw"}}},
		{"header", `curl http://x -H 'X-Api-Key: fake-key'`, []importers.Held{{Name: "x_api_key", Value: "fake-key"}}},
		{"user flag", `curl -u ann:fake-pw http://x`, []importers.Held{{Name: "authorization", Value: "Basic YW5uOmZha2UtcHc="}}},
		{"login in the address", `curl http://ann:fake-pw@x`, []importers.Held{{Name: "authorization", Value: "Basic YW5uOmZha2UtcHc="}}},
		{"user with no password", `curl -u ann http://x`, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, _ := curl.Import([]byte(tc.command+"\n"), "p.txt")

			if !slices.Equal(res.Items[0].Held, tc.held) {
				t.Errorf("held %+v, want %+v", res.Items[0].Held, tc.held)
			}
		})
	}
}
