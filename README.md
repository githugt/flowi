<p align="center">
  <img src="app/docs/images/flowi-intro.svg" width="900" alt="Go with the flow. Every protocol, backed by open standards. The f of Flowi's icon turns into a long boat of paddlers">
</p>

<h1 align="center">Flowi</h1>

<p align="center">
  <b>Test your whole backend from one fast desktop app.</b><br>
  Send HTTP, GraphQL, gRPC, queue and broker messages, database queries and file queries from the same editor,<br>
  then chain them into flows that run unchanged in CI.
</p>

<p align="center">
  <a href="https://github.com/githugt/flowi/actions/workflows/app.yml"><img alt="app" src="https://github.com/githugt/flowi/actions/workflows/app.yml/badge.svg?branch=master"></a>
  <a href="https://github.com/githugt/flowi/actions/workflows/cli.yml"><img alt="cli" src="https://github.com/githugt/flowi/actions/workflows/cli.yml/badge.svg?branch=master"></a>
  <a href="https://github.com/githugt/flowi/actions/workflows/lib.yml"><img alt="lib" src="https://github.com/githugt/flowi/actions/workflows/lib.yml/badge.svg?branch=master"></a>
  <img alt="Licence: AGPL-3.0 app and CLI, Apache-2.0 library" src="https://img.shields.io/badge/licence-AGPL--3.0%20%C2%B7%20Apache--2.0-5c92ff?style=flat-square">
  <img alt="Windows, macOS and Linux" src="https://img.shields.io/badge/Windows%20%C2%B7%20macOS%20%C2%B7%20Linux-555?style=flat-square">
</p>

<p align="center">
  <a href="#download"><b>Download</b></a> ·
  <a href="#what-you-can-send">What you can send</a> ·
  <a href="#flows">Flows</a> ·
  <a href="#notebooks-and-the-workbench">Notebooks</a> ·
  <a href="#ai-assistants">AI assistants</a> ·
  <a href="#command-line-and-library">Command line</a> ·
  <a href="docs/features.md">Features in depth</a> ·
  <a href="docs/collection-layout.md">Collection layout</a> ·
  <a href="CONTRIBUTING.md">Contributing</a>
</p>

<p align="center">
  <img alt="The Flowi window with a request and its response, the flow editor behind it and a drift check in front" src="app/docs/images/showcase/hero.png" width="900">
</p>

Everything is plain YAML in your own git repository, and secrets never leave your machine.

## Why Flowi

| | |
|---|---|
| 🔌 **Checks that go past HTTP** | Publish an event and wait for the message it causes. Look in the database for the row your API wrote. Read a queue. These are requests like any other, so asserts, extracts and hooks work the same way on all of them. |
| 🧭 **Whole journeys, not single calls** | Log in, create something, wait for the event, verify it, clean up: draw it as a flow and run it with one click. The same file runs in CI with `flowi run`. |
| ⚡ **Fast, and not Electron** | A native app with a Go core. It uses your system's own web view instead of shipping a copy of Chromium, so it starts quickly, stays light on memory, and big collections stay responsive. |
| 📁 **Your files, your git** | Collections are plain YAML, so branches, reviews and merges work as they do for code. A token or password you type is saved as a secret for the environments you pick, and Flowi warns about credentials left in a request and about secrets headed for the wrong host, before they reach a commit. |
| 📐 **Built on open standards** | OpenAPI and its overlays, Arazzo workflows, AsyncAPI and OpenTelemetry are used directly, not replaced by a private format. |
| ✅ **Tests without a framework** | A few clicks add an assert to a response. Hooks run before and after a request when you need more. |

## Download

