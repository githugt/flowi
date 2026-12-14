# Response conformance

`validate_responses` (setting, `off` by default; `warn` or `error`) judges each response of a request that came
from an imported OpenAPI description against it. `flowi run --validate-responses` sets it for one run
(`RunOptions.ValidateResponses`, `engine.Deps.ValidateResponses`).

| Check | Code | Source of truth |
|---|---|---|
| The status is documented (exact, `NXX` or `default`) | `FLW-CONF-001` | `<request>.schemas/<version>-responses.json` |
| The content type is one the status documents; a status with no content must have no body | `FLW-CONF-002` | the same file |
| A JSON body matches the response schema | `FLW-CONF-003` | `<version>-<status>.json`, only when marked `x-flowi-source: openapi` or `user` |
| No documentation is kept (imported before it was) | `FLW-CONF-004` | warning only, never fails |

The import writes both files. It also marks the schemas it writes, so a later response can no longer widen them
as it would a learned schema. A request is linked to its operation by `operation:` (the operationId); an operation
without one is not checked. Requests sent with a flowi overlay, and message-based requests, are not checked.

`warn` adds the problem to the step as a warning; `error` fails the step and adds a check line to its report.
Coverage (`analysis.Coverage`) lists statuses runs got that the description does not document
(`OperationCoverage.Undocumented`, `Totals.UndocumentedStatuses`).
