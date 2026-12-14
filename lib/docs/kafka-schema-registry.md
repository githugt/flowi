# Kafka with a Schema Registry: Avro, Protobuf and JSON Schema

A Kafka request can write and read messages in the Confluent Schema Registry wire format: a zero byte, the 4-byte
big-endian id of the schema, then the payload (for Protobuf, a message-index array first). You write the message as
JSON; Flowi encodes it with the schema from the registry. Messages it consumes are decoded to JSON, so `assert:`,
`extract:`, `match:` and hooks work on the fields (`body.id == 42`).

```yaml
versions:
  "1":
    async:
      protocol: kafka
      server: kafka://localhost:9092
      channel: users
      binding:
        value.format: avro
        registry.url: http://localhost:8081
      send:
        body:
          json: '{ "id": 42, "email": "a@example.com" }'
      receive:
        count: 1
        timeout: 10s
    assert:
      - body.id == 42
      - body.email == "a@example.com"
```

## Bindings

| Binding | Meaning |
|---|---|
| `value.format` | `avro`, `protobuf` or `json`. Setting it turns the codec on; without it the body goes as written. It must match the schema's type. |
| `value.subject` | The subject to write with: its latest schema is used. Default `<topic>-value`. |
| `value.schema_id` | Write with this schema id instead of looking a subject up. |
| `value.message` | Protobuf: the message to write, by full name (`shop.Order`). Default: the first message of the file. |
| `registry.url` | The registry's address. Falls back to the setting `kafka.registry_url`. |
| `registry.username`, `registry.password` | Basic authentication. `registry.password` is a credential: write `{{secret.name}}`. |

When reading, the schema id in each message decides the schema; `value.subject` and `value.schema_id` only matter for
writing. A message that is not in the wire format, or whose schema the registry does not know, fails the request
(`FLW-KAFKA-001`) and names the partition and offset. Message keys are not encoded.

## Settings

| Key | Meaning |
|---|---|
| `kafka.registry_url` | The registry, for every Kafka request that sets `value.format`. |
| `kafka.registry_headers` | Headers for the registry, as `Name=value` entries (an API key or `Authorization=Bearer {{secret.name}}`). |

Both are personal settings. A secret that goes to the registry (a header, or `registry.password`) is subject to
`secrets.host_check`: the registry's host must be loopback, one your environment names, or in `secrets.allowed_hosts`.
The registry is asked once per schema and run: lookups are cached for the length of the run.

## Formats

- **Avro** is encoded by Flowi itself (no library): records (an object; a missing field takes its default, a missing
  nullable field is null), primitives, arrays, maps, enums (the symbol), fixed and bytes (base64 text), and unions. A
  nullable field (`["null", "string"]`) is the plain value or `null`. A union of several non-null types is written, and
  decoded, as `{"string": "x"}` (the branch name as key); when written plain, the first branch that fits is used.
  `int` and `long` decode to numbers. Logical types read as their base type. Schema references (named types from
  other subjects) are supported.
- **Protobuf** reuses the `.proto` compiler and `dynamicpb` of the gRPC support: the schema text and its references are
  compiled in memory, the JSON is converted with the proto3 JSON mapping (64-bit integers are strings, field names are
  the proto names), and the message-index array is written and read, nested messages included.
- **JSON Schema** subjects use the same framing with the JSON as payload. The JSON is not validated against the schema.

Not covered: schema registration (the schema must already be in the registry), schema evolution or compatibility
checks, and key serialisation.
