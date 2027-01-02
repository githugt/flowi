# Features in depth

The longer descriptions behind the [README](../README.md): what you can send, requests, flows and the tools around them. Where the file layout is concerned, see [Collection layout](collection-layout.md).

## What you can send

A GraphQL request is an HTTP request with a query, variables and an operation name. An answer with an `errors` list fails
the step even though the status is 200. A subscription opens a WebSocket (`graphql-transport-ws`), waits for the number of
events you set, and shows them like any other message request.

gRPC methods come from server reflection or `.proto` files. Databases and data files are queried with SQL, with values
passed as parameters, and queries only read unless you allow writes.

You can bring in what you already have: OpenAPI, AsyncAPI, OpenRPC, `.proto`, Arazzo, Postman, Bruno, Insomnia, Hoppscotch,
Thunder Client, HAR, `.http` files and curl commands.

## Requests

One editor covers every kind of request: `{{templates}}` from environments, secrets and generators, several **variants**
of a request, **hooks**, assertions on the answer, values extracted from it, pinned examples and a history of responses.
The collage above shows six real answers: an HTTP login whose token feeds the next step, a gRPC call found by server
reflection, an SQS message sent and read back, a NATS request that waits for its reply, a PostgreSQL query with a
parameter, and a SQL query over a CSV file.

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/api-explorer.png"><img alt="The request editor with a response" src="../app/docs/images/api-explorer.png"></picture>

A **message request** can send, receive, or both. It subscribes first, sends, then collects the reply, so nothing is
missed. Set how many messages to wait for and a timeout, filter them with a condition, and check or extract values from
them as you would from an HTTP response. A WebSocket or SSE request has an Auth tab like an HTTP one (none, bearer,
basic, an API key, OAuth 2.0, a JWT, a client certificate, or a named authentication): the credential goes on the
connection when it opens, and is masked everywhere it could show.

![Receiving server-sent events, with message requests for each protocol in the tree](../app/docs/images/async-messages.png)

A **scenario** is a named set of changes you lay over a request when you send it: the same call as a VIP customer, over a
slow connection, or with a bad token. Flowi shows what it changes before it writes anything. (Scenarios are stored as
`overlays/*.flowi-overlay.yaml` and the CLI still calls them overlays; an **OpenAPI Overlay** is a different thing, a file
that edits an API description.)

## Flows

Drag steps onto the canvas, wire them together and press Run. Steps can be requests, asserts, conditions, delays,
subflows, webhooks and more. Dotted arcs show which values pass from one step to the next, and each step turns green or
red as it runs. Open any step to see what it sent and what came back, or run only part of the flow.

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/flow-editor.png"><img alt="A flow after a run: a loop that runs its steps three times, two at a time, and two branches run together" src="../app/docs/images/flow-editor.png"></picture>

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

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/arazzo-code.png"><img alt="The Arazzo file view of a flow" src="../app/docs/images/arazzo-code.png"></picture>

## Debugging a flow

In the window, a red dot before a step is a **breakpoint**: *Debug* in the Run menu runs the flow up to it and
pauses. While paused, the variables and the outputs of the finished steps can be changed, and *Continue* runs on to the
next breakpoint, *Step* runs one step.

- **A step that fails does not end the session.** The session pauses at the failed step ("Failed at login"). Change a
  variable or an output to fix it, then *Retry* runs that step again and goes on from there. *Stop* ends the session.
- **A breakpoint can have a condition**, written like a step's `when` over `vars`, `nodes` and `inputs`: `vars.count > 2`
  or `nodes.login.status == 401`. The run goes past the breakpoint when the condition is false, and *Step* ignores it.
  A condition that reads something not set yet (or has a mistake in it) is not taken as false: the run pauses and says
  why, so a breakpoint never silently stops firing. A condition that cannot be read is refused when it is typed.
- **Inside a loop, a branch or a group** a breakpoint pauses every time the run gets there, and the bar says which turn or
  lane is waiting (`each[2]/call`). A condition there can also read `item` and `index`. Only one step waits at a time, and
  no other step starts while it does (what is already under way finishes). The time limits of the loops and branches
  around it are off while debugging. *Step* stops at the next step on the same level or above. A step that fails in
  there pauses the session at the loop or branch that holds it, and *Retry* runs that whole step again.
- A breakpoint does not reach into a subflow: the flow that calls it runs it whole. Debug the subflow on its own to stop
  inside it.
- A debug session starts only when at least one breakpoint is set; a flow with none runs as usual. Breakpoints belong to
  the open flow, not to the file.

## Recording and forwarding messages

A message request (WebSocket, event stream, MQTT, Kafka, AMQP, NATS, SQS and the others) says where to listen, with what
credentials, and for which messages (its `match`). Three commands decide what to do with what arrives:

- `flowi stream capture <request> [--max 100] [--for 30s] [--into data/orders.csv]` listens and prints each message as
  it arrives, until the limit, the time, the end of the request or Ctrl-C. With `--into` the messages are kept in a CSV
  (`seq, at, type, key, partition, offset, headers, body, encoding`) inside the collection, where a dataset request can
  query it with SQL. A binary message is kept whole, in base64 (`encoding` says so), and sent on as its bytes. A header or a JSON field named like a credential is written as `(redacted)`; the file is as shared as your
  collection is, so mind what you capture.
