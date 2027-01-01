// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestSync_Given_a_collection_that_keeps_no_description_Then_it_says_so_and_exits_non_zero(t *testing.T) {
	e := newSendEnv(t)
	spec := filepath.Join(t.TempDir(), "pets.yaml")
	writeFile(t, spec, strings.Replace(petsSpec, "FIELD", "name", 1))

	code, out, errOut := e.run(context.Background(), "sync", spec, "--collection", "Tools")

	if code == 0 || out != "" || !strings.Contains(errOut, "the collection keeps no spec") {
		t.Errorf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}

func TestSync_Given_a_source_that_is_missing_or_not_a_description_Then_it_is_refused_and_nothing_is_written(t *testing.T) {
	e, _ := syncEnv(t)
	before := keptPets(t, e.dir)
	notSpec := filepath.Join(t.TempDir(), "notes.yaml")
	writeFile(t, notSpec, "just: some\nnotes: here\n")
	cases := []struct{ name, src, want string }{
		// Before: "no such file", which is how only Unix words it.
		{"a file that is not there", filepath.Join(t.TempDir(), "gone.yaml"), "gone.yaml"},
		{"a file that is not an OpenAPI description", notSpec, "not an OpenAPI 3 description"},
	}

	for _, c := range cases {
		code, out, errOut := e.run(context.Background(), "sync", c.src, "--collection", "Tools", "--apply")

		if code == 0 || strings.Contains(out, "Wrote") || !strings.Contains(errOut, c.want) {
			t.Errorf("%s: exit %d\nstdout: %s\nstderr: %s", c.name, code, out, errOut)
		}
	}
	if keptPets(t, e.dir) != before {
		t.Error("a refused sync changed the kept description")
	}
}

func TestSync_Given_an_address_with_a_password_that_cannot_be_fetched_Then_the_error_does_not_show_the_password(t *testing.T) {
	// Before: the error named the address as typed, so a password in it went to the terminal, logs and CI output.
	e, _ := syncEnv(t)

	code, out, errOut := e.run(context.Background(), "sync", "http://svc:pw-1234567@127.0.0.1:1/pets.yaml", "--collection", "Tools")

	if code == 0 || strings.Contains(out+errOut, "pw-1234567") || !strings.Contains(errOut, "127.0.0.1:1") {
		t.Errorf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}

func TestSync_Given_a_name_that_is_not_kept_Then_it_is_refused(t *testing.T) {
	e, newer := syncEnv(t)

	code, out, errOut := e.run(context.Background(), "sync", newer, "--collection", "Tools", "--spec", "nope")

	if code == 0 || out != "" || !strings.Contains(errOut, `no spec of that name: "nope"`) {
		t.Errorf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}
