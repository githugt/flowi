# Test matrix: requests and everything inside one request

Base commit f0f3dcb, branch `test/audit-requests`. Cells say `ok`, `partial: <gap>`, `missing` or `n/a`, and name the key
test files (lib: `lib/`, cli: `cli/internal/app/`, app Go: `app/internal/bridge/` and `app/internal/vm/`, front end:
`app/frontend/src/lib/`). The cell is the state after this change; "was" names what it was before when this change moved it.

The front end follows the repository rule that logic lives in Go: every `lib/request`, `lib/response` and `lib/checks`
module has a `*.test.ts` next to it. The Svelte components (`RequestEditor`, `ResponsePane`, the example and fuzz tabs) have
no tests of their own except a few source-wiring ones, so "front end" cells below mean the logic modules.

## Editing a request

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| URL, query, headers, method | ok: `write_api_test`, `edit_api_test` | n/a | ok: `request_service_test`, `vm/request_edit_test` | ok: `binding`, `bulk`, `headernames` | Params rows take the query out of the URL (tested). |
| Body kinds (json, text, form, multipart, file, JSON-RPC, GraphQL) | ok: `engine/body`, `preview_test` | n/a | ok: `vm/body_test`, `bridge/request_body_test` | ok: `modeloss`, `bodyshape` | Was partial: the bridge setters for form rows, file, parts, JSON-RPC had no test. |
| Authentication block / named auth | ok: `engine/auth_test`, `named_auth_test` | ok: `send` scripts | ok: `request_async_auth_test`, `request_body_test` | ok: `authchoice`, `authdraft` | |
| Versions (new, select, default, delete, `--version`) | ok: `send_test` (four rules, unknown version) | ok: `send_test` (`--version`, `--prefer-version`, unknown refused) | partial: `DeleteVersion` and `NewVersion` tested; `SelectVersion`, `SetDefault` only through vm | n/a | Was partial at the CLI. |
| Scenarios (flowi overlays) | ok: `overlay_api_test`, `engine/overlay_test` | ok: `overlay.txtar` | ok: `overlay` vm tests | ok: `overlays` | Owned by the overlay audit; only the send path is judged here. |
| Save, working copy, comments, changed on disk | ok: `write_api_test` (comments, stale `Expect`), `edit_api_test` | ok: `fmt`, `fmt_safety` | partial: `vm/request_test` covers drop-comments and disk change; bridge `Save`, `Revert`, `DiscardEdit`, `DeclineDrop` have no direct test | n/a | Stale-file refusal for a request is now asserted (it was only for flows). |
| Drafts, Scratch, try-out requests | ok: `drafts_api_test` (+`SessionDir`) | n/a | ok: `drafts_integration_test`, `vm/drafts_test`, `request_try_test` | ok: `saveduplicate` | |

## Templates

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| `{{env}}`, `with.*`, variables, undefined-variable errors | ok: `template/template_test`, `engine/send_test` | ok: `send_test` (FLW-TPL-001 names variable and request) | ok: `vm/requestrules_test` | ok: `variableat` | |
| Generators (`$uuid-v4`, `$int`, `$float`, `$now`, seeded) | ok: `template/generators_test` | ok: `send.txtar` (same seed, same values) | n/a | n/a | Was partial: `$float` bounds and bad arguments of `$float`, `$int`, `$now` were untested. |
| Secrets in templates, masking | ok: `engine/send_test`, `masking_test`, `preview_test` | ok: `send_test` (password never in stdout/stderr) | ok: `vm/send_test` | n/a | |
| Expression built-ins in checks | partial: `template_test` covers operators, `empty`, durations; the allowed built-in function set is not pinned | n/a | n/a | n/a | Not verified further. |