- `flowi stream forward <from> <to>` listens with one request and, when it has stopped, sends each message with another, in
  order: a topic copied to another, a queue drained into a dev one, production traffic played against a test environment.
  The second request reads `{{payload}}`, `{{key}}`, `{{type}}` and `{{seq}}`; the message reaches it as it arrived, even
  one that holds `{{ }}`. `--dry` says what would be sent. A message that carries one of your masked secrets is not
  sent (it would send the mask) and is listed. So is a message that is not valid for the destination: a request whose
  message is a JSON body takes only JSON. Exits 1 when a message could not be sent, or was not valid for the destination.
  See *What forward takes off the source* below.
- `flowi stream replay <file> <to>` sends the messages of a capture file. The file never held a credential-named field, so a
  replayed message has `(redacted)` there; use forward when the credentials matter.

Forward sends after listening, not at the same time, so what it copies is bounded by `--max` and `--for`.

#### Reading Kafka from a time or an offset

A Kafka request's `offset` binding says where a read without committed offsets starts: `latest` (the default),
`earliest`, an offset number (use it with `partition`), a time such as `2027-01-02T10:00:00Z`, or how long ago, such as
`-15m`. A number outside what a partition holds is kept to it. With a `group` that has already committed, the group goes
on from where it was.

#### What forward takes off the source

A message is acknowledged on its source (deleted, completed or committed) only once it has been sent. One that failed,
was skipped or was not valid, and everything of a `--dry` run, is left there. Ctrl-C while listening sends nothing and
takes nothing. `capture` is different: what it hears, it takes, as the listening request itself does.

| Source | A message that was not sent |
|---|---|
| SQS, Pub/Sub, Service Bus, AMQP, JetStream | goes back and is offered again (with `delete: false` or a Service Bus peek, nothing is ever removed) |
| Kafka with a consumer group | is read again by the next run, and so is everything after it on the same partition |
| Redis stream with a consumer group | stays pending for the group: a new run does not read it on its own (`XPENDING`, `XCLAIM`) |
| WebSocket, event stream, MQTT, NATS without a stream, Redis pub/sub, JetStream with `ack: none` | is not held by anyone, so it is gone: use `--into` to keep what arrived |

A message can arrive twice: when sending takes longer than the source's visibility, lock or acknowledgement time (30
seconds for SQS by default, 10 for Pub/Sub), or after an earlier one of its Kafka partition was not sent. Keep a run
short with `--max`. One run holds at most 1,000 messages of an AMQP queue.

Forward sends `{{payload}}`, `{{key}}`, `{{type}}` and `{{seq}}`. With `--headers` it also copies the headers,
attributes or application properties each message's sender set, not the ones a transport adds (topic, message id,
delivery count). Those named like a credential (`Authorization`, `x-api-key`) are never copied, and are listed; the
destination request's own headers win. It is refused for a destination whose messages have no headers (WebSocket, event
stream, Redis channel). The source decides what can be carried: a destination may refuse some (SQS takes ten).

### In the app

A message request that can be kept open (WebSocket, event stream, MQTT, NATS) has a live feed: *Connect and keep open*
shows what arrives. **Record…** in the feed's header keeps a set of those messages:

- **Record…** opens a bar over the feed (the messages keep arriving while you set it up): stop after a number of messages,
  after a number of seconds, or when the connection ends, and optionally save the messages as a CSV in the collection
  (`captures/<request>.csv` is suggested). While it records, the bar shows the count and the time against their limits, with
  **Stop**. It records what the connection you already have open receives from then on, so it opens nothing new and the
  request's own receive count does not end it. A recording keeps up to 100,000 messages or 64 MiB, whichever comes first;
  a binary message is kept in base64 and sent on as its bytes.
- **Edit…** lists what was recorded, 100 to a page. Untick a message to leave it out of what is sent and saved, delete it, change its text
  in place (an edited message is marked, with *Undo*) or add messages of your own, at the end or after a message. The
  list belongs to the recording, so closing the window loses nothing; **Save** writes the ticked messages to a file in the
  collection (a credential-named field is written as `(redacted)`, as with the command line) and says when the list has
  changed since.
- **Send to…** sends the ticked messages, in order and one at a time, with another message request of the collection (one
  that has a message to send; it reads `{{payload}}`, `{{key}}`, `{{type}}` and `{{seq}}`, and a request that ignores
  `{{payload}}` is flagged). **Dry run** is on until you turn it off: it lists each message and what would happen to it,
  and sends nothing. A message that holds a masked secret is skipped and listed. A message must also be valid for the
  destination's type: a request whose message is a JSON body takes only messages that are JSON, so the dry run (and a real
  send) skips the others and says why next to each (*skipped: not valid JSON, which this destination sends*); a request
  whose message is text takes anything. While a send runs the dialog shows how many messages have been dealt with
  (*Sent 12 of 100*, *Checked 12 of 100* for a dry run) next to **Stop**. After a real send it says how many were sent,
  skipped and failed, and why.
