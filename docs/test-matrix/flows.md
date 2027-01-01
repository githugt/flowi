# Test matrix: flows, running and reporting

Audit of base commit f0f3dcb. Judgement per cell: `ok` (happy path and the major negatives asserted), `partial: <gap>`,
`missing`, `n/a` (the feature does not live in that layer). Test files are named, not every test.

Layers: **lib** = `lib/` (engine, nodes, facades, report, scheduler), **cli** = `cli/internal/{cli,app}` (in-process) and
`cli/internal/app/testdata/script/*.txtar` (the real binary), **app Go** = `app/internal/{bridge,vm}`, **front end** =
vitest under `app/frontend/src`.

## Flow nodes and the engine

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| request, fetch, webhook, paginate nodes | ok: `engine/request_node_test.go`, `internal/nodes/call_test.go`, `paginate_test.go` | ok: `run.txtar` | n/a | n/a | |
| subflow (inputs, outputs, isolation, missing input) | ok: `internal/nodes/nodes_test.go`, `engine/run_test.go` | ok: `run.txtar` (onboarding-check) | ok: `subflowio_test.go` | ok: `subflownotes.test.ts` | |
| set, assert, compare, condition (cases, else) | ok: `internal/nodes/assert_test.go`, `compare_test.go`, `control_test.go` | ok | ok: `flow_edit_*_test.go` | ok | |
| loop: batch, run_till, loop_control (next, leave) | ok: `engine/loopcontrol_test.go`, `lanes_test.go` | n/a | n/a | n/a | |
| parallel lanes, concurrency, first-success | ok: `engine/lanes_test.go` | n/a | ok: lane edits `flow_edit_lanes_test.go` (added) | n/a | |
| try / catch / finally | ok: `engine/trycompare_test.go` (empty catch, failing catch, failing finally added) | n/a | n/a | n/a | |
| wait, delay, timeout, cancel, grace | ok: `engine/cancel_test.go`, `run_test.go` | ok: `TestRun_Given_interrupt_Then_exit_3_and_report_cancelled` | ok: `flow_cancel_test.go` (added), `flow_close_test.go` | n/a | |
| retries, flaky mark | ok: `engine/retries_test.go` | n/a | ok | ok: `retry.test.ts` | |
| error handling: on_error routes, handled failure | ok: `engine/schedule_test.go`, `reportbuild_test.go` | ok: handled mark added to `runoutput_test.go` | ok: `SetFailRoute` test added | n/a | |
| skip (step, hold mode, skipped in file) | ok: `engine/skip_test.go`, `run_api_test.go` (CheckSkips) | ok: `run_skip_step.txtar` | ok: `flow_skip_test.go`, `flowskip_test.go` | ok: `skipwords` via `stepstate.test.ts` | `SetHold` only through vm tests |
| stop node, approve node | ok: `internal/nodes`, `engine/run_test.go` | ok: `TestRunFlags_Given_approve...`, `approve_test.go` | ok: `approvals_test.go` | ok (added): `runpanelswiring.test.ts`, `approvals.test.ts` | |
| data-driven runs (`--data`, datasets) | ok: `engine/dataset_test.go`, `datamove_test.go` | ok: `data_test.go`, `TestReadDataRows_*` | ok: `dataset_test.go` | n/a | |
| inputs and outputs (declared, missing, masked) | ok: `engine/outputs_test.go`, `run_api_test.go` (FLW-RUN-009/010) | ok: `--input` in `run.txtar` | ok: `flow_startend_test.go` | ok: `runinputs.test.ts` | |
| cleanup, ledger | ok: `internal/nodes/cleanup_test.go` | ok: `ledger_test.go` | ok: `ledger_service_test.go` | n/a | Owned by the resource-ledger domain; listed for completeness |
| flow auth (sign-in flow, refresh, recover, cookie) | ok: `engine/flowauth_test.go` (cookie placement and a down identity provider added), `flowauth_api_test.go` | n/a | ok: `auths_flow_test.go` | n/a | The `query` placement in `putApplied` is unreachable (see decisions) |

