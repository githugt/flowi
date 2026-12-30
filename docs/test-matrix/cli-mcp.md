# Test matrix: CLI surface, MCP server and skills, telemetry and tracing

Base commit f0f3dcb, branch `test/audit-cli-mcp`. Cells: `ok`, `partial: <gap>`, `missing`, `n/a`.
"cli" means the script tests (`cli/internal/app/testdata/script/*.txtar`, which run the real command) and the in-process
tests of `cli/internal/app`; the in-package coverage of `cli/internal/cli` understates both. The app has no layer in this
domain (`app Go` and `front end` are `n/a` throughout; the app's MCP and telemetry settings belong to its own audit).

A note on the MCP security commit ea6ec24 (on `feat/mcp-toolkit`, not in the base): it adds `with` checks, read-only
notebook runs, limit clamping, panic recovery and env-filtered history. This branch does not touch those paths; its
panic test was dropped in favour of the one in `lib/mcp_security_test.go`.

## 1. CLI: running things

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| `send`: request, `--with`, exit 0/1/2/4, secrets masked | ok | ok | n/a | n/a | `send_test.go` (exit codes), `send.txtar`, `send_json.txtar` |
| `run`: flow, `--all`, tags, jobs, fail-fast, matrix, data, bundle | ok | ok | n/a | n/a | `flowrun_test.go`, `run_test.go`, `data_test.go`, `run*.txtar` |
| `test`: validate, flows, coverage gate (6), CI report | ok | ok | n/a | n/a | `ci_test.go` |
| `test --drift` (exit 7) | ok | ok (new) | n/a | n/a | was wrong: see bug 1. `drift_test.go` |
| `drift`: report, `--fail-on`, `--update`, JSON | ok | ok (new) | n/a | n/a | the old test only covered the clean case. `drift_test.go` |
| `drift` when the run itself fails | partial | partial | n/a | n/a | exit 0 with "0 differences" (decision 1) |
| `coverage`, `impact`, `diff`, `sync`, `access`, `mock` | ok | ok | n/a | n/a | `impact_test.go`, `diff_test.go`, `sync_test.go`, `mock_test.go`, `flowrun_test.go` |
| `stream capture/forward` | ok | ok | n/a | n/a | `stream_test.go`; `stream replay` partial: only registration |
| `serve`, tokens, `schedule` | ok | ok | n/a | n/a | `serve*.txtar`, `schedule.txtar` |

## 2. CLI: workspace, settings, secrets, housekeeping

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| `env ls` | ok | ok | n/a | n/a | `env.txtar` |
| `env new/set/unset/import/share` | ok | ok (new) | n/a | n/a | was missing at the CLI. `env_manage.txtar`: types, usage errors, share keeps a file unless `--force`, no secret in the shared file |
| `workspaces new/ls/rename/use/rm/restore` | ok | ok (new) | n/a | n/a | `workspaces_manage.txtar`; `workspaces_test.go` had 3 cases |
| `workspace mount/unmount/ls/locate` | ok | ok | n/a | n/a | `workspace.txtar` |
| `secret set/ls/get/unset/hosts/allow-host` | ok | ok | n/a | n/a | `secret.txtar`, `secret_hosts.txtar` |
| `secret check` (CI preflight) and `secret prune` | ok | ok (new) | n/a | n/a | only helpers were tested. `secret_ci.txtar` |
| `config get/set/list/explain/reset/edit` | ok | ok | n/a | n/a | `config.txtar` |
| `ignore add/ls/rm` | ok | ok (new) | n/a | n/a | `ignore.txtar` |
| `destination ls/test` | ok | ok (new) | n/a | n/a | `destination.txtar`: no address or key in a listing, secret in the address not echoed |
| `merge-driver install/run` | ok | ok (new) | n/a | n/a | `merge_driver.txtar` with real git; only fakes before |
| `ledger ls/clean` | ok | partial | n/a | n/a | usage error for `clean` without a run now tested; removal itself only in lib |
| `fmt`, `init`, `new flow`, `blueprint`, `notebook`, `import`, `export`, `migrate`, `changelog`, `news`, `schema`, `auth`, `cookies`, `overlay` | ok | ok | n/a | n/a | existing scripts and in-process tests |
| `version`, `completion` | n/a | partial | n/a | n/a | no test of `completion`; trivial |

## 3. CLI: contracts across commands

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Exit 2 for a wrong name, flag or input file; stdout empty on failure | n/a | ok (new) | n/a | n/a | `surface_test.go`: 20 cases. Before: unknown notebook, missing input file, `ledger clean` with no run, ignoring an error were exit 4 |
| `--output json` writes only JSON on stdout, no secret | n/a | ok (new) | n/a | n/a | `surface_test.go`: 16 listing commands plus a send |
| Exit codes 0 to 7 | n/a | ok | n/a | n/a | 1,2,3,4,5,6 existed; 7 added |
| Unknown names suggest the nearest | ok (MCP) | partial | n/a | n/a | CLI says "no request matches" with no suggestion (decision 2) |
| `--output json` for every printing command | n/a | partial | n/a | n/a | decision 3 |

## 4. MCP server and tools

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Protocol: initialize, ping, list, call, resources, prompts, cancel | ok | ok | n/a | n/a | `lib/mcp/server_test.go` |
| Protocol edge cases: id types, big integer ids, line at and over 4 MiB, malformed calls, null arguments, queued order, write failure, cancelled context | ok (new) | n/a | n/a | n/a | `server_test.go` |
| Tool arguments: wrong name, enum, type, required, gated (read-only) | ok | ok | n/a | n/a | `server_test.go` |
| explore: overview, find, get, history | ok | ok | n/a | n/a | `mcp_explore_test.go` |
| run: `flowi_send` | ok | ok | n/a | n/a | gaps closed: save with writes and secret in no file, time limit (bug 2) |
| run: `flowi_run_flow`, explain, diff | ok | ok | n/a | n/a | paging, cursors, env scope; unknown flow and env with nothing sent added |
| quality: `flowi_validate` | ok (new) | partial | n/a | n/a | was 0% in lib: clean, errors first, file and line, paging, bad cursor |
| quality: `flowi_impact` | ok (new) | partial | n/a | n/a | flows in the report, misspelling, unknown version |
| quality: `flowi_drift` | ok (new) | missing | n/a | n/a | was untested anywhere: read-only refusal with nothing written, env scope, update as baseline, read-only check changes no file |
| specs: spec check/apply, mock plan/apply | ok | ok | n/a | n/a | `mcp_specs_tools_test.go` |
| author: create, edit (request ops) | ok | ok | n/a | n/a | `mcp_author_test.go` |
| author: flow ops with, when, inputs, outputs, rename | ok (new) | n/a | n/a | n/a | were 0%: written, refused with the nearest, credential refused, nothing written on refusal |
| docs: notebook, run, edit, preview | ok | ok | n/a | n/a | `mcp_docs_tools_test.go` |
| Scope: pinned collection, allowed envs, rate limit, audit log | ok | ok | n/a | n/a | `mcp_scope_test.go`, `mcp_test.go` |
| Big payload as a handle, `flowi_read` | ok | ok | n/a | n/a | validate result over the budget added |
| `flowi skills` and skills as resources and prompts | ok | ok | n/a | n/a | `mcp_skills_test.go`, `mcp_skills_drift_test.go` |
| Call time limit | partial to ok | n/a | n/a | n/a | bug 2 |

## 5. Telemetry and tracing

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Telemetry off by default, levels, no names or secrets, catalogue matches docs | ok | ok | n/a | n/a | `telemetry_test.go` (lib 12, cli 12) |
| Unreachable endpoint never affects a command | ok | ok | n/a | n/a | |
| OTLP tracing: spans, no bodies or masked values, bounded events, dropped queue, flush before exit | ok | ok | n/a | n/a | `otel_test.go`; `lib/otel` 93% |

## Added in this change

- CLI scripts (6 files): `env_manage`, `ignore`, `workspaces_manage`, `secret_ci`, `destination`, `merge_driver`.
- CLI in-process: `surface_test.go` (2 table tests, 36 cases, plus a send events test), `drift_test.go` (7 tests, with a
  drifting proxy in front of the demo server).
- lib MCP: `mcp_quality_test.go` (10 tests), `mcp_run_tools_test.go` (5), 2 flow-edit tests in `mcp_author_test.go`.
- lib/mcp protocol: 10 tests in `server_test.go`.

## Bugs found and fixed

1. `cli/internal/cli/test.go`: with `--drift` the flows stage learned the new responses first, widening the schemas the
   drift stage then compared with, so `flowi test --drift` could not see a new or changed field (exit 0, never 7).
   The flows stage now runs without learning when `--drift` is on. Test: `TestTest_Given_flows_that_pass_and_a_response_that_drifted_Then_the_drift_stage_fails_with_exit_7`.
2. `lib/mcp_tools_api.go`: a send cut short by the call time limit came back as a bare `{"status":"cancelled"}` result;
   the "did not finish in N seconds ... --call-timeout" failure was never reached. A call that ends at its deadline is now
   that failure. Test: `TestMCPSend_Given_an_API_that_never_answers_...`.
3. `cli/internal/cli/exitcode.go`: an unknown or existing notebook, a bad notebook name, and ignoring an error code were
   exit 4 (system error); now exit 2.
4. `cli/internal/cli/importexport.go`: `sync` and `import` with a file that is not there, and `--overlay` likewise, were
   exit 4; now exit 2 (URLs that fail stay 4).
5. `cli/internal/cli/ledger.go`: `ledger clean` with neither a run id nor `--all` was exit 4; now exit 2.
6. `cli/internal/cli/ignore.go`, `destination.go`: `ls --collection <nothing>` said "nothing ignored" or "no
   destinations" with exit 0; now exit 2 naming the collection.
7. Found and fixed on main (ea6ec24), so not changed here: a panicking MCP tool ended the server.

Existing test judged weak: `TestDrift_Given_a_flow_whose_response_changed_since_learning_...` is titled as a drift
test but only asserted the clean run (and `!Contains(a) && !Contains(b)` is nearly always false-safe). Left as is; the
real cases are in `drift_test.go`.

## Needs a decision

1. `flowi drift` when the run itself did not pass (API down, extraction failed) prints "0 difference(s)" and exits 0, so
   a cron watcher is blind to an outage. Probably exit 1 (or 4) when nothing was compared.
2. CLI "no request/flow matches" gives no nearest name, though the MCP tools do. A hint needs the candidate names in the
   diagnostic.
3. `--output json` is ignored by `ls`, `version`, `workspace ls`, `config list/get`, `telemetry events/status`, `news`
   (without a feed) and `cookies clear`, against the rule in cli/AGENTS.md. Several JSON shapes use Go field names
   (`coverage`: `Operations`; `notebook ls`, `migrate`: `Name`, `Collection`) and `null` for an empty list.
4. `destination test <unknown>` names a synthetic file (`flows/try-<id>.arazzo.yaml`) in its error.
5. `merge-driver install` writes `.gitattributes` before it finds that the folder is not a git repository.
6. `ignore add BANANA` says "an error cannot be ignored" for an unknown code (the sentinel covers both).
7. `ledger clean <unknown run id>` says "Nothing to remove." and exits 0.
8. `--log-level loud` only warns and goes on (exit 0).
9. `stream replay`, `completion`, and the removal path of `ledger clean` have no CLI test.
