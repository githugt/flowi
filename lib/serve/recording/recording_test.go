// SPDX-License-Identifier: Apache-2.0

package recording

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
)

// shop is an upstream that answers like a small orders API and remembers what it was sent.
type shop struct {
	*httptest.Server
	mu   sync.Mutex
	auth []string
	body []string
}

func newShop(t *testing.T) *shop {
	t.Helper()
	s := &shop{}
	mux := http.NewServeMux()
	mux.HandleFunc("/orders", func(w http.ResponseWriter, r *http.Request) {
		s.note(r)
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"id":42,"status":"open"}`)
			return
		}
		_, _ = io.WriteString(w, `{"items":[{"id":1},{"id":2}]}`)
	})
	mux.HandleFunc("/orders/", func(w http.ResponseWriter, r *http.Request) {
		s.note(r)
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/99") {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"no such order"}`)
			return
		}
		_, _ = io.WriteString(w, `{"id":1,"token":"s3cret-token","status":"open"}`)
	})
	mux.HandleFunc("/order/options", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"options":["a","b"]}`)
	})
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("/logo.png", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte{0x89, 'P', 'N', 'G'})
	})
	mux.HandleFunc("/events", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: one\n\ndata: two\n\n")
	})
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func (s *shop) note(r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.auth = append(s.auth, r.Header.Get("Authorization"))
	s.body = append(s.body, string(b))
}

func newSession(t *testing.T, up *shop, mod ...func(*Options)) *Session {
	t.Helper()
	u, err := url.Parse(up.URL)
	if err != nil {
		t.Fatal(err)
	}
	o := Options{Upstream: u}
	for _, m := range mod {
		m(&o)
	}
	return New(o)
}

type reply struct {
	status int
	body   string
	header http.Header
}

func send(t *testing.T, s *Session, method, path, body string, header ...string) reply {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return reply{status: rec.Code, body: rec.Body.String(), header: rec.Header()}
}

func keys(rs []Request) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Name)
	}
	return out
}

func TestSession_Given_calls_to_one_endpoint_Then_they_pass_through_and_make_one_request(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)

	got := send(t, s, "GET", "/orders/1", "")
	send(t, s, "GET", "/orders/2", "")
	send(t, s, "GET", "/orders", "")

	if got.status != 200 || !strings.Contains(got.body, `"id":1`) {
		t.Fatalf("the caller got %d %q, want the real answer", got.status, got.body)
	}
	reqs := s.Requests()
	if want := []string{"Get an order", "List orders"}; !slices.Equal(keys(reqs), want) {
		t.Fatalf("requests = %v, want %v", keys(reqs), want)
	}
	if reqs[0].Path != "/orders/{{id}}" || len(reqs[0].Calls) != 2 || reqs[0].Folder != "orders" {
		t.Errorf("first request = %+v, want /orders/{{id}} from 2 calls in folder orders", reqs[0])
	}
	if n := s.Counts(); n.Calls != 3 || n.Requests != 2 {
		t.Errorf("counts = %+v, want 3 calls and 2 requests", n)
	}
}

func TestSession_Given_an_upstream_path_prefix_Then_calls_stay_under_it(t *testing.T) {
	up := newShop(t)
	// The shop answers /orders; a prefix of /v1 would be a 404 there, which is what shows the call went to /v1/orders.
	s := newSession(t, up, func(o *Options) { o.Upstream.Path = "/v1" })
	if got := send(t, s, "GET", "/orders", ""); got.status != http.StatusNotFound {
		t.Errorf("status = %d, want 404 from /v1/orders", got.status)
	}
	// "../" must not climb out of the prefix.
	send(t, s, "GET", "/../health", "")
	if c := s.Calls(); !strings.HasSuffix(c[len(c)-1].Path, "/health") {
		t.Errorf("calls = %+v", c)
	}
	d, _ := s.Call(1)
	if !strings.Contains(d.URL, "/v1/health") {
		t.Errorf("url = %s, want it under /v1", d.URL)
	}
}

func TestSession_Given_credentials_Then_the_upstream_gets_them_and_nothing_held_does(t *testing.T) {
	// Before: nothing was held; the replayer kept a response with the credential-looking values as received.
	up := newShop(t)
	s := newSession(t, up)

	send(t, s, "POST", "/orders", `{"item":"mug","password":"hunter2"}`,
		"Authorization", "Bearer real-token", "Content-Type", "application/json")
	send(t, s, "GET", "/orders/1", "", "X-Api-Key", "key-123")

	if up.auth[0] != "Bearer real-token" {
		t.Errorf("the upstream got Authorization %q, want the real one", up.auth[0])
	}
	if !strings.Contains(up.body[0], "hunter2") {
		t.Errorf("the upstream got body %q, want the real password", up.body[0])
	}
	first, _ := s.Call(0)
	second, _ := s.Call(1)
	everything, _ := json.Marshal([]Detail{first, second})
	for _, secret := range []string{"real-token", "hunter2", "key-123", "s3cret-token"} {
		if strings.Contains(string(everything), secret) {
			t.Errorf("a held call contains %q: %s", secret, everything)
		}
	}
	if !strings.Contains(string(everything), "{{secret.authorization}}") || !strings.Contains(string(everything), "{{secret.x_api_key}}") {
		t.Errorf("held headers should be secret placeholders: %s", everything)
	}
	if n := s.Counts().Secrets; n != 3 {
		t.Errorf("secrets = %d, want 3 (authorization, a body value, x_api_key)", n)
	}
}

func TestSession_Given_rules_Then_matching_calls_are_ignored_and_still_answered(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)
	if err := s.SetRules(append(DefaultRules(), Rule{ID: "h", Kind: KindPath, Op: OpStarts, Value: "/health"})); err != nil {
		t.Fatal(err)
	}

	pre := send(t, s, "OPTIONS", "/orders", "", "Access-Control-Request-Method", "POST", "Origin", "http://app")
	hz := send(t, s, "GET", "/health", "")
	logo := send(t, s, "GET", "/logo.png", "")
	send(t, s, "GET", "/orders", "")

	if hz.body != "ok" || logo.status != 200 || pre.status == 0 {
		t.Errorf("ignored calls must still be answered: health=%q logo=%d", hz.body, logo.status)
	}
	reasons := map[string]string{}
	for _, c := range s.Calls() {
		reasons[c.Method+" "+c.Path] = c.Reason
	}
	want := map[string]string{"OPTIONS /orders": "CORS preflight", "GET /health": "Path starts with /health", "GET /logo.png": "Static files", "GET /orders": ""}
	for k, v := range want {
		if reasons[k] != v {
			t.Errorf("reason of %s = %q, want %q", k, reasons[k], v)
		}
	}
	if n := s.Counts(); n.Ignored != 3 || n.Requests != 1 {
		t.Errorf("counts = %+v, want 3 ignored and 1 request", n)
	}
}

func TestSession_Given_a_method_rule_Then_a_path_with_the_same_word_is_kept(t *testing.T) {
	// A rule looks at one thing: "Method is OPTIONS" must not touch a request to /order/options.
	up := newShop(t)
	s := newSession(t, up)
	if err := s.SetRules([]Rule{{ID: "m", Kind: KindMethod, Op: OpIs, Value: "options"}}); err != nil {
		t.Fatal(err)
	}
	send(t, s, "GET", "/order/options", "")
	send(t, s, "OPTIONS", "/orders", "")
	got := map[string]State{}
	for _, c := range s.Calls() {
		got[c.Method+" "+c.Path] = c.State
	}
	if got["GET /order/options"] != StateKept || got["OPTIONS /orders"] != StateIgnored {
		t.Errorf("states = %v, want the GET kept and the OPTIONS ignored", got)
	}
}

func TestSession_Given_a_rule_added_later_Then_it_applies_to_calls_already_held(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)
	send(t, s, "GET", "/health", "")
	send(t, s, "GET", "/orders", "")
	if s.Counts().Requests != 2 {
		t.Fatalf("before the rule there should be 2 requests, got %+v", s.Counts())
	}
	rules := append(s.Rules(), Rule{ID: "h", Kind: KindPath, Op: OpContains, Value: "health"})
	_ = s.SetRules(rules)
	if s.Counts().Requests != 1 {
		t.Errorf("after the rule there should be 1 request, got %+v", s.Counts())
	}
	// Taking the rule off gives the call back.
	_ = s.SetRules(DefaultRules())
	if s.Counts().Requests != 2 {
		t.Errorf("without the rule there should be 2 requests again, got %+v", s.Counts())
	}
}

func TestSession_Given_ignored_calls_Then_allowing_them_makes_requests_of_them(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)
	_ = s.SetRules([]Rule{{ID: "h", Kind: KindPath, Op: OpStarts, Value: "/health"}})
	send(t, s, "GET", "/health", "")
	send(t, s, "GET", "/health", "")

	ig := s.Ignored()
	if len(ig) != 1 || len(ig[0].Calls) != 2 || ig[0].Rule != "h" || !ig[0].Can {
		t.Fatalf("ignored = %+v, want one group of 2 calls from rule h", ig)
	}
	s.Allow(ig[0].Calls...)
	if got := keys(s.Requests()); !slices.Equal(got, []string{"Get health"}) {
		t.Errorf("requests = %v, want the health check added back", got)
	}
	if len(s.Ignored()) != 0 {
		t.Errorf("nothing should be ignored any more: %+v", s.Ignored())
	}
}

func TestSession_Given_a_rule_that_cannot_be_used_Then_it_is_refused_and_nothing_changes(t *testing.T) {
	s := newSession(t, newShop(t))
	for _, bad := range []Rule{
		{Kind: KindMethod, Op: OpIs, Value: "FETCH"},
		{Kind: KindPath, Op: OpStarts, Value: "health"},
		{Kind: KindStatus, Op: OpIs, Value: "9"},
		{Kind: KindType, Op: OpIs, Value: "video"},
		{Kind: KindPath, Op: OpStarts, Value: ""},
		{Kind: "header", Op: OpIs, Value: "x"},
	} {
		if err := s.SetRules([]Rule{bad}); err == nil {
			t.Errorf("rule %+v should be refused", bad)
		}
	}
	if len(s.Rules()) != 2 {
		t.Errorf("rules changed: %+v", s.Rules())
	}
}

func TestRule_Label_and_status_patterns(t *testing.T) {
	cases := []struct {
		rule Rule
		want string
	}{
		{Rule{Builtin: BuiltinPreflight}, "CORS preflight"},
		{Rule{Builtin: BuiltinStatic}, "Static files"},
		{Rule{Kind: KindMethod, Op: OpIs, Value: "options"}, "Method is OPTIONS"},
		{Rule{Kind: KindPath, Op: OpStarts, Value: "/health"}, "Path starts with /health"},
		{Rule{Kind: KindPath, Op: OpMatches, Value: "/v*/ping"}, "Path matches /v*/ping"},
		{Rule{Kind: KindStatus, Op: OpIs, Value: "3xx"}, "Status is 3xx"},
		{Rule{Kind: KindType, Op: OpIs, Value: "font"}, "Type is font"},
	}
	for _, c := range cases {
		if got := c.rule.Label(); got != c.want {
			t.Errorf("Label(%+v) = %q, want %q", c.rule, got, c.want)
		}
		if err := c.rule.Validate(); err != nil {
			t.Errorf("Validate(%+v) = %v", c.rule, err)
		}
	}
	call := &Call{Path: "/v2/ping", Status: 304, ReqHeader: http.Header{}, ResHeader: http.Header{}}
	for _, r := range []Rule{
		{Kind: KindPath, Op: OpMatches, Value: "/v*/ping"},
		{Kind: KindStatus, Op: OpIs, Value: "3xx"},
		{Kind: KindStatus, Op: OpIs, Value: "304"},
	} {
		if !r.matches(call) {
			t.Errorf("%s should match %+v", r.Label(), call)
		}
	}
	if (Rule{Kind: KindStatus, Op: OpIs, Value: "4xx"}).matches(call) {
		t.Error("4xx should not match 304")
	}
}

func TestSession_Given_a_removed_request_Then_later_calls_to_it_stay_out_until_it_is_restored(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)
	send(t, s, "GET", "/orders/1", "")
	send(t, s, "GET", "/orders", "")
	key := s.Requests()[0].Key

	s.Remove(key)
	send(t, s, "GET", "/orders/2", "") // the same endpoint again
	if got := keys(s.Requests()); !slices.Equal(got, []string{"List orders"}) {
		t.Fatalf("requests = %v, want only List orders", got)
	}
	ig := s.Ignored()
	if len(ig) != 1 || ig[0].Reason != RemovedReason || ig[0].Key != key || len(ig[0].Calls) != 2 {
		t.Fatalf("ignored = %+v, want 2 calls removed by you", ig)
	}
	s.Restore(key)
	if len(s.Requests()) != 2 || len(s.Ignored()) != 0 {
		t.Errorf("restoring should bring the request back: %v", keys(s.Requests()))
	}
}

func TestSession_Given_edits_Then_the_request_shows_them_and_later_calls_keep_them(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)
	send(t, s, "GET", "/orders/1", "")
	key := s.Requests()[0].Key

	name, prefix, folder, status := "Fetch one order", "Shop: ", "api/orders", "review"
	s.Update([]string{key}, Patch{Name: &name, Prefix: &prefix, Folder: &folder, Status: &status})
	send(t, s, "GET", "/orders/2", "")

	r := s.Requests()[0]
	if r.Name != "Shop: Fetch one order" || r.NameFrom != NameFromYou || r.Folder != "api/orders" || r.Status != "review" || len(r.Calls) != 2 {
		t.Errorf("request = %+v", r)
	}
	empty := ""
	s.Update([]string{key}, Patch{Name: &empty, Prefix: &empty, Folder: &empty, Status: &empty})
	if r := s.Requests()[0]; r.Name != "Get an order" || r.NameFrom != NameFromRule || r.Folder != "orders" {
		t.Errorf("clearing the edits should give the generated ones back: %+v", r)
	}
}

func TestSession_Given_an_API_description_Then_it_names_the_request_before_the_rules(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up, func(o *Options) {
		o.Describe = func(method, _, tpl string) (string, bool) {
			if method == "GET" && tpl == "/orders" {
				return "Orders, newest first", true
			}
			return "", false
		}
		o.Known = func(_, _, tpl string) bool { return tpl == "/orders" }
	})
	send(t, s, "GET", "/orders", "")
	send(t, s, "GET", "/orders/1", "")
	reqs := s.Requests()
	if reqs[0].Name != "Orders, newest first" || reqs[0].NameFrom != NameFromDescription || !reqs[0].Known {
		t.Errorf("first = %+v, want the description's name and known", reqs[0])
	}
	if reqs[1].NameFrom != NameFromRule || reqs[1].Known {
		t.Errorf("second = %+v, want a rule name and not known", reqs[1])
	}
	if n := s.Counts(); n.Known != 1 {
		t.Errorf("known = %d, want 1", n.Known)
	}
}

func TestSession_Given_a_WebSocket_upgrade_or_an_event_stream_Then_it_is_not_recorded_and_says_why(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)

	ws := send(t, s, "GET", "/live", "", "Connection", "Upgrade", "Upgrade", "websocket")
	ev := send(t, s, "GET", "/events", "")

	if ws.status != http.StatusNotImplemented {
		t.Errorf("a WebSocket upgrade should be answered 501, got %d", ws.status)
	}
	if ev.status != 200 || !strings.Contains(ev.body, "data: two") {
		t.Errorf("the event stream should be passed on whole: %d %q", ev.status, ev.body)
	}
	got := s.Calls()
	if got[0].State != StateUnsupported || !strings.Contains(got[0].Reason, "WebSocket") {
		t.Errorf("first call = %+v", got[0])
	}
	if got[1].State != StateUnsupported || !strings.Contains(got[1].Reason, "event stream") {
		t.Errorf("second call = %+v", got[1])
	}
	if s.Counts().Requests != 0 {
		t.Error("neither should make a request")
	}
	s.Allow(0, 1) // they cannot be added back
	if s.Counts().Requests != 0 {
		t.Error("allowing an unsupported call must not make a request")
	}
}

func TestSession_Given_an_unreachable_upstream_Then_the_call_fails_with_502_and_is_held_as_failed(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)
	up.Close()
	got := send(t, s, "GET", "/orders", "")
	if got.status != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", got.status)
	}
	if c := s.Calls(); len(c) != 1 || c[0].State != StateFailed || s.Counts().Failed != 1 || s.Counts().Requests != 0 {
		t.Errorf("calls = %+v, counts = %+v", c, s.Counts())
	}
}

func TestSession_Given_a_pause_Then_calls_pass_on_without_being_held(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)
	s.Pause(true)
	if got := send(t, s, "GET", "/orders", ""); got.status != 200 {
		t.Fatalf("a paused session must still pass calls on: %d", got.status)
	}
	s.Pause(false)
	send(t, s, "GET", "/orders", "")
	if n := s.Counts().Calls; n != 1 || s.Paused() {
		t.Errorf("held %d calls, paused %v; want 1 call and not paused", n, s.Paused())
	}
}

func TestSession_Given_more_calls_than_it_holds_Then_the_rest_pass_on_and_are_counted(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up, func(o *Options) { o.MaxCalls = 2 })
	for range 4 {
		if got := send(t, s, "GET", "/orders", ""); got.status != 200 {
			t.Fatalf("status = %d", got.status)
		}
	}
	if n := s.Counts(); n.Calls != 2 || n.Dropped != 2 {
		t.Errorf("counts = %+v, want 2 held and 2 dropped", n)
	}
}

func TestSession_Given_a_change_Then_the_owner_is_told(t *testing.T) {
	up := newShop(t)
	var mu sync.Mutex
	n := 0
	s := newSession(t, up, func(o *Options) { o.OnChange = func() { mu.Lock(); n++; mu.Unlock() } })
	send(t, s, "GET", "/orders", "")
	s.Remove("x")
	mu.Lock()
	defer mu.Unlock()
	if n != 2 {
		t.Errorf("OnChange ran %d times, want 2 (a held call and a removal)", n)
	}
}

func TestSession_Call_Given_a_held_call_Then_the_detail_has_both_sides(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)
	send(t, s, "POST", "/orders", `{"item":"mug"}`, "Content-Type", "application/json")
	d, ok := s.Call(0)
	if !ok || d.Method != "POST" || d.Status != 201 || !strings.Contains(d.ReqBody, "mug") || !strings.Contains(d.ResBody, `"id":42`) {
		t.Errorf("detail = %+v", d)
	}
	if _, ok := s.Call(99); ok {
		t.Error("a call that was not held should not be found")
	}
}

func TestSession_WriteHAR_Given_a_session_Then_every_call_is_there_in_order_without_credentials(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)
	send(t, s, "GET", "/orders/1", "", "Authorization", "Bearer real-token")
	send(t, s, "GET", "/health", "")
	var buf bytes.Buffer
	if err := s.WriteHAR(&buf, "test"); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Log struct {
			Entries []struct {
				Request struct{ URL string }
			}
		}
	}
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Log.Entries) != 2 || !strings.HasSuffix(doc.Log.Entries[0].Request.URL, "/orders/1") || !strings.HasSuffix(doc.Log.Entries[1].Request.URL, "/health") {
		t.Errorf("entries = %+v", doc.Log.Entries)
	}
	for _, secret := range []string{"real-token", "s3cret-token"} {
		if strings.Contains(buf.String(), secret) {
			t.Errorf("the HAR file holds %q", secret)
		}
	}
}

// Before: the only way to learn what a rule would ignore was to add it and look at the list afterwards.
func TestSession_Preview_Given_a_rule_Then_it_counts_the_calls_it_would_ignore_and_changes_nothing(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)
	send(t, s, "GET", "/health", "")
	send(t, s, "GET", "/health/deep", "")
	send(t, s, "GET", "/orders", "")

	got, total, err := s.Preview(Rule{Kind: KindPath, Op: OpStarts, Value: "/health"})
	if err != nil || got != 2 || total != 3 {
		t.Errorf("preview = %d of %d, %v; want 2 of 3", got, total, err)
	}
	if n := s.Counts(); n.Ignored != 0 || n.Requests != 3 {
		t.Errorf("a preview must not change the session: %+v", n)
	}
	if _, _, err := s.Preview(Rule{Kind: KindPath, Op: OpStarts, Value: "health"}); err == nil {
		t.Error("a path without a leading slash must be refused")
	}
}

// Before: a method, status or type rule could only say "is", and a path rule only had "starts with", "contains" and
// "matches", so "keep only GET" or "leave out everything but /api" could not be written.
func TestRule_Given_the_opposites_and_lists_Then_they_match_as_they_read(t *testing.T) {
	get := &Call{Method: "GET", Path: "/api/pets.json", Status: 200, ReqHeader: http.Header{}, ResHeader: http.Header{"Content-Type": {"application/json"}}}
	post := &Call{Method: "POST", Path: "/other", Status: 404, ReqHeader: http.Header{}, ResHeader: http.Header{"Content-Type": {"image/png"}}}
	cases := []struct {
		rule          Rule
		label         string
		onGet, onPost bool
	}{
		{Rule{Kind: KindMethod, Op: OpIsNot, Value: "get"}, "Method is not GET", false, true},
		{Rule{Kind: KindMethod, Op: OpIn, Value: "get, head"}, "Method includes GET, HEAD", true, false},
		{Rule{Kind: KindMethod, Op: OpNotIn, Value: "GET,HEAD"}, "Method does not include GET, HEAD", false, true},
		{Rule{Kind: KindStatus, Op: OpIsNot, Value: "2xx"}, "Status is not 2xx", false, true},
		{Rule{Kind: KindStatus, Op: OpIn, Value: "404, 5xx"}, "Status includes 404, 5xx", false, true},
		{Rule{Kind: KindType, Op: OpIsNot, Value: "image"}, "Type is not image", true, false},
		{Rule{Kind: KindPath, Op: OpNotStart, Value: "/api"}, "Path does not start with /api", false, true},
		{Rule{Kind: KindPath, Op: OpNotCont, Value: "pets"}, "Path does not contain pets", false, true},
		{Rule{Kind: KindPath, Op: OpEnds, Value: ".json"}, "Path ends with .json", true, false},
		{Rule{Kind: KindPath, Op: OpNotEnds, Value: ".json"}, "Path does not end with .json", false, true},
		{Rule{Kind: KindPath, Op: OpNotMatch, Value: "/api/*"}, "Path does not match /api/*", false, true},
		{Rule{Kind: KindPath, Op: OpIsNot, Value: "/other"}, "Path is not /other", true, false},
	}
	for _, c := range cases {
		if err := c.rule.Validate(); err != nil {
			t.Errorf("%s: Validate = %v", c.label, err)
		}
		if got := c.rule.Label(); got != c.label {
			t.Errorf("Label = %q, want %q", got, c.label)
		}
		if got := c.rule.matches(get); got != c.onGet {
			t.Errorf("%s on the GET = %v, want %v", c.label, got, c.onGet)
		}
		if got := c.rule.matches(post); got != c.onPost {
			t.Errorf("%s on the POST = %v, want %v", c.label, got, c.onPost)
		}
	}
	for _, bad := range []Rule{
		{Kind: KindMethod, Op: OpContains, Value: "GE"},
		{Kind: KindStatus, Op: OpIn, Value: "304, 9"},
		{Kind: KindMethod, Op: OpIn, Value: " , "},
		{Kind: KindPath, Op: OpNotStart, Value: "api"},
		{Kind: KindType, Op: OpNotIn, Value: "image, video"},
	} {
		if bad.Validate() == nil {
			t.Errorf("rule %+v should be refused", bad)
		}
	}
}
