# 0028: Reporting: named destinations and a Report step

- **Status:** Accepted
- **Date:** 2026-12-28
- **Builds on:** 0009 (flow runtime), 0015 (serve), 0016 (operations)

## Context

Telling somebody a run failed was possible in two places, and neither was obvious:

- the `digest` step posts a run summary to stdout, a file or a webhook, with payload shapes for Slack, Discord, Teams and
  an email gateway;
- a schedule has one `on_failure` and one `on_success` address.

Both took the address as text in the flow or the schedule, so a Slack hook (which is a credential) was written into a
file or left for an environment variable. Neither could open and close an incident, neither could say "only when a
server fails", and anything that is not a webhook (a row in a database, a message on SNS or SQS) had to be built by
hand from a subflow.

## Decision

- **Destinations are named once in the collection** (`destinations:` in `flowi.yaml`, like `connections:`): a name, a
  kind, and what the kind needs. The kinds are `slack`, `teams`, `discord`, `pagerduty`, `opsgenie`, `webhook` and
  `request`. An address and a key are templates that read a secret (`{{secret.slack_hook}}`), so the file holds
  a reference and the value stays in the vault. A destination is validated when the collection is (`FLW-DEST-001`).
- **A `report` step names a destination.** It is a node in the Output group (`destination`, `send_when`, `only`, `of`), so
  it is wired, retried and skipped like any step, and the Analyze and CI views see it. It builds a message from the
  run's report so far (`internal/notify`), masks it, and delivers it. A destination that does not exist is
  `FLW-DEST-002`, found by validation before a run reaches the step. (`send_when` was first called `when`, which is also every step's run condition; a
  file with `when: failed`, `passed` or `always` on a Report step is read as `send_when`.)
- **The status of a run still going is read from its steps.** A report taken inside the run says "running"; the message
  reads failed when a step failed and nothing went on from it, and passed otherwise.
- **PagerDuty and Opsgenie open on a failure and close on a pass**, keyed on the collection, the flow and the
  environment, so a repeated failure is one incident and the next pass closes it. For them `send_when` defaults to `always`;
  for the others to `failed`. Closing an alert that is not open is not an error.
- **`only` limits a report to kinds of failure** (`assertion`, `server`, `client`, `network`, `timeout`, `other`),
  judged from what a step did: an answer in the 500s is `server` even when an assert line then failed on it.
- **The `request` kind is how everything else is reached.** It sends a saved request of the collection with the report as
  its values (`{{with.status}}`, `{{with.flow}}`, `{{with.failures}}`), so a row in a database, a message on SNS or
  SQS, or a call to a service without a kind of its own is an ordinary request that already has its authentication and
  its protocol. No second set of transports is built for reporting.
- **A destination can be tested.** `Sending.TestDestination` and `flowi destination test` run a flow that has no file
  (`Flows.Try`) with a Report step, so the address and key are read exactly as a run reads them. The sample says a run
  passed: an incident service closes an incident and never opens one, so a test pages nobody.
- **A delivery that fails fails the step** (`FLW-DEST-003`, with no address in the message, since it often holds a
  token). A flow that should go on sets `on_error` on the step.

## Consequences

- `digest` stays as it is. A new flow should use `report`; a digest remains the way to write a summary to a file.
- A schedule's `on_failure` and `on_success` name a destination of its flow's collection. The scheduler hands the
  ended run's saved report to a Report step in a flow that has no file, so the message, the secrets and the masking are
  those of a run. A value holding `:`, `/` or `.` is read as before, as a webhook address or `env:NAME`; a destination
  name holds none of these. An incident service named by `on_failure` is also told of a later pass, to close what it
  opened.
- A Report step reads the run so far, so it reports only what ran before it. Put it last, or on the failure outcome of
  the step that matters.
