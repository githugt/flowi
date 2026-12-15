# Flowi

**Test your whole backend from one fast desktop app.** Send HTTP, GraphQL, gRPC, queue and broker messages, database queries and
file queries from the same editor, then chain them into flows that run unchanged in CI. Everything is plain YAML in
your own git repository, and secrets never leave your machine.

![Successful requests: HTTP, gRPC, SQS, NATS, PostgreSQL and a CSV file](app/docs/images/collage.png)

## What you can send

| HTTP | GraphQL | gRPC | Messaging | Databases | Data files |
|---|---|---|---|---|---|
| GET | Query | Unary | WebSocket | PostgreSQL | CSV |
| POST | Mutation | Server streaming | Server-Sent Events | MySQL | XLSX |
| PUT | Subscription | Client streaming | MQTT | MariaDB | Parquet |
| PATCH | Variables | Bidirectional streaming | Kafka | SQLite | Folder of files |
| DELETE | Named operations | gRPC-Web | AMQP 0-9-1 | | |
| HEAD | POST or GET | | AMQP 1.0 | | |
| OPTIONS | | | NATS | | |
| QUERY | | | Redis | | |
| Custom method | | | Amazon SQS | | |
| | | | Amazon SNS | | |
| | | | Azure Service Bus | | |
| | | | Google Pub/Sub | | |

A GraphQL request is an HTTP request with a query, variables and an operation name. An answer with an `errors` list fails
the step even though the status is 200. A subscription opens a WebSocket (`graphql-transport-ws`), waits for the number of
events you set, and shows them like any other message request.

gRPC methods come from server reflection or `.proto` files. Databases and data files are queried with SQL, with values
passed as parameters, and queries only read unless you allow writes.

You can bring in what you already have: OpenAPI, AsyncAPI, OpenRPC, `.proto`, Arazzo, Postman, Bruno, Insomnia, Hoppscotch,
Thunder Client, HAR, `.http` files and curl commands.

## Why Flowi

- **Checks that go past HTTP.** Publish an event and wait for the message it causes. Look in the database for the row
  your API wrote. Read a queue. These are requests like any other, so asserts, extracts and hooks work the same way on
  all of them.
- **Whole journeys, not single calls.** Log in, create something, wait for the event, verify it, clean up: draw it as a
  flow and run it with one click. The same file runs in CI with `flowi run`.
- **Fast, and not Electron.** Flowi is a native app with a Go core. It uses your system's own web view instead of
  shipping a copy of Chromium, so it starts quickly, stays light on memory, and big collections stay responsive.
- **Your files, your git.** Collections are plain YAML, so branches, reviews and merges work as they do for code. Flowi
  warns about credentials typed into a request and about secrets headed for the wrong host, before they reach a commit.
- **Built on open standards.** OpenAPI and its overlays, Arazzo workflows, AsyncAPI and OpenTelemetry are used directly,
  not replaced by a private format.
- **Tests without a framework.** A few clicks add an assert to a response. Hooks run before and after a request when you
  need more.

## Requests

One editor covers every kind of request: `{{templates}}` from environments, secrets and generators, several **variants**
of a request, **hooks**, assertions on the answer, values extracted from it, pinned examples and a history of responses.
The collage above shows six real answers: an HTTP login whose token feeds the next step, a gRPC call found by server
reflection, an SQS message sent and read back, a NATS request that waits for its reply, a PostgreSQL query with a
parameter, and a SQL query over a CSV file.

<picture><source media="(prefers-color-scheme: light)" srcset="app/docs/images/light/api-explorer.png"><img alt="The request editor with a response" src="app/docs/images/api-explorer.png"></picture>

A **message request** can send, receive, or both. It subscribes first, sends, then collects the reply, so nothing is
missed. Set how many messages to wait for and a timeout, filter them with a condition, and check or extract values from
them as you would from an HTTP response. A WebSocket or SSE request has an Auth tab like an HTTP one (none, bearer,
basic, an API key, OAuth 2.0, a JWT, a client certificate, or a named authentication): the credential goes on the
connection when it opens, and is masked everywhere it could show.

![Receiving server-sent events, with message requests for each protocol in the tree](app/docs/images/async-messages.png)

A **scenario** is a named set of changes you lay over a request when you send it: the same call as a VIP customer, over a
slow connection, or with a bad token. Flowi shows what it changes before it writes anything. (Scenarios are stored as
`overlays/*.flowi-overlay.yaml` and the CLI still calls them overlays; an **OpenAPI Overlay** is a different thing, a file
that edits an API description.)

