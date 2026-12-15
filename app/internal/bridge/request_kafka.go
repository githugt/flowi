// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import "github.com/githugt/flowi/app/internal/vm"

// KafkaSchemaForm is the Schema Registry form of a Kafka request for a value format ("none", "avro", "protobuf" or
// "json"): the fields that apply and where an empty registry address comes from.
func (s *RequestService) KafkaSchemaForm(format string) vm.KafkaSchemaForm {
	// The setting is read through the library: not on the UI goroutine.
	return vm.PlanKafkaSchemaForm(format, vm.KafkaRegistryDefault(s.app.backend))
}
