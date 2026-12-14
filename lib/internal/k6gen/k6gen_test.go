// SPDX-License-Identifier: Apache-2.0

package k6gen

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

var update = flag.Bool("update", false, "rewrite golden files") //nolint:gochecknoglobals // the standard golden-file flag; flags must be package-level to register before the test runs

func fixture() model.Collection {
	return model.Collection{Requests: []model.Request{
		{Meta: model.Meta{ID: "R1"}, Path: "auth/login", Default: "1", Versions: []model.RequestVersion{{
			Label: "1", Method: "POST", URL: "{{env.base_url}}/v1/login",
			Headers: []model.KeyValue{{Key: "Accept", Value: "application/json"}},
			Body:    model.Body{JSON: `{"email": "{{email}}", "password": "{{secret.password}}"}`},
			Extract: []model.Extraction{
				{Name: "token", From: "body", Path: "$.data.token"},
				{Name: "session", From: "header", Header: "x-session"},
				{Name: "first", From: "body", Path: "$.items[*].id"},
			},
			Assert: []string{"status == 200"},
		}}},
		{Meta: model.Meta{ID: "R2"}, Path: "orders/get", Versions: []model.RequestVersion{{
			Label: "1", Method: "GET", URL: "{{env.base_url}}/orders/{{order_id}}",
			Query:   []model.KeyValue{{Key: "expand", Value: "items"}, {Key: "off", Value: "x", Disabled: true}},
			Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer {{token}}"}, {Key: "X-Now", Value: "{{ now() }}"}},
			Expect:  "200, 4xx",
		}}},
		{Meta: model.Meta{ID: "R3"}, Path: "admin/ping", Versions: []model.RequestVersion{{
			Label: "1", Method: "PUT", URL: "{{env.base_url}}/ping",
			Auth:   &model.Auth{Type: model.AuthBasic, Params: []model.KeyValue{{Key: "username", Value: "{{env.user}}"}, {Key: "password", Value: "{{secret.pw}}"}}},
			Body:   model.Body{Form: []model.KeyValue{{Key: "a", Value: "1"}}},
			Assert: []string{"status < 300", "response.body.ok == true"},
		}}},
		{Meta: model.Meta{ID: "R4"}, Path: "chat/ws", Versions: []model.RequestVersion{{Label: "1", Async: &model.Async{Protocol: "ws", Server: "ws://x"}}}},
	}}
}

func req(id, path string, with ...model.KeyValue) model.Node {
	return model.Node{ID: id, Type: "request", Request: &model.RequestCall{Request: model.Ref{Path: path}, With: with}}
}

func flowFixture() model.Flow {
	return model.Flow{
		Meta:   model.Meta{Name: "checkout"},
		Inputs: []model.Input{{Name: "email", Default: "ada@example.com"}},
		Nodes: []model.Node{
			req("login", "auth/login"),
			{ID: "pause", Type: "delay", Params: []model.Field{{Key: "duration", Value: "1500ms"}}},
			{ID: "remember", Type: "set", Values: []model.SetValue{{Name: "order", Value: "{{nodes.login.token}}"}}},
			req("get-order", "orders/get", model.KeyValue{Key: "order_id", Value: "{{vars.order}}"}, model.KeyValue{Key: "token", Value: "{{nodes.login.token}}"}),
			{ID: "ok", Type: "assert", Params: []model.Field{{Key: "check", Value: "nodes.login.status == 200"}}},
			{ID: "say", Type: "log", Params: []model.Field{{Key: "value", Value: "token={{nodes.login.token}}"}}},
			{ID: "later", Type: "fetch", Params: []model.Field{{Key: "url", Value: "http://x"}}},
			{ID: "n", Type: "note", Params: []model.Field{{Key: "text", Value: "check\nthe totals"}}},
			req("ping", "admin/ping"),
			req("chat", "chat/ws"),
			{ID: "cond", Type: "request", When: "x", Request: &model.RequestCall{Request: model.Ref{Path: "auth/login"}}},
		},
	}
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	file := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(got), 0o644); err != nil { //nolint:gosec // a golden file
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		t.Errorf("%s differs (run with -update and read the diff):\n%s", name, got)
	}
}

func TestGenerate_Given_a_flow_Then_the_script_matches_the_golden_file(t *testing.T) {
	f := flowFixture()

	res := Generate(Source{Title: "the flow checkout", Collection: fixture(), Flow: &f})

	golden(t, "flow.js", res.Script)
	if got := strings.Join(res.EnvVars, ","); got != "SECRET_password,SECRET_pw,base_url,email,user" {
		t.Errorf("env vars %s", got)
	}
	for _, want := range []string{"step later", "type fetch", "chat/ws", "response.body.ok", "{{now()}}", "step cond is not exported", "$.items[*].id", "first"} {
		if !strings.Contains(strings.Join(res.Unsupported, "\n"), want) {
			t.Errorf("unsupported lists no %q:\n%s", want, strings.Join(res.Unsupported, "\n"))
		}
	}
}

func TestGenerate_Given_a_folder_of_requests_Then_extracted_values_are_carried_to_the_next(t *testing.T) {
	c := fixture()

	res := Generate(Source{Title: "the folder auth", Collection: c, Requests: c.Requests[:2]})

	golden(t, "folder.js", res.Script)
	if !strings.Contains(res.Script, "Bearer ${nodes.auth_login?.token}") && !strings.Contains(res.Script, "Bearer ${nodes.auth_login.token}") {
		t.Errorf("the token the first request extracted is not carried:\n%s", res.Script)
	}
}

func TestGenerate_should_never_write_a_secret_value_or_leave_a_template_unescaped(t *testing.T) {
	c := model.Collection{Requests: []model.Request{{Path: "x", Versions: []model.RequestVersion{{
		Label: "1", Method: "POST", URL: "http://h/`${evil}`{{env.x}}", Body: model.Body{Text: `a\b ${x} {{secret.k}}`},
	}}}}}

	res := Generate(Source{Title: "t", Collection: c, Requests: c.Requests})

	if !strings.Contains(res.Script, "\\`\\${evil}\\`${__ENV.x}") {
		t.Errorf("a ${ in a template stayed live:\n%s", res.Script)
	}
	if !strings.Contains(res.Script, `a\\b \${x} ${__ENV.SECRET_k}`) {
		t.Errorf("body not escaped as expected:\n%s", res.Script)
	}
}

func TestJSONPath_should_follow_names_and_indexes_and_refuse_the_rest(t *testing.T) {
	cases := map[string]struct {
		out string
		ok  bool
	}{
		"$.data.token":    {"?.data?.token", true},
		"$.items[0].id":   {"?.items?.[0]?.id", true},
		"$['x-y']":        {`?.["x-y"]`, true},
		"$.a-b":           {`?.["a-b"]`, true},
		"$":               {"", true},
		"$.items[*].id":   {"", false},
		"$..id":           {"", false},
		"$.items[?(@.a)]": {"", false},
		"data.token":      {"", false},
	}
	for in, want := range cases {
		got, ok := jsonPath(in)
		if got != want.out || ok != want.ok {
			t.Errorf("%s: got %q %v want %q %v", in, got, ok, want.out, want.ok)
		}
	}
}
