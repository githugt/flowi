# Features in depth

The longer descriptions behind the [README](../README.md): what you can send, requests, flows and the tools around them. Where the file layout is concerned, see [Collection layout](collection-layout.md).

## What you can send

A GraphQL request is an HTTP request with a query, variables and an operation name. An answer with an `errors` list fails
the step even though the status is 200. A subscription opens a WebSocket (`graphql-transport-ws`), waits for the number of
events you set, and shows them like any other message request.

gRPC methods come from server reflection or `.proto` files. Databases and data files are queried with SQL, with values
passed as parameters, and queries only read unless you allow writes.

You can bring in what you already have: OpenAPI, AsyncAPI, OpenRPC, `.proto`, Arazzo, Postman, Bruno, Insomnia, Hoppscotch,
Thunder Client, HAR, `.http` files and curl commands.

## Requests

One editor covers every kind of request: `{{templates}}` from environments, secrets and generators, several **variants**
of a request, **hooks**, assertions on the answer, values extracted from it, pinned examples and a history of responses.
The collage above shows six real answers: an HTTP login whose token feeds the next step, a gRPC call found by server
reflection, an SQS message sent and read back, a NATS request that waits for its reply, a PostgreSQL query with a
parameter, and a SQL query over a CSV file.

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/api-explorer.png"><img alt="The request editor with a response" src="../app/docs/images/api-explorer.png"></picture>

A **message request** can send, receive, or both. It subscribes first, sends, then collects the reply, so nothing is
missed. Set how many messages to wait for and a timeout, filter them with a condition, and check or extract values from
them as you would from an HTTP response. A WebSocket or SSE request has an Auth tab like an HTTP one (none, bearer,
basic, an API key, OAuth 2.0, a JWT, a client certificate, or a named authentication): the credential goes on the
connection when it opens, and is masked everywhere it could show.

![Receiving server-sent events, with message requests for each protocol in the tree](../app/docs/images/async-messages.png)

A **scenario** is a named set of changes you lay over a request when you send it: the same call as a VIP customer, over a
slow connection, or with a bad token. Flowi shows what it changes before it writes anything. (Scenarios are stored as
`overlays/*.flowi-overlay.yaml` and the CLI still calls them overlays; an **OpenAPI Overlay** is a different thing, a file
that edits an API description.)

## Flows

Drag steps onto the canvas, wire them together and press Run. Steps can be requests, asserts, conditions, delays,
subflows, webhooks and more. Dotted arcs show which values pass from one step to the next, and each step turns green or
red as it runs. Open any step to see what it sent and what came back, or run only part of the flow.

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/flow-editor.png"><img alt="A flow after a run: a loop that runs its steps three times, two at a time, and two branches run together" src="../app/docs/images/flow-editor.png"></picture>

The flow above signs in, probes the API three times with a **batch**, polls with **run until** the answer says `ready`,
and asserts the result. Loops are boxes: the steps inside repeat, and the run log shows every round.

Every step has **outcomes**: success and failure to begin with, and you can add your own, such as "401" or "slow". Drag
from an outcome to the step that should run when it happens, so a failed login can lead somewhere instead of stopping
the run. The **Analyze** menu runs a flow across a matrix of environments and scenarios, checks that another user cannot
reach what the flow made, looks for drift, and draws a sequence diagram of the last run. **Run in CI…** in the Run
menu shows the command, a JUnit report option, GitHub Actions and GitLab CI jobs and the secrets a job needs.