- **Use as data** saves the ticked messages as a file (to the file already chosen, or to `captures/<request>.csv`, again if
  the list changed since) and asks which data file request reads it: one of the collection's CSV data file requests, which
  opens with its file set to the recording (a change to save with the others), or a new data file query, whose query looks
  at the first table of the file. A recording is a CSV like any other, so the rest is the data file feature as it is.
- **Discard** throws the recording away; a file it was saved to stays where it is. Text such as `{{vars.x}}` in a message is
  sent as typed, not replaced.

**Replay from a file.** On a collection's page, the *Uses* tab lists the files its requests read, and also the capture
files in its `captures/` folder that no request reads yet. A capture file (a CSV with the columns above) has **Send to…** on
its row: the same dialog as for a recording, on the file's messages as they are, with dry run, the JSON check and progress,
so yesterday's recording can be played again without recording again. Any message request of the collection that sends a
message can be the destination.

## Replayer

The replayer serves your saved responses as a local API, so a front end can work before the back end exists. Point it at
a real API in *record* mode and it forwards each call, saves the answer and turns calls it has not seen into new
requests. It can also misbehave on purpose, to test retries and error handling: answer a share of calls with an error,
drop the connection or add a delay. It can also cut a body off half way (`--fault-cut`: the headers promise the whole
body, half arrives and the connection closes) or send every body slowly (`--fault-body-rate`, bytes a second). A single
call can ask for it with a header, such as `X-Flowi-Fault: error:418`, `cut` or `slow:2000`.

The replayer's *Examples* list shows every request with the examples it can answer with. Its **Generate** button makes
the missing ones, and in a collection that kept an API description it is a menu with two ways:

- **One per request** makes one example for each request that has none, from the schema Flowi holds for it (the lowest
  success response).
- **One per documented response** makes an example for each response the description documents (200, 400, 404 and so on),
  using the description's own example values (see Designing an API from its description). The menu says first how many
  it would make, for how many requests and for which responses, and afterwards says how many were made. A response the
  request already has an example for, under any name, is left alone and never replaced or made twice. A collection with
  no description keeps the plain button.

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/replayer.png"><img alt="The replayer answering calls from saved examples" src="../app/docs/images/replayer.png"></picture>

## Record

Record turns the calls your app makes into requests. Flowi listens on a local address, such as `http://localhost:8787`,
and proxies to the real API: point your app, a browser or `curl` at it, and each call is passed on and answered
unchanged while Flowi keeps a copy. It runs beside the replayer, on a port of its own.

While it records, one tab lists the calls and another lists the requests they make, one for each endpoint, with ids in
the path written as `{{id}}`. Rename them, add a prefix, move them to a folder or remove some before anything is saved;
a removed request goes to *Ignored* and can be added back. Calls to leave out (CORS preflights, images and scripts, or a
rule of your own: a method, a path, a status or the kind of answer) are listed there too, with the reason. After Stop,
the review keeps the ones you tick, optionally with an example for each status an endpoint answered with, and can
also write a flow in the order the calls happened or save the whole session as a HAR file. When the collection already has a request for
an endpoint, or two requests (or two different bodies to one endpoint) are the same endpoint, the review shows them as a
base with the others under it and a warning beside each. Choose what happens to each: leave it out, keep it as a request
of its own, keep its answers as examples of the base, add it as a version, add it as a scenario, or replace what the base
sends (what you wrote stays). Replacing, adding a version and adding a scenario can be undone right after. Credentials in the calls
are written as secrets in the requests, never as values. If you choose an environment in the review, the values the calls
carried are stored there as secrets, so the requests send as they did; each id in a path becomes a variable of the request
with the value it had when recorded. Only HTTP and HTTPS (REST, GraphQL) are recorded.

## Webhooks

The **Webhooks** screen tests both ends of a webhook, without a tunnel or an outside service.

- **Send to your service.** Pick how the sender signs (GitHub, Stripe, Standard Webhooks or your own HMAC header), the
  address (`{{env.base_url}}/hooks/stripe` works) and the secret variable that holds the signing secret. For GitHub,
  also say which event it is (`push`, `pull_request`…): GitHub names it in a header, not in the body. Flowi posts
  the genuine event, then copies your service should refuse: a wrong signature, no signature header, one signed an hour
  ago (for the styles that sign a time) and a body changed after signing. *The same event twice* is off until you tick
  it; Flowi can show the two answers, not whether your service handled the event once. Each row says *accepted*,
  *refused*, *should refuse* or *should accept*.
- **Receive.** *Start listening* opens a port on `127.0.0.1` only, so the sender has to run on your machine or forward
  to it. Each webhook that arrives is listed with whether its signature checks out, and why not when it does not.
  **Save as request** keeps one as a request, without its credential headers, and **Send it on…** passes it to another
  address. The list holds the last 100, bodies up to 256 KB, and is gone when you close Flowi.

## HAR viewer

Open a HAR file, from your browser's Network tab or from a colleague, and read it as a timeline: every call with its
status, when it started and how long it took. Filter by *Errors*, *Slow* (a second or more) or *API only*, or search
URLs, headers and bodies. Authorization, cookies and password-like fields are masked, and the file is not written
anywhere.

**Run against my host…** sends the calls again, one after another, to an address you give, and shows what each one
answers now beside what was recorded. The recorded credentials are never sent (you can give an Authorization header to
send instead), a page's scripts and pictures are left out, and calls that change data are sent only if you tick them.
**Import as requests** hands the file to Import.

