// SPDX-License-Identifier: AGPL-3.0-or-later

package preflight

import "testing"

func TestCheckServerHost(t *testing.T) {
	cases := []struct {
		host string
		ok   bool
	}{
		{"", true},
		{"localhost", true},
		{"LocalHost", true},
		{"127.0.0.1", true},
		{"127.1.2.3", true},
		{"::1", true},
		{"[::1]", true},
		{"0.0.0.0", false}, // the old Dockerfile: every interface
		{"::", false},
		{"192.168.1.20", false},
		{"example.com", false},
		{"localhost.example.com", false},
	}
	for _, c := range cases {
		err := CheckServerHost(c.host)

		if (err == nil) != c.ok {
			t.Errorf("CheckServerHost(%q) = %v, want ok=%v", c.host, err, c.ok)
		}
	}
}