## Flows

Drag steps onto the canvas, wire them together and press Run. Steps can be requests, asserts, conditions, delays,
subflows, webhooks and more. Dotted arcs show which values pass from one step to the next, and each step turns green or
red as it runs. Open any step to see what it sent and what came back, or run only part of the flow.

<picture><source media="(prefers-color-scheme: light)" srcset="app/docs/images/light/flow-editor.png"><img alt="A flow after a run: a loop that runs its steps three times, two at a time, and two branches run together" src="app/docs/images/flow-editor.png"></picture>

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

<picture><source media="(prefers-color-scheme: light)" srcset="app/docs/images/light/arazzo-code.png"><img alt="The Arazzo file view of a flow" src="app/docs/images/arazzo-code.png"></picture>

## Replayer

The replayer serves your saved responses as a local API, so a front end can work before the back end exists. Point it at
a real API in *record* mode and it forwards each call, saves the answer and turns calls it has not seen into new
requests. It can also misbehave on purpose, to test retries and error handling: answer a share of calls with an error,
drop the connection or add a delay. A single call can ask for it with a header, such as `X-Flowi-Fault: error:418`.

<picture><source media="(prefers-color-scheme: light)" srcset="app/docs/images/light/replayer.png"><img alt="The replayer answering calls from saved examples, a share of them with an injected fault" src="app/docs/images/replayer.png"></picture>

## Scheduler

Run flows on a cron schedule, each with its own time zone, from the app or without a window with `flowi serve`. The same
server starts a flow when it receives an HTTP call with a trigger token. The screen draws the next runs on a 24-hour
timeline.

<picture><source media="(prefers-color-scheme: light)" srcset="app/docs/images/light/scheduler.png"><img alt="Schedules, the next 24 hours and the HTTP trigger" src="app/docs/images/scheduler.png"></picture>

## Blueprints

Blueprints are templates. Flow blueprints give you a whole flow to copy and adapt. Hook blueprints give you the steps
you add to many requests, such as signing in first or cleaning up after. Start from one, or save what you built as a
blueprint.

<picture><source media="(prefers-color-scheme: light)" srcset="app/docs/images/light/blueprints.png"><img alt="The blueprints screen" src="app/docs/images/blueprints.png"></picture>

## Drift checking

Flowi learns a schema from the responses it sees. **Check drift** runs a flow and compares every response with it, and
sorts the differences into *missing* (a required field is gone), *changed* (a field has another type) and *new* (a field
the schema does not know). When a change is intended, press **Accept** and the next check measures against the new
shape. The dialog also gives the command that runs the same check in CI.

<picture><source media="(prefers-color-scheme: light)" srcset="app/docs/images/light/drift-check.png"><img alt="A drift check: a missing field and a changed type, with Accept and the CI command" src="app/docs/images/drift-check.png"></picture>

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

<picture><source media="(prefers-color-scheme: light)" srcset="app/docs/images/light/collection-status.png"><img alt="A collection's endpoints grouped by status, with the kind of each request" src="app/docs/images/collection-status.png"></picture>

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

<picture><source media="(prefers-color-scheme: light)" srcset="app/docs/images/light/env-compare.png"><img alt="Environments side by side: a secret shows only whether it has a value" src="app/docs/images/env-compare.png"></picture>

## Folder structure

Flowi keeps three kinds of things in three places, and it matters which is which:

- **A collection** is plain files in a folder of your choice. This is what you commit and share through git.
- **The workspace** is yours: your settings, your environments, the encrypted vault, your drafts and trash. It lives in
  Flowi's config folder and is never part of a collection.
- **What runs produce** (saved responses, run reports, cookies, unsaved edits) lives in the workspace's `data` folder,
  one per collection, so that `git add -A` never picks up half-typed tokens or a response with a secret in it.

The files Flowi owns (a collection, request, folder, flow, environment, named authentication, blueprint and the settings)
have a schema in [`lib/schema`](lib/schema), which editors can use for completion.

### A collection (commit this)

