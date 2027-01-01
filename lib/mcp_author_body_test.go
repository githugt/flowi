// SPDX-License-Identifier: Apache-2.0

package flowi

import "testing"

func TestCheckBodyCredentials_Given_an_XML_body_with_a_password_typed_out_Then_it_is_refused(t *testing.T) {
	// Before: only JSON and form bodies were read by field name, so this was written into the collection's file.
	typed := checkBodyCredentials("body", "<login><user>ann</user><password>fake-pass-91</password></login>")
	referenced := checkBodyCredentials("body", "<login><password>{{secret.password}}</password></login>")

	if typed == nil || referenced != nil {
		t.Errorf("typed %+v referenced %+v", typed, referenced)
	}
}