## Hooks

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Pre/post order, layers, skip, `--no-hooks` | ok: `engine/send_test`, `hooks_test` | ok: `send_test` (`--no-hooks`, `--skip pre/post`) | ok: `hooks_reload_test` | ok: `hookmode`, `hookplan` | Was partial at the CLI. |
| Hook failures | ok: `engine/hooks_failure_test` (unknown hook flow, failing post hook keeps the response, failing pre hook skips post) | ok: `send_test` exit codes | n/a | ok: `whyfailed` | Was partial: unknown hook flow had no send-level test. |
| Hook flows, nesting, `hooks.max_depth` | ok: `engine/send_test`, `hooks_failure_test` (depth limit) | n/a | n/a | n/a | Was partial: the limit was only asserted as "not hit". |
| Inline hook code | ok: `defaulthooks_test`, `send_test` | n/a | ok: `vm/hookeditor_test` | ok: `hookplan` | |
| Seeding, rehook, blueprints | ok: `seed_api_test`, `rehook_api_test` | n/a | partial: `HooksService.AddBlueprint`, `AddBlueprintNow`, `SaveDroppingComments` have no bridge test | ok: `hookplan` | |

## Checks and extraction

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Assertions, `expect`, contracts | ok: `evalchecks_test`, `expect_test`, `schema_assert_api_test` | ok: `send_check.txtar`, `send_test` (failed assertion exits 1) | ok: `request_addcheck_test`, `request_try_test` | ok: `checks`, `assertstarters` | |
| Extraction, keeping values | ok: `evalresult_test`, `saved_test`, `engine/extract_failure_test` | n/a | ok: `request_try_test`, `hooks_extracted_names_test` | ok: `extractchip`, `extractname` | Was partial: a send whose extract finds nothing, and the guard that refuses to keep a secret, had no send-level test. |
| Outcomes | ok: `outcomes_test` | n/a | ok: `route_outcome_test` | ok: `outcomename` | |
| Trace checks | ok: `trace_check_test` | n/a | partial: `SetTraceChecks` (bridge) untested, vm tested | ok: `tracechecks` | |

## Examples, saved responses, saved values

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Pinned examples (`--pin`, pin from the window) | ok: `send_api_test` (names, traversal refused, credentials redacted) | ok: `send.txtar`, `send_test` (bad pin name before sending) | ok: `request_pin_test` (credential-header and binary/large warnings, `PinStored`) | ok: `pinexample` | Was partial: `PinWarning` had no test. |
| Per-response examples (list, edit, default, schema, try) | ok: `example_api_test`, `example_edit_api_test` (`SetDefault`, damaged files, names that reach outside) | n/a | ok: `examples_service_test`, `vm/examples_test` | partial: the editor and list components have no tests | Was partial in lib (`SetDefault` 33%) and the bridge (40%). |
| Saved responses and history | ok: `stored_api_test`, `stored_records_api_test`, `engine/save_test` | ok: `send.txtar` (`--save per-status`, no secret on disk) | ok: `saved_response_test`, `request_response_test` | ok: `baseline`, `respdiff` | |
| Saved (kept) values | ok: `kept_api_test`, `engine/saved_test` | n/a | ok: `kept_test` | n/a | |

## Runs of one request

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Request matrix | ok: `engine` sends per cell | n/a (CLI matrix is flows) | ok: `request_matrix_test` (unsaved refused, not open, cancel, second run refused, failing cell, bad dimensions), `vm/matrix_test` | n/a | Was partial: only the happy path and one refusal. |
| Fuzzing | ok: `internal/fuzzcases`, `fuzz_api_test` | n/a | ok: `request_fuzz_test` (confirmed in protected env, not open, second refused, cancel) | ok: `fuzz` | |
| Load testing | ok: `load_api_test` | n/a | ok: `runner_load_test` (cancel is not a baseline, forget keeps the baseline, running is not cleared) | ok: `loadview` vm | Was partial: no cancel or forget test. |
| Throttling / rate limits, timeouts | ok: `engine/limits_test`, `engine/send_failure_test` (FLW-HTTP-002 names the timeout) | ok: `send_test` (refused connection exit 4) | n/a | n/a | Was missing: timeout of a plain send. |

