# 0033: A mock from the description

- **Status:** Accepted
- **Date:** 2026-12-28
- **Builds on:** 0013 (OpenAPI and AsyncAPI), 0030 (spec sync); the replayer, which serves pinned examples

## Context

Designing an API description first means being able to use it before it is built. Importing a description already gave
requests and response contracts, and the replayer already answers calls from pinned examples, but an import pinned none,
so each answer had to be recorded or written by hand before `flowi serve` had anything to say.

## Decision

- **The importer can produce examples, and only when asked** (`openapi.Options.Examples`). An ordinary import is
  unchanged: it writes requests and contracts, and people pin what they have seen.
- **One example per exact status of each operation.** Ranges (`2XX`) and `default` are not statuses a caller can be given,
  so they get none. The name is the status, with the version's label after it when the request has several versions.
- **The body is the description's own example first**: the media type's `example`, then its first named example, then a
  schema's `example`, `default`, `const` or first `enum` value, and only then a value made from the type. That value is
  deterministic (the same text every time), so a mock does not change between runs and a diff of the files is meaningful.
- **Nothing is replaced.** Files that exist stay as they are, because a pinned example is the person's decision about what
  is served. A second plan lists them as kept. A response that the request already has an example for, under any name
  (a hand-written `created.json` for a 201), counts as there, so the response is not pinned twice; an example without a
  version fits every version.
- **It is a plan before it is a write** (`Specs.Mock`, then `Specs.ApplyMock`), like spec sync, and goes by the kept
  description with its overlays and the edits Flowi saved, so what is mocked is what the requests are made from.

## Consequences

- A mock made from a schema is only as good as the schema: a field described as a string answers `string`. A person
  who wants a realistic body edits the example, and it is then kept.
- Non-JSON responses (a CSV, an image) get an example with a status and no body.
- A request whose path is not in the collection (it was removed, or the description was imported into a folder) is listed,
  not guessed at.
