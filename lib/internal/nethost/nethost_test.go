// SPDX-License-Identifier: Apache-2.0

package nethost

import "testing"

func TestAuthority(t *testing.T) {
	tests := map[string]string{
		"localhost":                     "localhost",
		"localhost:4566":                "localhost",
		"flowi:flowi@localhost:5673":    "localhost",
		"amqp://u:p@host.example/vh":    "host.example",
		"http://pets.example.test/v1":   "pets.example.test",
		"[::1]:9":                       "::1",
		"::1":                           "::1",
		"2001:db8::1":                   "2001:db8::1",
		"http://[2001:db8::1]:80/x?y=z": "2001:db8::1",
		"user@name@host":                "host",
	}
	for in, want := range tests {
		if got := Authority(in); got != want {
			t.Errorf("Authority(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPrivate(t *testing.T) {
	tests := map[string]bool{
		"localhost": true, "dev.localhost": true, "printer.local": true, "rabbitmq": true,
		"127.0.0.1": true, "10.1.2.3": true, "192.168.0.9": true, "169.254.1.1": true, "::1": true, "0.0.0.0": true,
		"pets.example.test": false, "8.8.8.8": false, "": false,
		// Before: an address with no dot was taken for a bare host name, so a public IPv6 address passed as private.
		"2001:db8::1": false, "fd00::1": true,
	}
	for in, want := range tests {
		if got := Private(in); got != want {
			t.Errorf("Private(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestRedacted(t *testing.T) {
	tests := map[string]string{
		"flowi:flowi@localhost:5673":  "localhost:5673",
		"amqp://u:p@host.example/vh@": "amqp://host.example/vh@",
		"localhost:4566":              "localhost:4566",
		"https://pets.example.test/a": "https://pets.example.test/a",
	}
	for in, want := range tests {
		if got := Redacted(in); got != want {
			t.Errorf("Redacted(%q) = %q, want %q", in, got, want)
		}
	}
}