```text
my-collection/
├─ flowi.yaml                       the collection: id, name, description, variables, statuses, settings, hooks, dependencies
├─ ignored-problems.yaml            problems this collection chose not to be told about
├─ requests/
│  ├─ _folder.yaml                  a folder's settings, hooks, order, tags and status; they apply to everything below it
│  ├─ login.req.yaml                one request, with every version of it
│  ├─ login.schemas/                schemas Flowi learned: <version>-<status>.json, <version>-request.json
│  ├─ login.examples/               pinned responses: <status>.json, <version>-<status>.json
│  └─ auth/
│     ├─ _folder.yaml
│     └─ refresh.req.yaml
├─ flows/
│  ├─ _folder.yaml
│  ├─ checkout.arazzo.yaml          one flow, written as an Arazzo workflow
│  └─ checkout.layout.yaml          where its steps sit on the canvas; not part of the flow itself
├─ environments/                    environments that ship with the collection (yours are in the workspace)
│  └─ staging.yaml
├─ auths/
│  └─ partner-api.auth.yaml         a named authentication
├─ blueprints/
│  └─ two-calls.blueprint.yaml      a flow or hook blueprint
├─ overlays/
│  └─ vip.flowi-overlay.yaml        a scenario, laid over a request when it is sent
├─ descriptions/
│  ├─ requests.openapi.yaml         written by Flowi from the requests, rewritten after every change: do not edit
│  ├─ requests.asyncapi.yaml        the same for message requests
│  ├─ pets.openapi.yaml             a document an import kept (also .asyncapi.yaml, .openrpc.json)
│  ├─ pets.overlay.yaml             overlays kept with it, applied in order: .overlay.yaml, .overlay-2.yaml, ...
│  ├─ pets.edits.overlay.yaml       Flowi's own edits to it, such as wording edited in the app; applied last
│  ├─ pets.files/                   files the document refers to
│  └─ lint.yaml                     how seriously each API description rule is taken
└─ protos/                          .proto files kept by a gRPC import
```

- **Only these names are read.** A `.yaml` file in `requests/` or `flows/` that does not end in `.req.yaml` or
  `.arazzo.yaml` is reported as unrecognised, and a file in any other folder is ignored (apart from the ones above).
  Editor lock and backup files and `.git` are skipped.
- **Names.** A request or flow file is named after it, using letters, digits, `.`, `_` and `-`. Typed with spaces
  ("Sign up journey"), the request keeps its name and the file takes dashes (`Sign-up-journey.req.yaml`). The name of an
  authentication or an environment is its file name, and may have a single space inside while the setting
  `names.spaces` is on (it is by default).
- **Ids.** Each request, flow, environment and collection has an id in its file. A request keeps its id when it is moved
  or renamed, and the data in the workspace follows the id, not the path.
- **Folders** are real folders, and a folder is only what its name says. Two have a purpose in the code: the replayer
  puts calls it recorded in `requests/recorded/`, and a gRPC import goes under `requests/grpc/`. Any other folder,
  such as `flows/hooks/` in the example collection, is only a way to keep things in order.
- **Deleting or moving requests never touches `descriptions/`.** A document is the source of many requests and is what
  Update and Save work from, so it stays until you remove it from the collection page.

### The workspace (yours, not committed)

```text
~/.config/flowi/                    the config folder (FLOWI_CONFIG_DIR changes it; the system's own config folder on macOS and Windows)
├─ settings.yaml                    your personal settings
└─ workspaces/<name>/
   ├─ workspace.yaml                the collections mounted (id and path), schedules, environment groups, workspace settings
   ├─ environments/<name>.yaml      your environments, seen by every collection of the workspace
   ├─ vault.enc                     the encrypted secrets (made when the first secret is saved)
   ├─ users/default/                what belongs to the person using the app (one user for now, the folder is ready for more)
   │  ├─ drafts/                    collections not saved to a folder of their own yet
   │  │  ├─ scratch/                Scratch, where a request starts
   │  │  └─ <id>/                   any other draft collection: the same layout as above
   │  ├─ trash/<id>/                item.json and files/: what was deleted and can be restored
   │  ├─ kept/                      unsaved flow edits kept when the app quit
   │  └─ session/                   open tabs, sidebar state and what you have already been shown
   └─ data/<collection id>/         what a collection's runs produce, below: one folder per collection, whoever uses it
```

Folders appear when there is something to put in them: a new workspace has no `vault.enc` until a secret is saved, and
no `trash/` or `kept/` until something is deleted or kept. `users/` holds your own state (drafts, trash, which tabs
are open), so it would differ between people sharing a workspace; `data/` holds what a collection produced and is
found by the collection's id, so it follows the collection wherever its folder is mounted.

### What runs produce

```text
data/<collection id>/
├─ edits/<request id>.yaml          a request's unsaved edit, kept out of the request file
├─ responses/<request id>/<version>/last.json     saved responses, and <name>.json for the ones you keep
├─ runs/<flow id>/<run id>.json     the report of each flow run
├─ cookies/jar.json                 the cookies of the collection (only with cookies.storage: file, the default)
├─ access/<flow id>.json            the last access check of a flow
├─ activity/requests/<id>.json      when a request was first opened here (and flows/<id>.json for a flow)
└─ downloads/<request id>/          response bodies streamed to disk
```

