# Test matrix: API descriptions and analysis

Domain: spec sync, spec lint, spec overlay and export, designing from a description, schema inference and drift, mock
and serve, replayer and record, impact and reach, collection governance (changes review), blueprints, behaviour probes,
k6 and docs export. Base commit f0f3dcb, branch test/audit-specs.

Cells: `ok`, `partial: <gap>`, `missing`, `n/a`. Front end logic lives in Go, so a front end cell is judged by its
`*.test.ts` and wiring tests, not by Svelte coverage. Judgements are of the state after this change; "was" names the
state before when it differed.

## Spec sync and descriptions

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Sync: diff, breaking vs safe vs info, versions 1.0 to 1.1 | ok: `internal/specdiff` tests, `spec_sync_api_test.go` | ok: `sync_test.go`, `sync_negative_test.go` (was partial: no negatives) | ok: `spec_overlay_test.go` | ok: `specupdate.test.ts`, `specupdatewiring.test.ts` | Swagger 2.0 either side covered in lib |
| Sync: what a change reaches (requests, flows, "maybe" for templates) | ok: `specimpact` (was partial: body and parameter rules only reached through one table) | ok: `impact_test.go` | ok | ok | `rules_test.go` added |
| Apply, confirmation, edits survive | ok | ok (apply, second sync clean) | ok: unconfirmed breaking refused, other source refused | ok | |
| Check (read only) vs update dialog | n/a | n/a | ok: `CheckSpecChanges` | ok | |
| Source reading: file, URL, failures | ok: `FetchImportSource` | ok: missing file, not a spec, unknown `--spec`, no kept spec, password in URL | ok: file, URL, 404, web page, refused port, password (was missing) | n/a | |
| Kept spec copies, spec origin | ok: `kept_spec_api_test.go`, `spec_origin_api_test.go` | partial: via import scripts only | ok | ok | |
| `descriptions/<name>.source` | n/a | n/a | n/a | n/a | not yet a feature of import, nothing to test |
| Spec lint (rules, lint.yaml, levels, typo) | ok: `speclint_api_test.go`, `internal/speclint` | ok: `speclint_test.go` via `flowi validate` (was missing) | ok: findings tests | ok | `SpecLintRules`, `DescriptionFiles` only reached through app |
| Spec overlay: preview, save, YAML | ok: `spec_overlay_api_test.go` | ok: `overlay.txtar` | partial: `PreviewOverlay` happy path only with fake specs; `OverlayYAML` untested | ok: `overlaydirty.test.ts` | |
| Overlay export (flowi overlay as OpenAPI Overlay) | ok: `overlay_export_api_test.go` | ok: `overlay_export.txtar` | ok: `flowi_overlay_service_test.go` (was missing: 0%) | partial: wiring only | |
| Design from description: mock plan and apply | ok: `spec_mock_api_test.go` | ok: `mock_test.go` (negative now asserts the message) | ok: replayer Generate in `examples_documented_test.go` | ok | |
| Export description (OpenAPI, AsyncAPI) | ok: `speclint_api_test.go` ExportDescription | ok: `import_export.txtar` | ok | ok | |

## Schemas, drift, conformance

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Schema inference and learning | ok: `schemas_api_test.go`, `internal/../schemainfer` | ok: `schema_test.go` (kinds) | ok: `schemas_test.go` | ok | `schemainfer/sample.go` thin but reached via lib |
| Schema generation, `flowi schema` | ok | ok | n/a | n/a | |
| Drift check | ok: `drift_api_test.go` | ok: `drift_test.go` (was wrong: the one test only ran the clean case and its name claimed more; assertion was vacuous) | ok: `collection_drift_test.go` | ok | |
| Drift accept (`--update`, `--request`) | ok | ok (was missing) | ok | ok | |
| Conformance | ok: `conformance_api_test.go` | ok: `conformance.txtar` | ok: `conformance_test.go` | ok | `contentTypeOf` thin |
| Reach analysis | ok: `reach_api_test.go` | ok: `new_flow_reach.txtar` | ok | ok | |

