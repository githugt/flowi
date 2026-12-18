// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"testing"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestSections_Given_WebSocketAndSSE_When_Listed_Then_AuthTabAndNoCredentials(t *testing.T) {
	// Before: the editor worked this out in the component.
	for _, p := range []string{"ws", "sse"} {
		got := vm.Sections(vm.EditorShape{Kind: vm.KindAsync, Protocol: p, Sends: true, SignIn: "auth"}).All

		if !contains(got, "Auth") || contains(got, "Credentials") {
			t.Fatalf("%s sections = %v", p, got)
		}
	}
}

func TestSections_Given_ProtocolWithCredentialBindings_When_Listed_Then_CredentialsTab(t *testing.T) {
	got := vm.Sections(vm.EditorShape{Kind: vm.KindAsync, Protocol: "mqtt", Sends: true, SignIn: "credentials"}).All

	if !contains(got, "Credentials") || contains(got, "Auth") {
		t.Fatalf("sections = %v", got)
	}
}

func TestSections_Given_SSEWithoutSendAndSNS_When_Listed_Then_MessageAndReceiveLeftOut(t *testing.T) {
	sse := vm.Sections(vm.EditorShape{Kind: vm.KindAsync, Protocol: "sse", SignIn: "auth"}).All
	sns := vm.Sections(vm.EditorShape{Kind: vm.KindAsync, Protocol: "sns"}).All

	if contains(sse, "Message") || contains(sns, "Receive") || contains(sns, "Auth") || contains(sns, "Credentials") {
		t.Fatalf("sse = %v, sns = %v", sse, sns)
	}
}

func TestSections_Given_Dataset_When_DriverTakesLoginInUrl_Then_ConnectionTab(t *testing.T) {
	pg := vm.Sections(vm.EditorShape{Kind: vm.KindDataset, Driver: "postgres"})
	lite := vm.Sections(vm.EditorShape{Kind: vm.KindDataset, Driver: "sqlite"})

	if !contains(pg.All, "Connection") || !contains(pg.Main, "Connection") || contains(lite.All, "Connection") || contains(lite.Main, "Connection") || contains(pg.All, "Credentials") {
		t.Fatalf("pg = %v, sqlite = %v", pg, lite)
	}
}

func TestSections_Given_HTTPAndGRPC_When_Listed_Then_TheirOwnTabs(t *testing.T) {
	http := vm.Sections(vm.EditorShape{Kind: vm.KindHTTP})
	grpc := vm.Sections(vm.EditorShape{Kind: vm.KindGRPC})

	if http.Main[0] != "Params" || http.Simple[1] != "Body" || !contains(http.All, "Cookies") || grpc.Main[0] != "Message" || !contains(grpc.All, "Proto") || contains(grpc.All, "Cookies") {
		t.Fatalf("http = %v, grpc = %v", http, grpc)
	}
}

func TestSections_Given_TraceChecks_When_Listed_Then_OnlyHTTPHasTheTraceTab(t *testing.T) {
	http := vm.Sections(vm.EditorShape{Kind: vm.KindHTTP}).All
	grpc := vm.Sections(vm.EditorShape{Kind: vm.KindGRPC}).All
	kafka := vm.Sections(vm.EditorShape{Kind: vm.KindAsync, Protocol: "kafka", Sends: true}).All

	if !contains(http, "Trace") || contains(grpc, "Trace") || contains(kafka, "Trace") {
		t.Fatalf("http = %v, grpc = %v, kafka = %v", http, grpc, kafka)
	}
}

func TestCheckHelp_Given_EachKind_When_Asked_Then_ContextAndExample(t *testing.T) {
	cases := map[string][2]string{
		vm.KindHTTP:    {"request.check", "status == 200"},
		vm.KindDataset: {"dataset.check", "row_count >= 1"},
		vm.KindAsync:   {"message.check", "received >= 1"},
		vm.KindGRPC:    {"message.check", "received >= 1"},
	}

	for kind, want := range cases {
		ctx, ex := vm.CheckHelp(kind)

		if ctx != want[0] || ex != want[1] {
			t.Errorf("%s: %q %q", kind, ctx, ex)
		}
	}
}

func TestSimpleBodyKind_Given_BodyKinds_When_Mapped_Then_RawTakesOtherFormats(t *testing.T) {
	cases := []struct{ kind, format, want string }{{"text", "json", "json"}, {"text", "xml", "raw"}, {"none", "json", ""}, {"form", "", "form"}, {"graphql", "", "graphql"}}

	for _, c := range cases {
		if got := vm.SimpleBodyKind(c.kind, c.format); got != c.want {
			t.Errorf("%v: got %q", c, got)
		}
	}
}

func TestSummariseHooks_Given_FailedHook_When_Summarised_Then_CountsAndBadTone(t *testing.T) {
	rows := []vm.HookRow{{"section", ""}, {"node", "passed"}, {"node", "failed"}, {"node", "idle"}, {"api", "passed"}, {"section", ""}, {"builtin", "passed"}}

	got := vm.SummariseHooks(rows)

	want := vm.HookSummary{Count: 3, Passed: 1, Failed: 1, Waiting: 1, Tone: "bad", BuiltInAt: 5}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSummariseHooks_Given_NoBuiltInAndStates_When_Summarised_Then_Tone(t *testing.T) {
	run := vm.SummariseHooks([]vm.HookRow{{"node", "passed"}, {"node", "running"}})
	ok := vm.SummariseHooks([]vm.HookRow{{"node", "passed"}})
	none := vm.SummariseHooks([]vm.HookRow{{"node", "idle"}})
	builtInOnly := vm.SummariseHooks([]vm.HookRow{{"section", ""}, {"builtin", "failed"}})

	if run.Tone != "run" || ok.Tone != "ok" || none.Tone != "" || run.BuiltInAt != -1 || builtInOnly.Tone != "" || builtInOnly.BuiltInAt != 0 {
		t.Fatalf("run %+v ok %+v none %+v built-in %+v", run, ok, none, builtInOnly)
	}
}

func TestMessagesTabAndPreviousAndHeaders_Given_Inputs_When_Asked_Then_Decided(t *testing.T) {
	parts := []vm.TablePart{{"table", "Headers", 3}, {"table", "Trailers", 2}, {"table", "Extracted", 9}, {"code", "Headers", 4}}

	if !vm.ShowsMessagesTab("async", 0) || !vm.ShowsMessagesTab("http", 1) || vm.ShowsMessagesTab("http", 0) {
		t.Error("messages tab")
	}
	if !vm.ShowsPreviousResponse(true, false) || vm.ShowsPreviousResponse(true, true) || vm.ShowsPreviousResponse(false, false) {
		t.Error("previous response")
	}
	if got := vm.HeaderCount(parts); got != 5 {
		t.Errorf("header count = %d", got)
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func TestSections_Given_EveryKind_When_Listed_Then_ExamplesAndHooksAreThere(t *testing.T) {
	for _, kind := range []string{vm.KindHTTP, vm.KindAsync, vm.KindGRPC, vm.KindDataset} {
		got := vm.Sections(vm.EditorShape{Kind: kind, Protocol: "kafka", Sends: true})

		if !contains(got.All, "Examples") || !contains(got.All, "Hooks") {
			t.Errorf("%s sections = %v", kind, got.All)
		}
	}
}
