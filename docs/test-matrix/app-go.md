# Test matrix: the app's Go layer (bridge, vm, canvas, session and shell services)

Base commit f0f3dcb. Scope: `app/internal/bridge` services that no other audit owns, `app/internal/vm` view models,
`canvas`, `card`, `palette`, `preflight`, `tracing`, `backend`. Not covered here (other audits): protocols and importers,
requests, auth/secrets/workspace/env, flows and runs, specs and analysis, capture, notebooks, docs. `vmtest`, `uidev`
and `main.go` are scaffolding and were ignored.

There is no lib or cli layer for these features (they are app-only), so those columns read `n/a`. The front end column
names only what was looked at; this audit did not touch `app/frontend`.

Cells: `ok`, `partial: <gap>`, `missing`, `wrong`, `n/a`. "Before" is the state at f0f3dcb; the Notes column says what
this change did.

## Shell: session, welcome, announcements, settings, system

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Restore open tabs and tab groups between runs | n/a | n/a | ok: `other_services_test.go`, `vm/session_test.go` | not audited | tab groups only when tabs are restored |
| First launch shows the welcome page once | n/a | n/a | ok: `other_services_test.go` (`ShowWelcome`) | not audited | unreadable marker = not a first run: only the vm test |
| What's new / upgrade notes since the last seen version | n/a | n/a | ok (was missing): `welcome_service_test.go` | not audited | first launch has no note and records the version; dismiss persists; releases after the seen one only |
| Announcements: load, dismiss, turn off | n/a | n/a | ok (was missing at the bridge): `welcome_service_test.go`, `vm/announcements_test.go` | not audited | dismissal survives restart; a refused setting shows an error notice and keeps the notice |
| Telemetry choice and previews | n/a | n/a | ok (was missing at the bridge): `welcome_service_test.go`, `vm/telemetry_test.go` | not audited | refused level keeps the old level and shows the problem |
| Settings page: set, bad value, reset, reset group | n/a | n/a | ok (Reset/ResetGroup were missing): `settings_reset_test.go`, `settings_palette_test.go` | not audited | failed reset keeps the value and shows the problem |
| Tracing page: save, status, test, trace link, clear headers | n/a | n/a | ok (TraceURL, ClearHeaders, Test were missing): `tracing_test.go`, `vm/tracing_test.go` | not audited | header values never in the view (vm test) |
| Quit gate and quit with kept edits | n/a | n/a | ok (was partial): `quitgate_test.go`, `system_service_test.go` | not audited | failed keep keeps the app open and says why; edits are kept before the quit |
| File and folder pickers, reveal in file manager | n/a | n/a | ok (was missing): `system_service_test.go`, `workspace_actions_test.go` | not audited | no dialogs = "type the path"; cancel = empty answer, no error |
| Frontend error report to the log | n/a | n/a | ok (was missing): `system_service_test.go`, `system_report_test.go` | not audited | one line per report, bounded, kind whitelisted |
| System diagnostics text | n/a | n/a | ok: `system_diagnostics_test.go` | not audited | no paths or secrets (name, system, counts only) |
| Linux start-up check (WebKit helpers, sandbox tools) | n/a | n/a | partial: `preflight/preflight_test.go` (fake system) | n/a | `hostSystem` (the real file system probe) untested by design |
| Actor, uithread guard, await/watch | n/a | n/a | ok: `actor_test.go`, `await_test.go`, `uithread_*_test.go` | n/a | |
| Opening a workspace in the background | n/a | n/a | ok: `backend/workspace_test.go`, `firstload_opening_test.go` | n/a | rest of `backend/*.go` are one-line adapters to lib |

