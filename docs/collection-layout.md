# Collection layout

What Flowi puts on disk, and where. This page is the written contract of the layout; the [README](../README.md) has the overview.

Flowi keeps three kinds of things in three places, and it matters which is which:

- **A collection** is plain files in a folder of your choice. This is what you commit and share through git.
- **The workspace** is yours: your settings, your environments, the encrypted vault, your drafts and trash. It lives in
  Flowi's config folder and is never part of a collection.
- **What runs produce** (saved responses, run reports, cookies, unsaved edits) lives in the workspace's `data` folder,
  one per collection, so that `git add -A` never picks up half-typed tokens or a response with a secret in it.

The files Flowi owns (a collection, request, folder, flow, environment, named authentication, blueprint and the settings)
have a schema in [`lib/schema`](../lib/schema), which editors can use for completion.

## A collection (commit this)

```text
my-collection/
├─ flowi.yaml                       the collection: id, name, description, variables, connections, destinations, statuses, settings, hooks, dependencies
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
├─ notebooks/
│  ├─ first-login.md                a Markdown page with live request and flow blocks; results are written under them
│  └─ guides/                       folders keep notebooks in order, as they do requests and flows
│     └─ call-login.md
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
- **Notebooks** are named after their file, with the folders in front: `notebooks/guides/call-login.md` is the notebook
  `guides/call-login`. The sidebar draws them under their collection in these folders, as it does flows.
- **Folders** are real folders, and a folder is only what its name says. Two have a purpose in the code: the replayer
  puts calls it recorded in `requests/recorded/`, and a gRPC import goes under `requests/grpc/`. Any other folder,
  such as `flows/hooks/` in the example collection, is only a way to keep things in order.
- **Deleting or moving requests never touches `descriptions/`.** A document is the source of many requests and is what
  Update and Save work from, so it stays until you remove it from the collection page.
- **`descriptions/<name>.source`** is optional: one line holding where a description came from, either an `https://` address or
  a path inside the collection. The MCP tools `flowi_spec_check` and `flowi_spec_apply` read the newer description from it; an
  address that holds credentials, uses plain http (except on this computer) or points into a private network is refused.

## The workspace (yours, not committed)

```text
~/.config/flowi/                    the config folder (FLOWI_CONFIG_DIR changes it; the system's own config folder on macOS and Windows)
├─ settings.yaml                    your personal settings
└─ workspaces/<name>/
   ├─ workspace.yaml                the collections mounted (id and path), the workspace's character, schedules, environment groups, workspace settings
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

## What runs produce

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

## Sensitive data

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

## Keeping it stable

These names and folders are a contract: git history, other people's collections, editors and CI scripts depend on
them. Do not rename or move one, or change what it holds, without a migration for collections that already have it (the
`format` number in `flowi.yaml` and `min_version` exist for that) and without updating this page. A test
(`lib/layout_doc_test.go`) fails when the code starts using a file kind or folder this page does not mention.
