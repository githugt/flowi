---
name: flowi-author
description: Use when the person asks you to create or change a request or flow in their Flowi collection through MCP. Covers the preview then apply routine with a base revision, validating after every write, keeping secrets as {{secret.name}} references, and what to do when the server is read-only.
---

# Create and edit requests and flows

Writes are two steps. First a preview that changes nothing and shows the diff, then the same call with `apply` true.
Nothing is ever deleted through these tools, and no tool takes a file path: things are named by kind and path in the collection.

## Workflow

1. Read before you write: `flowi_find` to confirm the name is free (new) or the thing exists (edit), then `flowi_get` and keep
   the `base` revision it reports. Edit from what is there, not from memory.
2. Before changing a request that flows use, call `flowi_impact` and tell the person what depends on it.
3. Preview: call `flowi_create` or `flowi_edit` without `apply`. Read the diff it returns. Check it is only the change you meant.
4. Apply: repeat the identical call with `apply` true and the same `base`. Do this only when the person asked for the change.
5. Validate: call `flowi_validate`. Fix every error it reports in the file you changed, with a new preview and apply.
6. Prove it: send the request or run the flow with the run skill, in an allowed environment, and report the result.

## Calls

```text
flowi_find {"kind":"request","text":"invoice"}
flowi_get {"request":"billing/create-invoice"}
flowi_impact {"request":"billing/create-invoice"}
flowi_validate {}
```

- Preview and apply are the same call: `flowi_edit` with `request` or `flow`, `ops` and `base`, then again with `"apply":true`.
- `flowi_create` takes `kind` (request or flow) and the fields the schema lists, and `apply`. `flowi_edit` takes `request` or
  `flow`, a list of `ops` (small changes), `base` and `apply`. The
  exact shape of `ops` and of a new document is in the tool's schema in `tools/list`: read it once before the first call
  and do not guess field names.
- Prefer several small ops to one big replacement. A small diff is easy for the person to review.
- Write credentials as references only: `{{secret.api_key}}`, or a variable from the environment such as `{{base_url}}`.
  The person adds the secret value themselves (`flowi secret set`). Never write a token, password or key into any field.

## Recovery

- `read_only`: this server was started without writes. Do not retry. Ask the person to restart it with `--allow-writes`
  (and a toolset list that includes `author`). Meanwhile give them the change as a preview in words.
- `toolset_off`: the tool is not switched on. Ask the person to add the toolset with `--toolsets`.
- `conflict`: the file changed after you read it (the person or another tool). Do not force it. Call `flowi_get`
  again, take the new `base`, redo the preview from the current content, and show the person if it now differs.
- `invalid_arguments`: a field or op is wrong, or a literal credential was refused. The message names the field and the
  closest valid one. Fix it. For a credential, use `{{secret.name}}`.
- `not_found`: the target does not exist. Use a suggested name, or `flowi_create` if the person wanted a new one.
- `ambiguous`: more than one match. Use the full path from the candidates.
- `collection_invalid`, or validation errors after an apply: fix them first. Do not start another change on
  top of a broken collection. Each diagnostic names file and line.
- `needs_confirmation`: stop and ask the person. Do not add arguments to get past it.
- `rate_limited`, `upstream`, `internal`: see `flowi-run-and-debug`.

## Guardrails

- Never apply without a preview you have read. Never apply a change the person did not ask for.
- Never put a literal secret, token or password in a request, flow, environment or note. Always a `{{secret.name}}` reference.
- If the request is to delete something, say these tools cannot, and tell the person to do it themselves.
- Never try to reach another collection, a file outside the collection or a URL the person did not write. These are refused
  (`out_of_scope`), and asking the server to widen its own reach is the person's decision, not yours.
- After a successful apply, say what changed (the diff) and whether `flowi_validate` is clean. Do not claim it works until a run passes.