## Files, labels and lookups

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| New, duplicate, move, rename | ok: `write_api_test`, `duplicate_delete_api_test`, `move_api_test`, `internal/names` | n/a (`new` makes flows) | ok: `request_rename_test`, `request_service_test` | ok: `saveduplicate` | A moved or deleted request leaves flows pointing at it; validation reports it (now asserted). |
| Delete to trash, restore, purge | ok: `trash_api_test`, `fresh_delete_test` | n/a | ok: `trash_paths_test`, `trash_rules_test`, `trash_service_test` | ok: `undodelete` | Was partial: bridge Restore, Delete, Empty and where-it-lands notes had no test. |
| Status and tags | ok: `labels_api_test`, `tags_api_test`, `model/status_test` | ok: `ls_filter.txtar` (`--tag`, `--status`, inheritance) | ok: `vm/labels_test` | ok: `statustone` | Was missing at the CLI. |
| Variable reads | ok: `variable_reads_api_test` (unknown collection, unparsable template skipped) | n/a | ok: `collection_variables_test` | n/a | |
| Completions | ok: `completions_api_test` | n/a | ok: `vm/complete_test` | ok: `valuehint` | |
| Parse request, paste curl/.http | ok: `parse_request_api_test`, `importers/curl` | n/a | ok: `paste_test` (secrets named, never valued) | ok: `paste` | |
| CLI `send` flags and exit codes | n/a | ok: `send_test`, `send*.txtar` | n/a | n/a | Was partial. |
| CLI `ls`, `fmt` | n/a | ok: `ls.txtar`, `fmt*.txtar` | n/a | n/a | |

## Response viewing

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Body, headers, timing, trace | ok: `engine/record_test`, `charset_test`, `httpx/download_test` (boundary sizes) | ok: `send.txtar` (`--headers`, `--quiet`) | ok: `request_response_test`, `response_figures_test` | partial: logic modules (`headerview`, `timingbar`, `jsonlocate`, `textsearch`) ok; `ResponsePane` and `NetworkView` have no tests | |

## Judgement counts (37 features)

| | covered | partial | missing | wrong |
|---|---|---|---|---|
| Before | 17 | 19 | 1 | 0 |
| After | 30 | 7 | 0 | 0 |

## Added in this change

- lib engine: `hooks_failure_test.go` (4: unknown hook flow, failing post hook keeps the response, failing pre hook skips post,
  nested hooks past `max_depth`), `send_failure_test.go` (timeout; empty/path-only/non-http URL), `extract_failure_test.go` (2).
- lib: `template/generators_test.go` (2: `$float` bounds, bad arguments of `$float`, `$int`, `$now`), `example_edit_api_test.go`
  (4: `SetDefault`, damaged example listed with a problem, names reaching outside refused), `variable_reads_api_test.go` (3),
  `write_api_test.go` (2: stale `Expect` on a request, move/delete of a used request is reported), `drafts_api_test.go` (1).
- cli: `send_test.go` (2: hook controls, `--version`), `testdata/script/ls_filter.txtar` (1).
- app Go: `request_matrix_test.go` (6), `request_fuzz_test.go` (3), `runner_load_test.go` (3), `request_body_test.go` (6),
  `request_pin_test.go` (5), `examples_service_test.go` (2), `trash_service_test.go` (3). `vmtest.Backend` now keeps
  `LastLoadContext`, so a test can see a load test being cancelled.
- front end: none (no front end code changed).

## Bugs found and fixed

None. Every new test passed against the existing code. The gaps were missing assertions, not wrong behaviour.

## Needs a decision

- Saving a request never passes `SaveOptions.Expect` from the app (flows do): a request file changed on disk while the window
  has unsaved edits is handled by the "changed on disk" banner in the view model, not by the library refusing the write.
  Decide whether `Requests` should offer `Sum` like `Flows`.
- Moving or deleting a request leaves flows that name it as they are; only validation reports it (documented, now tested).
  Decide whether a move should rewrite references.
- The Svelte components of the request and response screens have no tests; only wiring tests exist for some. Decide whether
  to add component tests or accept the logic-module tests.
- `model.Settings` values of the wrong Go type (for example a `time.Duration` where a string is read) are ignored without a
  diagnostic and the default applies. Files always carry strings, so this affects library callers only.
