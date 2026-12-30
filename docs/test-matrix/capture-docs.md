# Test matrix: message capture and forwarding, notebooks, documentation, data

Domain: recording and forwarding messages, destinations, notebooks, the docs site, the response workbench, the resource
ledger, data tables and dataset requests, examples per documented response, welcome and home views.
Base commit `f0f3dcb`. Cells: `ok`, `partial: <gap>`, `missing`, `n/a`. A cell says what it was **after** this change;
"was" names what it was before when this change moved it.

## Recording and forwarding messages

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Capture a stream (max, for, ended, into CSV) | ok: `streams_api_test.go`, `streams_negative_test.go` | ok: `app/stream_test.go`, `stream_replay_test.go` (was partial: no `--for`, no unknown request) | ok: `vm/capture_test.go`, `bridge/request_capture_test.go` | ok: `response/capture.test.ts` | |
| A request that does not listen is refused before it is sent | ok (was missing; bug) | ok | n/a | n/a | |
| Capture file never holds a credential (header, JSON field) | ok (was partial: `X-Api_Key` leaked) | ok | ok | n/a | |
| Capture file CSV round trip (commas, quotes, lines, seq, key) | ok (was partial) | ok | ok | n/a | |
| Capture file refused outside the collection, before listening | ok (was wrong order; bug) | ok | ok: `vm/capture_test.go` | n/a | |
| Forward (order, unchanged text, masked secret skipped, failures listed) | ok | ok | n/a | n/a | Destination looked up before listening (bug) |
| Dry run and validity per destination (JSON destination) | ok: `streams_validity_test.go` | ok: `streamreport_test.go`, `stream_replay_test.go` | ok: `vm/capture_gaps_test.go` | ok | |
| Progress and Stop on a send | ok (was missing) | n/a (Ctrl-C) | ok: `vm/capture_stop_test.go` (was missing: Stop and Discard during a send) | ok: `capture.test.ts` "a send under way" | vmtest fake now honours a stopped send |
| Replay from a capture file | ok | ok (was missing) | ok: `FileReplay` in `vm/capture_gaps_test.go`, `vm/capture_stop_test.go`, `bridge/request_capture_gaps_test.go` | ok | |
| Edit a recording (untick, edit, add, remove, undo, save) | n/a | n/a | ok: `vm/capture_test.go`, `bridge/request_capture_controls_test.go` (was partial: bridge stop/remove/undo/discard/dismiss untested) | ok | |
| Recording limits and progress bar | n/a | n/a | ok: `vm/capture_progress_test.go` (was partial: percent and stop text untested) | ok | |
| Use a recording as data | n/a | n/a | ok: `vm/capture_gaps_test.go`, `bridge/request_capture_gaps_test.go` | ok | |

## Destinations

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| List and save (duplicate name, unknown request, unknown collection, empty list) | ok: `destination_api_test.go`, `destination_negative_test.go` (was partial) | ok: `destination_ledger_test.go` (was missing) | ok: `bridge/destinations_service_test.go`, `vm/destinations_test.go` | ok: `destinationsscreen.test.ts` | |
| Test send (accept, refuse, unreachable, request kind) with no address or secret in the message | ok (was partial) | ok (was missing) | ok | ok | |

## Notebooks

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Create (steps, howto, blank), name taken, bad step | ok: `notebook_edit_api_test.go`, `notebook_edit_negative_test.go` | ok: `app/notebook_test.go`, `notebook_negative_test.go` (name taken exits 2, was 4) | ok: `bridge/notebooks_service_errors_test.go` (was missing: New, SaveText, HTML) | ok: `notebooklists.test.ts` | |
| Edit blocks (set, add, remove, needs) incl. bad index, missing notebook, path out | ok (was partial) | n/a | ok | ok: `notebookscreen.test.ts` | |
| Run (values between blocks, only, stop, write, cancel, flow block) | ok: `notebook_api_test.go`, `notebook_results_test.go` | ok: `--block`, `--stop` added | ok: `notebooks_service_test.go` | ok | |
| Credentials never written to a page (JSON, form body, values) | ok (was partial: `api_key` forms and long multibyte values) | ok | n/a | n/a | |
| Move, duplicate, delete to Trash, restore | ok | n/a | ok (errors in words, no announcement on failure: was missing) | ok: `notebookmenu.test.ts`, `trashrowwiring.test.ts` | |
| Links between pages, HTML export | ok: `notebook_api_test.go` | ok: export, `--html` | ok | ok | |
| Cells and parsing (`internal/notebook`) | ok: `notebook_test.go`, `edit_test.go`, `cells_test.go` | n/a | n/a | n/a | `Kind`, `Target`, `WithBlock`, `SavedText` have no direct test; reached through the facade |

## Documentation site

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Generate (index, request, flow, notebook pages, links, determinism) | ok: `internal/docsite/docsite_test.go` | ok: `app/notebook_test.go` (export docs) | ok: `bridge/docs_service_test.go` | ok | |
| Credentials never published (headers, query, form, JSON body, URL, notebook blocks) | ok: `docsite_leak_test.go` (was wrong: see bugs) | ok: `notebook_negative_test.go` | n/a | n/a | |
| Write to folder (replace same path, keep other files, path escape refused) | ok: `notebook_api_test.go` | ok (was missing: other files kept, unknown collection) | ok: `vm/docspublish_test.go` | ok: `publishdocsdialog.test.ts` | |
| Publish docs dialog | n/a | n/a | ok | ok | `DocsDone` untested in vm |
| Per-request docs and pinned examples | ok | ok | ok | ok | |
| Docs search | n/a | n/a | n/a | n/a | The site has no search; none found in the code |

