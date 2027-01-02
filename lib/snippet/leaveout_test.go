// SPDX-License-Identifier: Apache-2.0

package snippet_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/snippet"
)

func TestLeaveOut_Given_credentials_of_any_origin_When_left_out_Then_none_is_in_the_result(t *testing.T) {
	// Before: only vault secrets were hidden, and a token taken from a login was printed in full.
	in := engine.PreviewRequest{
		Method:  "POST",
		URL:     "https://ann:fake-pw@api.test/x?api_key=fake-key&page=2",
		Headers: []engine.Header{{Name: "Authorization", Value: "Bearer fake-live-token"}, {Name: "Accept", Value: "*/*"}},
		Body:    `{"password":"fake-pass-123"}`,
		Parts:   []engine.PreviewPart{{Name: "token", Value: "fake-part"}},
	}

	out, left := snippet.LeaveOut(in)
	text, err := snippet.Generate(snippet.Curl, out)

	if err != nil {
		t.Fatal(err)
	}
	all := text + out.Parts[0].Value
	for _, secret := range []string{"fake-pw", "fake-key", "fake-live-token", "fake-pass-123", "fake-part"} {
		if strings.Contains(all, secret) {
			t.Errorf("%q is still there:\n%s", secret, all)
		}
	}
	want := []string{"the Authorization header", "the login in the address", "the api_key query parameter", "password in the body", "the token field"}
	if !slices.Equal(left, want) || out.Headers[0].Value != "Bearer <token>" {
		t.Errorf("left = %q, header = %q", left, out.Headers[0].Value)
	}
	if in.Headers[0].Value != "Bearer fake-live-token" || in.Parts[0].Value != "fake-part" {
		t.Errorf("the given request was changed: %+v", in)
	}
}
