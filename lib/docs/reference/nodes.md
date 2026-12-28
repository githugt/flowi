# Node reference

Generated from the node registry (`go test ./internal/nodes/ -run Reference -update`). Do not edit.

Every node also takes the common fields `id`, `name`, `description`, `needs` (steps this one waits for, taken when they succeed), `after_failure_of` (steps whose failure starts this one; a step in both lists runs either way), `after_outcome` (`step:outcome` entries: the step starts this one when its request ends with that outcome, one of the `outcomes` its version names; a step with no arrows follows the one before it), `when`, `concurrent`, `on_error` (`fail`, `continue`, `goto:<id>`), `timeout`, `skip` (`true`: the step, and what is inside it, does not run in any run of the flow, and is reported as skipped) and `attach` (the id of a request or subflow node right next to it that the canvas shows it with; a view only, the run order is the list order) and `attach_at` (`above` or `below`: draw it in a stack above or below that request, not beside it).

## Call

### `request`

Run a saved request, with its version resolution and API hooks.

Fields: `request`, `version`, `overlay`, `open`, `listen`, `over`, `close`, `hooks`, `with`, `headers`.

### `fetch`

An ad-hoc HTTP call (no saved request, no hooks), optionally transformed.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `url` | template | yes |  |
| `method` | string |  | Default GET. |
| `headers` | map of templates |  |  |
| `query` | map of templates |  |  |
| `body` | any |  | A string is sent as text; a mapping or list as JSON. |
| `transform` | template |  | Rendered with response in scope; becomes `nodes.<id>.value`. |

### `webhook`

Send a payload to a URL; wait for the answer or fire and forget.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `url` | template | yes |  |
| `method` | string |  | Default POST. |
| `headers` | map of templates |  |  |
| `query` | map of templates |  |  |
| `payload` | any |  | A string is sent as text; a mapping or list as JSON. |
| `wait` | boolean |  | Default true. With false the run goes on; a failure is only a warning. |

### `subflow`

Run another flow with its declared inputs; its outputs become this node's.

Fields: `flow`, `with`.

## Data

### `set`

Write variables. `values` is a list run in order, each `{name, from, value}` where `from` is `expr` (the default; `value` is a template), `literal` (`value` as written), `generate` (`value` uses generators such as `{{$uuid-v4}}`; optional `seed`) or `response` (post-hooks; `in` is `body`, `header`, `cookie` or `status`, with `path`, `header`, `cookie` or `regex`). Add `keep: collection` or `keep: global` to a value to also hold it in memory for that scope, where any request reads it as a plain `{{name}}` until Flowi closes. Or `target` and `value` for one variable or, in pre-hooks, a request field.

Fields: `values`.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `target` | string |  | Without `values`: `vars.<name>`; in pre-hooks also `request.method`, `request.url`, `request.headers.<Name>`, `request.query.<name>`, `request.body[.<path>]`, `cookies.<name>`. |
| `value` | any |  | Without `values`: what `target` is set to. |

## Check

### `assert`

Check a condition, or that an earlier request's response matches its kept schema; on_fail: error stops, warn continues.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `check` | expression |  | True or false, written without braces. Give check, schema, problem or any of them. |
| `schema` | string |  | The id of an earlier request step: passes when what it received matches the response schema kept for its request. |
| `problem` | string |  | The id of an earlier request step: passes when what it received is a problem details document (RFC 9457): application/problem+json, a JSON object whose type, title, status, detail and instance are used as the RFC says. |
| `on_fail` | one of `error`, `warn` |  |  |
| `message` | template |  |  |

### `compare`

Compare two values (two responses, or a response and a saved good one) and list what differs; ignore the fields that always change.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `a` | expression | yes | The value to check, written without braces, e.g. nodes.create.body. |
| `b` | expression | yes | What it is compared with, e.g. nodes.expected.body. |
| `ignore` | any |  | Paths left out of the comparison, e.g. [$.id, $.items[*].createdAt]. [*] stands for any position of a list. |
| `on_fail` | one of `error`, `warn` |  |  |

### `fuzz`

Send a request with bad bodies made from its good one, and fail when the server breaks. Say where bad values go and, if you like, what they are.