## Impact, coverage, governance

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Impact (request, `--against`, spec impact) | ok: `impact_*_test.go` | ok: `impact_test.go` | ok: `collection_uses_test.go` | ok | |
| Coverage gate | ok: `coverage_api_test.go` | ok: `coverage_test.go` | ok | ok | |
| Changes review (git): reading, wording, impact, secrets | ok: `changes/review_test.go` plus `changes/diff_test.go` (was partial: body, auth, environment, outcomes, generic settings untested) | ok: `diff_test.go` in app | ok: `collection_changes_test.go` | ok: `changes.test.ts` | credential never shown: fixed leak, see below |
| Changelog | n/a | ok: `changelog_test.go` | n/a | n/a | |
| Link decisions, findings, health | ok: `analysis` tests | n/a | ok: `collection_links_test.go`, `collection_health_test.go` | ok | |
| Behaviour probes | ok: `internal/nodes/probe_test.go`, `engine/behaviour_probe_test.go` | partial: none through the binary | ok: step inspector | ok | all five kinds, warn, inconclusive covered |

## Serve, replayer, record

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Serve: examples, faults, strict mode, synthesized bodies | ok: `serve/replay` tests, `serve_api_test.go` | ok: `serve.txtar`, `serve_test.go` | ok: `replayer_service` | ok | array query parameters in strict mode untested |
| Serve tokens, triggers, TLS, hosts | ok | ok: `serve_tokens.txtar` | n/a | n/a | |
| Forwarding, record on serve | ok | partial | ok | ok | |
| Recorder: session, rules, review, keep, undo | ok: `serve/recording` | n/a | ok: `recorder_service_test.go` and `recorder_controls_test.go` (was missing: pause, remove, restore, allow, disallow, preview, discard, resume, HAR) | partial: `RecordCalls`, `RecordIgnored` have no test | HAR never carries a credential, asserted |
| Replayer bridge: Stop, Clear, Call | ok | n/a | ok: `window_flow_methods_test.go` | ok | |
| Examples tab service | ok | n/a | ok: `examples_service_actions_test.go` (was missing: duplicate, default, beautify, not-open errors); `Try`, `Feed`, schema actions are only covered at the vm layer | ok | the shared test backend has no feed |
| Blueprints | ok: `blueprint_api_test.go` | ok: `blueprint_test.go` | ok: `blueprints_service_test.go` (was 0% on the bridge) | ok: `blueprintpage.test.ts` | |
| k6 export | ok: `k6gen`, `export_k6_api_test.go` | ok: `export_k6.txtar` | ok | n/a | |
| Docs export | ok: `docsite_test.go` (credentials, HTML escaping, links) | ok: `notebook_test.go` | ok: `docs_service_test.go` | ok | |

## Added in this change

- lib: `changes/diff_test.go` (13 tests; credentials in headers, query, form, JSON bodies, authentication, address
  passwords, database connection strings, environment variables; body, auth, outcome, extraction, version wording),
  `internal/specimpact/rules_test.go` (7 tests, about 70 rows: what each kind of change reaches by what a request sends).
- cli: `sync_negative_test.go` (4), `speclint_test.go` (3), `drift_test.go` (7), plus a stronger mock and drift assertion.
- app Go: `blueprints_service_test.go` (13), `recorder_controls_test.go` (7), `examples_service_actions_test.go` (3),
  `flowi_overlay_service_test.go` (7), `spec_source_test.go` (3).
- front end: none; logic is in Go and what exists wires up.

## Bugs found and fixed

- `lib/changes/diff.go`: the password of a database connection string (and any `scheme://user:pw@host` in a setting the
  review has no sentence for) was printed in the changes review, which is shown on screen and pasted into pull requests.
  Now hidden by `hideAddressPasswords`.
- `lib/internal/specimpact/body.go`: a request body with a template where a value stands (`{"id":{{id}}}`) was masked
  with a control character, which JSON forbids, so the body could not be read and no body change reached that request.
  The mask is now printable.
- `app/internal/bridge/spec_overlay.go` and `cli/internal/cli/importexport.go`: an error for a spec address that failed
  repeated the address as typed, including a password in it. Both now show it redacted (`sync`, imports, overlays).
- Wrong test fixed: `TestDrift_Given_a_flow_whose_response_changed...` only ran the clean case and its check was
  vacuous; renamed and made to assert the compared output.

## Needs a decision

- `flowi sync` with an unreadable file or a source that is not an OpenAPI description exits 4 (system error); the exit
  code table says input files are 2. `import openapi` shares this. Not changed.
- `FetchImportSource` is documented as sending no credentials but Go sends the Basic credentials of a URL's user part.
- Front end `RecordCalls.svelte` and `RecordIgnored.svelte` have no test; they only render.
- `analysis/sources.go` (flow input sources) is 0% in its own package; it is reached from the app, outside this domain.
- Drift and strict-mode array query parameters (`typedValue` array branch) have no test.
