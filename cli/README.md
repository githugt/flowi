# flowi-cli

`flowi`, the command-line tool of **Flowi**: send saved API requests, run flows in CI, import and
export API descriptions, and serve a fake API from your saved responses.

## Why a command line

The [desktop app](https://github.com/githugt/flowi) is where you build requests and flows. The CLI runs
the same collections where the app cannot: in CI, on a server, in a script, or on a schedule. All logic
lives in [flowi-lib](https://github.com/githugt/flowi/tree/master/lib), so a flow behaves the same everywhere. The
CLI builds without cgo, so it is one static binary on every platform.

## Install

```bash
go install github.com/githugt/flowi/cli/cmd/flowi@latest
```

Needs Go 1.27 or later; the binary lands in `$(go env GOPATH)/bin`. Release builds for macOS, Linux and Windows are
attached to each [GitHub release](https://github.com/githugt/flowi/releases).

To build from a clone instead:

```bash
git clone https://github.com/githugt/flowi && cd flowi/cli
just build        # puts the binary in ./bin/flowi
```

Runs on macOS, Linux and Windows (Windows 10 or later: programs built with Go 1.21 or later do not run on Windows 7
or 8).

## Five-minute tour

```bash
flowi init ./my-api                          # create a collection and mount it
flowi workspace mount ../other-api           # or mount an existing one
flowi ls requests                            # what is in it
flowi secret set staging password            # prompts; the value goes to the encrypted vault
flowi secret get staging password --reveal   # prints it again (without --reveal: only whether it is set)
flowi send auth/login --env staging --with email=a@example.com
flowi run user-creation --env staging        # run a flow
flowi impact auth/login                      # who uses this request, and do they still fit it?
flowi diff user-creation --rev main          # what changed in this flow, step by step
```

`flowi send` prints the response body on standard output and everything else on standard error, so
`flowi send auth/login | jq .token` works.

## Commands

| Command | What it does |
|---|---|
| `init`, `workspace mount/ls`, `ls`, `new` | Create and mount collections; list and create requests and flows (`flowi new flow team/chain --from two-calls`; `flowi new flow --reach orders/get` builds the flow that gets to a request: the requests whose responses extract the values it reads come first, wired with `with` entries; `--dry-run` prints the steps); `ls --tag <tag>` or `--status review` lists only what carries the tag or has the [development status](../lib/docs/reference/status-and-tags.md) |
| `send <request>` | Send one saved request: HTTP, GraphQL (an `errors` list in a 200 answer fails it, exit 1; a subscription collects its events), gRPC, a message (publish to or receive from Kafka, MQTT, NATS, SQS and more) or a database query. `--env`, `--with name=value`, `--prefer-version`, `--flowi-overlay`, `--pin` to keep the answer as an example, `--check` to only test the connection (an HTTP request goes out as a HEAD; a data file is opened and read) |
| `run <flow>` | Run a flow with a live progress tree. A folder (`run billing`), `--tag <tag>` (repeatable) and `--all` run many flows; `--skip-tag` leaves some out, `--jobs 4` runs four at once with each flow's output shown whole in flow order, `--fail-fast` stops starting flows after the first that does not pass. For many flows `--report junit=…` and `html=…` are one merged file. `--validate-responses off\|warn\|error` checks responses against the OpenAPI description (below). `--input`, `--seed` to repeat generated values, `--skip-step <id>` to leave a step of one saved flow out (a later step that reads what it would have made is reported before the run, `FLW-RUN-022`), `--matrix env=local,staging` to run every combination, `--data users.csv` to run once per row of a CSV or JSON file (see [data-driven runs](../lib/docs/data-driven-runs.md)), `--overlay`, `--bundle` to keep the run for offline replay (every step answers from the recording: HTTP, messages, gRPC, database and data file queries; nothing is connected to), `--report junit=report.xml` (also `json`, `markdown`, `text`, `html` (one page to share), `mermaid`, `har`) |
| `test` | The CI command: validate, run every flow (or the `--tag` / `--skip-tag` selection, `--jobs N`, `--fail-fast`), a coverage gate (`--fail-under 80`, `--fail-undocumented`) and, with `--drift`, a drift check; one report (`--report junit=…`), one exit code, a table of the stages (below) |
| `impact <request>` | List everything that uses a request, and whether each still fits its contract. Exits 1 if something is broken |
| `diff <flow>` | Show what changed in a flow since a git revision (`--rev main`) or an earlier file (`--against old.arazzo.yaml`): steps added, removed, moved, renamed, retyped or rewired, matched by step id. `--exit-code` exits 1 when anything changed |
| `migrate [--check]` | Show whether each collection is in the file format this release writes and whether this release satisfies its `min_version`. `--check` exits 1 if not, so CI fails early with a clear reason |
| `validate`, `fmt` | Check collections for errors; rewrite files in canonical form |
| `coverage`, `drift`, `access` | How much of an API description the flows use (`coverage --from-report run.json` takes the seen statuses from run reports, for a CI job with no history); whether live responses still match the schemas learned before (`drift --update` accepts what it saw as the new baseline: commit the changed `*.schemas` files); whether another user can reach what a flow made (`access --report junit=access.xml` for a CI report) |
| `import grpc --reflect <addr>` | Ask a running gRPC server for its services by reflection and create one request per method (`--dry-run` lists them) |
| `import <kind> <file>` | Bring in OpenAPI, AsyncAPI, OpenRPC, `.proto`, Arazzo, Postman, Bruno, Insomnia, Hoppscotch, Thunder Client, HAR, `.http` or curl (a URL works; `-` reads standard input), and Mermaid sketches |
| `export k6 <flow>` or `export k6 --requests <folder>` | Write a flow, or a folder of requests, as a [k6](https://k6.io) script: requests, headers, bodies, variables as `-e` environment variables (secrets as `SECRET_<name>`, never written), extracted values carried between steps, status checks. What k6 cannot say simply becomes a `not exported` comment and is listed on standard error. A handoff to k6, not a load mode |
| `mcp [--collection C] [--toolsets T] [--allow-env E] [--allow-writes]` | An [MCP](https://modelcontextprotocol.io) server on standard input and output, working in one collection, with the toolsets you choose (see below) |
| `skills list\|show NAME\|install` | The skills that teach an AI assistant the order to use `flowi mcp`'s tools in (explore, run and debug, author, spec sync, notebooks). `install` writes `<dir>/<name>/SKILL.md` (default `.claude/skills` here, `--user` for your home folder, `--dir DIR` for another); a file that differs is never overwritten without `--force` |
| `export arazzo\|mermaid <flow>` | Write a flow as Arazzo 1.0 or as a Mermaid flowchart for docs |
| `export openapi\|asyncapi [--collection c] [-o file]` | Write the collection's requests as an OpenAPI description, or its message requests as an AsyncAPI description |
| `completion bash\|zsh\|fish\|powershell` | Print a shell completion script (for example `source <(flowi completion bash)`) |
| `serve` | One process for the replayer, HTTP flow triggers and cron schedules (below) |
| `auth tokens`, `auth forget <id>` | List the OAuth tokens flowi keeps (what each is for, when it expires, whether it renews; never the token) and drop one so the next send signs in again |
| `env ls/new/set/unset/import/share` | Environments: create one, set plain variables (`flowi env set staging retries 3 --type number`), copy the ones a collection ships into the workspace (`flowi env import`), or write one into the collection so it goes with it in git (`flowi env share staging`; secrets are written as names only). Where the workspace has no environment of that name, a send or run uses the collection's own file, with secrets from `FLOWI_SECRET_<ENV>_<NAME>` |
| `merge-driver install` | Let git merge flow files: two branches that changed different steps of a flow no longer conflict on the Arazzo steps and the digest line flowi derives. It adds `*.arazzo.yaml merge=flowi` to the collection's `.gitattributes` (commit it) and registers the driver in the repository's git config (each clone runs it once). Where both branches changed the same lines of the flow, git's usual markers stay, and `flowi validate` says so (`FLW-FILE-003`) instead of a YAML error |
| `schedule`, `secret`, `cookies`, `blueprint`, `overlay`, `destination`, `ledger`, `config` | Cron schedules; the secret vault; cookie jars; flow templates; scenarios (the app's name for flowi overlays: changes laid over a request); where a run's report is sent (`destination ls`, `destination test <name>`); what runs created and did not remove (`ledger ls`, `ledger clean <run-id>`); settings (`flowi config explain timeout`) |

Every command takes `--output json` for NDJSON events followed by the result. Run `flowi <command> --help`
for the details.

In a GitHub Actions job (`GITHUB_ACTIONS=true`), `flowi run` and `flowi validate` also print each problem as a
workflow annotation (`::error file=…,line=…::…`), and `flowi run` appends a summary to `$GITHUB_STEP_SUMMARY`.
`--output github` prints the annotations on any machine.

### Import and export

Importers report each item with ✓, ⚠ or ✗ and show problems at their line and column. Postman test scripts are translated
where they use the common idioms (`pm.environment.set(…, pm.response.json().x)` becomes an extract; `pm.response.to.have.status`,
`pm.expect(…).to.eql` and the like become asserts); the lines that are not, are kept word for word in the request's docs. Credentials become
`{{secret.…}}` placeholders and are never written to a file. When items cannot be imported nothing is
written unless you pass `--partial`. Use `--dry-run` to list the files first.

### MCP server

`flowi mcp` lets an AI assistant or editor use your collection. Register it with an MCP client as a stdio server whose
command is `flowi mcp` (add `--config-dir …` to pick a workspace), for example in a Claude Code `.mcp.json`:

```json
{ "mcpServers": { "flowi": { "command": "flowi", "args": ["mcp"] } } }
```

The server is built to keep an assistant's context small and its reach narrow.

**One collection, allowed environments, read-only.** The tools work in one collection (`--collection`, needed when several
are mounted). A send or run may use only the environments you allow with `--allow-env` (default: the collection's default
environment; `'*'` for all); saved runs and responses of other environments are not listed either. No file of the collection
changes unless you pass `--allow-writes`: without it a send keeps no response, a notebook run learns no schema, and the
tools that write are unlisted or refuse with `read_only`. `with` values may only fill what a request reads: they cannot
replace a variable of the environment. Sends and runs are limited to 60 a minute, and each call has a time limit
(`--call-timeout`). Every call is appended to `mcp-audit.jsonl` in the workspace folder (tool, target, environment, outcome,
time and size, never a value).

**Toolsets** (`--toolsets`, default `explore,run,quality`; `flowi_read` is always on):

| Toolset | Tools |
| --- | --- |
| `explore` | `flowi_overview` (what is here, small), `flowi_find` (by name, tag, method, status), `flowi_get` (one request or flow, summarised), `flowi_history` (saved runs and responses) |
| `run` | `flowi_send`, `flowi_run_flow`, `flowi_explain` (why a send failed, before reading bodies), `flowi_diff` (against a run that worked, or against the schema) |
| `quality` | `flowi_validate`, `flowi_impact` (what uses a request, whether it still fits), `flowi_drift` |
| `specs` | `flowi_spec_check`, `flowi_spec_apply`, `flowi_mock_plan`, `flowi_mock_apply` (the API description's source is the address in `descriptions/<name>.source`) |
| `author` | `flowi_create`, `flowi_edit` (a preview first; applying needs the revision that was read) |
| `docs` | `flowi_notebook`, `flowi_notebook_run`, `flowi_notebook_edit` (only with `--allow-writes`), `flowi_docs_preview` |

With the default toolsets the tool list is about 11 KB; all six with writes is about 22 KB.

**Large results.** A result over `--max-output` (12 KB) is not sent whole: it is kept under a handle, with an outline of its
shape, and `flowi_read` opens the part you need (a JSON Pointer or path, or `offset`/`limit`, or `grep`). Lists come in pages
with a cursor. A handle that expired says so and how to get it again.

**Errors that help.** A failure has a code (`invalid_arguments`, `not_found`, `ambiguous`, `out_of_scope`, `read_only`,
`toolset_off`, `needs_confirmation`, `conflict`, `too_large`, `expired_handle`, `rate_limited`, `upstream`, `internal`), the
nearest valid names, and up to three calls to make next, only of tools that are on.

Results are masked like any run, and the values of `FLOWI_SECRET_*` are scrubbed again from every result; no tool reveals a
secret. Sending and running call the API for real, and keep their usual history in the workspace's data folder. Standard
output carries protocol messages only, and a vault that needs a passphrase cannot ask for it there: set `FLOWI_VAULT_KEY` or
use the keychain. Calls are handled one at a time, in order; a client can cancel one that has not finished.

#### Skills for the assistant

Tools say what they can do; skills say in which order to use them and what to do when one fails. Flowi ships five, one per
job: `flowi-explore` (find your way around, read large results in parts), `flowi-run-and-debug` (send, run, explain, diff,
validate, impact, and why a send is refused), `flowi-author` (preview, then apply with the revision you read, secrets only as
`{{secret.name}}`), `flowi-spec-sync` (check, apply, mock) and `flowi-notebooks`. Each is a short `SKILL.md`: when to use it, the
calls with example arguments, a recovery line for each failure code, and what never to do.

```bash
flowi skills list                        # names and what each is for
flowi skills show flowi-explore          # print one
flowi skills install                     # .claude/skills/<name>/SKILL.md in the current project
flowi skills install --user              # in your home folder's .claude/skills, for every project
flowi skills install --dir ~/skills --force flowi-author
```

Installing twice changes nothing. A file whose content differs (you edited it, or it came from an older flowi) is never
overwritten unless you pass `--force`, and then nothing at all is written; `--output json` prints one line per file. Run it again
after upgrading flowi to get the new text. A client that does not read skill folders still gets them: `flowi mcp` offers
every skill as a prompt of the same name and as a resource `flowi://skills/<name>` (Markdown), and its instructions say so.

### Serve: replayer, triggers, schedules

```bash
flowi serve                                   # replayer on 127.0.0.1:8525, schedules, triggers if a token exists
curl -X POST localhost:8525/v1/login          # answered from auth/login's pinned example
flowi serve --record https://api.example.com  # forward calls, save the real answers, and make requests of new calls
flowi schedule add nightly --flow user-creation --cron '0 3 * * *' --env staging
flowi schedule add checks --notebook guides/morning --cron '0 8 * * *'   # a notebook instead of a flow
```

- **Replayer.** A call is matched to a request by method and path and answered from its pinned example or
  last saved response. Request headers such as `X-Flowi-Status: 401` or `X-Flowi-Latency: 800ms` steer it. `X-Flowi-Fault: error:418`, `drop`, `cut` or `slow:2000` makes one call misbehave on purpose. Examples can carry `when` conditions on the query, headers and body (equals, contains, regex, JSONPath), use request values in their body and headers (`{{request.path.id}}`, no secrets or environment), and an operation with a response schema but no example is answered with a body built from the schema. `--strict` answers a call that breaks the API description (unknown path or method, bad parameters, an invalid body) with a 400 `application/problem+json`. See [the replayer](../lib/docs/replayer.md).
- **Triggers.** `POST /flows/<flow>/run` starts a flow (add `?wait=30s` to wait). Make a bearer token with
  `flowi serve tokens new <name>`, which can be limited to flows (`--flow 'smoke/*'`), environments (`--env staging`) and a
  time (`--expires 30d`); a limited token reads only the runs it started, `tokens ls` shows the limits (never the
  values, of which only a hash is kept), `tokens disable` / `enable`, `tokens rotate` and `tokens rm` act at once even in a
  running `flowi serve`. Each call is recorded under the token's name (the run's report says `trigger:<name>`).
  `flowi serve token` still makes the single full-power token; without any token, triggers are off.
  `POST /notebooks/<name>/run` runs a notebook the same way (the body takes only `env`; results are read at `/runs/<id>`
  and the notebook's file is not changed). Only a token without `--flow` or `--env` limits may start one, because a block
  can name its own environment. The endpoint speaks plain HTTP unless you give
  `--tls-cert` and `--tls-key` (PEM files), and it refuses an address other machines can reach without TLS unless you
  pass `--insecure-listen` to say a proxy in front terminates it (the container image does); ten bad tokens from one address in a minute lock that
  address out (429) until the minute ends.
- **Schedules** run a flow or a notebook and are kept in `workspace.yaml`. A scheduled notebook run changes nothing in its file; how it ended is recorded
  with the collection's data. Everything binds to localhost by default, and Ctrl-C finishes running work first.
  `--on-failure` and `--on-success` on `flowi schedule add` name where `flowi serve` tells when a run ends: a webhook address
  that takes a Slack-compatible `{"text": …}` POST, or `env:NAME` to read the address from an environment variable (a
  webhook address is a credential; `workspace.yaml` is not committed, but prefer `env:NAME`). A delivery that fails is logged
  with the host only and never changes the run.
- **Several instances.** Run more than one `flowi serve` against the same schedules and triggers by pointing them at one
  Valkey or Redis server: set `serve.valkey_addr` to its `host:port` (or pass `--valkey-addr`), and `serve.valkey_tls` to
  connect over TLS. Run records and schedule ticks are then seen once across the instances. Store the server's password
  with `printf '%s' "$PASSWORD" | flowi serve valkey-password`. It goes to the workspace vault, and
  `FLOWI_SECRET_SERVE_VALKEY_PASSWORD` overrides it (for containers). Leave `serve.valkey_addr` empty to keep each instance
  on its own. If the server is down, each instance carries on alone.
- **Health.** `--health-addr 127.0.0.1:8527` serves `GET /healthz` (alive) and `GET /readyz` (503 while it drains or every run slot is in use) with no token, and `--metrics` adds `GET /metrics` in the Prometheus text format. [`deploy/`](deploy/) has a systemd unit, a Dockerfile, a Compose file and a Kubernetes manifest that use them.

## Environments and secrets

Environments belong to the workspace, not to a collection, so they are never committed. Secret values live
only in the workspace vault, whose key is kept in the OS keychain. On CI or a machine without a keychain, set
`FLOWI_VAULT_KEY` (any passphrase), or give each value as `FLOWI_SECRET_<ENV>_<NAME>`.
Any setting can be overridden with `FLOWI_<KEY>`; see [`.env.example`](.env.example).

A collection is someone else's code, so a send that would put a secret in a request stops (`FLW-SEC-005`) unless
the host is named by a variable of the selected environment (its base URL), is this computer, or is on your own list:
`flowi secret allow-host api.example.com` (also `host:port` and `*.example.com`), `flowi secret hosts`,
`flowi secret deny-host`. A collection file cannot change the list. `secrets.host_check` (`FLOWI_SECRETS_HOST_CHECK`)
is `block` by default, `warn` sends with a warning, `off` does not check. It covers HTTP and message requests; a
redirect is covered by `http.redirect_credentials`.

### CI: `flowi test` and the setup action

```yaml
# .github/workflows/api.yml
jobs:
  api:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: githugt/flowi/.github/actions/setup-flowi@master   # puts flowi on PATH; with: version: 0.3.0
      - run: flowi test --env ci --jobs 4 --skip-tag slow --fail-under 80 --fail-undocumented --validate-responses error --report junit=flowi.xml --report html=flowi.html
      - uses: actions/upload-artifact@v4
        if: always()
        with: { name: flowi, path: "flowi.*" }
```

The action downloads the release archive for the runner's system and architecture (`flowi_<version>_<os>_<arch>`),
checks it against `checksums.txt` and adds it to `PATH`; `version` is a release without the `v`, or `latest`
(the default). `flowi test` stops at validation errors; then runs the flows, then the coverage gate (statuses come
from the runs just made), then with `--drift` the drift check, which sends each flow's requests a second time. A
failed stage does not hide a later one unless `--fail-fast` is given.

### Response conformance

With `validate_responses` set to `warn` or `error` (a setting at any layer, so per collection or folder; `--validate-responses`
overrides it for one run), every response of a request that came from an imported OpenAPI description is checked:
the status is documented (an exact status, a range such as `4XX`, or `default`), the content type is one of the
documented media types, and a JSON body matches the response schema. `warn` adds a warning to the step (shown in the
run, in JUnit's `system-err` and in the HTML report); `error` fails the step (`FLW-CONF-001` to `003`). A request
sent with a flowi overlay is not checked, and requests imported before Flowi kept the documented responses say so
(`FLW-CONF-004`): import the description again. `flowi coverage` lists the statuses a run got that the description
does not document, and `--fail-undocumented` of `flowi test` fails on them.

**External secret providers.** A secret can come from another tool instead of the vault. Define the provider in your own
settings (`secrets.providers`, one `name=command` entry each, optionally `name@30s=command` for the time it may take, 15s by
default) and name it from the environment file:

```yaml
# your settings.yaml (never a collection file)
secrets:
  providers:
    - op=op read
    - vault@30s=vault kv get -field=value
```

```yaml
# an environment
vars:
  api_key: { secret: true, provider: op, ref: "op://Shared/payments/api-key" }
```

The value is read by running the command with `ref` as its last argument (or in place of a `{ref}` word), directly and
without a shell; a reference that starts with `-` is refused. A collection can only name a provider and give a reference: it
cannot define or change a command, because `secrets.providers` is a personal setting. The answer is kept for the run, masked
like every secret, and checked against the trusted hosts (`FLW-SEC-005`). `FLOWI_SECRET_<ENV>_<NAME>` still wins. Problems are
`FLW-SEC-007` (provider not defined), `FLW-SEC-008` (the command failed or printed nothing) and `FLW-SEC-009` (timed out).

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Success (for `send`, an HTTP error status alone is not a failure) |
| 1 | A flow, hook or assertion failed, a check found differences, or `impact` found a broken consumer |
| 2 | Invalid usage, files or configuration (undefined variable, missing secret, …) |
| 3 | Cancelled or aborted |
| 4 | System error, including network failures and reports that could not be written |
| 5 | Several flows ran and some failed (1) while others hit a system error (4): neither hides the other |
| 6 | `flowi test`: the coverage gate failed (too few operations used, or an undocumented status seen) |
| 7 | `flowi test --drift`: a response drifted from the schema learned before |

`flowi test` returns the code of the first stage that failed, in this order: 3, then 2 (validation errors), the flows
(1, 4 or 5), 6, 7. Its table (and `--output json`, as a final `TestResult` line) lists every stage with its own code.

## Development

```bash
just demo        # walk through the main commands in a throw-away sandbox, against the demo API
just cli ls requests   # run flowi inside that sandbox; your real settings are never touched
just check       # tidy, lint and test with the race detector
```

Optional extras (OpenTelemetry traces, usage reporting, signed announcements) are off until configured;
see [flowi-lib](https://github.com/githugt/flowi/tree/master/lib).

## Licence

AGPL-3.0-or-later. See [`LICENSE`](LICENSE).