Take the package for your system from the **[releases page](https://github.com/githugt/flowi/releases)**. The app's releases are the ones named `app/v…`; the `cli/v…` ones are the command line tool.

| System | Package |
|---|---|
| **macOS** (Apple silicon) | unzip `flowi-app_*_macos_arm64.zip` and open `flowi-gui.app` |
| **Windows** 10 or later | run `flowi-app_*_windows_amd64_setup.exe` |
| **Debian 13, Ubuntu 24.04** or later | `sudo apt install ./flowi-app_*_linux_amd64.deb` |
| **Fedora** | `sudo dnf install ./flowi-app_*_linux_amd64.rpm` |
| **Arch, CachyOS, Manjaro** | `sudo pacman -U flowi-app_*_linux_amd64.pkg.tar.zst` |

> **First start:** the macOS app is not notarized yet (right-click and choose Open the first time), and the Windows installer is not signed yet, so SmartScreen warns first.

The command is `flowi-app`. To build it yourself, see the [app README](app/README.md), which also lists what the window needs on Linux.

**Try it with data:** choose **Try the example** on the welcome or home screen, or in the sidebar. Flowi opens a small collection, starts its demo server and selects its environment, so its flows run at once. The server stops when the app quits. From the command line, mount the example collection in [`lib/examples`](lib/examples) and start its demo server by hand, as the [library README](lib/README.md) describes.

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

You can bring in what you already have: OpenAPI, AsyncAPI, OpenRPC, `.proto`, Arazzo, Postman, Bruno, Insomnia, Hoppscotch, Thunder Client, HAR, `.http` files and curl commands. [More on each kind of request](docs/features.md#what-you-can-send).

## Requests

One editor covers every kind of request: `{{templates}}` from environments, secrets and generators, several **variants** of a request, **hooks**, assertions on the answer, values extracted from it, pinned examples and a history of responses. A **message request** subscribes first, sends, then collects the reply, so nothing is missed. A **scenario** is a named set of changes you lay over a request when you send it: the same call as a VIP customer, over a slow connection, or with a bad token, and Flowi shows what it changes before it writes anything.

## Flows

Drag steps onto the canvas, wire them together and press Run. Steps can be requests, asserts, conditions, delays, subflows, webhooks and more. Dotted arcs show which values pass from one step to the next, and each step turns green or red as it runs. Every step has **outcomes**, so a failed login can lead somewhere instead of stopping the run. A **Report** step tells Slack, Teams, PagerDuty or your own webhook how the run went, and a **Clean up** step removes what the run created, with a **ledger** of anything left behind.

<p align="center">
  <img alt="A flow after a run, with a loop that runs its steps three times and two branches that run together, and a drift check in front of it" src="app/docs/images/showcase/flows.png" width="900">
</p>

Every flow is also a readable file, written as an [Arazzo](https://spec.openapis.org/arazzo/latest.html) workflow so that other tools can read it. The **Analyze** menu runs a flow across a matrix of environments and scenarios, checks that another user cannot reach what the flow made, looks for drift, and draws a sequence diagram of the last run. [Flows in depth](docs/features.md#flows) · [Reporting](docs/features.md#reporting) · [Resource ledger](docs/features.md#resource-ledger).

## Serve it, schedule it

The **replayer** serves your saved responses as a local API and can break it on purpose to test retries. **Record** sits between your app and a real API and turns the calls into requests. The **scheduler** runs flows and notebooks on a cron schedule or from an HTTP trigger, from the app or with `flowi serve`, tells a **destination** when one fails, and shows when each is next due and how the last ones went. [Replayer](docs/features.md#replayer) · [Record](docs/features.md#record) · [Scheduler](docs/features.md#scheduler).

Smaller screens do one job each: send signed **webhooks** to your service or receive them, read a **HAR** file and run it against your own host, **decode** a token or an encoded value, browse a **database**, **compare** two responses or environments, and run a **security check** against an API you may test. [Webhooks](docs/features.md#webhooks) · [HAR viewer](docs/features.md#har-viewer) · [Decoder](docs/features.md#decoder) · [Database browser](docs/features.md#database-browser) · [Compare](docs/features.md#compare) · [Security check](docs/features.md#security-check).

<p align="center">
  <img alt="The replayer listening on a local address with the calls it answered, and the schedules screen in front of it" src="app/docs/images/showcase/serving.png" width="900">
</p>

## Notebooks and the workbench

A **notebook** is a Markdown page with blocks that run a request or a flow, such as a runbook or an onboarding guide. A later block can use what an earlier one returned, and a block can check its own answer. Run a notebook in the app or with `flowi notebook run`, export it as one HTML page, or publish the whole collection as a documentation site. The **workbench** asks a saved response a question: filter, join, group and chart it, or write SQL or JSONPath, without sending anything again. [Notebooks](docs/features.md#notebooks-and-documentation-site) · [Response workbench](docs/features.md#response-workbench).

## AI assistants

`flowi mcp` is a [Model Context Protocol](https://modelcontextprotocol.io) server that works in one collection. An assistant can explore it, send requests and run flows only in the environments you allow, and changes no file unless you start it with `--allow-writes`. `flowi skills install` adds short instructions that teach the assistant the tools. [MCP server](docs/features.md#mcp-server) · [Skills](docs/features.md#skills-for-ai-assistants).

## Keep a collection in shape

Statuses, tags, secret and credential checks, and coverage of your API description show on one overview. **Blueprints** are templates for whole flows and for the hook steps you add to many requests, and **environments** can be compared side by side. Drift checking compares every response with the schema Flowi learned, so you accept the changes you meant. [Governance](docs/features.md#collection-governance) · [Blueprints](docs/features.md#blueprints) · [Drift checking](docs/features.md#drift-checking) · [And more](docs/features.md#also-included).

<p align="center">
  <img alt="A collection's overview with its endpoints grouped by path, the blueprints screen and the environments compared side by side" src="app/docs/images/showcase/governance.png" width="900">
</p>

## Your files

A **collection** is plain files in a folder of your choice: what you commit and share through git. The **workspace** is yours (settings, environments, the encrypted vault, drafts and trash) and is never part of a collection. What runs produce (responses, run history, cookies) stays out of git. The names and folders are a contract that other people's collections, editors and CI scripts depend on: see [Collection layout](docs/collection-layout.md).

## Command line and library

**[`cli/`](cli)** is the `flowi` command, one static binary. It runs the same collections and flows in CI or on a server: `flowi test` to validate, run every flow and check coverage with one exit code, `flowi send` and `flowi run` (with JUnit, JSON, Markdown and HTML reports), `flowi drift`, `flowi impact`, `flowi coverage`, `flowi access`, `flowi secret check` to fail early on a missing secret, `flowi import` and `flowi export`, `flowi serve` for schedules, triggers and the replayer, `flowi notebook` and `flowi mcp`, and `flowi merge-driver install` so that git can merge flow files.

```bash
go install github.com/githugt/flowi/cli/cmd/flowi@latest
flowi run user-creation --env staging --report junit=report.xml
```

**[`editors/vscode/`](editors/vscode)** is a thin VS Code extension over the CLI: Send and Run CodeLens, validation problems from `flowi validate`, and the JSON Schemas for YAML completion.

**[`lib/`](lib)** is the Go library both are built on: collections, requests, flows, transports, the vault and the importers, with no user interface and no cgo, for embedding in your own programs. See its [README](lib/README.md) and the [development guide](lib/docs/development.md).

## Working in the repository

`go.work` links the three modules, so a change in `lib/` shows up in `cli/` and `app/` straight away. From the root:

```bash
just run         # start the app
just check       # tidy, lint and test every module
```

Each part is tagged on its own, with its folder as a prefix: `lib/v0.10.0`, `cli/v0.10.0`, `app/v0.10.0`. A `cli/` or `app/` tag builds and publishes that part's release. See [CONTRIBUTING.md](CONTRIBUTING.md).

## Licence

The app and the command line are AGPL-3.0-or-later and the library is Apache-2.0. Each folder's `LICENSE` file applies to that folder.