### Sensitive data

A session cookie or a token in a saved response is as good as a password until it expires, so what is kept is yours to
choose. The cookie jar is a plain file that only you can read (mode `0600`), and it is outside your collections, so it is
not committed. The cookies are the one part with a choice, the setting
`cookies.storage`:

| Value | Where the cookies go | Trade-off |
| --- | --- | --- |
| `file` (default) | `data/<collection id>/cookies/jar.json` | They last between runs and between the app and the command line. Anyone who can read your files can read them, backups and synced folders included. |
| `encrypted` | the workspace vault (`vault.enc`) | Encrypted like a secret, so a send with cookies needs the vault unlocked. |
| `memory` | nowhere on disk | They last while Flowi runs. The command line starts without cookies each time. |

It is a user or workspace setting, never a collection one, so a collection you clone cannot lower it. Changing it moves
the cookies on the next send and deletes the plain file. Saved responses (`responses/`) are plain files whatever the
setting says; `responses.save: none` keeps them off disk.

### Keeping it stable

These names and folders are a contract: git history, other people's collections, editors and CI scripts depend on
them. Do not rename or move one, or change what it holds, without a migration for collections that already have it (the
`format` number in `flowi.yaml` and `min_version` exist for that) and without updating this section. A test
(`lib/layout_doc_test.go`) fails when the code starts using a file kind or folder this section does not mention.

## Install

Download the package for your system from the [releases page](https://github.com/githugt/flowi/releases).

- **macOS:** unzip `flowi-app_*_macos_arm64.zip` and open `flowi-gui.app`. The app is not notarized yet: right-click and choose Open the first time.
- **Windows 10 or later:** run `flowi-app_*_windows_amd64_setup.exe`. The installer is not signed yet, so SmartScreen warns first.
- **Debian 13 or Ubuntu 24.04 or later:** `sudo apt install ./flowi-app_*_linux_amd64.deb`
- **Fedora:** `sudo dnf install ./flowi-app_*_linux_amd64.rpm`
- **Arch, CachyOS, Manjaro:** `sudo pacman -U flowi-app_*_linux_amd64.pkg.tar.zst`

The command is `flowi-app`. To build it yourself, see the [app README](app/README.md), which also lists what the
window needs on Linux.

To try it with data, choose **Try the example** on the welcome or home screen, or in the sidebar. Flowi opens a small
collection, starts its demo server and selects its environment, so its flows run at once. The server stops when the app
quits. From the command line, mount the example collection in [`lib/examples`](lib/examples) and start its demo server
by hand, as the [library README](lib/README.md) describes.

## Command line and library

**[`cli/`](cli)** is the `flowi` command, one static binary. It runs the same collections and flows in CI or on a server:
`flowi send` and `flowi run` (with JUnit, JSON, Markdown and HTML reports), `flowi drift`, `flowi impact`, `flowi coverage`,
`flowi access`, `flowi secret check` to fail early on a missing secret, `flowi import` and `flowi export`, `flowi serve`
for schedules, triggers and the replayer, and `flowi merge-driver install` so that git can merge flow files.

**[`editors/vscode/`](editors/vscode)** is a thin VS Code extension over the CLI: Send and Run CodeLens, validation problems from `flowi validate`, and the JSON Schemas for YAML completion.

```bash
go install github.com/githugt/flowi/cli/cmd/flowi@latest
flowi run user-creation --env staging --report junit=report.xml
```

**[`lib/`](lib)** is the Go library both are built on: collections, requests, flows, transports, the vault and the
importers, with no user interface and no cgo, for embedding in your own programs. See its [README](lib/README.md) and
the [development guide](lib/docs/development.md).

## Working in the repository

`go.work` links the three modules, so a change in `lib/` shows up in `cli/` and `app/` straight away. From the root:

```bash
just run         # start the app
just check       # tidy, lint and test every module
```

Each part is tagged on its own, with its folder as a prefix: `lib/v0.4.1`, `cli/v0.4.1-alpha.1`,
`app/v0.4.1-alpha.1`. A `cli/` or `app/` tag builds and publishes that part's release.

## Licence

The app and the command line are AGPL-3.0-or-later and the library is Apache-2.0. Each folder's `LICENSE` file applies
to that folder.
