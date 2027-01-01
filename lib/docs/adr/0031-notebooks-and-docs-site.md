# 0031: Notebooks and a documentation site

- **Status:** Accepted
- **Date:** 2026-12-28
- **Builds on:** 0007 (request rendering), 0009 (flow runtime), 0028 (report destinations, for the report page)

## Context

A collection is a tree of requests. A person who wants to write down *how to call this*, for a runbook or a new
colleague, had to leave Flowi for a wiki, where the examples go stale and the real request cannot be run. And a
collection could only be read by someone with Flowi; there was nothing to hand to a partner or put on an intranet.

## Decision

- **A notebook is a Markdown file** in `notebooks/`, with fenced blocks whose language is `flowi`. Each block is YAML
  naming a request or a flow, with `with` (a request's bare names) or `inputs` (a flow's). The page stays plain Markdown:
  any viewer shows it, a diff reads, and git merges it.
- **Reading never runs anything.** `Notebooks.Run` runs the blocks, in order, only when asked, and writes the results
  into the file only with `Write`. A result sits between two comment lines under its block, so a second run replaces it
  and the text around it is never touched. A page with no results parses and renders back byte for byte.
- **A block can use an earlier one**: `{{blocks.<name>.<key>}}` is its status, one of its extracted values or outputs,
  or a value of its body. A reference to a block that did not run, or to a value it does not have, makes that block an
  error that names it; a request is never sent with a hole in it. This is resolved by the notebook before sending, so
  it needs nothing from the engine.
- **A notebook is a file in a collection, and a collection is committed**, so what a run writes into it is redacted by
  the rule saved reports already use: a JSON field, a form field or an extracted value named like a credential is
  `(redacted)`. The block that follows still gets the real value from memory. Free text bodies are shown as received.
- **A docs site is plain HTML**: one folder of pages with the style inline, no script and nothing fetched, so it can be
  put on any file server or opened from disk. It is made only from what is written in the collection (requests, flows,
  pinned examples, notebooks): never environment values, secrets or saved responses, and credential-named values shown
  as `(redacted)`. Names and paths are escaped and made safe as page paths, so a name cannot add markup or leave the folder.
- **Markdown for those pages is rendered by a small escape-first renderer** (`internal/mdhtml`), not a dependency:
  everything is escaped before anything is added, raw HTML is shown as text, and a link is kept only for http, https,
  mailto or an anchor. A notebook is a file anyone can commit, so what it says must never become markup.
- **The run report already had an HTML form** (`flowi run --report html=…`), as one page to share; it is not duplicated.

## Amendment: checks on a block, and blocks made from forms

- **A block may carry `expect:` and `assert:`**, laid over the version that is sent for that send only
  (`SendOptions.Expect`, `SendOptions.Assert`) rather than evaluated beside it. The engine then judges them with the
  request's own checks, in the real scope (variables, extracted values), and they show in the same list. Evaluating them
  afterwards on the stored record (`EvalChecks`) was the cheaper choice and was rejected: it cannot see variables, so a
  check that reads `{{vars.x}}` would be unknown. The request is not changed.
- **A block is written from a form**, in a fixed order (`Block.YAML`), by replacing the fence only. A comment inside a block
  is therefore lost when a form saves it; text, results and everything outside the fence are not touched. An edit that
  would not read back as a block that can run is refused and writes nothing.
- **What a block must give is read, not typed**: the names a request reads from `with` or bare (`analysis.RequestInputs`),
  less what an environment holds, with the default of the version and what the named blocks above leave (a request's
  extractions, a flow's outputs) offered as `{{blocks.x.name}}`.

## Amendment: folders, and a page that is a draft until it is saved

- **A notebook is named by its path under `notebooks/`**, so `guides/start/first` is `notebooks/guides/start/first.md`.
  Each part of the name is held to the old rule for a name, and `..`, a leading `.` and an empty part are refused, so a name
  cannot leave the folder. The sidebar draws notebooks under their collection and folders as it does flows.
- **The library edits text, not files.** Every edit (`SetBlockIn`, `AddBlockIn`, `RemoveBlockIn`, `AddStepIn`, `NeedsIn`,
  `RunIn`, `Preview`) takes the page's text and returns the new text; only `Save` and `New` write. The app holds the text as a
  draft, so a form value or a block added is a change the tab shows as unsaved, can be undone, and is written by Save. Running a
  draft writes nothing; the page with its results is handed back for the window to keep in the draft. The file-based
  functions stay, as thin wrappers, for the CLI.
- **Rename, move, copy and delete are files too.** `Notebooks.Move` renames to a name that may carry a folder (making the
  folders it needs and removing those it leaves empty; a taken name is refused), `Notebooks.Duplicate` copies beside the
  original, and `Trash.DeleteNotebook` puts the page in the trash like a request or a flow (the trash item holds the one `.md`
  file, vetted as a notebook name when it is restored). The sidebar's menu and a drag onto a folder call them; a notebook with
  unsaved changes is not moved, so no draft is left under the old name.

## Consequences

- A block runs a request with the environment's real values, so running a notebook can change data in that environment.
  That is what the person wrote; opening it does not.
- A free text body (HTML, a log line) may hold a value the redaction cannot know is a credential. `--write` saves what
  the response said; review a notebook before committing it as one would any file.
- The sequence diagram and response diffs are not in the report page; `--report mermaid=…` writes the diagram.
