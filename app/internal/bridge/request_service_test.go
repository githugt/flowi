// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func TestRequestService_Open_should_show_the_selected_version(t *testing.T) {
	_, v, _, _ := openLogin(t)

	if v.Name != "Login" || v.Kind != "http" || v.Current.Method != "POST" || v.Selected != "1" || v.Dirty {
		t.Fatalf("view %+v", v)
	}
}

func TestRequestService_Edit_should_change_the_version_and_mark_it_dirty(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)
	next := v.Current
	next.URL = "{{env.base_url}}/signin"

	reqs.Edit(v.Node, next)
	got := pub.last["request"].(bridge.RequestView)

	if got.Current.URL != "{{env.base_url}}/signin" || !got.Dirty {
		t.Fatalf("view %+v", got)
	}
}

func TestRequestService_Send_should_publish_the_response(t *testing.T) {
	reqs, v, pub, b := openLogin(t)

	reqs.Send(v.Node, "")
	got := pub.last["request"].(bridge.RequestView)

	if got.Response == nil || !got.Response.Passed || len(got.Response.Received) == 0 || got.Sending {
		t.Fatalf("response %+v, sending %v", got.Response, got.Sending)
	}
	if !b.Called("Send") {
		t.Fatal("the backend was not asked to send")
	}
}

