// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/app/internal/vm"
)

// Before: value.format and its siblings were rows of the generic option table; nothing said which applied.
func TestKafkaSchemaFields_Given_a_format_When_listed_Then_only_the_relevant_fields_come_back(t *testing.T) {
	cases := map[string]int{"none": 0, "": 0, "avro": 5, "json": 5, "protobuf": 6}
	for format, want := range cases {
		if got := len(vm.KafkaSchemaFields(format)); got != want {
			t.Errorf("%q: %d fields, want %d", format, got, want)
		}
	}
}

func TestKafkaSchemaFields_Given_protobuf_When_listed_Then_the_message_is_there_and_only_the_password_is_secret(t *testing.T) {
	var message bool
	for _, f := range vm.KafkaSchemaFields("protobuf") {
		message = message || f.Key == "value.message"
		if f.Secret != (f.Key == "registry.password") {
			t.Errorf("%s secret = %v", f.Key, f.Secret)
		}
	}
	if !message {
		t.Fatal("no value.message")
	}
}

func TestPlanKafkaSchemaForm_Given_the_personal_registry_When_planned_Then_the_note_says_where_it_is_defined(t *testing.T) {
	set := vm.PlanKafkaSchemaForm("avro", "http://r:8081")
	unset := vm.PlanKafkaSchemaForm("avro", "")
	none := vm.PlanKafkaSchemaForm("none", "")

	if !strings.Contains(set.RegistryNote, "personal settings") || !strings.Contains(unset.RegistryNote, "kafka.registry_url") || none.RegistryNote != "" {
		t.Fatalf("notes = %q / %q / %q", set.RegistryNote, unset.RegistryNote, none.RegistryNote)
	}
}
