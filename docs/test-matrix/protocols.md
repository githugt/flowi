# Test matrix: protocols, transports and importers

Base commit `f0f3dcb`, branch `test/audit-protocols`. Cells: `ok` (happy path and the major negatives are asserted),
`partial: <gap>`, `missing`, `n/a`. "Before" and "after" in Notes refer to this audit.

Layers: lib = `lib/**`, cli = `cli/internal/app` (in-process tests and `testdata/script/*.txtar`, which run the real
binary), app Go = `app/internal/bridge` and `app/internal/vm`, front end = vitest under `app/frontend/src`.
Everything that sends a request has the same CLI path (`send.txtar`, `send_test.go`), so the cli column names the
protocol-specific script only where one exists.

## HTTP sending

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Methods and body kinds (json, text, form, multipart, file, query/WebDAV verbs) | ok: `engine/build_test.go`, `internal/httpx/body_test.go`, `methods_test.go`, `webdav_test.go` | ok: `send.txtar` | ok: `vm/request_test.go` | n/a | Files outside the collection are refused (FLW-REQ-003). |
| Redirects (follow, max, credential stripping, 301/302/303 vs 307/308) | ok: `httpx/client_test.go`, `regression_test.go`, `redirect_method_test.go`, `engine/redirect_settings_test.go` | ok | n/a | n/a | Before: partial, the POST-to-GET rule per status was not asserted. |
| Timeouts, retries, Retry-After, cancel | ok: `httpx/retry_test.go`, `client_test.go`, `engine/cancel_test.go`, `retries_test.go` | ok: `send_test.go` exit codes | n/a | n/a | |
| TLS, custom CA, mTLS, proxy, HTTP/1.1, 2, h2c, 3 | ok: `httpx/client_test.go`, `http3_test.go`; `engine/auth_test.go` (missing cert) | n/a | n/a | n/a | An untrusted certificate and a missing client certificate are both refused. |
| Compression (gzip, br, zstd response; gzip request) | ok: `httpx/client_test.go` | n/a | n/a | n/a | |
| Cookies kept by the client | ok: `httpx/jar_test.go`, `engine/send_test.go` | ok: `cookies.txtar` | n/a | n/a | |
| Large and streaming bodies | ok: `httpx/download_test.go`, `engine/charset_test.go` | n/a | n/a | n/a | Threshold, short body and no leftover file are asserted. |

## GraphQL, gRPC, WebSocket, SSE

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| GraphQL query, variables, operation name, GET, mutation refused over GET | ok: `engine/graphql_test.go`, `graphqlx` | ok: `graphql.txtar` | ok: `vm/request_test.go` | ok: `graphqlbodywiring.test.ts` | |
| GraphQL `errors` list fails the step (and warn/ignore modes) | ok: `engine/graphql_test.go` | ok: `graphql.txtar` | n/a | n/a | |
| GraphQL subscription over graphql-transport-ws | ok: `engine/graphql_subscription_test.go`, `transport/graphqlws` | ok: `graphql.txtar` | n/a | n/a | Close codes, ping, errors and timeout are asserted. |
| gRPC methods from reflection and `.proto` | ok: `grpcx/grpcx_test.go`, `grpc_api_test.go` | ok: `import_grpc_test.go`, `import_proto.txtar` | ok: `vm/grpc_test.go`, `bridge/grpc_methods_test.go` | ok | Reflection v1 and v1alpha, missing import, no reflection hint. |
| gRPC unary, status codes, metadata, deadline, TLS | ok: `grpcx`, `engine/grpc_test.go` | ok: `grpc_send_test.go` | n/a | n/a | |
| gRPC streaming (server, client, bidi, partial on timeout) | ok: `grpcx/grpcx_test.go` | n/a | n/a | n/a | |
| WebSocket (auth block, messages, close, kept open) | ok: `transport/ws`, `engine/async_auth_test.go` | ok: `send_test.go` | ok: `vm/async_test.go` | ok | |
| SSE (events, auth, reconnect off, kept open) | ok: `transport/sse` | ok: `send_test.go` | ok | ok | |

## Message brokers

