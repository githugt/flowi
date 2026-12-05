# 0026: Connections kept open between steps: listen, collect, close, and release with the iteration

- **Status:** Accepted
- **Date:** 2026-12-02
- **Builds on:** 0018 (async requests), 0009 (flow runtime)

## Context

0018 made every async request connect, work and close within one step, and said connections kept open between steps
were "not done". They were done afterwards: a request step may say `open: <name>` (connect, subscribe at once, keep the
connection under that name), `over: <name>` (send and collect on that connection) and `close: true` (close after the
step), and a session holds what arrives between steps in an inbox. Using them for a real service exposed what was
missing:

- To watch an event stream while another step makes something happen, the watching step had to wait for a count of
  messages and close, or run beside the writing step in a `concurrent` branch or a `parallel` group. A step could not
  simply start listening.
- A connection was released only by an `over` step with `close: true`, or when the run ended. A step that failed in
  between left it open, and a connection opened inside a `batch` or `run_till` iteration made the second iteration fail
  with "a connection named … is already open".
- Messages that arrived and that no step ever collected were dropped with the connection, silently.

## Decision

- **`listen: true` on a request step that has `open`.** The step connects and subscribes, sends when its request sends
  (waiting for the send, so nothing sent while subscribing is lost), and returns without waiting for what arrives. Later
  steps run `over` the connection and collect with their own count, `match` and timeout; the inbox holds what arrives
  in between (64 MiB, `ErrInboxFull`). Without `listen` the opening step waits for what its request receives, as it
  always did, so existing flows run unchanged: the default is in the editor, not in the engine. A step added to a flow
  from a request that receives and can be kept open (`model.Async.Listens`: WebSocket, SSE, MQTT 5, core NATS) starts
  with `listen: true` and a connection name made from the request; a step already in a flow keeps what its file says.
  The step's "Keep listening" switch sets it.
- **A `close` control node**, next to `stop` and `loop_control`. `connections` is a list of names (or names separated
  by commas), or `all`; `message` is an optional template for the run log. It closes through the runtime
  (`nodes.Runtime.CloseConnections` and `CloseAllConnections`), since a node never opens or closes anything itself.
  `all` never fails. A name that is not open is a warning (`FLW-ASYNC-009`), not a failure: the step may have failed to
  open it, or something may have closed it already. Validation warns of a name no step of the flow opens
  (`FLW-ASYNC-007`, as for `over`). It is not a connection feature only: the runtime method and the name are not
  specific to receiving, so other handles that a step opens and a later step uses can be closed the same way.
- **Iterations release what they open.** A connection opened by a step inside an item of a `batch` or a round of a
  `run_till` closes when that item or round ends, whether it passed, failed, or ended through `loop_control`. The
  engine tracks it per turn (`turnConns`); a turn closes a connection only while it is still the session it opened, so
  a name reused by a later turn is not closed by an earlier one. A connection a subflow opens inside an iteration
  belongs to the iteration too, but **a subflow's own end closes nothing**: its caller may use the connection.
- **What was never collected is reported.** When a connection closes (a `close` step, `close: true`, the end of an
  iteration, or the end of the run), a session that can say how many received messages are still held
  (`transport.Unreader`) is asked, and `FLW-ASYNC-008` warns that "connection `events` received 12 messages that no
  step collected". A message that a `match` expression skipped was looked at and is not counted.

## Consequences

- The file format gains `listen` on request steps and the `close` node type; `schema/common.schema.json` and
  `docs/reference/nodes.md` (generated from the specs) are updated, and a flow that uses `close` or `listen` is not
  understood by other Arazzo tools (it is Flowi's own, as `open` and `over` already were).
- Closing is by name and by the run's whole table: `all` also closes connections that a calling flow opened.
- Not done: a general registry of resources (database or file handles). There is no database node, and file writes are
  one-shot per node call; nothing here is named for receiving, so it can grow into one.
