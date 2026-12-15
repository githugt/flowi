// SPDX-License-Identifier: Apache-2.0

package model

import "testing"

// Before: n/a. A connection is the start of an address written out in the request, so every kind of request is read and
// changed through its own address field.
func TestRequestVersion_Given_each_kind_of_request_Then_Address_and_WithAddress_use_its_own_field(t *testing.T) {
	kinds := []RequestVersion{{URL: "a"}, {Async: &Async{Server: "a"}}, {GRPC: &GRPC{Server: "a"}}, {Dataset: &Dataset{Server: "a"}}}
	for _, v := range kinds {
		changed := v.WithAddress("b")

		if v.Address() != "a" || changed.Address() != "b" {
			t.Errorf("%+v: before %q after %q (the original must not change)", v, v.Address(), changed.Address())
		}
	}
}

func TestRequestVersion_Rebased_should_swap_the_start_of_a_linked_address_only(t *testing.T) {
	old := Connection{Name: "shop", URL: "{{env.base_url}}"}
	now := Connection{Name: "shop", URL: "https://x.test/v2"}
	tests := []struct {
		name        string
		v           RequestVersion
		now         *Connection
		wantAddr    string
		wantName    string
		wantChanged bool
	}{
		{"linked, address changes", RequestVersion{URL: "{{env.base_url}}/users/1", Connection: "shop"}, &now, "https://x.test/v2/users/1", "shop", true},
		{"linked, same address", RequestVersion{URL: "{{env.base_url}}/u", Connection: "shop"}, &old, "{{env.base_url}}/u", "shop", false},
		{"typed over", RequestVersion{URL: "https://mine.test/u", Connection: "shop"}, &now, "https://mine.test/u", "", true},
		{"deleted", RequestVersion{URL: "{{env.base_url}}/u", Connection: "shop"}, nil, "{{env.base_url}}/u", "", true},
		{"another connection", RequestVersion{URL: "{{env.base_url}}/u", Connection: "other"}, &now, "{{env.base_url}}/u", "other", false},
		{"none", RequestVersion{URL: "{{env.base_url}}/u"}, &now, "{{env.base_url}}/u", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, changed := tc.v.Rebased(old, tc.now)

			if got.Address() != tc.wantAddr || got.Connection != tc.wantName || changed != tc.wantChanged {
				t.Fatalf("address %q, name %q, changed %v", got.Address(), got.Connection, changed)
			}
		})
	}
}

func TestConnection_Problem_should_refuse_a_secret_a_bad_name_and_no_address(t *testing.T) {
	for _, c := range []Connection{{Name: "a b", URL: "u"}, {Name: "a"}, {Name: "a", URL: "http://x/{{secret.k}}"}} {
		if c.Problem() == "" {
			t.Errorf("%+v was accepted", c)
		}
	}
	if p := (Connection{Name: "a-1", URL: "{{env.base_url}}"}).Problem(); p != "" {
		t.Fatal(p)
	}
}
