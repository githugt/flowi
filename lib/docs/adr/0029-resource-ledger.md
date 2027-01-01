# 0029: A resource ledger: removing what a flow created

- **Status:** Accepted
- **Date:** 2026-12-28
- **Builds on:** 0009 (flow runtime), 0028 (report destinations)

## Context

A flow that creates data in a shared system (an order, a user, a file) leaves it there. Flowi had `try` with `finally`,
but a failure of the run, a cancel, or a loop that made a thing for each of its items all skipped it, and nothing
recorded afterwards what had been made. Staging filled up with test data nobody could attribute.

## Decision

- **A `cleanup` step registers a removal.** It names a request (a DELETE, a cancel) and the values to send it
  (`with`), read *when the step runs*. Put after the step that creates something, it reads that step's answer, and in a
  loop it registers one removal for each item. It also takes `headers` (never saved with the run), `remove_when`
  (`always`, the default; `failed`; `never`) and a `label` for the ledger. The choice is not called `when`, which is
  every step's run condition: under one name a saved `when: never` was read back as a condition and failed the run.
  Files that have the old word are read as `remove_when`.
- **The run removes what it registered when it ends**, last made first (a thing made from another goes first), on a
  context a cancel does not end and with a bound of a minute. It happens whatever the result: a run that failed halfway
  still removes what it had made. A removal that does not work is a warning (`FLW-RUN-035`) and never changes the run's
  own result. A cleanup that names a request the collection lacks is `FLW-RUN-036`, also found by validation.
- **The report keeps a list of resources**: the step, a label, the request and its values, and a state: `pending`
  (not removed: `remove_when` said keep it, or the run was aborted), `cleaned` or `failed`. Values are masked, like the rest
  of a saved report.
- **The ledger is read from saved runs, not from a store of its own.** `Runs.Ledger` lists what is not `cleaned`
  across the runs Flowi keeps; `Runs.CleanUp` removes a saved run's entries later with a draft flow of ordinary request
  steps, in the environment the run used, and writes the new states back into that run's file, leaving every other field
  of the file as it was. There is no second place that can disagree with the run.
- **A secret cannot be removed later.** A value that holds a secret is sent from memory while the run goes and is
  masked in the file, so a later cleanup would send the mask. Such an entry is flagged (`secret`) and skipped, with a
  message that says why. The alternative, keeping secrets in a second file, is the thing the masking is there to avoid.

- **Guards on a removal.** A value read from a step that comes out empty fails the step rather than being sent. An
  error status is a failed removal even when nothing else in the request checks it (`expect` overrides). Values read
  back from a saved run are data, sent as they are: they came from a server's answer, and reading them as templates
  would let an answer name a secret.

## Consequences

- Cleaning is a normal request, so it uses the request's authentication, hooks and the run's environment, and appears
  as a run (purpose `cleanup`) that stays out of trends.
- A request deleted or renamed after the run cannot be called; the entry says so and stays in the ledger.
- A run pruned by `run.keep` takes its entries with it. A thing that must outlive that is cleaned before then; the
  ledger lists it as pending until it is.
- Subflows register on the same run, and are removed when the outermost run ends.
- Not done: a schedule that cleans the ledger, and recording what a `request` step created without a cleanup step.