## Tree, home, panels, tabs

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Tree menu actions (new request/async/GraphQL/gRPC/folder/environment/flow, duplicate, rename, delete, mermaid) | n/a | n/a | ok (was partial): `workspace_actions_test.go`, `workspace_service_test.go`, `workspace_delete_test.go` | not audited | refusal gives an error notice and opens nothing; unknown action gives an info notice; empty/unchanged rename calls nothing |
| New scratch request / flow, NewIn kinds | n/a | n/a | ok: `workspace_actions_test.go` | not audited | |
| Find box over saved responses and runs | n/a | n/a | ok (was missing at the bridge): `workspace_search_test.go`, `vm/search_history_test.go` | not audited | credential-looking text neither found nor shown |
| Home: counts, ideas, drafts, needs-you | n/a | n/a | ok: `home_test.go`, `needs_you_test.go`, `drafts_integration_test.go` | not audited | |
| Footer panels: log, problems, history (clear, delete one) | n/a | n/a | ok (DeleteHistory was missing): `panels_delta_test.go`, `workspace_actions_test.go` | not audited | |
| Details / inspector panel | n/a | n/a | ok: `panels_test.go`, `flow_inspect_test.go` | not audited | |
| Journal, kept edits, trash paths | n/a | n/a | ok: `journal_test.go`, `kept_test.go`, `trash_*_test.go` | not audited | |
| Git conflict help: show, keep a side, open in editor, ignore examples | n/a | n/a | ok: `git_service_test.go` | not audited | |
| Git merge driver install | n/a | n/a | ok (was missing): `git_service_test.go` | not audited | refused when the flowi tool is not on PATH (nothing written), outside a repository, or on a row that is not a broken file; installed once, line not duplicated (uses the git program, skipped if absent) |
| Collection manager: mount, new, open Arazzo/bundle/example, relocate, save/discard draft, unmount, repo advice | n/a | n/a | ok (was partial): `manager_settle_test.go`, `vm/manager_test.go`, `vm/repoadvice_test.go` | not audited | each refusal returns to the caller; advice list is never null |

## Blueprints, examples, flowi overlays

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Blueprint library listing, where a flow would go | n/a | n/a | ok: `other_services_test.go` | not audited | |
| Make a flow from a template, save its source, customise a built-in default, use hooks as the default | n/a | n/a | ok (all four were missing): `blueprints_service_test.go` | not audited | gone blueprint, refusal, built-in not editable, flow template refused as default, problems returned and nothing stored |
| Examples tab: list, new, edit, delete, duplicate, default flag | n/a | n/a | ok: `examples_service_test.go`, `vm/examples_test.go` | not audited | |
| Example schema: keep, edit a row, add new fields, drop; Beautify; Try; Feed; generate missing | n/a | n/a | ok (was missing at the bridge): `examples_service_test.go` | not audited | every node-taking call answers "not open" for a closed request |
| Example shapes and outcomes (HTTP, GraphQL, gRPC, publish, subscribe, reply, dataset) | n/a | n/a | ok (was partial): `vm/examples_test.go` | not audited | invariants checked for every shape; unknown status keeps its tone |
| Flowi overlays: pick, effective request, save as overlay, edit text, delete, uses, export as OpenAPI Overlay, save export | n/a | n/a | ok (was missing): `flowi_overlay_test.go`, `flowi_overlay_views_test.go`, `vm/overlay_test.go` | not audited | refusals reach the caller; exported file is written 0600; closed-tab calls no longer hang (bug 1) |
| Save impact: what an edit breaks before saving | n/a | n/a | ok (was missing): `vm/saveimpact_load_test.go`, `request_breaking_test.go`, `vm/saveimpact_test.go` | not audited | library failure never holds a save up |

