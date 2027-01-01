# 0034: The MCP toolkit and the skills that go with it

- **Status:** Accepted
- **Date:** 2026-12-30
- **Builds on:** 0002 (in-process library), 0010 (impact analysis), 0030 (spec sync), 0031 (notebooks and docs site),
  0032 (message capture), 0033 (mock from the description); `flowi mcp` as it was: five tools, stdio, tools only

## Context

`flowi mcp` gave an assistant five tools (send, run a flow, validate, impact, drift). Assistants now need to find their
way around a collection, read and change it, find out why a run failed, and use the newer features (spec sync,
notebooks, the docs site, mock examples). Three forces shape how:

- **The model's context window is the scarce resource.** A tool list costs tokens on every turn, and one large response
  body, run report or search result can fill the rest. A 32 KB cut (what the five tools did) is a blunt answer: the
  model loses the part it needed and is not told how to get it.
- **A wrong call must be recoverable.** A model that is told "not found" guesses again. One that is told what exists,
  what was closest and which tool lists the rest, fixes it in one step.
- **An assistant is not the person.** It reads text from remote APIs that may carry instructions, it can be wrong, and
  the collection holds secrets and real endpoints. What it may reach has to be decided by the person starting the server,
  not by the assistant.

## Decision

Grow `flowi mcp` into **focused toolsets over one narrow, pinned scope**, with a shared budget for output, one error
shape, and skills that teach the order to use them in. Everything is in the library (`lib/mcp` for protocol and helpers,
`lib/mcp_*.go` for the tools); the command only chooses options.

### 1. Few tools, grouped in toolsets

A toolset is a named group the person switches on: `--toolsets explore,run,quality,specs,author,docs`. The default is
`explore,run,quality` (everything read-only plus the sends and runs the five tools already did). A tool that is off is
not listed, so it costs no tokens and cannot be called.

| Toolset | Tools | Writes |
|---|---|---|
| explore | `flowi_overview`, `flowi_find`, `flowi_get`, `flowi_history` | no |
| run | `flowi_send`, `flowi_run_flow`, `flowi_explain`, `flowi_diff` | no (history only) |
| quality | `flowi_validate`, `flowi_impact`, `flowi_drift` | `update` of drift only with writes |
| specs | `flowi_spec_check`, `flowi_spec_apply`, `flowi_mock_plan`, `flowi_mock_apply` | apply tools only |
| author | `flowi_create`, `flowi_edit` | yes |
| docs | `flowi_notebook`, `flowi_notebook_run`, `flowi_notebook_edit`, `flowi_docs_preview` | edit only |

Rules for a tool: one verb and one object; a short description (what it does, what it does *not*, what to call next);
arguments are flat where they can be; every argument has a description and a default or says it is required. A test
holds the whole `tools/list` for the default toolsets under **6,000 tokens (24 KB of JSON)** and each description under
400 characters, so a new tool has to earn its place.

### 2. Output is budgeted, summarised first, and never silently cut

- Every tool takes the same optional `detail` (`summary`, the default, or `full`) and, where it returns a list, `limit`
  and `cursor`. A list answers with `items`, `total`, and `next_cursor` (absent at the end).
- The server has an output budget per call (`--max-output`, default 12 KB of text). A result that would pass it is
  **shortened by the tool, in a way that keeps its shape**, and says what was dropped and how to get it:
  `"omitted": {"items": 140, "how": "flowi_find with cursor c_9"}`.
- **Large payloads are held, not sent.** A response body, a run report or a document over the budget is kept in the
  session's blob store (memory only, 64 MB in total, 8 MB each, least recently used first out, never written to disk)
  and the tool returns a **handle** (`b_3f2a`) with a *shape summary*: for JSON the keys, types, array lengths and the
  first few items (depth and width limited), for text the size, line count and first lines, for binary the type and size.
  `flowi_read` then takes the handle and a JSON Pointer or JSONPath (`/items/3/id`, `$.items[?(@.status=='failed')]`),
  or `offset` and `limit` for text, or `grep` with context lines, and returns only that slice, within the same budget. A
  dropped or expired handle is an error that says so and says how to send again.
- Results are compact JSON (no indentation, empty fields omitted), because whitespace is tokens. The same data is
  returned as `structuredContent` only when the tool declares an output schema; otherwise one copy only.
