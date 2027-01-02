// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import "testing"

// Before: n/a. There was no security check page.

func TestAddressPath_Given_urls_as_written_Then_the_server_is_left_off(t *testing.T) {
	for url, want := range map[string]string{
		"{{env.base_url}}/orders/{{id}}": "/orders/{{id}}",
		"https://api.example.com/me?x=1": "/me",
		"http://{{host}}:8080/health":    "/health",
		"{{whole_address}}":              "the-name",
	} {
		if got := addressPath(url, "the-name"); got != want {
			t.Errorf("addressPath(%q) = %q, want %q", url, got, want)
		}
	}
}