## Decoder

Paste a value from a log or a ticket and the **Decoder** says what it is: a JWT (with whether it has expired; the
signature is not checked), a Unix time, Base64, gzip, hex, URL encoding, a Flowi error code or an HTTP status.
Encodings inside encodings are undone one by one. Nothing is sent or saved.

## Reporting

Tell somebody how a run went, from the flow itself. A **destination** is named once in the collection's `flowi.yaml`:
Slack, Teams, Discord, PagerDuty, Opsgenie, a webhook of your own, or a saved request. An address or key reads a secret
(`{{secret.slack_hook}}`), so the file never holds the value. A **Report** step names a destination and sends a message
about the run so far: which steps failed and why, with the credentials masked.

- **A token or key.** A webhook can send headers, for a receiver that asks for one. Keep the value in a secret:

  ```yaml
  destinations:
    - name: own
      kind: webhook
      url: https://hooks.example/flowi
      headers:
        Authorization: Bearer {{secret.hook_token}}
  ```

- **When.** `failed` (the default), `passed` or `always`. PagerDuty and Opsgenie default to `always`: a failure opens an
  incident, and the next pass of the same flow closes it, so a flow that keeps failing is one incident.
- **Which failures.** `only: server, timeout` reports just those kinds: `assertion`, `server` (an answer in the 500s),
  `client` (400s), `network`, `timeout` and `other`.
- **Anything else.** A destination of kind *request* sends a saved request with the report as its values, so a row in a
  database, a message on SNS or SQS, or a call to a service Flowi has no kind for is an ordinary request with its own
  authentication.
- **Test it first.** `flowi destination test <name>` (and Test in the app) sends a sample that says a run passed, so an
  incident service is never paged by a test.


## Response workbench

Ask a saved response a question instead of reading it: which orders are over 100, what each customer spent. The
**Workbench** screen lists the responses Flowi has kept that hold JSON (a request's last answer, one saved by status, a
pinned example), by collection, with a search box. Nothing is sent again.

- **A response is a table.** The list of records in the body (a top-level list, or the field called `data`, `items`,
  `results`..., or any other list of objects) becomes the rows, and a nested object becomes columns (`address_city`). A
  list inside a record stays as JSON text. A body that is one record is one row. A response of several received messages
  (gRPC streaming, WebSocket, SSE, a queue) is one row for each message.
- **Builder** is the way in. Choose a response, then pick from lists: **Join** another (up to four in all; the matching
  columns are suggested), **Where**, **Group by**, **Show** (columns, a count, a total, an average, the smallest or
  largest) and **Sort by**. Each choice runs at once, and the SQL it amounts to is shown under it. **Edit as SQL** takes
  that statement to the Custom view.
- **Custom** is for writing it. The responses are on the left; each picked one is a table, with its name (which can be
  changed) and its columns, which go into the statement when clicked. **SQL** runs over up to four tables, so responses can
  be joined and summed; **JSONPath** reads the first response and shows its matches as rows. Ctrl+Enter runs it.
- **Table or chart.** The answer is a table. When it has a label column and a number column (an id is not drawn as bars), it
  can also be shown as a bar chart.
- **It stays as you left it.** Going to another tab and back keeps the picked responses, the choices, the statement and
  the answer; the builder runs its question again. Closing the Workbench tab starts over.
- **Nothing is changed.** The tables live in memory for the one question; a statement that would write is refused, and the
  database is set to refuse it too. Only responses already on disk are read.

## Database browser

See what is in a database before you write a query. The **Database browser** lists the sources your collection already
uses (database requests, and connections with a PostgreSQL, MySQL or MariaDB address), and for each one its tables and
views, their columns, types and keys, and the first rows. Values of columns named like a secret are shown as
`(hidden)`. It only reads. **Start a query** makes a database request for the table, beside the others of that
collection. It covers SQL databases (SQLite, PostgreSQL, MySQL, MariaDB), not Redis or MongoDB.

## Compare

**Compare** puts any two things side by side: two saved sends (of the same request or not), two environments, two saved
flow runs or pasted text. JSON is compared by value, and the items of a list are matched by a field you pick (such as
`id`), so a re-ordered list is not "everything changed". **Ignore** leaves out what you do not care about, such as a
timestamp, and keeps it listed. **Copy as Markdown** gives the differences as a table for a ticket. Secrets are never
read.

## Security check

**Security check** tries the usual mistakes against your own API. Use it only on an API you may test.

For each request it sends the request as it is, then changed copies: without its token, with an altered one, with
another user's token (kept in a secret you choose), from another origin, and with a broken input. It also reads the
answer's cookie flags and security headers, and looks for secrets and stack traces. The button says how many calls it
may make. Requests that change data are left out unless you tick them, and an environment marked **protected** is never
offered.

Each cell says *held*, *open*, *weak*, *public* (there is no credential to take away), *none* or *not checked*, and why.
For an open or weak one you see what was sent and what came back; **Copy for a bug report** writes it out, and **Keep as
a test** (for the token checks) makes a request that expects 401, 403 or 404, to run again after the fix. A result
says what these calls found, not that the API is secure. When the only credential is a cookie kept from an earlier
call and the answer is the same without it, the cell says *not checked*: write the cookie or token in the request.