## Running

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| run a flow, seed, env, report saved | ok: `run_api_test.go`, `engine/run_test.go` | ok: `run.txtar`, `run_json.txtar` | ok: `flow_service_test.go` | ok: `runstate.test.ts` | |
| select steps: only, until, from, edit-and-rerun | ok: `engine/partial_test.go`, `flow_select_api_test.go` | n/a | ok: `flow_inspect_test.go`; refusals added in `flow_cancel_test.go` | ok: `flowrerun` via `runstate.test.ts` | |
| try an unsaved draft | ok: `flow_try_api_test.go` | n/a | ok: `flow_service_test.go` | ok: `flowtrial.test.ts` | |
| preview / dry run | ok: `flow_preview_api_test.go`, `engine/preview_test.go` | n/a | ok: `flow_preflight_test.go` | ok: `runpreflight.test.ts` | |
| run many flows: folder, `--tag`, `--skip-tag`, `--all`, `--jobs`, `--fail-fast` | ok: `flow_select_api_test.go` | ok: `app/ci_test.go`, `flowrun_test.go` | n/a | n/a | |
| run an Arazzo file, run a bundle (offline replay of every request kind) | ok: `arazzo_run_api_test.go`, `replay_playback_test.go` | ok: `flowrun_test.go` | ok: `flow_code` tests | ok: `codeeditswiring.test.ts` | Standalone-Arazzo save in the bridge only through its vm tests |
| `--matrix` (env, overlay, input dimensions) | ok: `import_matrix_test.go` | ok: `matrix_test.go`, `flowrun_test.go` | ok: `matrix_test.go` (vm) | ok: `matrixlimit.test.ts`, `matrixprogress.test.ts` | |
| exit codes 0 to 7 | ok: n/a | ok: `exitcode_test.go`, `ci_test.go`, `flowrun_test.go` | n/a | ok: exits listed in the CI dialog tests | 6 and 7 through `flowi test` |
| `flowi test`: validate, flows, coverage gate, drift | ok: `coverage_api_test.go` | ok: `ci_test.go`; validation failure, JSON result and drift added | ok: `ci_service_test.go`, `citest_test.go` | ok: `checkgate.test.ts` | Drift stage was vacuous: bug fixed |
| `flowi coverage` | ok: `coverage_api_test.go` | partial: used/unused and fail-under (`impact_test.go`); report inputs and bad thresholds added; the undocumented list is tested (`surface_more_test.go`); `--fail-undocumented` has no end-to-end test | n/a | n/a | needs a server answering a status the spec lacks |
| drift check in a run | ok: `drift_api` via `drift_test` | ok: `TestDrift_*` | ok: `collection_drift_test.go` | ok: `driftwiring.test.ts`, `driftcheck.test.ts` | |

## Reporting and output

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| JUnit, Markdown, JSON, text, HTML | ok: `report/writers_test.go` (golden files, escaping, flaky, checks) | ok: `run_report.txtar`, `ci_test.go` (merged files) | n/a | n/a | |
| Mermaid sequence diagram, HAR | ok: `report/mermaid_test.go` | ok: `TestRun_Given_a_mermaid_report...` | n/a | ok: `runnersequence.test.ts` | |
| console output (marks, indent, log, digest) | n/a | ok: `runoutput_test.go` (every event kind added) | n/a | n/a | live TUI path (`runText.live`) not covered |
| NDJSON events | n/a | ok: `run_json.txtar` | n/a | n/a | |
| GitHub annotations, step summary | n/a | ok: `TestPrintDiagnostics_github_*`, `TestWriteStepSummary_*` | n/a | n/a | |
| secrets never in reports or output | ok: `engine/masking_test.go`, `reportbuild_test.go` | ok: `! stdout $PASSWORD` in `run.txtar`, `run_report.txtar` | ok: `flow_resultline_test.go` | n/a | |
| report destinations (Slack, mail, incident) | ok: `internal/nodes/report_test.go`, `internal/notify` | ok: `destination_test.go` | ok: `destinations_service_test.go` | n/a | Owned by the destinations domain |

