# 0030: Spec sync: what a newer API description changes, and what it reaches

- **Status:** Accepted
- **Date:** 2026-12-28
- **Builds on:** 0010 (impact analysis), 0013 (OpenAPI and Arazzo, kept descriptions)

## Context

A collection imported from an OpenAPI description keeps that description. When its owner publishes a newer one, the
choices were to import it blind (re-import merges what a person edited, but says nothing about what the API changed)
or to run everything and see what fails. `impact --against` already judges consumers by the new response schemas, but
it says nothing about the request side (a parameter that became required, a body field that was removed), and it does
not say, for a person deciding whether to update, *what kind* of change each one is.

## Decision

- **One differ over a reduced view of both descriptions.** `internal/specdiff` reads a description to its *surface*:
  each operation with its parameters, the fields of its request body and of each response, and how it is secured, with
  `$ref`s resolved and `allOf` merged. A schema already being followed is one field and not followed again, so a
  `Pet` whose `parent` is a `Pet` ends. We did not use libopenapi's `what-changed`: its changes carry no owning
  operation, which every later step needs.
- **Each difference is one change with a kind and a severity, decided by side.** There are 47 kinds. A change of what
  the API takes is breaking when callers must now do more (a required parameter or field added, a value or media type no
  longer accepted, a type narrowed) and safe when they need not; a change of what it gives is breaking when callers can
  no longer rely on what they read (a field removed, a type changed, a field that may now be missing or null, an enum
  value added) and safe otherwise. An integer widened to a number is safe going in and breaking going out; the reverse
  for narrowing. A moved operation (same `operationId`) is one move, not a removal and an addition. A removed 2xx
  response is breaking; any other removed response is information.
- **The diff is checked against its own inverse.** `Apply(old, Diff(old, new))` must give `new` again, which is the
  property the tests use to say a diff says everything that differs and nothing more.
- **Impact is found by what each side does.** A request-side change is looked for in what a request sends (its query
  rows, headers, JSON body fields and form keys, with `{{templates}}` counted as unknown, so those hits say they are
  not certain); a response-side change in what the flows and requests that call the operation *read*, using the
  `analysis` reads that `impact` already trusts. A request is matched to an operation by its `operationId`, else by method
  and the end of its URL. A flow is reached when it runs a request that is reached.
- **A sync is a preview first.** `Specs.Sync` returns the changes, the hits and the plan of the re-import (the existing
  3-way merge, so edits are kept) and writes nothing. `Specs.ApplySync` refuses unless it is told, with `confirmed`, that
  the changes were looked at; the CLI's `--apply` is that. The overlays and the edits Flowi saved are laid over both
  descriptions, so only what the owner changed is reported.
- **Swagger 2.0 is converted in memory on both sides.** `openapi.ToOpenAPI3` is what the importer already did before it
  read a Swagger document; `Sync` runs both descriptions through it before the diff, and overlays are applied to the
  description as written (before the conversion), so a collection imported from Swagger can be synced. Nothing on disk is
  converted. The plan of a sync is the one `Specs.PreviewUpdate` makes (it also reads the files kept beside the
  description), so what a sync writes is what Update from spec writes.
- **A sync says which versions it compares.** `SpecSync.FromVersion` and `ToVersion` are the `info.version` of the kept
  description and of the new one (after the overlays, before the conversion: Swagger 2.0 keeps it in the same place),
  read from the document's syntax tree so that `version: 1.0` written without quotes stays "1.0" and not the number 1.
  Either is empty when the description gives none or gives something that is not a plain value. `SpecSync.Title()` makes
  the heading, "petstore 1.0 → 1.1", with no arrow when either is unknown and no arrow when they are the same; the
  CLI summary, the JSON (`from_version`, `to_version`) and the app's review (`SpecReviewView.Heading`, built in Go; the
  screen only shows it) all use it. This is additive: nothing that read a `SpecSync` changes.
- **The app shows the same thing as a review.** Collection page, Documents, and the Manager's list of a collection's
  specs: "Check for changes…" (read only) and "Update from spec…" open one dialog: the changes sorted breaking, safe, info, what each reaches, and an "If you update" summary.
  The app's `ApplySpecUpdate` refuses a newer description with breaking changes unless it is told they were read
  (the tick), then writes through `ApplySync`.

## Consequences

- Defaults, descriptions, examples, servers and tags are not compared: they break no caller. A change of them is
  applied by the re-import but not listed.
- A parameter in a path or a cookie is not matched to what a request sends; only query and header parameters are.
- Matching by URL can reach a request of another API that ends in the same path; requests with an `operationId`
  (every import has one when the description gives it) are matched exactly.
- A flow that overrides a value with `with` is still reached by a request-side change, because it runs the request.
