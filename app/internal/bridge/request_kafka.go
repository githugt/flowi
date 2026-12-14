// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import "github.com/githugt/flowi/app/internal/vm"

// KafkaSchemaForm is the Schema Registry form of a Kafka request for a value format ("none", "avro", "protobuf" or
// "json"): the fields that apply and where an empty registry address comes from.
func (s *RequestService) KafkaSchemaForm(format string) vm.KafkaSchemaForm {
	var def string
	s.app.actor.Do(func() { def = vm.KafkaRegistryDefault(s.app.backend) })
	return vm.PlanKafkaSchemaForm(format, def)
}
