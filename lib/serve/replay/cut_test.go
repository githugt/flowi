// SPDX-License-Identifier: Apache-2.0

package replay_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/serve/replay"
)

// cutCall calls the fixture's login over a real connection and reads what comes.
func cutCall(t *testing.T, edit func(*replay.Options), header ...string) (status int, body []byte, declared int64, err error) {
	t.Helper()
	f := loginFixture(t, edit)
	srv := httptest.NewServer(f.h)
	t.Cleanup(srv.Close)
	req, rerr := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/v1/login", nil)
	if rerr != nil {
		t.Fatal(rerr)
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	res, rerr := http.DefaultClient.Do(req)
	if rerr != nil {
		t.Fatal(rerr)
	}
	defer func() { _ = res.Body.Close() }()
	body, err = io.ReadAll(res.Body)
	return res.StatusCode, body, res.ContentLength, err
}

func TestHandler_Given_a_cut_fault_Then_half_the_body_arrives_and_the_connection_closes(t *testing.T) {
	// Before: a client's handling of a response that stops part way could not be tried.
	_, whole, _, err := cutCall(t, func(*replay.Options) {})
	if err != nil || len(whole) < 4 {
		t.Fatalf("err %v body %q", err, whole)
	}

	status, got, declared, err := cutCall(t, func(o *replay.Options) { o.Faults = replay.Faults{CutRate: 1} })

	if status != 200 || declared != int64(len(whole)) {
		t.Fatalf("status %d declared %d, want the whole answer's headers", status, declared)
	}
	if err == nil || len(got) != len(whole)/2 {
		t.Fatalf("err %v, got %d of %d bytes: want half and then an error", err, len(got), len(whole))
	}
}

func TestHandler_Given_a_body_rate_Then_the_body_is_sent_in_pieces_that_take_that_long(t *testing.T) {
	// Before: a slow download could only be had with a delay before the answer.
	var waited time.Duration
	pieces := 0

	_, got, _, err := cutCall(t, func(o *replay.Options) {
		o.Sleep = func(_ context.Context, d time.Duration) error {
			waited += d
			pieces++
			return nil
		}
	}, "X-Flowi-Fault", "slow:50")

	want := time.Duration(len(got)) * time.Second / 50
	if err != nil || pieces < 2 || waited > want || waited < want-200*time.Millisecond {
		t.Fatalf("err %v, %d bytes in %d pieces waiting %v, want about %v", err, len(got), pieces+1, waited, want)
	}
}

func TestFaults_Validate_Given_a_cut_rate_or_body_rate_that_means_nothing_Then_it_refuses(t *testing.T) {
	for name, f := range map[string]replay.Faults{
		"cut over one": {CutRate: 2}, "sum with cut": {CutRate: 0.6, DropRate: 0.6}, "negative body rate": {BodyRate: -1},
	} {
		if err := f.Validate(); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