Each has publish, subscribe/await, a filter, a timeout with the partial messages, cancel, auth and a failing broker,
all against an in-process fake (kafka `kfake`, mqtt mochi, nats-server, redis miniredis, pubsub pstest, sqs/sns fake
HTTP, amqp and amqp10 wire-level fakes added here). Engine behaviour common to all (`engine/async_test.go`: match,
hooks, secrets masked, timeout, cancel, events) and `send_test.go` (cli) run on a fake transport.

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Kafka (schema registry, offsets, auth) | ok: `transport/kafka` | n/a | ok: `vm/async_test.go` | ok | |
| MQTT 3.1.1 and 5 (qos, retain, auth, probe) | ok: `transport/mqtt` | n/a | n/a | n/a | Before: partial, `mqtts` and `ws` dialling (0%) were not tested. Added in `mqtt_secure_test.go`. |
| NATS core and JetStream | ok: `transport/nats` | n/a | n/a | n/a | `TestRun_Given_a_named_consumer_..._no_message_is_left_in_flight` failed once under full parallel load and passed on rerun (see Needs a decision). |
| Redis pub/sub and streams | ok: `transport/redis` | n/a | n/a | n/a | |
| AMQP 0-9-1 | ok: `transport/amqp/amqp_test.go` | n/a | n/a | n/a | Before: missing, only target parsing was tested (21%). Now 85%. |
| AMQP 1.0 | ok: `transport/amqp10/run_test.go` | n/a | n/a | n/a | Before: missing (47%, `Run` untested). Now 95%. |
| Azure Service Bus | partial: send mapping, receive mapping, binding and auth errors, cancel; no receive, peek or settle | n/a | n/a | n/a | Before: missing. The SDK's client and receiver are concrete types with no seam, and the emulator needs CBS and `$management` over AMQP 1.0 (see Needs a decision). |
| SNS | ok: `transport/sns` | n/a | n/a | n/a | |
| SQS | ok: `transport/sqs` | n/a | n/a | n/a | `TestRun_should_leave_the_messages_in_the_queue_when_delete_is_false` failed once under load, passed on rerun. |
| Google Pub/Sub | ok: `transport/pubsub` | n/a | n/a | n/a | |
| Message request node (send/receive/both, count, match, timeout, secrets never recorded) | ok: `engine/async_test.go` | ok: `send_test.go` | ok: `vm/async_test.go` | ok | |

## SQL and data files

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Queries with parameters, rows, cut rows | ok: `engine/dataset_test.go`, `dataset/*_test.go` | ok: `data_test.go`, `sendoutput_dataset_test.go` | ok: `vm/dataset_test.go` | ok | SQLite, CSV, Parquet, memory; Postgres and MySQL behind `integration` tag. |
| Read-only by default | ok: `dataset/readonly`, `engine/dataset_test.go` | ok: `data_test.go` | n/a | n/a | Before: partial, `EXPLAIN ANALYZE DELETE ...` passed the text guard (only the read-only transaction stopped it). Fixed. |
| Writes only when allowed (setting and request flag) | ok: `engine/dataset_test.go` | n/a | n/a | n/a | |

## Importers

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| OpenAPI 3.x and Swagger 2 (contracts, links, files, overlays) | ok: `openapi/*_test.go`, `import_matrix_test.go` | ok: `import_export.txtar`, `import_openapi_split.txtar`, `import_overlay.txtar` | n/a | n/a | |
| AsyncAPI 2.x and 3.x | ok: `asyncapi/import_test.go` | ok: `import_asyncapi.txtar` | n/a | n/a | |
| OpenRPC | ok: `importers/openrpc` | ok: `import_openrpc.txtar` | n/a | n/a | |
| .proto and gRPC reflection | ok: `grpc_api_test.go` | ok: `import_proto.txtar`, `import_grpc_test.go` | ok | n/a | |
| Arazzo (import and export) | partial: `arazzo/import.go` sub-workflow steps, `callNode` with no resolver and `formSchema` are untested | ok: `import_export.txtar` | n/a | n/a | `arazzo.Options.Resolve` is required and a nil one panics on a step with an operation (callers always pass one). |
| Postman (collection, environment, scripts reported) | ok: `importers/postman` | ok: `import_tools.txtar` | n/a | n/a | |
| Bruno | ok: `importers/bruno` | ok | n/a | n/a | |
| Insomnia, Thunder Client, Hoppscotch | ok: one package each | ok | n/a | n/a | |
| HAR (flow in order, per-status examples, id wiring) | ok: `importers/har` | ok | n/a | n/a | |
| `.http` / `.rest` | partial: any text with no method line imports as `GET <that text>`, e.g. `{` | ok: `import_http_swagger.txtar` | n/a | n/a | An empty file and a comments-only file are refused (now asserted). See Needs a decision. |
| curl (bash and cmd quoting, paste, `-`) | ok: `importers/curl` | ok | ok: `bridge/paste_test.go` | ok | |
| Credentials become secrets, never written | ok: `TestImport_should_never_write_credentials` in every importer, `import_matrix_test.go` | ok: `import_tools.txtar` | n/a | n/a | |
| Unsafe request, folder and operation names | ok: `importers/unsafe_names_test.go`, `unsafe_names_spec_test.go` | n/a | n/a | n/a | Before: partial, only 5 of 11 importers were checked; OpenAPI, AsyncAPI, `.http` and Bruno were not. |
| Malformed input (empty, cut off, binary, wrong shape, deeply nested) | ok: `importers/malformed_test.go` plus per-importer refusal tests | ok: `import_tools.txtar` | ok: `vm/importwizard_test.go` | ok | Before: partial, only some importers were tried and none with binary or 5000-deep input. No importer panics. |
| Per-item report (skipped, lossy, `--partial`) | ok: `import_report_test.go`, per importer | ok: `import_tools.txtar` | ok: `vm/importwizard_test.go` | ok: `importpreview.test.ts` | |
| Duplicates and re-import (refuse, skip, overwrite, version, scenario, undo) | ok: `import_duplicates_test.go`, `import_into_test.go` | ok: `import_export.txtar` | ok: `vm/importwizard_test.go` | ok | |
| Source handling (URL fetch, BOM, UTF-16, paste, folder, detection) | ok: `import_fetch_test.go`, `import_detect_test.go`, `import_api_test.go` | ok | ok: `bridge/paste_test.go` | ok: `importdetectwiring.test.ts` | https to http redirect is refused. |

