# 0027: Recording is its own tool: a proxy that holds calls until they are reviewed

- **Status:** Accepted
- **Date:** 2026-12-28
- **Builds on:** 0015 (serve), 0022 (families and datasets), the HAR importer

## Context

The replayer can record: `--record URL` forwards each call, saves the answer in the workspace data dir and turns a call
nothing matches into a new request. It works, but it is a mode of a mock server. The screen is called "Replayer", its
record settings sit among latency, faults and strict mode, and a call is saved the moment it arrives, so a noisy session
(health checks, preflights, one call too many) leaves requests the person has to delete afterwards. The replayer and the
recorder also share one server and one port, so they cannot run together.

## Decision

- **A recording is a `recording.Session`** (`lib/serve/recording`): an HTTP proxy that forwards each call to one upstream,
  answers with the real response, and **holds** every call in memory. Nothing is written to a collection while it runs.
  It is separate from `replay.Handler`, so it has its own port and runs beside the replayer.
- **What to keep is decided afterwards, and can be changed while recording.** The session derives, from the held calls:
  - a state for each call: kept, ignored (with the rule that ignored it), not supported (WebSocket upgrade, event
    stream) or failed (the upstream did not answer). Rules are read when the state is asked for, so adding a rule applies
    to the calls already held, and removing one gives them back;
  - the requests those calls make, grouped by method and path with ids as `{{id}}` (the HAR importer's grouping, exported
    as `har.EndpointOf`), each with a name, a folder and the statuses seen;
  - edits the person made to those requests: a name, a folder, a status, a removal. An edit is kept against the
    request's key, so later calls to the same endpoint keep it.
- **Ignore rules are sentences about one thing each**: the method, the path (starts with, ends with, contains, matches, is), the status,
  or the response type. Each comparison has its opposite ("is not", "does not contain"), and the method, status and type
  also take a list ("includes GET, HEAD"), so "keep only GET" is the rule "Method is not GET". They never read headers or bodies, so a word in a body cannot ignore a call. Two rules are
  built in and can be switched off: *CORS preflight* (an OPTIONS call carrying `Access-Control-Request-Method`) and
  *static files* (the answer is an image, style, script or font). Ignored calls are still forwarded; they are held
  under Ignored and can be added back.
- **Removing a request** ignores that endpoint with the reason "removed by you", so later calls do not bring it back,
  and the person can undo it from Ignored.
- **Keeping is the HAR importer.** `Session.Keep` writes the kept calls as a HAR document and imports it, so ids,
  credentials (placeholders, never values), request bodies and the optional flow of the session are the importer's, not
  a second implementation. `har.ImportWith` gains options: the folder, a namer, and examples for each status.
  Each id in a path is also a variable of the request (`id: 7`, the first call's value), so a kept request can be sent.
  A credential in a file is only ever a `{{secret.name}}` placeholder; the session holds the values the calls carried in
  memory only, and when the person chooses an environment in the review, Keep declares each as a secret of it and stores
  the value in the vault (`Session.SecretValues`). A secret that cannot be stored is reported and the requests are kept.
- **Requests that are one endpoint form a set, with a base.** The requests of one method and path (the host does not
  count; a variable segment is "any one segment") on any host, the request the collection has for it, and the other looks
  at it that the calls of one endpoint make (*variations*: calls whose body or query differs apart from ids and times) are a
  set. The base is the collection's request when it has one; otherwise the first recorded request, or the one the person
  makes the base. Every other member has an action: leave out, keep as a request of its own (never at a taken path), keep
  its answers as examples of the base, add as a version of the base, add as a scenario (an overlay holding only what
  differs), or replace what the base sends. The proposal is made by comparing what each sends with the base, field by
  field, ignoring ids, times and tokens: nothing differs, an example; a few values differ, a scenario; fields added,
  removed or of another type, or many values, a version. A schema cannot say that `vip` and `normal` are two cases of one
  field and not two different strings, so the person decides; a variation is left out until they do, since a different
  name or amount in each call is data and not a variant. `Session.Plan` returns the new requests (a `Result`) and the
  changes (`importers.RecordedChange`); `Workspace.KeepRecording` applies them.
- **A replacement keeps what the person wrote.** `MergeIncoming`: what comes in owns the wire (method, address, query,
  body, the headers it recorded apart from the ones a client adds by itself); the person owns the label, name, docs,
  authentication, variables they set, headers they added, a credential they pointed at their own secret, and an address
  that begins with a variable. The review lists what a replacement would change before it is made, and a keep that
  replaced requests or added versions can be undone from the message that follows it (`Workspace.UndoChanges`).
- **The same choices serve imports and saving.** The merge, the proposal, the preview and the undo are not about
  recordings, so they are named for what they do (`importers.Change`, `MergeIncoming`, `PreviewChanges`,
  `UndoChanges`, `AppliedChanges`), and a change says where it came from (`Source`) and whether the incoming
  documentation replaces the base's (`TakesDocs`: an imported description is the document's to update, a recording
  has none). An import plan lists its `Duplicates`: a request it would write that the collection has at the same
  file (a re-import) or at another (the same method and path shape). `ApplyOptions.Actions` chooses per request, by
  planned file: leave out, keep as a request of its own, version, scenario or replace; without one a request is
  written as planned, so `flowi import` is as it was and the window preselects the proposal (never a replacement).
  A re-import follows `Overwrite` and `SkipExisting` unless a request has an action. A request that is left out or
  changes another is dropped from the plan with its examples and schemas. Saving a try-out request asks the same
  when the collection already has the call (`Workspace.DuplicateOf`, `ApplyChange`); the try-out request goes to the
  trash.
- **Examples are optional and on by default.** Each distinct status of an endpoint with a JSON answer becomes
  `<request>.examples/<status>.json`, with the importers' redaction of credential-looking keys applied. The replayer
  already serves them. They are in the collection, so they are committed and shared; bodies can still hold personal
  data, which the screen says.
- **Names**: a description of the API in the collection names an endpoint by its operation summary, else a rule from the
  method and path ("List orders", "Get an order"), else the method and path. The review shows which one it was.
- **Only HTTP and HTTPS are recorded.** A WebSocket upgrade is answered 501 and shown as not supported; an event stream
  is passed through unrecorded. Messaging and datasets are not proxied; a messaging *listener* is a later, separate tool.
- **Limits**: a body larger than `MaxBody` fails the call as it does in the replayer; a session holds at most
  `MaxCalls` calls and says so when it stops holding.

## Consequences

- The replayer's record mode stays as it is for `flowi serve --record`; the app's Replayer screen drops its Record
  section once the Record tool exists.
- The tool needs its own service in the app (a second server instance, its own port), a screen, a bar shown on every tab
  while a recording runs, and a review that is the Requests tab after Stop.
- Held calls live in memory only. A crash loses the session. The optional HAR file is the way to keep one.