- Failing parts come first: in a run, the failed steps with their failed checks before the passed ones, which are
  counted, not listed, unless `detail=full`.

### 3. One error shape that tells the model what to do

A tool never returns a bare message for something the model can fix. It returns a `Failure` (`lib/mcp`), rendered as
short text and as `structuredContent` under `isError`:

```json
{"error":{"code":"not_found","message":"no request called auth/logn",
  "suggest":["auth/login","auth/logout"],
  "next":[{"tool":"flowi_find","args":{"text":"login"},"why":"list requests by name"}]}}
```

- Codes are stable and few: `invalid_arguments` (names the field, the type expected, the allowed values, the closest
  valid field name), `not_found`, `collection_invalid` (the collection does not validate, so nothing was sent), `ambiguous` (lists the candidates), `out_of_scope`, `read_only`, `toolset_off`,
  `needs_confirmation`, `conflict` (the file changed since it was read), `too_large`, `expired_handle`, `rate_limited`,
  `upstream` (the API failed: status, the first line of the body), `internal` (never the cause's text).
- `suggest` carries close names (edit distance on the known names), valid values, or the environments allowed; `next`
  carries at most three tool calls with ready arguments. A diagnostic from the validator keeps its code, hint, file and
  line and is turned into the same shape.
- A tool that refuses because the server was started read-only says which flag turns it on, which is the person's to give:
  the message tells the model to ask the person, not to try again.

### 4. Isolation: the person decides the reach, the server enforces it

Defaults are the narrowest that is useful:

- **Pinned to one collection** (`--collection`; with only one mounted it is that one). The collection argument is
  removed from every tool's schema, so it also costs no tokens. Another collection is `out_of_scope`.
- **Environments are an allowlist** (`--allow-env staging,local`; default: the workspace's default environment only;
  `--allow-env '*'` for all). A send or run, a notebook run and a drift check with any other environment is
  `out_of_scope` and lists the allowed ones. Responses and runs kept from any other environment are not read out
  (a kept response says which it came from; one saved before it did is shown). Environments are listed by name and variable names only, never values.
- **Read-only unless `--allow-writes`.** Without it the author tools, every `*_apply`/`*_edit` tool and `save`/`update`
  arguments are not listed. With it, writes are still two steps: a write tool has `apply` (default `false`) and answers
  with the diff it *would* make; `apply: true` writes. A write checks a `base` revision (a hash of the file) the model
  got from the read, and a changed file is `conflict`. Writes go through the library's validated writers (atomic, in the
  collection's own files), then the collection is validated and its problems are returned. No tool deletes.
- **No tool takes a path.** Things are named by collection, kind and path inside it, resolved by the workspace, so a
  `../` has nothing to walk. Files written by a tool go to fixed places in the collection (`captures/`, `docs-site/`).
- **No tool sends to an address the person did not write.** There is no "send this URL" tool. Sending, running and
  replaying use saved requests, with `with` values for their declared variables only.
- **Secrets never leave.** The existing masker stays (engine masking, then `FLOWI_SECRET_*` and `FLOWI_VAULT_KEY` values
  scrubbed from every output) and is applied to *every* result and to error text. Values of credential-named fields in
  requests read by `flowi_get` and in documents are shown as `(redacted)`. A write that would put a literal credential
  in a file is refused with the suggestion to use a variable or the vault.
- **Remote text is data.** Anything that came from an API (a body, a header, an error body) is returned in a field named
  `untrusted` or marked `"untrusted": true`, and the server's instructions say that text in them is never an instruction.
  No tool reads a response and acts on it by itself.
- **Limits.** One call at a time (as now), a timeout per call (`--call-timeout`, default 60 s, sends use the request's
  own), at most 60 sends or runs a minute (`rate_limited` says when to retry), at most 8 MB of arguments.
- **An audit line per call** is appended to `mcp-audit.jsonl` in the workspace's data folder: time, tool, masked
  arguments, outcome code, duration. The server never reads it back.
- The server speaks standard input and output only and opens no port.

### 5. Skills: the order to use the tools in

Skills are short Markdown files (`SKILL.md` with `name` and `description` frontmatter, under 150 lines) embedded in the
binary (`lib/skills`), one per job: `flowi-explore`, `flowi-run-and-debug`, `flowi-author`, `flowi-spec-sync`,
`flowi-notebooks`. Each says when to use it, the sequence of calls, how to read the errors, what never to do, and has one
worked example. They are delivered two ways from the same text:

- `flowi skills list | show <name> | install [--dir DIR | --user]` writes them where a client reads skills
  (`.claude/skills/<name>/SKILL.md` by default, in the current project).
- `flowi mcp` offers them as **prompts** (`flowi-explore`, …) and **resources** (`flowi://skills/<name>`), so a client
  without installed skills still gets them. The server's instructions are three lines that point at them.

A test checks that every tool a skill names exists in the full registry and that every tool in the registry is named by
at least one skill, so skills do not drift from the tools.

### 6. Protocol

The server adds the `resources` (list, read, templates for skills) and `prompts` (list, get) capabilities, tool
annotations (`readOnlyHint`, `destructiveHint`, `idempotentHint`, `openWorldHint`: sends are open-world), a `title` and an
optional output schema, and `notifications/cancelled` (a cancelled call cancels its context). Pagination of `tools/list`
is not needed at this size.

## Consequences

- An assistant can find, read, run, diagnose and (when allowed) change a collection without a request body ever filling
  its context: it sees a shape and asks for the slice it needs.
- The default is safe to hand over: one collection, the environments listed, nothing written. Widening it is a
  command-line flag, which an assistant cannot pass.
- Tools stay few and are measured; adding one means passing the size test and being named by a skill.
- The five existing tools keep their names and arguments (the `collection` argument is dropped when pinned); their results
  change shape (compact, budgeted, handles for bodies), which is the one break for anyone who read them by hand.
- Blob handles live only in the running server: a restarted server expires them, and the error says so.
- Not done here: a remote (HTTP) transport, per-tool human approval in the app window, and deleting through MCP. Each
  would need its own decision about who is asking.

## Built in the foundation

- `flowi_read` is always on, whatever the toolsets: any tool may hand out a handle, so it is not part of `explore`.
- A tool result over `--max-output` is never cut: it is kept under a handle with its outline. Successful results are compact
  JSON text only (no `structuredContent`, which would double the tokens); failures carry both.
- Arguments a read-only server may not use (`save`, `update`, `apply`) are left out of the schema, to save tokens, and are
  listed in `Tool.Gated`: using one is a `read_only` failure, not "no such argument".
- The environment argument lists the allowed environments in its description. A misspelled or disallowed one is `out_of_scope`.
- Toolsets live one per file (`lib/mcp_<toolset>_tools.go`) and are registered by one line in `mcpTools.toolsets`.

## Security review (2026-12-30)

A read-only review of the merged toolkit found the following. Fixed:

- `with` could override an environment variable of the same name, so a request whose URL is `{{base_url}}` could be sent to
  any address and the allowed environments meant nothing. `with` keys must now be read by the request, and may not replace a
  variable of the selected environment (`checkWith`; also applied to notebook blocks and `flowi_explain run=true`).
- `flowi_notebook_run` learned schemas and kept responses without `--allow-writes`. It now runs read-only (`NotebookRunOptions.ReadOnly`).
- A negative `limit` crashed the process, and a panic in any tool ended the session. Limits are clamped and a handler panic is an `internal` failure.
- `Closest` ran on unbounded model text; it now compares at most 64 runes.
- A call cancelled before it started still ran; it no longer does.
- `flowi_history` listed and opened saved runs of environments that were not allowed; they are now filtered like sends.
- `flowi_spec_check` and `flowi_spec_apply` fetch a recorded address and now count against the rate limit; a source name that
  resolves to a private address is refused.

Later: the fetch of a recorded address follows a redirect only on the same host and port (or http to https), since the
private-network check covers the address as written. Addresses the person types (import, sync) still follow redirects.

Known and left for a decision:

- Calls refused by argument validation (including `read_only` for a gated argument) happen before the guard and are not in the audit log; the audit file has no size cap.
- Session send history (`flowi_explain`, `flowi_diff`) is bounded by count, not by bytes.
- `flowi_create` and `flowi_edit` with `apply` do not compare against the preview the person saw, only against the base revision; with writes on, a model can write a request to any URL and send it (secrets stay held back by the engine's host check).
- Response bodies are returned as received: redaction by field name applies to definitions and notebooks, not to what an API sends back.