## Resource ledger

A flow that creates data in a shared system should not leave it there. A **Clean up** step, put after the step that
creates something, names the request that removes it (`request`) and the values to send (`with`, such as
`id: "{{nodes.create.body.id}}"`), with `headers` when the removal needs one of the run's tokens. The values are read
when the step runs, so a loop registers one removal for each item. When the run ends, passed or failed, cancelled or
not, Flowi sends the removals, the last made first.

```yaml
- id: undo_create
  type: cleanup
  request: orders/delete
  with:
    id: "{{nodes.create.body.id}}"
```

The flow builder writes these steps itself when **Clean up after the run** is ticked. **Try on staging** sends each
removal as an ordinary step instead, so its result is shown.

- **`remove_when`.** `always` (the default), `failed` (keep the data of a run that passed, for someone to look at) or
  `never` (only list it). A step's `when` is its run condition, as on every step; a file that still has `when: never`,
  `failed` or `always` on a Clean up step is read as `remove_when`.
- **The ledger** lists what saved runs made and did not remove: a removal that failed, or one kept on purpose. Remove a
  run's leftovers later from the Ledger screen or with `flowi ledger clean <run-id>` (`--all` for every run); the
  removal is an ordinary request, sent in the environment and with the overlay the run used, and the run's file is
  updated. A run whose report lists a leftover is not pruned with older runs; clearing it from the Runs tab also takes
  it off the ledger.
- **A removal that could hit the wrong thing is not sent.** A value in `with` that comes out empty fails the step
  (`DELETE /orders/` can mean every order), and the builder takes the id from the step it undoes or asks.
- **Removed means removed.** A removal answered with anything but success is listed as failed, unless the request's
  `expect` says that status is fine (`2xx, 404` for a thing that may be gone already).
- **What is saved is sent as text.** A later removal from the ledger never reads a saved value as a template.
- **Secrets.** A saved run masks secrets and keeps no headers of a removal, so an entry whose values held a secret,
  or that had headers, can be removed while the run goes but not afterwards; the ledger says so.
- **Protected environments** list a Clean up step's removal among the writes they ask about, unless it is `never`, and
  what a paginate, probe, fetch or webhook step sends when it changes data.

## Moving data between an API and a table

A **Page through a list** step calls a request page after page and gathers the items of every page: `items` says where a
page's list is (`{{page.body.data}}`), and the style says how the API pages.

- **`cursor`** (the default) sends the cursor back, empty on the first page, and reads the next one from `next`
  (`{{page.body.next}}`). No cursor, or the same one twice, ends the walk. **`offset`** and **`page`** advance by what
  came back, or by one from 1, and a page shorter than `size` ends it.
- **Limits are not failures.** `max_pages` (100 by default, so a walk always ends) and `max_items` stop the walk, and
  the step says why in `stopped`: `end`, `empty-page`, `repeat`, `max_pages` or `max_items`. A page that fails fails the
  step.
- **`unique`** drops an item seen before (`{{item.id}}`) and counts it in `duplicates`: an API that pages by offset
  repeats rows when rows are added during the walk. A page that holds only repeats ends the walk.
- **`into`** also writes the items, masked, one JSON object a line, to `saved/<into>.ndjson`.

The rest is steps that already exist. To copy a list into a table, loop over `{{nodes.<step>.items}}` and send a
database request that inserts `{{item.<field>}}` for each. To send a table's rows to an API, loop over the select's
`{{nodes.<step>.body.rows}}`, send the request for each, and put a **Clean up** step after it: the ledger then holds one
removal for each row sent, and a run that fails halfway takes them back.

## Failing fuzz cases

A fuzz keeps what broke: for each failing bad body (the first 50), the body that was sent and the answer, with values
named like a credential masked. In the app, open the row to read both, **Copy report** for a bug report, or, on a
request's Fuzz tab, **Send again** to send only that body and see whether it still breaks.

## Behaviour probes

Fuzzing tests what an API does with bad input. A **Probe behaviour** step tests how it behaves, and gives a verdict (`pass`,
`fail`, or `inconclusive` when it could not tell) with a line of evidence for each thing it looked at. A `fail` fails the
step, with the evidence in the message and in the step's outputs; `on_fail: warn` keeps the run going.

- **`idempotent`** sends the request twice or more with the same values (an idempotency key in `with` is the same on every
  call) and compares status and body; `ignore` leaves out a field that always changes.
- **`conditional`** reads the answer's `ETag` (or `Last-Modified`), sends it back and expects a 304 with no body.
- **`race`** releases `times` calls at the same instant and expects exactly `succeeds` of them to answer 2xx (one, by
  default: a coupon is redeemed once). It lists how many calls got each status.
- **`rate_limit`** calls until the API answers 429 (at most `max_calls`), reads `Retry-After`, waits that long and checks
  the next call is let in. No 429 within the limit, or a wait longer than `max_wait`, is `inconclusive`. The calls are real:
  point it at an environment that can take them.
- **`pagination`** walks the list with two page sizes and compares the items by `unique`: an item that comes with one size
  and not the other, or one repeated across pages, fails it.

## Spec sync

A collection imported from an OpenAPI description keeps it. When its owner publishes a newer one:

