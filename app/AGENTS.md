# AGENTS.md: flowi

Instructions for AI coding agents (and a useful checklist for people) working in this repository.
`flowi` is the Flowi desktop app: Go and Wails 3 for the window, Svelte 5 and TypeScript for the screens, built on
`flowi-lib`. Read `README.md` for what the app does.

## Musts

- **Run `just check` before you call work done.** It tidies, lints, runs the Go tests with the race detector,
  type-checks the Svelte code and runs the front end's unit tests. It takes minutes: run it in the background and
  write the output to a file.
- **Never commit or push** unless the owner asks you to in that conversation. When they do, follow "Before you commit or push" in `../AGENTS.md`: run `just check` from the repository root (it covers `lib`, `cli` and `app`; this module's check covers only itself).
- **Run `just bindings` after you change an exported method of a service** in `internal/bridge`, and do
  not edit `frontend/bindings` by hand: it is generated.
- **Keep logic in Go.** Screen logic belongs in `internal/vm` (plain Go, no UI toolkit), shared with the tests,
  and the bridge turns it into views. The front end renders views and sends user actions; it does not repeat rules.
- **Run every view-model on the one UI goroutine** (`bridge.Actor`). Calls into `flowi-lib` happen off it, through
  the worker, and report back on it. Tests use `NewInlineActor` and the fake backend in `internal/vm/vmtest`.
- **Use the design tokens** in `frontend/src/app.css` for every colour, size and radius. `src/lib/rules/tokens.test.ts`
  fails on a hard-coded colour.
- **Check what you change on screen.** Build with `go build -tags server -o bin/flowi-server .`,
  start it with a throw-away `FLOWI_CONFIG_DIR` and `WAILS_SERVER_PORT=8731`, open that port in a browser, and look. Say what you could not check in the native
  window.
- **Put the SPDX header on every Go file** (`// SPDX-License-Identifier: AGPL-3.0-or-later`).
- **Wrap errors with context** and show users a clear message, never a Go error string or a stack.

## Must nots

- **No Fyne, and no second UI toolkit.** The old Fyne app is retired.
- **Do not push cgo into the libraries.** This app uses cgo (through Wails); `flowi-lib` and `flowi-cli` must not.
- **No global mutable state, no `init()`.** Pass dependencies explicitly.
- **No secrets** in files, logs, tests, fixtures or screenshots. Secret fields are password fields; values are
  never put in a view that is logged or published as an event.
- **No hard-coded paths, names or home directories** in code, tests or screenshots. Use temporary directories and
  fake data.
- **Do not commit build output** (`bin/`, `frontend/dist`, `frontend/node_modules`).
- **Do not let a Wails build task rewrite tracked files.** `wails3 task package`, `wails3 task build` and
  `wails3 task common:update:build-assets` regenerate `frontend/bindings` as TypeScript (deleting the `.js` files),
  the icons and the platform plists. Run them in a throw-away clone, or check `git status` afterwards and restore what
  you did not mean to change (`git checkout -- frontend/bindings build/...`). `frontend/bindings` comes from
  `just bindings` only.
- **No `console.log` or leftover debug code** in the front end; no `fmt.Print*` in Go (use `slog`).

## Dos

- Write code that reads like a story: orchestrators decide the flow and pass errors on; workers hold the logic.
  Name functions with a verb that says what they do and return.
- Use Svelte 5 runes (`$state`, `$derived`, `$props`). Keep components small, and share behaviour in `src/lib`.
- Give controls a label or title, and keep the app usable by keyboard. Respect all themes, including the
  high-contrast one.
- Keep text short and plain; say what the user can do next.
- Ask before you delete or overwrite something the user made, and make the question say what will happen.
- Write tests as Arrange, Act, Assert with blank lines between, named
  `TestFunc_Given_<context>_When_<action>_Then_<outcome>` (Go) or in plain words (vitest). Add a test for every
  behaviour change, and a `// Before: …` comment saying what was wrong.
- No real `time.Sleep` in tests: use the inline actor, channels or polling.
- Releases and the changelog come from Conventional Commits (`feat:`, `fix:`, `docs:`…). To release, use
  `just release-app <version>` from the repository root (see `../CONTRIBUTING.md`).

## Effects in Svelte

`$effect` is the last tool, not the first. About 80 of them copied or derived state, and one threw away
in-progress edits when any view update arrived. Choose in this order:

1. **A value computed from other values: `$derived`** (or `$derived.by`). Never an effect that writes a `$state`.
2. **A copy of a prop the person edits: `$derived` that is written to** (a writable derived), or `{#key node}` /
   a child component, so a new node resets it and a view update does not.
3. **A one-shot fetch or a subscription: `onMount`**, or `live()` for state that follows a Go event.
4. **Per-node UI state that must survive a tab switch: `lib/app/nodeui.ts`**, not an effect that saves and restores.
5. **A real side effect** (focus, a timer, `localStorage`, the DOM): an effect, and write its cleanup. Read only
   what it needs; `untrack` the rest, so it does not run again for a value it only samples.

An effect that sets state it also reads will loop; an effect keyed on a whole view object runs on every event.
Compare the primitive you care about (`view.rev`, `view.node`) and leave the object alone.

## Layout

| Path | What it holds |
|---|---|
| `main.go`, `menu.go` | the Wails application and its menu |
| `internal/bridge` | one Go service per area (workspace, flows, requests, settings…); Svelte calls their methods |
| `internal/vm` | screen logic, tested without a window; `Backend` is split by role (`backend_*.go`), each view-model takes only the roles it uses; `vmtest` is a fake backend with one file per role |
| `internal/uidev`, `cmd/uidev` | a made-up workspace and canned sends and runs, and the server that shows the front end over them in a browser: `just uidev` (build tag `server`, localhost only, nothing saved) |
| `internal/canvas` | the layout of the flow canvas |
| `internal/preflight` | the Linux start-up check: WebKit's helpers and sandbox tools, and the install command per distribution |
| `internal/backend`, `internal/uithread` | the adapter to `flowi-lib`, and the UI-goroutine guard |
| `frontend/src` | `App.svelte`, `main.ts`, `app.css`; everything else is in the two folders below |
| `frontend/src/components/<area>` | Svelte components, one folder per area (listed below) |
| `frontend/src/lib/<concern>` | shared TypeScript (logic, state, helpers), one folder per concern (listed below) |

### Front-end folders

Components (`src/components/`), 14 areas, no catch-all folder:

| Folder | What it holds |
|---|---|
| `ui` | generic controls and overlays: Button, TextInput, Select, Menu, Modal, Popover, Tabs, Splitter… |
| `display` | generic things that show state: Icon, Mark, Status, Banner, Toasts, Skeleton, Hint, Tip, HoverCard… |
| `code` | code and tree viewers and editors: CodeEditor, CodeBlock, JsonNode, XmlNode… |
| `screens` | the screens that open as tabs (`*Screen`) and the pieces only one screen uses |
| `shell` | the window around the work: sidebar and tree, rail, footer, command palette, activity |
| `dialogs` | dialogs of the tree and collections: move, place, labels, new collection, sign-in, spec texts |
| `env` | environments, variables and saved values |
| `overlays` | spec overlays and versions of a request |
| `flow` | the flow editor: canvas, step cards, wires, code view |
| `step` | what edits or shows one step: Inspector, row editors, output dock |
| `request` | the request editor and its sections |
| `examples` | a request's examples and the replayer's bar |
| `response` | the response pane and what hangs off it: results, traffic, messages |
| `run` | running and what it left: runner, run dock, timeline, matrix |

Shared TypeScript (`src/lib/`), by concern: `app` (window state, events, errors, types), `canvas`, `checks`, `code`
(languages, completion), `collection`, `env`, `flow`, `footer`, `format` (text for numbers, times, counts), `home`,
`keys` (keyboard), `menu`, `request`, `response`, `rules`, `run`, `settings`, `testing` (helpers for tests only),
`tree` (the sidebar tree), `ui` (clipboard, motion, portals and the like).

Rules for the layout:

- **A new component goes in the folder of the area it belongs to; a new module in the folder of its concern.** Do not
  add a folder for one file, and do not add a "misc" or "utils" folder: if nothing fits, the area is missing.
- **Import lib modules through the `$lib` alias** (`import { app } from '$lib/app/app.svelte'`): it is set in
  `vite.config.ts` (also used by vitest) and in `tsconfig.json` (svelte-check). Use `./` only for a file in the
  same folder, and `../ui/Button.svelte` style paths for a component of another folder. The generated bindings are
  imported by their relative path (`../../../bindings/…`).
- **A test sits next to what it tests.** `x.test.ts` is beside `x.ts`; a test of one component (or of components of
  one folder) is in that component's folder; a test that guards a rule across many components, or across `app.css`,
  or `package.json` (the design, wording and wiring ratchets), is in `lib/rules/`.
- **A test that reads a file by path** uses `import.meta.glob(..., { query: '?raw' })` or a `new URL(..., import.meta.url)`
  relative to the test, so moving a file means moving its tests and fixing these paths: run `npx vitest run`.