## Debugging, history, diff and merge

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| breakpoints, condition, step, continue, stop | n/a | n/a | ok: `flow_debug_test.go` (Continue, Step, SetDebugVar and SetDebugOutput added), vm `flowdebug_test.go`, `flowdebughold_test.go` (inside loops, real engine); lib `breakpoint_test.go` | ok: `debugsessionwiring.test.ts` | |
| inspect a step, timeline, why-failed | ok: `mcp_debug_*_test.go` | n/a | ok: `flow_inspect_test.go`, `flow_timeline_test.go` | ok: `runexplainer.test.ts`, `runtimeline.test.ts` | |
| saved runs: list, open, delete, clear | ok: `runs_api_test.go` (unsafe ids refused) | n/a | ok: `flow_history_test.go` (added: delete, clear, store refusal, unknown run) | ok: `pastruns.test.ts`, `runstab.test.ts` | |
| compare two runs | ok: `runs_api_test.go` | n/a | ok: `flow_history_test.go` (steps, in-depth, bad index, missing record) | ok: `runcompare` via `pastruns.test.ts` | |
| flow diff | ok: `flow_diff_api_test.go` | ok: `diff_test.go` | ok | n/a | |
| flow merge (git merge driver) | ok: `flow_merge_api_test.go` | ok: `mergedriver_test.go` | n/a | n/a | |
| save, conflict on disk, drop comments, undo, revert | ok: `flow_api_test.go` | n/a | ok: `flow_save_test.go` (added), vm `flowdoc_test.go` | ok: `flowkeys.test.ts` | |

## Editing a flow in the app

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| add, insert, convert, duplicate, wrap, group | ok: `flow_api_test.go` | n/a | ok: `flow_edit_add_test.go`, `flow_steps_test.go`; `AddStepInto`, `AddPresetStep` added | ok: `addtoflow.test.ts`, `wrapwiring.test.ts` | |
| drop, drag preview | n/a | n/a | ok: `Drop`, `Preview` (`window_flow_methods_test.go`) | ok: `canvasglide.svelte.test.ts` | |
| wire: needs, arrows, outcomes, data wires | n/a | n/a | ok: `flow_service_test.go`, `flowwire_test.go` | ok: `wirepanelwiring.test.ts` | |
| lanes: cases and branches, move, remove, when | n/a | n/a | ok: `flow_edit_lanes_test.go` (added) | n/a | |
| rename a step id | n/a | n/a | ok: added; found a bug | ok: `inlinenamewiring.test.ts` | |
| fields, options, branch policy, start/end | n/a | n/a | ok: `flow_edit_fields_test.go`, `flow_edit_options_test.go`; `SetBranchPolicy` and `SetFailRoute` added | ok: `stepnote.test.ts` | |
| clip: copy and paste steps | ok: `flow_api_test.go` (snippets) | n/a | ok: `flow_clip_test.go` | ok: `pastenote.test.ts` | |
| fold a group, relayout, mermaid | n/a | n/a | ok: `Collapse` on a group added | ok: `canvasscale.test.ts` | |

## Runner screen

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| tick and order steps, folders, reset | n/a | n/a | ok: `runner_test.go`, `runner_settings_test.go` (added) | ok: `runner.test.ts`, `runnersequence.test.ts` | |
| iterations, retries, timeout, wait, fail policy, inputs | n/a | n/a | ok: `runner_settings_test.go` (added) | ok: `runinputs.test.ts` | |
| start, protected environment confirm, saved-answers offer | ok | n/a | ok: `runner_test.go` | ok: `runpanelswiring.test.ts` (added) | |
| keep as flow, update flow, schedule it | n/a | n/a | ok: `window_flow_methods_test.go` added `UpdateFlow` | n/a | |
| fuzz and load | ok: `lib` load and fuzz tests | n/a | ok: `runner_fuzz_test.go`, `runner_load_test.go`, `window_flow_methods_test.go` | ok: `load.test.ts`; panels wiring added | |
| keep (runs from the keeper) | n/a | n/a | ok: `runner_integration_test.go` | n/a | |
| dry run, step through | ok: `engine/breakpoint_test.go` | n/a | ok: `runner_extras_test.go` (real workspace) | wiring: `runnerextraswiring.test.ts` | |
| run failed again, comparison with the run before | n/a | n/a | ok: `runner_extras_test.go`, vm `runnerrerun_test.go` | wiring: `runnerextraswiring.test.ts` | |
| k6 script | ok: `internal/k6gen` (kept values carried) | ok (flow export) | ok: `runner_extras_test.go` | wiring: `runnerextraswiring.test.ts` | |