```bash
flowi sync https://example.com/openapi.yaml --collection shop
```

lists every change and says whether it is **breaking** (a caller written for the old description can stop working: a
required parameter or field added, a field you read removed, a type narrowed, an enum value you send no longer taken,
an operation removed or moved) or **safe**, and which requests and flows of the collection each change reaches. A
change of what the API takes is looked for in what your requests send; a change of what it gives, in what your flows
and requests read from the response. A value that is a `{{template}}` is marked "maybe", because it is not known until
the request is sent.

Nothing is written until you add `--apply`, which keeps the new description and brings the requests up to date,
keeping what you edited in them. Without it the command exits 1 when a change is breaking, so a pipeline can stop on
it. `--output json` gives the same as data. The summary line names the versions the descriptions give themselves
(`info.version`), `pets 1.0 → 1.1: 1 breaking, 0 safe, 0 info`, and the JSON has them as `from_version` and
`to_version`; both are empty, and the line has no arrow, when a description gives none. Defaults, descriptions, examples and servers are not compared, because they
break no caller.

Either description can be Swagger 2.0: it is converted to OpenAPI 3 in memory, as the importer does, to compare, and no
file of yours is changed. Vendor extensions and OAuth flows are not compared.

In the app, a kept description has two actions on the collection page (Documents) and in the Manager's list of a
collection's specs:

- **Check for changes…** only reads. It compares a newer file or address with the kept copy and shows the review; nothing
  is prepared to write.
- **Update from spec…** shows the same review, then writes it.

The review is headed with the versions, "petstore 1.0 → 1.1" (the kept copy's `info.version`, then the newer one's), and
the last step says them again: "Updated petstore 1.0 → 1.1 from petstore-1.1.yaml." With either version unknown it is the
name alone.

The review lists every change sorted breaking, then safe, then info (grouped by operation), with chips to show one kind.
Choosing a change shows what it reaches: requests, flow steps and hooks, each marked "sure", or "might" when the value is
a `{{template}}`. "If you update" says which description is replaced, how many requests are refreshed, added and removed,
how many files are written, and how many requests and flows the breaking changes reach. An update with a breaking change
needs the box "I have read the N breaking changes" ticked first (the button is red until then); with nothing breaking it
is the usual button. The arrow keys move through the changes and Space ticks the box.

## Designing an API from its description

Write or change the OpenAPI description first, and the rest follows from it:

- **Requests** come from importing it (`flowi import openapi`), and `flowi sync <spec>` brings them up to date when it
  changes, saying what a change breaks (see Spec sync).
- **Checks** come with the import: each documented response is kept as a contract, and a run is checked against it.
- **A mock** comes from `flowi mock --apply`: a pinned example for each documented response of each operation, which
  `flowi serve` answers calls with, so a front end can work before any back end exists. The example is the one the
  description gives for the response (`example` or `examples` on the media type, or in the schema), else one made from the
  schema: a value of the right type, format, bounds and enum, the same every time (a date-time is
  `2024-01-01T00:00:00Z`, an integer its minimum or 1, a name `string`). Write-only fields are left out, and a schema that
  contains itself ends after a few levels. Responses with no JSON body, such as a 204, answer with the status alone.
- Without `--apply` it only lists what it would write. An example that is already there is never replaced, so one you
  wrote or edited stays what is served, and a response that already has an example under another name is not given a
  second one. Run it again after a `sync` to give the new responses their examples. In the app the same thing is the
  replayer's **Generate** menu, *One per documented response*.
- An operation whose request is not in the collection is listed and left alone: import or sync first.

The description is still edited as a file (or its wording in the app, see Spec sync): there is no visual editor for its
structure.

## Notebooks and documentation site

**Notebooks** are Markdown pages in the collection's `notebooks/` folder: a runbook, an onboarding guide, a "how do I
call this". A fenced block whose language is `flowi` runs a request or a flow:

````markdown
```flowi
name: login
request: auth/login
with:
  email: ada@example.com
```
````

A later block can use what a named one left: `{{blocks.login.token}}`, `{{blocks.login.status}}`, or a value of its
body (`{{blocks.login.body.items[0].id}}`). A reference to a block that has not run is an error that names it; the
request is never sent with a hole in it. Opening a notebook runs nothing. `flowi notebook run <name>` runs the blocks
and prints the page with each result under its block; `--write` saves the results in the file, and a second run
replaces them. A value named like a credential (`token`, `password`, `secret`…) is never written into the page, though
a later block still gets it. `flowi notebook export <name> -o page.html` writes one self-contained HTML page.

A block can check its own answer without changing the request: `expect: 404` (a status, a range like `4xx`, or a list)
and an `assert:` list written as a request's checks are (`status == 201`, `response.body.id != empty`). They stand for
that block only, show with the request's own checks under it, and a block that fails one fails the run. A wrong check is
reported when the page is read, not after the request has gone out.

Blocks are numbered in order. `number: 1` on a block starts again from 1 (for a new part of a page), `number: 10`
carries on from 10, and the blocks below count on from it.

The key in a block says what kind it is (`request:` or `flow:` today), so a new kind of block is a new key in the same
`flowi` fence. A block with a key that this version of Flowi does not have says so, and the rest of the page still works.