## Import and export surfaces

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| CLI `import <kind>` and `export <kind>` (dry run, `--init`, `--into`, `--force`, `--skip-existing`, `--partial`, overlays) | ok | ok: `import_*.txtar`, `export_k6.txtar` | n/a | n/a | |
| App `ImportService` (bridge) | n/a | n/a | ok: `bridge/import_service_test.go` (new), `paste_test.go`, `workspace_place_test.go`; `vm/importwizard_test.go` | n/a | Before: partial, `SetCollection`, `StartOver`, `SetActionAll`, file status and detection were at 0%. |
| App import screen | n/a | n/a | n/a | ok: `importkinds.test.ts`, `importpreview.test.ts`, `importscreenwiring.test.ts`, `importdetectwiring.test.ts` | Logic lives in `vm/importwizard.go`. |

## Added in this change

- `lib/transport/amqp`: a wire-level AMQP 0-9-1 fake broker (`fakebroker_test.go`) and 15 tests: publish with confirm,
  receive with headers and ack, exchange binding with own-message skip, filter, count with the rest left queued,
  timeout, cancel, missing queue (404), nacked publish, refused sign-in (password never in the error), URL credentials,
  nothing listening, probe publishes nothing, wrong scheme, receive with no queue or exchange.
- `lib/transport/amqp10`: a wire-level AMQP 1.0 fake broker (SASL PLAIN, session, links, credit, settlement, detach) and
  12 tests: send with properties, receive with headers, own-message skip, filter, timeout, cancel, rejected transfer,
  refused address on send and receive, wrong password, URL credentials, nothing listening, bad bindings.
- `lib/transport/servicebus`: 9 tests for the send and receive message mapping, header order, binding and auth errors
  before any connection, secrets not echoed, an already cancelled send.
- `lib/transport/mqtt`: 3 tests, `mqtts` with a trusted and an untrusted certificate, and MQTT over WebSocket.
- `lib/internal/httpx`: redirect method and body per status code (301, 302, 303 become GET; 307, 308 repeat the POST).
- `lib/importers`: hostile names for OpenAPI, AsyncAPI, `.http` and Bruno; malformed input table over ten importers
  (89 cases); empty and comments-only `.http`.
- `lib/dataset/readonly`: three refused `EXPLAIN ANALYZE` cases and one accepted look-alike.
- `app/internal/bridge`: 5 tests for `ImportService`.
- `cli`: `import_tools.txtar` refuses a cut-off and a wrong-kind document.

Totals: 48 test functions (lib 43, app Go 5, cli 0 functions plus one script block, front end 0), plus 4 table rows.

## Bugs found and fixed

- `lib/dataset/readonly/readonly.go`: `EXPLAIN ANALYZE DELETE|UPDATE|INSERT ...` (also `EXPLAIN` over a data-changing `WITH`)
  passed the statement guard. PostgreSQL and MySQL run the statement when ANALYZE is given, so only the read-only
  transaction was left to stop it, and the person got a driver error instead of the clear message. The guard now applies the
  same rule to `EXPLAIN` as to `WITH`. Test: `TestCheck_should_refuse_anything_that_could_change_data` (`// Before:`).

## Needs a decision

- **Service Bus receive, peek and settle** have no hermetic test: `azservicebus.Receiver` is a concrete type. Options: a
  small interface in `servicebus` over the receiver calls (sender, receive, peek, complete, abandon) so a fake can stand in,
  or an AMQP 1.0 fake with CBS and `$management`, which is a large harness.
- **`.http` importer accepts any text as a request**: a file whose first line is not a request imports as `GET <text>`
  (REST Client allows a bare URL, so the method is optional). Requiring the target to look like a URL, a path or a
  `{{template}}` would stop `{` or `null` from becoming a request. It changes behaviour, so it is left to the owner.
- **`arazzo.Import` panics with a nil `Options.Resolve`** on a step that names an operation. Every caller in the repo passes one;
  decide whether the library should return a diagnostic instead.
- **Flaky under full parallel load:** `transport/nats` `..._no_message_is_left_in_flight` and `transport/sqs`
  `..._delete_is_false` each failed once in a first full run of `./transport/...` and passed on three reruns. Both depend on
  real time; a deterministic clock or polling would remove the flake.
- **Probe docs:** `transport.Probe` clears Send and Receive before calling a transport's `Probe`, but `amqp.Transport.Probe`
  and `mqtt.Transport.Probe` call `Run` directly, so calling them without the helper would publish. Not reachable today.
- Not covered, by choice: Postgres and MySQL drivers (gated `integration` tests), real brokers (`integration_test.go`,
  `just test-integration`), Parquet boolean writing and some gRPC-Web URL forms (low value).