## Workbench, ledger, data

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Workbench (SQL, JSONPath, join, chart, limit, write refused, bad body) | ok: `workbench_api_test.go`, `workbench_bodies_test.go`, `internal/respquery` | n/a | ok: `bridge/workbench_service_test.go`, `vm/workbench_test.go` | ok: `workbenchscreen.test.ts` | `vm/workbench.go` `sectionConfigured` at 53% |
| Resource ledger list | ok: `ledger_api_test.go`, `ledger_negative_test.go` (was partial) | ok: `destination_ledger_test.go` (was missing) | ok: `bridge/ledger_service_test.go` | ok: `ledgerscreen.test.ts` | |
| Ledger clean (removed, refused removal, secret, unknown run, stopped) | ok (was partial) | ok (was missing: usage errors, secrets, exit codes) | ok | ok | |
| Datatables and dataset requests (CSV, SQL) | ok: `datatables_api_test.go`, `dataset_api_test.go` | partial: `flowi data` (the run `--data` file) is in the run domain | ok: `bridge/datatables_test.go`, `dataset_test.go` | ok | not re-audited in depth |
| Examples per documented response | ok: `internal/respdocs` (`Statuses`, `null` file added) | n/a | ok: `vm/examples_documented_test.go`, `bridge/examples_service_test.go` | ok: `exampleswiring.test.ts` | |
| Welcome and home views | n/a | n/a | partial: `bridge/welcome_service.go` Dismiss, DismissUpgrade, TurnOffAnnouncements, ChooseTelemetry are thin pass-throughs to tested `vm` code, without a bridge test; `vm/homedrafts.go` `SaveDrafts` 0% | ok: `lib/home/*.test.ts`, `homeneeds.test.ts` | |

## Added in this change

- lib (Go): `streams_negative_test.go` (15: stop part way, unknown request, no messages, failures counted in progress,
  dry replay, missing/empty file, CSV round trip, header redaction, path refused before listening, unreachable server,
  send-only request refused, forward to a missing destination, forward `--into`, JSON destination); `ledger_negative_test.go`
  (5); `destination_negative_test.go` (5); `notebook_results_test.go` (7); `notebook_edit_negative_test.go` (7);
  `workbench_bodies_test.go` (4); `internal/docsite/docsite_leak_test.go` (4 tests, 20 cases); `internal/respdocs` (2).
- cli: `app/stream_replay_test.go` (8), `app/destination_ledger_test.go` (8), `app/notebook_negative_test.go` (10),
  exit-code cases in `internal/cli/exitcode_test.go` (5).
- app Go: `vm/capture_stop_test.go` (9), `vm/capture_progress_test.go` (3), `bridge/request_capture_controls_test.go` (3),
  `bridge/notebooks_service_errors_test.go` (5). `vmtest/streams.go` gained `StreamBefore` and honours a stopped send.
- front end: none needed; the capture, notebook, docs, ledger, destination, workbench and home components already have tests
  (all 406 tests of those folders pass).

## Bugs found and fixed

1. `lib/internal/docsite/docsite.go`: the published site showed typed credentials in a header, query parameter or form
   field named `api_key`, `private_key`, `x-jwt`, `pwd` (the name list only knew dashes and a few words); in the
   address line (`?api_key=...`, `user:password@host`); in a JSON body that holds a `{{template}}` outside a string; and in
   `with:` of a notebook block. Now uses `credname.Sensitive`, and redacts the URL, loose JSON and notebook blocks.
2. `lib/streams_api.go` and `lib/notebook_api.go`: capture files and notebook pages used the narrower
   `engine.LooksLikeCredential` (an `X-Api_Key` header or an `api_key` form field was kept); now `credname.Sensitive`.
3. `lib/notebook_api.go` `valueStrings`: a value over 200 bytes was cut inside a UTF-8 character, leaving invalid text
   in the page.
4. `lib/streams_api.go` `Capture`: an `--into` path outside the collection was refused only after the listening, so the
   messages were lost; now refused first.
5. `lib/streams_api.go` `Forward`: a mistyped destination was found after the listening; now first.
6. `lib/streams_api.go` `Capture`: a request that does not listen was sent to find out (a capture of a send request
   published its message, of an HTTP request called it); now refused before sending with `ErrStreamNotMessages`.
7. `cli/internal/cli/exitcode.go`: notebook name taken, no such notebook, bad notebook name or block, a capture file
   outside the collection or not a capture, and a request that does not receive messages exited 4 (system failure);
   now 2 (usage).

## Needs a decision

- `engine.LooksLikeCredential` is narrower than `internal/credname` (no underscores, `pwd`, `jwt`, `signature`, names
  ending in `key`). Still used by `engine/reportrequest.go`, `engine/credentials.go`, `serve/replay/capture.go`,
  `mcp_docs_notebook.go`, `mcp_docs_edit.go`. Making it call `credname` would redact more in those places.
- `flowi notebook ls --output json` prints Go field names (`Name`, `Rel`, `Blocks`, `Problems`), unlike
  `destination ls` and `ledger ls`, which have a stable lower-case shape.
- Docs site: a text body (`Body.Text`) and a GraphQL query are shown as written; a credential typed in them is not found
  by name. Redacting free text needs a policy.
- `stream replay` of a file that does not exist exits 4 (an I/O error wrapped without a sentinel); arguably a usage error.
- `lib/streams_api_test.go` `TestStreamsForward_Given_dry...` uses a real `time.Sleep(100ms)` to show nothing was sent.