**The page's text** is Markdown, and a line break in it is a line break on the page, as in Obsidian: headings (each level in its own colour), **bold**, *italics*, ~~struck out~~,
==highlighted==, inline code, fenced code coloured for its language, links, nested lists, task lists, tables, rules,
nested quotes, and callouts written as Obsidian and GitHub write them (`> [!note]`, `> [!warning] Title`, `> [!formula]`, `> [!idea]`; `-` or `+`
after the `]` makes one fold, closed or open). The exported HTML page reads the same, apart from the colouring inside code
blocks, which is the app's.

You do not have to write the YAML. `flowi notebook new first-login --step auth/login --step auth/verify` makes a page
with a block for each, named after its request, and fills in what each needs: the request's own default, what an
earlier block leaves (`{{blocks.login.token}}`), or an empty value to fill in (`--style howto` makes one request with a
list of what it needs). In the app the block is a form, and a value can be picked from what the blocks above leave.
Notebooks are listed in the sidebar under their collection and the folders they are kept in, as flows are, and on the
collection page's Notebooks tab; **New notebook** asks for a title (and a folder, written `guides/name`) and the requests
and flows to start from, in order. Right-click a notebook (or press F2, Delete or the Menu key on it) to rename or move it,
duplicate it or delete it (it goes to the Trash and can be put back); dragging it onto a folder or a collection moves it
there. A change on the page (a value in a block, a block added or removed, a word typed in
Edit text) is a draft: the tab shows it is unsaved, Undo steps back, Read shows the draft as it will look, and Save writes
the file. The Simple view shows only the form and the result; the Advanced view adds **Checks** (the status it should
have, and your own assertions, laid over the block for this page only), which opens shut. A cog on each block holds its
name, environment and version, and is lit when one is not the default. A run says what it checked, what the request
extracted for the blocks below, and the response.

