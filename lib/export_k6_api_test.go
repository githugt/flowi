// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"strings"
	"testing"
)

func TestExportK6_should_write_the_demo_flow_with_its_requests_and_carry_the_token(t *testing.T) {
	w := demoWorkspace(t)
	target, err := w.Flows().Find("user-creation", "")
	if err != nil {
		t.Fatal(err)
	}

	got, err := w.Exports().K6(target)

	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`import http from "k6/http"`, "export default function", "${__ENV.SECRET_password}", "nodes.login.token"} {
		if !strings.Contains(got.Script, want) {
			t.Errorf("script lacks %q:\n%s", want, got.Script)
		}
	}
	if strings.Contains(got.Script, "demo") && strings.Contains(got.Script, `"demo"`) {
		t.Error("the secret's value is in the script")
	}
}

func TestExportK6Requests_should_send_a_folder_in_path_order_and_refuse_an_empty_one(t *testing.T) {
	w := demoWorkspace(t)
	col := w.Collections().List()[0].Manifest.ID

	got, err := w.Exports().K6Requests(col, "auth")
	_, missing := w.Exports().K6Requests(col, "nothing-here")

	if err != nil {
		t.Fatal(err)
	}
	if i, j := strings.Index(got.Script, "auth/login"), strings.Index(got.Script, "auth/verify"); i < 0 || j < i {
		t.Errorf("order wrong: login at %d, verify at %d", i, j)
	}
	if !strings.Contains(got.Script, "Bearer ${nodes.auth_login.token}") {
		t.Errorf("the extracted token is not carried to verify:\n%s", got.Script)
	}
	if missing == nil {
		t.Error("a folder without requests was exported")
	}
}
