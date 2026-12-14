// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import "slices"

// Binding names of a Kafka request that use a Schema Registry (lib/docs/kafka-schema-registry.md).
const (
	KafkaValueFormat    = "value.format"
	KafkaRegistryURL    = "registry.url"
	kafkaRegistrySetKey = "kafka.registry_url"
)

// KafkaChoice is one entry of the format select.
type KafkaChoice struct {
	ID    string `json:"id"` // "none", "avro", "protobuf" or "json"
	Label string `json:"label"`
}

// KafkaField is one field of the Schema Registry form, bound to the binding named Key.
type KafkaField struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Help        string `json:"help"`
	Placeholder string `json:"placeholder"`
	// Secret is a credential: shown as dots, written as {{secret.name}}.
	Secret bool `json:"secret"`
}

// KafkaSchemaForm is the Schema Registry part of a Kafka request's Binding tab for the chosen value format.
type KafkaSchemaForm struct {
	Formats []KafkaChoice `json:"formats"`
	// Fields are the fields that matter for the format; none for "none".
	Fields []KafkaField `json:"fields"`
	// RegistryNote says where the registry address comes from when the request leaves registry.url empty.
	RegistryNote string `json:"registryNote"`
}

// KafkaFormats are the value formats the select offers.
func KafkaFormats() []KafkaChoice {
	return []KafkaChoice{
		{"none", "None (the body goes as written)"},
		{"avro", "Avro"},
		{"protobuf", "Protobuf"},
		{"json", "JSON Schema"},
	}
}

// KafkaSchemaFields are the registry fields that apply to a value format ("none" or unknown: none).
func KafkaSchemaFields(format string) []KafkaField {
	if !slices.Contains([]string{"avro", "protobuf", "json"}, format) {
		return nil
	}
	fields := []KafkaField{
		{Key: "value.subject", Label: "Subject to write with", Help: "The latest schema of this subject is used. Empty: <topic>-value.", Placeholder: "orders-value"},
		{Key: "value.schema_id", Label: "Schema id to write with", Help: "Used instead of looking a subject up. Reading always uses the id in the message.", Placeholder: "e.g. 12"},
	}
	if format == "protobuf" {
		fields = append(fields, KafkaField{Key: "value.message", Label: "Protobuf message", Help: "The message to write, by full name. Empty: the first message of the file.", Placeholder: "shop.Order"})
	}
	return append(fields,
		KafkaField{Key: KafkaRegistryURL, Label: "Registry address", Help: "Empty: the kafka.registry_url setting.", Placeholder: "http://localhost:8081"},
		KafkaField{Key: "registry.username", Label: "Registry user name", Placeholder: ""},
		KafkaField{Key: "registry.password", Label: "Registry password", Help: "A credential: write {{secret.name}} so it stays in the vault.", Placeholder: "{{secret.registry_password}}", Secret: true},
	)
}

// PlanKafkaSchemaForm builds the form for a format. registryDefault is the personal kafka.registry_url ("" when unset).
func PlanKafkaSchemaForm(format, registryDefault string) KafkaSchemaForm {
	form := KafkaSchemaForm{Formats: KafkaFormats(), Fields: KafkaSchemaFields(format)}
	if form.Fields == nil {
		form.Fields = []KafkaField{}
	}
	if len(form.Fields) > 0 {
		if registryDefault == "" {
			form.RegistryNote = "No registry address is set here or in your personal settings (kafka.registry_url): set one, or the send fails."
		} else {
			form.RegistryNote = "A request with no registry address uses " + registryDefault + " (kafka.registry_url, defined in your personal settings)."
		}
	}
	return form
}

// KafkaRegistryDefault is the personal kafka.registry_url setting.
func KafkaRegistryDefault(b Backend) string { return PersonalString(b, kafkaRegistrySetKey) }