## Scheduler, CI and approvals

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| schedules: add, save, remove, validate | ok: `schedule_api_test.go` | ok: `schedule.txtar` (bad cron, missing flow, hooks, duplicates) | ok: `schedules_service_test.go` (added), `needs_you_test.go` | ok: `schedulerow.test.ts`, `cronpreview.test.ts` | |
| schedules of a notebook: save, fire, record the run, Run now | ok: `notebook_schedule_test.go`, `serve/scheduler/notebook_test.go` | ok: `schedule.txtar` (`--notebook`) | ok: `schedulenotebook_test.go`, `needs_you_test.go` | ok: `schedulesresults.test.ts`, `needsyou.test.ts` | |
| cron firing, time zones, catch-up | ok: `engine/schedule_test.go`, `schedule_property_test.go`, `serve/scheduler/scheduler_test.go` | n/a | ok: `schedulefires_test.go` (vm) | ok | |
| failure and success notifications | ok: `serve/scheduler/alert_test.go`; real HTTP post added in `post_test.go` (redirect, refusal, token not leaked) | ok: hooks in `schedule.txtar` | n/a | n/a | |
| HTTP trigger token | ok | ok: `serve_tokens_test.go` | ok: `NewToken` added | n/a | |
| CI dialog and plan (`flowi run` and `flowi test` lines, job files, secret names) | n/a | ok: `ci_test.go` | ok: `ci_service_test.go` (secrets by name only, test plan options added), vm `ci_test.go` | ok: `lastgreen_wiring.test.ts` | |
| approvals (answer yes or no, run ends, queue) | ok: `internal/nodes` | ok: `--approve` | ok: `approvals_test.go` | ok: `approvals.test.ts`, `runpanelswiring.test.ts` | |
| needs-you view | n/a | n/a | ok: `needs_you_test.go` | ok: `rundock.test.ts` | |
| impact and drift live in a run | ok: `impact` tests | ok: `impact_test.go`, `impactoutput_test.go` | ok: `collection_chain_*` | ok: `driftwiring.test.ts` | |

## Added in this change

- **lib (10)**: `serve/scheduler/post_test.go` (5: accepting receiver, refusing receiver, redirect not followed, unreachable address with token not leaked, cancelled context and unusable address); `engine/trycompare_test.go` (3: empty catch lane, failing catch lane, failing finally lane); `engine/flowauth_test.go` (2: cookie placement, failed sign-in sends nothing).
- **cli (6 tests, one a table of 8 cases)**: `cli/internal/app/ci_test.go` (validation failure ends `flowi test` with exit 2, JSON `TestResult`, drift passes, drift found gives exit 7, `coverage` with a bad report or threshold and a good JSON report); `cli/internal/cli/runoutput_test.go` (table of 8 event kinds: handled, error, skipped, cancelled, nested, warning, cancelled run, aborted run).
- **app Go (36)**: `bridge/flow_edit_lanes_test.go` (5), `flow_history_test.go` (6), `flow_cancel_test.go` (3), `flow_edit_blocks_test.go` (4: lanes of a parallel, preset step, fail route, branch policy), `flow_save_test.go` (4), `flow_debug_test.go` (2), `runner_settings_test.go` (4), `schedules_service_test.go` (4), `ci_service_test.go` (2).
- **front end (3)**: `components/run/runpanelswiring.test.ts` (approval dialog, protected-environment confirm on the load and fuzz panels, run strip label).

## Bugs found and fixed

- `cli/internal/cli/test.go`: `flowi test --drift` ran the flows stage with schema learning on, so every changed response was written into the stored schema before the drift stage compared against it, and drift could never be found (exit 7 unreachable for a changed type). The flows stage now runs with `SkipSchemas` when `--drift` is given. Test: `TestTest_Given_drift_and_a_response_that_no_longer_matches_its_learned_schema_Then_exit_7_and_the_flow_is_named`.
- `app/internal/bridge/flow_edit_lanes.go`: renaming a step id published the view while the old id was still selected, so the step was deselected and the inspector emptied. The view is published again once the new id is selected. Test: `TestFlowService_Rename_Given_a_name_in_use...`.

## Needs a decision

- `flowi test --drift` now leaves the stored schemas as they are (no learning) for the whole command. Teams that rely on `flowi test` also refreshing schemas in the same run must run `flowi run` once without `--drift`.
- `engine/flowauth.go putApplied` has a `query` branch that no parameter can reach (`header` and `cookie` only). Either offer a query parameter in flow auth or remove the branch.
- `flowi coverage --fail-undocumented` and the "undocumented status" listing have no end-to-end test: they need a server that answers a status the OpenAPI description lacks.
- `runText.live` (the Bubble Tea view, `flowi run` on a terminal) and `drainRun` are untested in-process; a terminal test harness would be needed.
- Bridge gaps left: `UpdateFlow` (runner keep), `CancelLoad`, `CancelFuzzRun`, drag `Preview`, `SaveStandaloneArazzo`.
