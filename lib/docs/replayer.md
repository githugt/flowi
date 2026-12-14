# The replayer: matching, templates, synthesis, strict mode

`flowi serve` answers HTTP calls from what your requests already have: pinned examples
(`<request>.examples/*.json`) and saved responses. This page covers how it chooses among them, what it fills in, what
it makes up when there is nothing, and how to make it refuse calls that break the API description. The code is
`lib/serve/replay`; the example file has a JSON Schema (`flowi schema example`).

A call is first matched to a request by method and path (with its literal query parameters). Everything below
decides which response of that request answers.

## Choosing a response

In this order: `X-Flowi-Example` or `X-Flowi-Status` on the call, then the examples whose `when` holds for the call,
then sequence mode, then the example marked `default`, then status 200, the lowest 2xx, or the first.

### Match predicates (`when`)

An example (or a saved response file) carries a list of conditions; all must hold.

```json
{
  "status": 200,
  "when": [
    {"path": "query.page", "test": "equals", "value": "2"},
    {"path": "header.x-trace", "test": "regex", "value": "^t-[0-9]+$"},
    {"path": "body", "test": "jsonpath", "expr": "$.filters[0].tag", "value": "fluffy"}
  ],
  "body": {"items": []}
}
```

| `path` | reads |
|---|---|
| `query.<name>` | the first value of a query parameter |
| `header.<name>` | the first value of a header (any case) |
| `body.<field>` | a field of a JSON body; dots reach into objects and list indexes (`body.items.0.id`) |
| `body` | the whole body as text, for `contains` and `regex` |
| `path.<param>` | a path parameter of the request URL (`{{petId}}`) |
| `method` | the HTTP method |

| `test` | holds when |
|---|---|
| `missing` / `present` | the value is absent or empty / there |
| `equals` | the value is exactly `value` |
| `contains` | the value contains `value` |
| `regex` | the value matches `value` (RE2 syntax, searched, not anchored unless you anchor it) |
| `jsonpath` | with `path: "body"`: a value selected by `expr` (RFC 9535) has the text `value`. Numbers and booleans compare by their JSON text |

A file with a regular expression that does not compile, or a JSONPath that does not parse, is skipped (logged at
debug level) instead of silently never matching.

**The most specific match wins.** When several examples match, the one with more conditions answers; if the counts
tie, the one whose tests say more (`equals` and `jsonpath`, then `regex`, then `contains`, then `present` and
`missing`); if that ties, the first in file-name order. The answer for one call never changes between runs.

Saved responses (`<data>/responses/<request-id>/<version>/<status>.json`) read the same `when` list, but the next
save of that status rewrites the file, so keep conditions on pinned examples.

## Templates

Response bodies and header values use Flowi's `{{ … }}` syntax, in a sandbox. The call is available as:

| | |
|---|---|
| `request.path.<param>` | path parameters |
| `request.query.<name>`, `request.header.<name>` | first value; header names in lower case |
| `request.body.<field>` | JSON body fields (`request.body.items[0].id` or `request.body.items.0.id`) |
| `request.method` | the method |
| `$uuid-v4`, `$int(1, 9)`, `$first-name`, `$now` … | the generators, as in requests; `{{uuid}}` and `{{now}}` also work |

Expressions work (`{{request.query.page ?? 'first'}}`, `{{request.body.n + 1}}`). **There is no `env`, `vars` or
`secret`**: a response file travels with a collection, and what it asks for must not reach the machine it is replayed
on. A reference the sandbox cannot answer is left as written. A body or query value the call did not send is empty,
as before. Inside a JSON body, a value put in a string is escaped; a header value that would carry a line break is
dropped.

## Synthesized responses

When an operation was imported from OpenAPI (or has a schema in `<request>.schemas/<version>-<status>.json`) and has
no example or saved response with that status, the replayer builds one from the schema, with
`X-Flowi-Source: synthesized`:

- an example or saved 2xx response always wins; the schema's 2xx is used only when there is none. Other statuses
  (404, 422 …) are synthesized when asked for with `X-Flowi-Status` and nothing pinned covers them
- `const`, `enum`, then `example`/`default` of the schema, else the type: `string` (with `format`: `date-time`,
  `date`, `time`, `email`, `uuid`, `uri`, `hostname`, `ipv4`, `ipv6`, `byte`, `password`; `minLength`/`maxLength`),
  `integer` and `number` (`minimum`, `maximum`, exclusive bounds, `multipleOf`), `boolean`, `array`
  (`minItems`/`maxItems`, `uniqueItems`), `object` (every property, and every `required` one)
- `allOf` is merged; `oneOf` and `anyOf` take their first branch; `nullable` is understood
- the same request (method, path parameters, query and body) always gets the same body, whatever the process or
  platform: it is drawn from a fixed generator seeded with a hash of the call
- not done: `pattern` (a regular expression is not turned into a value), `not`, conditional schemas, `additionalProperties`

## Strict mode

`flowi serve --strict` (`ServeOptions.Strict`, `replay.Options.Strict`) answers a call that breaks the API
description with **400** and `Content-Type: application/problem+json` ([RFC 9457](https://www.rfc-editor.org/rfc/rfc9457)):

```json
{
  "type": "urn:flowi:problem:invalid-request",
  "title": "Request does not match the API description",
  "status": 400,
  "detail": "query limit: \"ten\" is not an integer; header X-Tenant: is required and missing",
  "instance": "/owners/5/pets",
  "errors": [
    {"in": "query", "name": "limit", "detail": "\"ten\" is not an integer"},
    {"in": "header", "name": "X-Tenant", "detail": "is required and missing"}
  ]
}
```

Problem types: `urn:flowi:problem:unknown-path`, `unknown-method` (with `Allow`) and `invalid-request`. What is checked:

- the path and method (always); without `--strict` they are a 404 and a 405
- required and typed parameters (path, query, header, cookie) against their schemas, and the JSON request body
  against the request schema. An OpenAPI import keeps both in `<request>.schemas/<version>-spec.json`; a request made
  by hand has none, and only path and method are checked
- bodies other than JSON, and bodies over 1 MiB, are not checked

Strict mode cannot be combined with `--record`, `--forward` or `--pass-through`, which exist to answer calls the
description does not have. The DNS-rebinding guard and the loopback binding apply as before.

## Not done: AsyncAPI and gRPC mocks

The replayer is an HTTP handler over the HTTP routes; async (WebSocket, MQTT, Kafka …) and gRPC request versions are
left out of its route table on purpose. A mock of those needs a server per protocol (a broker, an HTTP/2 gRPC server
with reflection), which is not a small change to this package.