Fields: `request`, `version`, `overlay`, `hooks`, `with`, `headers`.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `count` | integer 1–200 |  | The most bad bodies to send in all (default 20), not for each field. Each has one thing wrong, in one place. They are taken one place at a time, round after round, in a fixed order, so a small count still touches many fields once before it touches any twice. |
| `places` | any |  | Where bad values go, as a list of `{path, values, only, skip}`. `path` is owner.email, tags[0] or body (the whole body). `skip: true` leaves the place and what is under it out. `values` are your own bad values for it, added to the built-in ones or, with `only: true`, instead of them. A value that is valid JSON is that value (`null`, `12`, `true`, `[]`; `"12"` is the text 12); anything else is text. In text, `${long:5000}`, `${repeat:ab:300}`, `${nul}`, `${crlf}`, `${rtl}` and `${emoji}` stand for what they say. A path the body does not have is added to its parent. Without `places`, every field gets the built-in values. |
| `plan` | boolean |  | Send nothing: list what would be sent (the fields and each bad body's place and value) in the step's outputs. |
| `expect` | one of `no_server_error`, `rejected` |  | What passes: no_server_error (default) fails on a 5xx or no answer; rejected also fails when the server accepts a bad body (a 2xx or 3xx). |

### `condition`

Branch: check with then/else, or cases (first true when) with else as default.

Fields: `then`, `else`, `cases`.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `check` | expression |  | True or false, written without braces, e.g. nodes.login.status == 200. then runs when it is true, else when it is not; leave it empty when you use cases. |

## Control

### `delay`

Wait a fixed or random time (2s, 1s..3s).

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `duration` | template | yes | A duration ("2s") or a range ("1s..3s") picked with the run's seed; may be a template. |

### `batch`

Run the body for each item of a list, or N times, with bounded concurrency.

Fields: `body`.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `over` | template |  | The list to repeat over, usually a list an earlier step produced or an input. The steps inside run once per item; there `item` is the current one and `index` its position. Set over or times, not both. |
| `times` | integer 1–100000 |  | Repeat a fixed number of times instead of over a list; `index` counts from 0 (and `item` is the same number). |
| `concurrency` | integer ≥ 1 |  | Iterations in flight (default 1); capped by the run-wide limit. |
| `label` | template |  | Names each iteration in the run tree, reports and failures instead of its number (item, index in scope): `{{item.email}}` gives users[ada@example.com]/create. Slashes and brackets become _, long names are cut, repeats get #2. |
| `layout` | one of `vertical`, `horizontal` |  | How the canvas draws the steps in the body: vertical (default) stacks them top to bottom in a box under the loop, horizontal puts them in one row. It changes only the picture, not the run. |

### `run_till`

Repeat the body until a condition holds or a limit is reached.

Fields: `body`.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `until` | expression | yes | Checked after each iteration; sees that iteration's nodes. |
| `max` | integer 1–10000 |  | Most iterations (default 10). |
| `interval` | duration |  | Wait between iterations. |
| `max_duration` | duration |  | Stop once this much time has passed. |
| `layout` | one of `vertical`, `horizontal` |  | How the canvas draws the steps in the body: vertical (default) stacks them top to bottom in a box under the loop, horizontal puts them in one row. It changes only the picture, not the run. |

### `parallel`

Run branches at once; wait for all, any, or the first success.

Fields: `branches`.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `wait` | one of `all`, `any`, `first-success` |  | Default all. |
| `concurrency` | integer ≥ 1 |  | Branches in flight (default: all); capped by the run-wide limit. |

### `try`

Run the steps of try; if one fails run catch, then finally whatever happened.

Fields: `branches`.

### `approve`

Hold the run until a person says go. Use it before a step that changes data on a server that matters.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `message` | template |  | What the person is asked: what will happen next, and where. May be a template. |
| `timeout` | duration |  | How long to wait for an answer (2m, 1h); with none, as long as the run lasts. No answer in time is a no. |

### `stop`

End the run here: nothing after it starts. Useful in a branch of a condition.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `status` | one of `passed`, `failed` |  | How the run ends: passed (default) is a normal end that skips the rest, failed ends it as a failure. |
| `message` | template |  | Why it stops; written to the run log, or into the failure. |

### `loop_control`

Inside a loop: end this item or round here and go on with the next, or leave the loop. Useful in a branch of a condition.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `action` | one of `next`, `leave` |  | What it does: next (default) ends the current item (batch) or round (run_till) here, counts it as passed and goes on with the next one; leave ends the loop: a run_till counts as met, a batch starts no more items and lets the ones already running finish. It acts on the nearest loop around it, and only works inside a batch or run_till body. |
| `message` | template |  | Why; written to the run log. |

### `close`

Close connections kept open between steps (a request with open) at this point of the flow, instead of when the run ends. Useful after a failed step, in a branch of a condition.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `connections` | any | yes | What to close: the names of connections (a list, or names separated by commas), or `all` for every connection still open. `all` never fails. A name that is not open is a warning, not a failure: it may never have opened, or have closed already. Messages a connection held that no step collected are reported as it closes. |
| `message` | template |  | Why; written to the run log. |

## Output

### `log`

Write a message or value to the run log.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `value` | template | yes |  |

### `note`

An annotation in the run summary; no side effect.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `text` | template | yes |  |

### `digest`

A summary of the run so far, or of a finished node, sent to stdout, a file or a webhook.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `of` | string |  | "run" (default) or the id of an earlier node. |
| `sink` | one of `stdout`, `file`, `webhook` |  | Default stdout. |
| `format` | one of `markdown`, `text`, `json` |  | Default markdown. |
| `file` | file name |  | For sink file: a plain file name, written under the workspace's `digests/<flow-id>/`. |
| `url` | template |  | For sink webhook: receives {"text": …}, or the report itself for format json. |
| `style` | one of `text`, `slack`, `discord`, `teams`, `email` |  | For sink webhook: the payload shape: text and slack send {"text"}, discord {"content"}, teams a MessageCard, email {to, subject, text}. Default text. Ignored for format json. |
| `to` | template |  | For style email: the recipient. |
| `subject` | template |  | For style email: the subject. Default "Flowi digest". |

### `save`

Save a value (masked) under the workspace's `saved/<flow-id>/`: overwrite, latest by status, or append.

| Parameter | Kind | Required | Notes |
|---|---|---|---|
| `key` | file name | yes | What the value is saved as: a plain file name without extension. |
| `value` | any | yes | What to save, e.g. "{{nodes.login}}". |
| `mode` | one of `overwrite`, `latest-by-status`, `append` |  | overwrite (default): `<key>.json`; latest-by-status: `<key>/<status>.json` from `value.status`; append: a line in `<key>.ndjson`. |