`flowi export docs --out site/` writes the whole collection as a documentation site for people who do not have Flowi:
an index, a page for each request (what it sends, what it checks, its pinned examples), a page for each flow and each
notebook. The pages are plain HTML with no script and nothing to fetch. Environments' values, secrets and saved
responses are never in them, and a header, query parameter or body field named like a credential shows `(redacted)`.
In the app, **Publish docs…** on the collection page's Documents tab (and **Export › Docs site…** on a notebook, which
starts with only the notebooks ticked) opens one dialog: tick what goes in (requests, flows, notebooks), choose the
folder (a path inside the collection's folder, or any folder; Browse… where the system has a folder dialog), and read
the list of pages that would be written, grouped by folder and with the ones that replace a page already there marked.
Nothing is written until **Publish to folder**, which says where the files went and can open the folder. The same rules
as the command apply: a page of the same path is replaced and other files are left alone. The dialog also refuses the
collection's own folder, a file, and a folder outside the collection that holds other files, and says why. The library
makes the pages (`Exports().DocsOf` takes the kinds to include; a site of notebooks alone has no links to requests), so
credential-named values stay `(redacted)` here too. It only writes files; hosting them is yours to do.
A run's report as one HTML page to share is `flowi run <flow> --report html=report.html` (see Reporting); `mermaid=` writes its sequence diagram.

## MCP server

`flowi mcp` works in one collection with the toolsets `explore`, `run`, `quality` (on by default), `specs`, `author` and `docs`,
and always `flowi_read` for opening large results in parts. It sends and runs only in environments you allow, changes no file
without `--allow-writes`, limits sends to 60 a minute, keeps results small (a larger one becomes a handle plus an outline),
returns failures with a code, the nearest names and the next calls, and writes an audit line per call. The full list of tools
and flags is in `cli/README.md`; the design is ADR 0034.

## Skills for AI assistants

`flowi mcp` gives an assistant tools, and a model that has only tools tends to guess their order and to repeat a failed call.
The **skills** are short instructions, built into the binary, that fix that. There are five, one per job:

- `flowi-explore`: orient with an overview, find by name, tag, method or status, read one request or flow, see its history,
  and open a large result in parts with `flowi_read` instead of asking for all of it.
- `flowi-run-and-debug`: validate, send a request or run a flow in an allowed environment, explain a failure before reading
  bodies, compare with a run that worked, check impact before and after a change, and what `out_of_scope` and
  `rate_limited` mean and do not mean.
- `flowi-author`: create and edit with a preview first, apply with the revision that was read (a changed file is a
  `conflict`), validate after every write, secrets only as `{{secret.name}}`, and when the server is read-only, ask the person to
  start it with `--allow-writes`.
- `flowi-spec-sync`: check the kept API description for breaking changes, preview and apply the update, plan and apply mock
  examples.
- `flowi-notebooks`: read, run and edit a notebook, and preview the documentation site.

Each has the same four parts: the workflow, the exact calls with example arguments, what to do for each failure code, and
what never to do. A test keeps them in step with the tools: a skill may name only tools that exist, and every tool is named
by at least one skill.

```bash
flowi skills list                 # names and what each is for
flowi skills show flowi-author    # the text
flowi skills install              # .claude/skills/<name>/SKILL.md in this project
flowi skills install --user       # in your home folder's .claude/skills, for every project
```

Installing writes `<folder>/<name>/SKILL.md`, says what it wrote, and changes nothing the second time. A file that differs
is not overwritten without `--force`. The same text reaches a client that does not read skill folders over MCP, as prompts
named after the skills and as resources `flowi://skills/<name>`.

## Scheduler

Run flows and notebooks on a cron schedule, each with its own time zone, from the app or without a window with `flowi serve`. A schedule
tells one of the collection's destinations (Slack, Teams, PagerDuty, a webhook …) when a run fails or passes. The same
server starts a flow or a notebook when it receives an HTTP call with a trigger token. Give each caller its own named
token: the screen lists which token made each recent call, and one can be turned off or removed without touching the
others. The screen draws the next runs on a 24-hour timeline.

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/scheduler.png"><img alt="Schedules, the next 24 hours and the HTTP trigger" src="../app/docs/images/scheduler.png"></picture>

## Blueprints

Blueprints are templates, and Flowi ships some of its own. The page has three tabs:

- **New requests:** the hooks a new request starts with, by type (HTTP read and write, GraphQL query, mutation and
  subscription, gRPC, messages, databases and data files). They follow the request when its type changes, until you
  edit them, and a collection can keep its own copy.
- **Add-ons:** checks and negative tests to add to a request, such as "Fast enough", "Created", "Not found" and "Bad
  credentials". A negative test takes the success checks away, so it does not contradict them.
- **Flows:** whole flows to copy and adapt, such as sign in and call, token refresh, create, read and delete, poll until
  ready, and publish and await.

You can also save your own hooks or flows as blueprints. In the CLI, `flowi blueprint ls --built-in` lists the shipped
ones; give a path such as `built-in/templates/sign-in-then-call` to `blueprint show` or `new flow --from`.

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/blueprints.png"><img alt="The blueprints screen" src="../app/docs/images/blueprints.png"></picture>

## Drift checking

Flowi learns a schema from the responses it sees. **Check drift** runs a flow and compares every response with it, and
sorts the differences into *missing* (a required field is gone), *changed* (a field has another type) and *new* (a field
the schema does not know). When a change is intended, press **Accept** and the next check measures against the new
shape. The dialog also gives the command that runs the same check in CI.

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/drift-check.png"><img alt="A drift check that passes, with the command that runs it in CI" src="../app/docs/images/drift-check.png"></picture>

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
  `Deprecation` or `Sunset` headers. A request made from an operation that the collection's OpenAPI 3 description marks
  `deprecated` is listed under Problems (`FLW-REQ-019`), before the server says anything.
- **Impact, coverage and access.** See what uses a request and whether it still fits, how much of an API description
  your flows exercise, and whether another user can reach what a flow made.

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/collection-status.png"><img alt="A collection's endpoints grouped by path, with the kind of each request" src="../app/docs/images/collection-status.png"></picture>

## Also included

- **Types from a response.** In a response's menu, copy the type of its JSON body as TypeScript interfaces, Go structs or
  Kotlin data classes. It describes that one response: a field some list item lacks is optional.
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
- **One question for every credential.** In the app, a token, password or key typed into a request, an authentication, a
  destination or an environment is asked about when you save: a **secret** (the default) or **plain text**. For a secret
  you pick which environments get a value, the same one or a different one each, and it is copied into each of them:
  nothing reaches an environment you did not pick. A line under the field says whether it is plain text or which
  environments hold the secret.
- **Safe imports.** An import shows a preview of every file and writes nothing until you confirm. Credentials become
  secrets, never text in a file. A request the collection already has (the same file, or another file that makes the
  same call) is marked in the preview, with what differs. Choose per request, or for all of them: leave it out, keep it
  as a request of its own, add it as a version, add it as a scenario, or replace what the request you have sends (your
  notes and variables stay). Before anything is changed you are told what; replaced requests and added versions can be
  undone right after. Saving a try-out request into a collection that has the same call asks the same.
- **Runner.** Choose Run… on a collection, a folder, a request, a flow or a group of tabs, tick and order the steps, and
  run them. The result lists every iteration and each call in the order it happened; click a call to read what was
  sent and what came back.
  - **Dry run** shows what each step would send in the chosen environment, and sends nothing. A value that an earlier
    step sets is named, not guessed.
  - **Step through** waits before each step. Send the next one, run the rest, or stop.
  - **Run failed again** sends only the steps that failed or were not reached. They are given what the other steps read
    from their responses, so an order is not made twice. A value the run kept masked (a token) cannot be handed over,
    so the step that reads it from the server runs again too.
  - **Comparison.** After a second run, each step says what changed: passed or failed, the HTTP status, or a large
    difference in time. The result sums it up in one sentence.
  - **k6 script** writes the ticked steps as a load-test script to copy or save, and lists what the script cannot say.
- **Tab groups.** Name and colour tabs that belong together, fold them into one chip when you need the room, and run
  them from the group's menu. Folding keeps the tab you are on in view.
- **Simple or Advanced.** One switch in the status bar: Simple shows what you need to send a request and read the
  answer, Advanced every control and detail.

<picture><source media="(prefers-color-scheme: light)" srcset="../app/docs/images/light/env-compare.png"><img alt="Environments side by side: a secret shows only whether it has a value" src="../app/docs/images/env-compare.png"></picture>