## Canvas and flow-editing helpers

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Drop targets (card over a strip, unit onto a connector, request block) | n/a | n/a | ok (was partial): `canvas/drop_test.go`, `canvas/geometry_test.go` | not audited | dropping beside itself and into empty space give no slot |
| Wire preview ("take" path of a step's last run) | n/a | n/a | ok (was partial): `vm/flowwire_test.go`, `flow_service_test.go` | not audited | credential headers masked, bounds (30 children, 200 characters), bad paths |
| Condition cases and parallel branches: add, remove, set test | n/a | n/a | ok (was missing at the bridge; `window_flow_methods_test.go`): `flow_edit_lanes_test.go`, `vm/flowdoc_test.go` | not audited | MoveCase, Collapse, SaveAsBlueprint, SetFailRoute/SetAttach*, flow_edit_drop, SavedStepData still only reached through vm tests: owned by the flows audit |
| Card layout, palette, tracing exporter | n/a | n/a | ok: `card/*_test.go`, `palette/*_test.go`, `tracing/*_test.go` | not audited | |

## Added in this change

97 test functions, all in app Go (`-race` clean; bridge 79.8% to 82.9%, vm 86.5% to 87.5%, canvas 92.5% to 96.7%).

- bridge, welcome and shell: `welcome_service_test.go` (8), `settings_reset_test.go` (4), `system_service_test.go` (9),
  `tracing_test.go` (+3), `workspace_search_test.go` (2).
- bridge, tree: `workspace_actions_test.go` (14, includes reveal, inside, scratch flow, delete one history entry).
- bridge, git and manager: `git_service_test.go` (+4), `manager_settle_test.go` (+4).
- bridge, blueprints, examples, overlays: `blueprints_service_test.go` (10), `examples_service_test.go` (+6),
  `flowi_overlay_test.go` (10), `request_breaking_test.go` (2), `flow_edit_lanes_test.go` (3).
- vm: `flowwire_test.go` (+5), `examples_test.go` (+4), `saveimpact_load_test.go` (3).
- canvas: `drop_test.go` (+6).

## Bugs found and fixed

1. `bridge/flowi_overlay.go` (`FlowiOverlayDiff`, `SaveAsFlowiOverlay`) and `bridge/request_service.go` (`DeleteVersion`):
   on a request whose tab was closed, the call waited for an answer nobody would give, so the dialog hung for good
   (the `with` helper skips the callback for an unknown node). They now return "<node> is not open". Test:
   `TestRequestService_FlowiOverlay_Given_a_request_that_is_not_open_Then_each_call_says_so` (hangs without the fix).

## Needs a decision

- `bridge/flow_edit_drop.go`, `flow_edit_wire.go` (SetFailRoute, attach moves), `flow_savedrun.go`, `flow_run.go`
  (RunPart, CompareRuns, ClearRuns), `flow_debug.go` (Continue, SetDebugVar), `runner_service.go` (Reset, UseSuggestion),
  `schedules_service.go` (PreviewCron, NewToken), `env_service.go` (SetColour, SetExtends, Revert), `recorder_service.go`
  (Resume, Allow, SaveHAR), `request_live.go`, `request_edit.go` (SetBodyFormat, SetMultipart, SetJSONRPC...) have
  exported methods that no bridge test names. They belong to the flows, runs, env and requests audits; they were not
  duplicated here. Several are reached through vm tests, but not through the bridge wiring.
- `backend/*.go` is 5.7% covered and is a set of one-line adapters to lib; the lib behaviour is tested in lib. A
  contract test that each adapter calls the lib method it is named for would catch a wrong delegation, at the cost of a
  workspace per test. Not done.
- The `git` merge driver test needs the git program; it skips when it is absent (so a CI image without git silently
  loses it). Say if it should fail instead.
- Lint of `app` needs `frontend/dist`; not built here, see the check results in the report.

## Methods no test called

`backend/adapter_test.go` runs the adapter between the window and the library over a real temporary workspace:
environments and their groups, named authentications, folders and the trash, secrets, hook blueprints, mounting and
relocating, requests of every kind, flows, settings, statuses, schedules and the trigger token. The adapter's other
methods (notebooks, imports, spec copies, drift, overlays, streams, examples) are still only run through the fake
backend. `bridge/window_*_methods_test.go` cover the window-facing methods that had no test.

The window's ways of attaching a step to a request (`SetAttach`, `SetAttachAt`, `AddAttached`, `AddAttachedAt`,
`MoveAttachedBy` and the drag onto a request block) were removed: the app draws every step as a card, so none of them
could be reached. The `attach` field of a flow file is still read, checked and drawn in Mermaid exports.

The layout from before the cards (`canvas.Layout` without `WithCards`: strips, request blocks and `WithAttached`, with
the matching drawing in `Canvas.svelte`) is now run by tests only.