Every flow is also a readable file you can edit in the **Code** view, written as an
[Arazzo](https://spec.openapis.org/arazzo/latest.html) workflow so that other tools can read it. Flows export to Arazzo
and Mermaid.

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/arazzo-code.png"><img alt="The Arazzo file view of a flow" src="../app/docs/images/arazzo-code.png"></picture>

## Replayer

The replayer serves your saved responses as a local API, so a front end can work before the back end exists. Point it at
a real API in *record* mode and it forwards each call, saves the answer and turns calls it has not seen into new
requests. It can also misbehave on purpose, to test retries and error handling: answer a share of calls with an error,
drop the connection or add a delay. A single call can ask for it with a header, such as `X-Flowi-Fault: error:418`.

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/replayer.png"><img alt="The replayer answering calls from saved examples, a share of them with an injected fault" src="../app/docs/images/replayer.png"></picture>

## Scheduler

Run flows on a cron schedule, each with its own time zone, from the app or without a window with `flowi serve`. The same
server starts a flow when it receives an HTTP call with a trigger token. The screen draws the next runs on a 24-hour
timeline.

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/scheduler.png"><img alt="Schedules, the next 24 hours and the HTTP trigger" src="../app/docs/images/scheduler.png"></picture>

## Blueprints

Blueprints are templates. Flow blueprints give you a whole flow to copy and adapt. Hook blueprints give you the steps
you add to many requests, such as signing in first or cleaning up after. Start from one, or save what you built as a
blueprint.

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/blueprints.png"><img alt="The blueprints screen" src="../app/docs/images/blueprints.png"></picture>

## Drift checking

Flowi learns a schema from the responses it sees. **Check drift** runs a flow and compares every response with it, and
sorts the differences into *missing* (a required field is gone), *changed* (a field has another type) and *new* (a field
the schema does not know). When a change is intended, press **Accept** and the next check measures against the new
shape. The dialog also gives the command that runs the same check in CI.

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/drift-check.png"><img alt="A drift check: a missing field and a changed type, with Accept and the CI command" src="../app/docs/images/drift-check.png"></picture>

## Collection governance

Keep a growing collection in order, and catch mistakes while you work.

- **Statuses and tags.** Mark requests, flows and folders as `planning`, `in-development`, `review`, `testing` or
  `production`, and add tags. Both are inherited from the folder. Filter the sidebar with `status:` and `tag:`, and group
  a collection's endpoints by path, tag, folder or status.
- **Secret and credential checks.** Flowi flags a declared secret with no value, a credential typed straight into a
  request instead of a secret (`FLW-LINT-004`), credentials sent over plain `http` (`FLW-LINT-005`), a secret about to
  go to a host it is not allowed for (`FLW-SEC-005`), and secrets in an environment file that ships with the collection
  (`FLW-SEC-006`).
- **API description checks.** Lint rules for imported and generated descriptions, and a warning when a response carries
  `Deprecation` or `Sunset` headers.
- **Impact, coverage and access.** See what uses a request and whether it still fits, how much of an API description
  your flows exercise, and whether another user can reach what a flow made.

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/collection-status.png"><img alt="A collection's endpoints grouped by status, with the kind of each request" src="../app/docs/images/collection-status.png"></picture>

## Also included

- **Named authentication.** Define "staging admin" or "partner API" once in the collection's `auths` folder and pick it
  on any request, including a WebSocket or SSE one.
- **Authentication schemes.** Besides bearer tokens, basic auth and API keys, a request can sign in with OAuth 1.0a or
  2.0, a JWT, Digest, AWS Signature v4, Hawk, NTLM, DPoP, an HTTP message signature (RFC 9421) or a client certificate
  (mTLS).
- **Environment comparison.** See every variable of several environments side by side, with differences and gaps
  marked. A secret shows only whether it has a value, never the value.
- **Schema generation.** Flowi writes an OpenAPI or AsyncAPI description from your requests and the schemas it learned.
- **OpenTelemetry tracing.** Send traces of your runs to a collector over OTLP/HTTP. It is off by default and never
  includes bodies, headers or secrets.
- **Encrypted vault.** Secrets are stored encrypted, with the key in the operating system's keychain, and masked
  wherever they could show.
- **Safe imports.** An import shows a preview of every file and writes nothing until you confirm. Credentials become
  secrets, never text in a file.
- **Runner.** Choose Run… on a collection, a folder, a request, a flow or a group of tabs, tick and order the steps, and
  run them. The result lists every iteration and each call in the order it happened; click a call to read what was
  sent and what came back.
- **Tab groups.** Name and colour tabs that belong together, fold them into one chip when you need the room, and run
  them from the group's menu. Folding keeps the tab you are on in view.
- **Simple or Advanced.** One switch in the status bar: Simple shows what you need to send a request and read the
  answer, Advanced every control and detail.

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/env-compare.png"><img alt="Environments side by side: a secret shows only whether it has a value" src="../app/docs/images/env-compare.png"></picture>