func TestRequestService_Send_Given_an_XML_response_Then_the_body_goes_to_the_window_for_its_tree(t *testing.T) {
	tests := []struct {
		name, contentType, text string
		want                    bool
	}{
		{name: "application/xml", contentType: "application/xml; charset=utf-8", text: `<D:multistatus xmlns:D="DAV:"/>`, want: true},
		{name: "text/xml", contentType: "text/xml", text: `<a/>`, want: true},
		{name: "a +xml media type", contentType: "application/atom+xml", text: `<feed/>`, want: true},
		{name: "html is not shown as a tree", contentType: "text/html", text: `<html/>`},
		{name: "plain text", contentType: "text/plain", text: `<a/>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reqs, v, pub, b := openLogin(t)
			b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusPassed,
				Record: &engine.Record{Status: 207, Body: engine.Body{Text: tt.text, ContentType: tt.contentType, Size: int64(len(tt.text))}}}}

			reqs.Send(v.Node, "")
			got := pub.last["request"].(bridge.RequestView)

			if has := got.Response.BodyXML != ""; has != tt.want {
				t.Fatalf("bodyXml %q, want present %v", got.Response.BodyXML, tt.want)
			}
		})
	}
}

func TestRequestService_setters_should_edit_the_selected_version(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)

	reqs.SetURL(v.Node, "{{env.base_url}}/signin?next=home")
	reqs.SetAuth(v.Node, "bearer", "{{secret.token}}")
	reqs.SetBodyKind(v.Node, "text")
	reqs.SetBodyText(v.Node, `{"a":1}`)
	got := pub.last["request"].(bridge.RequestView)

	if got.Current.URL != "{{env.base_url}}/signin" || len(got.Current.Query) != 1 || got.Current.Query[0].Key != "next" {
		t.Fatalf("url %q query %+v", got.Current.URL, got.Current.Query)
	}
	if !slices.Equal(got.Auth.Preview.Lines, []string{"Authorization: Bearer {{secret.token}}"}) {
		t.Fatalf("preview %+v", got.Auth.Preview) // Before: the Auth section showed a sentence made in the front end
	}
	if got.Auth.Kind != "bearer" || got.Auth.Value != "{{secret.token}}" || got.BodyKind != "text" || got.BodyKept != "json" || got.Current.Body.JSON != "" {
		t.Fatalf("auth %+v, body kind %q, body %+v", got.Auth, got.BodyKind, got.Current.Body)
	}
}

// The Params rows hold what the URL carries, so writing the rows takes the query out of the URL: it is not sent twice.
func TestRequestService_SetRows_Given_rows_for_the_query_When_set_Then_the_URL_holds_no_query_of_its_own(t *testing.T) {
	// Arrange
	reqs, v, pub, _ := openLogin(t)
	reqs.SetURL(v.Node, "{{env.base_url}}/signin")

	// Act
	err := reqs.SetRows(v.Node, "query", []model.KeyValue{{Key: "next", Value: "home"}})

	// Assert
	got := pub.last["request"].(bridge.RequestView)
	if err != nil || got.Current.URL != "{{env.base_url}}/signin" || got.FullURL != "{{env.base_url}}/signin?next=home" {
		t.Fatalf("err %v, url %q, full %q", err, got.Current.URL, got.FullURL)
	}
}

func TestRequestService_Snippet_should_follow_edits_and_formats(t *testing.T) {
	reqs, v, pub, b := openLogin(t)
	b.PreviewResult = engine.Preview{Masked: engine.PreviewRequest{Method: "POST", URL: "https://s/login"}}

	reqs.SetSnippetFormat(v.Node, "wget")
	got := pub.last["request"].(bridge.RequestView)

	if got.Snippet.Format != "wget" || len(got.Snippet.Formats) != 7 {
		t.Fatalf("snippet %+v", got.Snippet)
	}
}

func TestRequestService_UsedBy_and_Cookies_should_answer_for_the_request(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	used := reqs.UsedBy(v.Node)
	cookies := reqs.Cookies(v.Node)

	if used.Rows == nil || cookies.Cookies == nil {
		t.Fatalf("used by %+v, cookies %+v", used, cookies)
	}
}

func TestRequestService_async_and_grpc_requests_should_expose_their_blocks(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Requests = append(c.Requests,
		model.Request{Meta: model.Meta{ID: "R8", Name: "Events"}, Path: "events", File: "/c/requests/events.req.yaml", Default: "1",
			Versions: []model.RequestVersion{{Label: "1", Async: &model.Async{Protocol: "nats", Server: "nats://localhost", Channel: "orders", Send: &model.AsyncSend{}}}}},
		model.Request{Meta: model.Meta{ID: "R9", Name: "Rpc"}, Path: "rpc", File: "/c/requests/rpc.req.yaml", Default: "1",
			Versions: []model.RequestVersion{{Label: "1", GRPC: &model.GRPC{Server: "grpc://localhost:9", Method: "x.Svc/Get"}}}})
	pub := &published{}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	reqs := app.Requests()
	open := func(label string) bridge.RequestView {
		for _, n := range app.Workspace().Tree().Roots[0].Children[0].Children {
			if n.Label == label {
				v, err := reqs.Open(n.ID)
				if err != nil {
					t.Fatal(err)
				}
				return v
			}
		}
		t.Fatalf("no request %q", label)
		return bridge.RequestView{}
	}

	async := open("Events")
	reqs.SetMode(async.Node, "send_receive")
	got := pub.last["request"].(bridge.RequestView)
	grpc := open("Rpc")

	if async.Kind != "async" || async.Async == nil || async.Async.Mode != "send" || len(async.Async.Protocols) < 5 {
		t.Fatalf("async %+v", async.Async)
	}
	if got.Async.Mode != "send_receive" || got.Async.Block.Receive == nil {
		t.Fatalf("after SetMode %+v", got.Async)
	}
	if grpc.Kind != "grpc" || grpc.GRPC == nil || grpc.GRPC.Block.Method != "x.Svc/Get" {
		t.Fatalf("grpc %+v", grpc.GRPC)
	}
}

func TestRequestService_should_send_the_json_body_and_pin_and_extract(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)
	reqs.Send(v.Node, "")
	got := pub.last["request"].(bridge.RequestView)

	err := reqs.ExtractAsVariable(v.Node, "ok", "$.ok")
	file, pinErr := reqs.PinExample(v.Node, "success")

	if got.Response == nil || got.Response.BodyJSON == nil {
		t.Fatalf("no json body: %+v", got.Response)
	}
	if err != nil || pinErr != nil || file == "" {
		t.Fatalf("extract %v, pin %q %v", err, file, pinErr)
	}
}

// Before: sharing a request with its response took three manual, unmasked copies.
func TestRequestService_BugReport_should_write_the_last_send_as_markdown_and_say_what_it_masked(t *testing.T) {
	reqs, v, _, _ := openLogin(t)
	_, before := reqs.BugReport(v.Node)
	reqs.Send(v.Node, "")

	got, err := reqs.BugReport(v.Node)

	if before == nil {
		t.Error("a report before any send did not say to send first")
	}
	if err != nil || !strings.HasPrefix(got.Text, "### ") || !strings.Contains(got.Text, "**cURL**") || got.Masked == nil {
		t.Fatalf("err %v masked %v text:\n%s", err, got.Masked, got.Text)
	}
}

// Before: a failed response was a status chip and a body: the reader worked out what it meant.
func TestRequestService_Given_a_failed_send_When_it_is_a_429_Then_the_view_carries_a_diagnosis_and_the_ticket_the_reason(t *testing.T) {
	reqs, v, pub, b := openLogin(t)
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusFailed, Seed: 8,
		Record: &engine.Record{Status: 429, Version: "1", RequestPath: "auth/login", At: time.Now(), Header: []engine.Header{{Name: "Retry-After", Value: "6"}}, Body: engine.Body{JSON: map[string]any{"error": "rate_limited"}}}}}

	reqs.Send(v.Node, "")
	got := pub.last["request"].(bridge.RequestView)
	ticket, err := reqs.BugReport(v.Node)

	if got.Response == nil || got.Response.Diagnosis == nil || got.Response.Diagnosis.Kind != vm.DiagRateLimit || got.Response.Diagnosis.RetryAt == "" {
		t.Fatalf("no rate-limit diagnosis: %+v", got.Response)
	}
	if err != nil || !strings.Contains(ticket.Text, "**Why it failed**") || !strings.Contains(ticket.Text, "You are sending too fast") {
		t.Fatalf("err %v ticket:\n%s", err, ticket.Text)
	}
}

// Before: any send problem dimmed the response as an old one, so the answer to a send that did fail (a timeout, a TLS
// error) could not carry its own explanation, and a refused send would have shown the old response's explanation.
func TestRequestService_Given_a_send_problem_When_the_send_has_its_own_response_Then_it_keeps_the_diagnosis_but_a_refused_send_does_not(t *testing.T) {
	reqs, v, pub, b := openLogin(t)
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusError, Seed: 8,
		Diags:  diag.List{diag.New(diag.CodeHTTPTimeout, diag.Location{}, map[string]string{"timeout": "30s"})},
		Record: &engine.Record{Version: "1", RequestPath: "auth/login", At: time.Now(), Attempts: []engine.AttemptRecord{{Error: "timed out after 30s"}}}}}
	reqs.Send(v.Node, "")
	own := pub.last["request"].(bridge.RequestView)

	b.SendErr = errors.New("the backend is down")
	reqs.Send(v.Node, "")
	refused := pub.last["request"].(bridge.RequestView)

	if own.SendError == "" || own.Response == nil || own.Response.Diagnosis == nil || own.Response.Diagnosis.Kind != vm.DiagTimeout {
		t.Fatalf("a timeout with its own record should be diagnosed: %+v", own.Response)
	}
	if refused.SendError == "" || refused.Response == nil || refused.Response.Diagnosis != nil {
		t.Fatalf("a refused send shows the older response, which is not what failed: %+v", refused.Response)
	}
}

// Before: nothing said which failures it could not explain, so a wrong guess would have looked like the rule.
func TestRequestService_Given_a_send_that_passed_Then_the_view_has_no_diagnosis_and_the_ticket_no_reason(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)

	reqs.Send(v.Node, "")
	got := pub.last["request"].(bridge.RequestView)
	ticket, _ := reqs.BugReport(v.Node)

	if got.Response == nil || got.Response.Diagnosis != nil || strings.Contains(ticket.Text, "Why it failed") {
		t.Fatalf("a passing send was diagnosed: %+v\n%s", got.Response, ticket.Text)
	}
}

// Before: the pane could not say how a response differed from the one before it.
func TestRequestService_ComparePrevious_should_list_what_changed_since_the_earlier_send(t *testing.T) {
	reqs, v, _, b := openLogin(t)
	_, none := reqs.ComparePrevious(v.Node)
	reqs.Send(v.Node, "")
	_, onlyOne := reqs.ComparePrevious(v.Node)
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusFailed, Seed: 8,
		Record: &engine.Record{Status: 404, Version: "1", RequestPath: "auth/login", Body: engine.Body{JSON: map[string]any{"ok": false}}}}}
	reqs.Send(v.Node, "")

	got, err := reqs.ComparePrevious(v.Node)

	if none == nil || onlyOne == nil || !strings.Contains(onlyOne.Error(), "no earlier response") {
		t.Errorf("before a second send: %v, %v", none, onlyOne)
	}
	if err != nil || got.Same || got.OldStatus != 200 || got.NewStatus != 404 || got.BodyMode != "json" || len(got.Body) != 1 || got.Body[0].Path != "$.ok" || got.Body[0].Old != "true" || got.Body[0].New != "false" {
		t.Fatalf("err %v diff %+v", err, got)
	}
}

// Before: only the send just before could be compared; a picked one could not.
func TestRequestService_CompareWith_should_compare_the_shown_response_with_a_picked_send(t *testing.T) {
	// Arrange
	reqs, v, pub, b := openLogin(t)
	reqs.Send(v.Node, "")
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusFailed, Seed: 8,
		Record: &engine.Record{Status: 404, Version: "1", RequestPath: "auth/login", Body: engine.Body{JSON: map[string]any{"ok": false}}}}}
	reqs.Send(v.Node, "")
	exchanges := pub.last["request"].(bridge.RequestView).Exchanges
	var first int
	for _, e := range exchanges {
		if !e.Current {
			first = e.ID
		}
	}

	// Act
	got, err := reqs.CompareWith(v.Node, first)
	_, self := reqs.CompareWith(v.Node, exchanges[0].ID)
	_, unknown := reqs.CompareWith(v.Node, 9999)

	// Assert
	if err != nil || got.OldStatus != 200 || got.NewStatus != 404 {
		t.Errorf("err %v diff %+v: the picked older send is the before", err, got)
	}
	if self == nil || unknown == nil {
		t.Errorf("comparing with itself or with an unknown send gave no error: %v, %v", self, unknown)
	}
}

// Before: the ignored fields were matched in the window's TypeScript; Go now leaves them out and says how many.
func TestRequestService_CompareIgnoring_should_leave_out_the_ignored_fields_and_count_them(t *testing.T) {
	reqs, v, pub, b := openLogin(t)
	reqs.Send(v.Node, "")
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusFailed, Seed: 8,
		Record: &engine.Record{Status: 404, Version: "1", RequestPath: "auth/login", Body: engine.Body{JSON: map[string]any{"ok": false}}}}}
	reqs.Send(v.Node, "")
	var first int
	for _, e := range pub.last["request"].(bridge.RequestView).Exchanges {
		if !e.Current {
			first = e.ID
		}
	}
	all, _ := reqs.CompareWith(v.Node, first)
	var patterns []string
	for _, c := range all.Body {
		patterns = append(patterns, c.Path)
	}

	got, err := reqs.CompareIgnoring(v.Node, first, patterns)

	if err != nil || len(all.Body) == 0 || len(got.Body) != 0 || got.Ignored != len(all.Body) {
		t.Errorf("err %v: %d changes, then %+v", err, len(all.Body), got)
	}
}

// Before: a check being written could only be tried by sending again, which made another record for a POST.
func TestRequestService_EvalChecks_should_judge_checks_on_the_shown_response_without_sending(t *testing.T) {
	reqs, v, _, b := openLogin(t)
	reqs.Send(v.Node, "")
	sent := countCalls(b, "Send")

	got := reqs.EvalChecks(v.Node, []string{"status == 200", "response.body.ok == false", "vars.token != empty"})

	if len(got.Checks) != 3 || got.At == "" || got.Checks[0].Verdict != "passed" || got.Checks[1].Verdict != "failed" || got.Checks[2].Verdict != "unknown" {
		t.Fatalf("%+v", got)
	}
	if countCalls(b, "Send") != sent {
		t.Fatalf("a check was tried by sending: %v", b.CallLog())
	}
}

func TestRequestService_EvalChecks_Given_no_response_yet_Then_there_is_nothing_to_judge(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	got := reqs.EvalChecks(v.Node, []string{"status == 200"})

	if got.At != "" || got.Checks == nil || len(got.Checks) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestRequestService_URLSpans_and_Suggest_should_know_the_environment(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	spans := reqs.URLSpans(v.Node, "https://x.test/{{env.base_url}}/{{env.nope}}")
	got := reqs.Suggest(v.Node, "https://x.test/{{env.", len("https://x.test/{{env."))

	var parts []string
	for _, s := range spans {
		parts = append(parts, s.Part)
	}
	joined := strings.Join(parts, ",")
	if !strings.Contains(joined, "variable") || !strings.Contains(joined, "unknown-variable") {
		t.Fatalf("parts %v", parts)
	}
	if len(got.Items) == 0 || !strings.HasPrefix(got.Items[0].Insert, "env.") || got.From != len("https://x.test/{{") {
		t.Fatalf("suggestions %+v", got)
	}
}

func TestRequestService_TemplateSpans_should_colour_variables_and_not_read_text_as_a_url(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	// Before: header and query values had no template colour; URLSpans on them would have coloured "Bearer" as a scheme or host.
	spans := reqs.TemplateSpans(v.Node, "Bearer {{env.nope}}")

	var parts []string
	for _, s := range spans {
		parts = append(parts, s.Part)
	}
	if got := strings.Join(parts, ","); got != "text,unknown-variable" {
		t.Fatalf("parts %v, want text then unknown-variable", parts)
	}
}

func TestRequestService_Settings_should_list_what_a_version_may_set(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	reqs.AddSetting(v.Node, "timeout")
	got := reqs.Settings(v.Node)
	problems := reqs.SetSettings(v.Node, []bridge.SettingRowView{{Key: "timeout", Raw: "soon"}})
	schemas := reqs.Schemas(v.Node)

	if len(got.Rows) != 1 || got.Rows[0].Key != "timeout" || len(got.Available) == 0 {
		t.Fatalf("settings %+v", got)
	}
	if len(problems) != 1 {
		t.Fatalf("problems %v", problems)
	}
	if schemas == nil {
		t.Fatal("schemas must be a list")
	}
}

func TestRequestService_ShowExchange_should_show_an_earlier_send_until_ShowLatest(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)
	reqs.Send(v.Node, "")
	reqs.ShowExchange(v.Node, 1)
	shown := pub.last["request"].(bridge.RequestView)
	reqs.ShowLatest(v.Node)
	latest := pub.last["request"].(bridge.RequestView)

	if !shown.ShowingHistory || !strings.HasPrefix(shown.Response.Title, "History · ") || latest.ShowingHistory {
		t.Fatalf("shown %+v, latest %+v", shown.ShowingHistory, latest.ShowingHistory)
	}
}

// Before: the response pane could only step back to "an earlier response" through the footer's history; the request
// itself listed nothing, so there was nothing to pick from beside its response.
func TestRequestService_Exchanges_should_list_this_requests_sends_newest_first_and_mark_the_one_shown(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)
	reqs.Send(v.Node, "")
	reqs.Send(v.Node, "")

	latest := pub.last["request"].(bridge.RequestView).Exchanges
	reqs.ShowExchange(v.Node, latest[1].ID)
	older := pub.last["request"].(bridge.RequestView).Exchanges

	if len(latest) != 2 || !latest[0].Current || latest[1].Current || latest[0].ID <= latest[1].ID {
		t.Fatalf("latest %+v", latest)
	}
	if older[0].Current || !older[1].Current {
		t.Fatalf("after picking the older one: %+v", older)
	}
}

func TestRequestService_SaveTo_should_move_the_request_and_ask_to_open_it(t *testing.T) {
	other := model.Collection{Root: "/d", Manifest: model.Manifest{Meta: model.Meta{ID: "C2", Name: "Other"}, File: "/d/flowi.yaml"}}
	pub := &published{}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection(), other}}, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	reqs := app.Requests()
	if _, err := reqs.Open("r:C1:R1"); err != nil {
		t.Fatal(err)
	}

	reqs.SaveTo("r:C1:R1", "c:C2", "kept/login")

	// Moved to another collection, it is another row: that one opens and this tab closes.
	if pub.last["open"] != "r:C2:R1" || pub.last["close"] != "r:C1:R1" {
		t.Fatalf("open %v, close %v", pub.last["open"], pub.last["close"])
	}
}

func TestRequestService_SetMethod_Given_a_WebDAV_method_Then_its_headers_and_example_body_are_filled_in(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)

	if err := reqs.SetMethod(v.Node, "propfind"); err != nil {
		t.Fatal(err)
	}

	got := pub.last["request"].(bridge.RequestView)
	depth := ""
	for _, h := range got.Current.Headers {
		if h.Key == "Depth" {
			depth = h.Value
		}
	}
	if got.Current.Method != "PROPFIND" || depth != "1" || !strings.Contains(got.Current.Body.Text, "<D:propfind") || got.BodyFormat != "xml" {
		t.Fatalf("method %q headers %+v format %q", got.Current.Method, got.Current.Headers, got.BodyFormat)
	}
}

func TestRequestService_SaveAsNew_should_copy_to_the_chosen_place_and_open_it_leaving_the_original(t *testing.T) {
	reqs, v, pub, b := openLogin(t)

	reqs.SaveAsNew(v.Node, "c:C1/requests/auth", "login-two")

	opened, _ := pub.last["open"].(string)
	if opened == "" || opened == v.Node || !b.Called("DuplicateRequestTo C1 auth/login-two") || pub.last["close"] != nil {
		t.Fatalf("open %q close %v calls %v", opened, pub.last["close"], b.CallLog())
	}
}

func TestRequestService_SaveAsNew_Given_a_row_that_is_not_a_place_Then_a_notice_and_no_copy(t *testing.T) {
	reqs, v, pub, b := openLogin(t)

	reqs.SaveAsNew(v.Node, v.Node, "x")

	notice, _ := pub.last["notice"].(bridge.Notice)
	if notice.Level != "error" || b.Called("DuplicateRequestTo C1 x") {
		t.Fatalf("notice %+v calls %v", notice, b.CallLog())
	}
}

func TestRequestService_PlaceOf_should_name_the_folder_the_request_is_in(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	got := reqs.PlaceOf(v.Node)

	if got != "c:C1/requests/auth" {
		t.Fatalf("got %q", got)
	}
}

func TestRequestService_SuggestCopyName_should_add_copy_to_the_name(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	got := reqs.SuggestCopyName(v.Node)

	if got != "login-copy" {
		t.Fatalf("got %q", got)
	}
}

func TestRequestService_view_should_name_the_verb_the_tab_and_pickers_colour(t *testing.T) {
	_, v, _, _ := openLogin(t)

	if v.Verb != "POST" {
		t.Fatalf("verb %q", v.Verb)
	}
}

func TestRequestService_DeleteVersion_should_refuse_the_only_version(t *testing.T) {
	reqs, v, _, b := openLogin(t)

	needsConfirm, err := reqs.DeleteVersion(v.Node, false)

	if err == nil || needsConfirm || len(b.Saved) != 0 {
		t.Fatalf("needs confirm %v, err %v, saved %d", needsConfirm, err, len(b.Saved))
	}
}

func TestRequestService_stored_responses_should_be_listed_shown_pinned_and_deleted(t *testing.T) {
	c := vmtest.SampleCollection()
	rec := engine.Record{Status: 201, Version: "1"}
	b := &vmtest.Backend{Cols: []model.Collection{c}, SavedRecord: &rec, Stored: []flowi.StoredResponse{
		{Kind: flowi.StoredExample, Name: "ok", Status: 200},
		{Kind: flowi.StoredSaved, Version: "1", Name: "201", Status: 201},
		{Kind: flowi.StoredSaved, Version: "1", Name: "last", Status: 201},
	}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	v, err := app.Requests().Open(req.ID)
	if err != nil {
		t.Fatal(err)
	}
	svc := app.Requests()

	listed := svc.StoredResponses(v.Node)
	shown := svc.ShowStored(v.Node, "1", "201")
	title := ""
	if rv, err := svc.Open(v.Node); err == nil && rv.Response != nil {
		title = rv.Response.Title
	}
	problem := svc.DeleteStored(v.Node, "saved", "1", "last")
	after := svc.StoredResponses(v.Node)

	if len(listed) != 3 || listed[0].Kind != "example" || len(after) != 2 || problem != "" || shown != "" {
		t.Fatalf("listed %+v, after %+v, problem %q shown %q", listed, after, problem, shown)
	}
	if !strings.Contains(title, "Saved 201") {
		t.Fatalf("the response pane shows %q", title)
	}
}

func TestRequestService_SetVersionDetails_should_give_the_selected_version_a_name_and_a_description(t *testing.T) {
	c := vmtest.SampleCollection()
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	v, err := app.Requests().Open(req.ID)
	if err != nil {
		t.Fatal(err)
	}

	app.Requests().SetVersionDetails(v.Node, "  Before the tax change ", "Prices without VAT.")
	got, _ := app.Requests().Open(v.Node)

	if got.Current.Name != "Before the tax change" || got.Current.Docs != "Prices without VAT." || got.VersionNames[0] != "Before the tax change" || len(got.VersionNames) != len(got.Versions) {
		t.Fatalf("version %+v, names %v", got.Current, got.VersionNames)
	}
}

func TestRequestService_Missing_should_list_undefined_variables_once_each(t *testing.T) {
	usePassword := func(v *model.RequestVersion) { v.Body.JSON = `{"pw":"{{secret.password}}"}` }
	tests := []struct {
		name    string
		env     string
		secrets []flowi.SecretInfo // the vault's answer
		edit    func(v *model.RequestVersion)
		want    []bridge.MissingVar
	}{
		{name: "all_defined", env: "staging", edit: func(*model.RequestVersion) {}, want: []bridge.MissingVar{}},
		{
			name: "declared_secret_without_a_value_is_missing", env: "staging", edit: usePassword,
			want: []bridge.MissingVar{{Expr: "secret.password", Name: "password", Secret: true}},
		},
		{
			name: "stored_secret_is_defined", env: "staging", edit: usePassword,
			secrets: []flowi.SecretInfo{{Environment: "staging", Name: "password", Set: true}}, want: []bridge.MissingVar{},
		},
		{
			name: "overridden_secret_is_defined", env: "staging", edit: usePassword,
			secrets: []flowi.SecretInfo{{Environment: "staging", Name: "password", Override: true}}, want: []bridge.MissingVar{},
		},
		{
			name: "env_and_secret_missing_in_empty_environment", env: "local",
			edit: func(v *model.RequestVersion) {
				v.Body.JSON = `{"pw":"{{secret.password}}","again":"{{env.base_url}}"}`
			},
			want: []bridge.MissingVar{{Expr: "env.base_url", Name: "base_url"}, {Expr: "secret.password", Name: "password", Secret: true}},
		},
		{
			name: "own_variables_and_generators_count_as_defined", env: "staging",
			edit: func(v *model.RequestVersion) {
				v.Variables = []model.KeyValue{{Key: "email", Value: "a@b.c"}}
				v.Headers = []model.KeyValue{{Key: "X-Mail", Value: "{{var.email}} {{email}} {{$uuid-v4}} {{token}} {{$nope}}"}}
			},
			want: []bridge.MissingVar{{Expr: "token", Name: "token"}, {Expr: "$nope"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reqs, v, _, app, b := openLoginWith(t)
			b.SecretList = tt.secrets
			app.Workspace().SelectEnvironment(tt.env)
			next := v.Current
			tt.edit(&next)
			reqs.Edit(v.Node, next)

			got := reqs.Missing(v.Node)

			if got.Environment != tt.env || !slices.Equal(got.Vars, tt.want) {
				t.Fatalf("got %+v, want %+v in %q", got, tt.want, tt.env)
			}
		})
	}
}

func TestRequestService_ExpressionNames_should_offer_the_body_fields_the_request_is_known_to_return(t *testing.T) {
	reqs, v, _, b := openLogin(t)
	b.FieldList = []flowi.Completion{{Text: "body.data.id", Detail: "from schema"}}

	got := reqs.ExpressionNames(v.Node)

	found := false
	for _, it := range got {
		found = found || (it.Insert == "body.data.id" && it.Detail == "from schema")
	}
	if !found {
		t.Errorf("body.data.id is not offered: %v", got)
	}
}

func TestRequestService_SaveBody_should_write_the_response_body_where_the_dialog_says_and_do_nothing_on_cancel(t *testing.T) {
	reqs, v, _, app, _ := openLoginWith(t)
	reqs.Send(v.Node, "")
	target := filepath.Join(t.TempDir(), "out.json")
	var offered string
	answer := target
	app.SetPickers(bridge.Pickers{Save: func(_, name string) (string, error) { offered = name; return answer, nil }})

	saved, err := reqs.SaveBody(v.Node)
	answer = ""
	cancelled, cancelErr := reqs.SaveBody(v.Node)

	data, readErr := os.ReadFile(target)
	if err != nil || saved != target || readErr != nil || !strings.Contains(string(data), `"ok": true`) {
		t.Fatalf("saved %q err %v, file %q (%v)", saved, err, data, readErr)
	}
	if offered == "" || cancelled != "" || cancelErr != nil {
		t.Fatalf("offered %q, cancelled %q err %v", offered, cancelled, cancelErr)
	}
}

func TestRequestService_SetOutcomes_should_keep_the_list_as_written_and_an_empty_one_means_the_defaults(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)
	rows := []model.Outcome{{Name: "success"}, {Name: "failure", Disabled: true}, {Name: "not-found", When: "response.status == 404"}}

	reqs.SetOutcomes(v.Node, rows)
	written := pub.last["request"].(bridge.RequestView).Current.Outcomes
	reqs.SetOutcomes(v.Node, []model.Outcome{})
	reset := pub.last["request"].(bridge.RequestView).Current.Outcomes

	if len(written) != 3 || !written[1].Disabled || written[2].Name != "not-found" {
		t.Errorf("written %+v", written)
	}
	if len(reset) != 0 {
		t.Errorf("an empty list is the defaults, got %#v", reset)
	}
}

// The response judged the checks the request had when it was sent. One added or edited afterwards has not been
// checked, so the window must not show it as passed.
func TestRequestService_Send_should_say_which_checks_the_response_judged(t *testing.T) {
	reqs, v, _, _ := openLogin(t)
	reqs.SetAssert(v.Node, []string{"status == 200"})

	reqs.Send(v.Node, "")
	reqs.SetAssert(v.Node, []string{"status == 200", "body.ok == true"})
	got, _ := reqs.Open(v.Node) // an update does not repeat a response the window was sent

	if got.Response == nil || len(got.Response.Checks) != 1 || got.Response.Checks[0] != "status == 200" {
		t.Fatalf("checks judged %+v", got.Response)
	}
}

// Before: the window had no way to say what status a request expects, so a negative test needed its hook edited.
func TestRequestService_SetExpect_should_save_a_status_and_refuse_text_that_is_not_one(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)

	bad := reqs.SetExpect(v.Node, "unauthorized")
	afterBad := pub.last["request"]
	ok := reqs.SetExpect(v.Node, " 4xx ")
	got := pub.last["request"].(bridge.RequestView)

	if bad == "" || ok != "" {
		t.Fatalf("bad %q, ok %q", bad, ok)
	}
	if got.Current.Expect != "4xx" {
		t.Fatalf("expect %q (after the refused text: %v)", got.Current.Expect, afterBad != nil)
	}
	reqs.SetExpect(v.Node, "")
	if again := pub.last["request"].(bridge.RequestView); again.Current.Expect != "" {
		t.Fatalf("not cleared: %q", again.Current.Expect)
	}
}

// Before: the Extract tab never said whether a path matched; the user found out in a later step. The response says
// what each extraction the send tried took, and an extraction added afterwards is not yet listed.
func TestRequestService_Send_should_say_what_each_extraction_took_or_that_it_matched_nothing(t *testing.T) {
	reqs, v, _, b := openLogin(t)
	b.NextSend.Result.Record.Outputs = map[string]any{"token": "abc"}
	reqs.SetExtract(v.Node, []model.Extraction{{Name: "token", From: "body", Path: "$.token"}, {Name: "id", From: "body", Path: "$.id"}})

	reqs.Send(v.Node, "")
	reqs.SetExtract(v.Node, []model.Extraction{{Name: "token", From: "body", Path: "$.token"}, {Name: "id", From: "body", Path: "$.id"}, {Name: "later", From: "status"}})
	got, _ := reqs.Open(v.Node) // an update does not repeat a response the window was sent

	want := []bridge.ExtractedView{{Name: "token", Value: "abc", Found: true}, {Name: "id"}}
	if got.Response == nil || !slices.Equal(got.Response.Extracted, want) {
		t.Fatalf("extracted %+v", got.Response)
	}
}

func TestRequestService_Send_Given_other_kinds_of_response_Then_the_view_says_the_kind_and_carries_what_the_viewer_draws(t *testing.T) {
	png := base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n"))
	tests := []struct {
		name string
		body engine.Body
		kind string
		has  func(bridge.ResponseView) bool
	}{
		{"a picture", engine.Body{Base64: png, ContentType: "image/png", Size: 6}, "image", func(r bridge.ResponseView) bool { return r.BodyImage == "data:image/png;base64,"+png }},
		{"a page", engine.Body{Text: "<h1>Hi</h1>", ContentType: "text/html; charset=utf-8", Size: 11}, "html", func(r bridge.ResponseView) bool { return r.BodyHTML == "<h1>Hi</h1>" }},
		{"a pdf", engine.Body{Base64: png, ContentType: "application/pdf", Size: 6}, "pdf", func(r bridge.ResponseView) bool { return r.BodyHex != "" && r.BodyImage == "" }},
		{"binary", engine.Body{Base64: png, ContentType: "application/octet-stream", Size: 6}, "binary", func(r bridge.ResponseView) bool { return strings.HasPrefix(r.BodyHex, "00000000  89 50 4e 47") }},
		{"plain text", engine.Body{Text: "hi", ContentType: "text/plain", Size: 2}, "text", func(r bridge.ResponseView) bool { return r.BodyHex == "" && r.BodyHTML == "" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			reqs, v, pub, b := openLogin(t)
			b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusPassed, Record: &engine.Record{Status: 200, Body: tt.body}}}

			// Act
			reqs.Send(v.Node, "")
			got := pub.last["request"].(bridge.RequestView).Response

			// Assert
			// Before: the view had no kind or content type for the body, so all of these were drawn as text.
			if got.BodyKind != tt.kind || got.ContentType != tt.body.ContentType || !tt.has(*got) {
				t.Fatalf("kind %q type %q response %+v", got.BodyKind, got.ContentType, got)
			}
		})
	}
}

func TestRequestService_ExampleTaken_Given_a_name_that_is_taken_When_asked_Then_the_screen_is_told(t *testing.T) {
	// Before: pinning replaced an example of the same name without a word.
	reqs, v, _, b := openLogin(t)
	reqs.Send(v.Node, "")
	b.TakenExamples = map[string]bool{"success": true}

	taken, err := reqs.ExampleTaken(v.Node, "", "", "success")
	free, errFree := reqs.ExampleTaken(v.Node, "", "", "other")

	if err != nil || errFree != nil {
		t.Fatalf("errors %v %v", err, errFree)
	}
	if !taken || free {
		t.Fatalf("taken %t, free %t", taken, free)
	}
}

func TestRequestService_ExampleTaken_Given_nothing_sent_When_asked_Then_it_says_to_send_first(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	_, err := reqs.ExampleTaken(v.Node, "", "", "x")

	if err == nil {
		t.Fatal("no error for a request that was never sent")
	}
}

// Before: a chip showed only whether its name was defined; the value and the place to set it were in another screen.
func TestRequestService_VariableHint_should_give_the_value_and_for_an_unset_name_the_row_a_click_adds(t *testing.T) {
	reqs, _, _, _ := openLogin(t)

	known := reqs.VariableHint("env.base_url")
	unset := reqs.VariableHint("env.nope")
	secret := reqs.VariableHint("secret.nope")
	generator := reqs.VariableHint("$nope")

	if !known.Known || !strings.HasPrefix(known.Text, "base_url → ") || known.Name != "" {
		t.Errorf("known %+v", known)
	}
	if unset.Known || unset.Name != "nope" || unset.Secret || unset.Environment == "" {
		t.Errorf("unset %+v", unset)
	}
	if secret.Known || secret.Name != "nope" || !secret.Secret {
		t.Errorf("secret %+v", secret)
	}
	if generator.Known || generator.Name != "" || generator.Environment != "" {
		t.Errorf("generator %+v", generator)
	}
}

// Before: the window inferred a passing check from the absence of an error note; the engine now says each result.
func TestRequestService_should_carry_what_the_send_said_about_each_check(t *testing.T) {
	reqs, v, pub, b := openLogin(t)
	b.Mu.Lock()
	b.NextSend.Result.Checks = []engine.CheckEval{{Line: "status == 200", Verdict: engine.CheckPassed}, {Line: "status == 201", Verdict: engine.CheckFailed, Note: "status = 200"}}
	b.Mu.Unlock()

	reqs.Send(v.Node, "")

	got := pub.last["request"].(bridge.RequestView).Response.CheckResults
	if len(got) != 2 || got[0].Verdict != "passed" || got[1].Verdict != "failed" || got[1].Note != "status = 200" {
		t.Fatalf("%+v", got)
	}
}

func TestRequestService_SetBodyText_Given_a_typed_body_Then_its_echo_leaves_the_text_out_and_later_views_carry_it(t *testing.T) {
	// Before: every keystroke came back with the whole body, 3 to 4 MB of JSON for a 1 MB body.
	reqs, v, pub, _ := openLogin(t)
	reqs.SetBodyKind(v.Node, "text")
	big := `{"k":"` + strings.Repeat("x", 1<<20) + `"}`

	reqs.SetBodyText(v.Node, big)
	echo := pub.last["request"].(bridge.RequestView)
	reqs.SelectVersion(v.Node, echo.Selected) // any later change: a view that is not the echo of a keystroke
	later := pub.last["request"].(bridge.RequestView)

	echoJSON, _ := json.Marshal(echo)
	laterJSON, _ := json.Marshal(later)
	t.Logf("echo of a keystroke in a 1 MB body: %d bytes; the next view, with the body: %d bytes", len(echoJSON), len(laterJSON))
	if echo.BodyKept != "json" || echo.Current.Body.JSON != "" || len(echoJSON) > 100<<10 {
		t.Fatalf("echo keeps %q, body %d bytes, view %d bytes", echo.BodyKept, len(echo.Current.Body.JSON), len(echoJSON))
	}
	if later.BodyKept != "" || later.Current.Body.JSON != big || !later.Dirty {
		t.Fatalf("later view keeps %q, body %d bytes, dirty %v", later.BodyKept, len(later.Current.Body.JSON), later.Dirty)
	}
}

func TestRequestService_SetBodyText_Given_a_typed_body_When_the_edit_is_discarded_Then_the_view_carries_the_saved_body(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)
	saved := v.Current.Body.JSON
	reqs.SetBodyKind(v.Node, "text")
	reqs.SetBodyText(v.Node, `{"typed":true}`)

	reqs.DiscardEdit(v.Node)
	got := pub.last["request"].(bridge.RequestView)

	if got.BodyKept != "" || got.Current.Body.JSON != saved || got.Dirty {
		t.Fatalf("keeps %q, body %q (saved %q), dirty %v", got.BodyKept, got.Current.Body.JSON, saved, got.Dirty)
	}
}

// Before: saving a request that did what one of the collection's does made a second request, and nothing asked.
func TestRequestService_SaveDuplicate_Given_a_request_the_collection_has_Then_the_dialog_is_told_and_SaveMerged_adds_it_and_opens_that_one(t *testing.T) {
	other := model.Collection{Root: "/d", Manifest: model.Manifest{Meta: model.Meta{ID: "C2", Name: "Other"}, File: "/d/flowi.yaml"}}
	pub := &published{}
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection(), other}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	reqs := app.Requests()
	if _, err := reqs.Open("r:C1:R1"); err != nil {
		t.Fatal(err)
	}

	if got := reqs.SaveDuplicate("r:C1:R1", "c:C2", "kept/login"); got.Found {
		t.Fatalf("nothing is there yet: %+v", got)
	}
	b.DuplicateFound = flowi.Duplicate{Base: "auth/login", BaseName: "Login", Proposed: "scenario", Why: "user: ann → bob"}
	b.DuplicateID = "R9"
	b.ChangeLines = []string{"body is replaced"}
	got := reqs.SaveDuplicate("r:C1:R1", "c:C2", "kept/login")

	if !got.Found || got.Request != "Login" || got.Proposed != "scenario" || got.Why != "user: ann → bob" || len(got.Lines) != 1 {
		t.Fatalf("dialog = %+v", got)
	}
	reqs.SaveMerged("r:C1:R1", "c:C2", "kept/login", "version")
	if len(b.AppliedSaves) != 1 || b.AppliedSaves[0].Action != "version" || b.AppliedSaves[0].Base != "auth/login" {
		t.Fatalf("applied %+v", b.AppliedSaves)
	}
	if pub.last["open"] != "r:C2:R9" || pub.last["close"] != "r:C1:R1" {
		t.Errorf("open %v, close %v: the request it went into opens in place of this tab", pub.last["open"], pub.last["close"])
	}
	reqs.SaveMerged("r:C1:R1", "c:C2", "kept/login", "nonsense")
	if len(b.AppliedSaves) != 1 {
		t.Error("an action that is not one does nothing")
	}
}

func TestRequestService_ResponseType_should_declare_the_type_of_the_body_shown(t *testing.T) {
	// Before: types for a response were written by hand from the body.
	reqs, v, _, _, _ := openLoginWith(t)
	_, unsent := reqs.ResponseType(v.Node, "go")
	reqs.Send(v.Node, "")

	got, err := reqs.ResponseType(v.Node, "typescript")

	if unsent == nil {
		t.Error("want an error before anything was sent")
	}
	if err != nil || !strings.Contains(got, "export interface Login {") || !strings.Contains(got, "ok: boolean") {
		t.Fatalf("err %v, got:\n%s", err, got)
	}
}
