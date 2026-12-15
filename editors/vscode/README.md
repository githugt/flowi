# Flowi for VS Code

A thin extension that drives the `flowi` command line tool. It holds no Flowi logic of its own.
It needs the `flowi` binary (see the root README) and the Red Hat YAML extension (`redhat.vscode-yaml`).

## What it does

- **CodeLens.** A `Send` lens at the top of every `*.req.yaml` runs `flowi send <request> --headers`. A `Run` lens at
  the top of every `*.arazzo.yaml` (or `*.flow.yaml`) runs `flowi run <flow>`. Output goes to the **Flowi** output
  channel (screenshot: the channel with the command line, the status line and body, then `exit 0`). The command runs
  in the collection folder (the nearest folder with a `flowi.yaml`), so the collection must be mounted in your Flowi workspace.
- **Problems panel.** `flowi validate --output json <collection>` prints one JSON object per line (code, severity,
  file, line, column, message, hint). They become entries in the Problems panel with the file, line, and the FLW code
  (screenshot: a squiggle on the `id:` line with `FLW-ID-002`). It runs on save of a Flowi file and through the
  command **Flowi: Validate collection**. `validate` only reports line 0 for some collection-level problems; those show on line 1.
- **YAML schemas.** `yamlValidation` associates the Flowi JSON Schemas with request, flow, folder, manifest, auth and
  blueprint files, so the YAML extension gives completion and validation.

## Settings

| Setting | Default | Meaning |
|---|---|---|
| `flowi.binaryPath` | `flowi` | Path to the binary |
| `flowi.defaultEnvironment` | empty | Passed as `--env` |
| `flowi.validateOnSave` | `true` | Validate when a Flowi file is saved |
| `flowi.runOutput` | `text` | `text` or `json` (NDJSON events) for `flowi run` |

## Schemas: bundled copies, not `flowi schema`

`yamlValidation` needs files on disk at activation, and the YAML extension resolves the `$ref` to
`common.schema.json` relative to the schema file. Running `flowi schema <kind>` at start-up would make completion
depend on the binary being installed and on a process spawn, and would not resolve `common.schema.json`. So
`schemas/` holds copies of `lib/schema/*.schema.json`. `npm run sync-schemas` refreshes them (it runs before
packaging); `npm run check-schemas` fails when they have drifted, for CI.

Note: the flow schema is titled `*.flow.yaml`, but flows on disk are `*.arazzo.yaml`; both are associated.

## Develop

```sh
npm install
npm test               # compiles and runs the mocha tests of the parsers (src/parse.ts)
npx vsce package       # builds flowi-vscode-<version>.vsix
```

Press F5 in VS Code with this folder open to try it. The extension host itself is not covered by automated tests.
