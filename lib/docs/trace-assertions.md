# Trace assertions: `trace:`

A request can check the distributed trace the system produced for it: that a span exists, how long it took, how many
there were, what attributes it carried, and that nothing in the trace failed. Flowi sends the request with a W3C
`traceparent` header, waits for the trace to reach your tracing backend, reads it back and judges the checks.

```yaml
versions:
  "1":
    method: POST
    url: "{{env.base_url}}/orders"
    body:
      json: '{ "sku": "A-1", "qty": 2 }'
    expect: 201
    trace:
      - span: POST /orders
        max_duration: 300ms
        attributes:
          http.status_code: 201
      - span: INSERT orders        # exact name, or with * for any run of characters: "db.*"
        count: 1
      - span: cache.get
        exists: false              # nothing may call the cache
      - no_errors: true            # no span of the trace has error status
```

## What an entry says

Each entry names a span (`span:`) and any of these conditions. Every condition must hold, and each shows with the
request's other checks (`trace: span "POST /orders" duration <= 300ms`).

| Key | Holds when |
|---|---|
| `span` | The name to look for: exact, or with `*` standing for any run of characters. Leave it out only with `no_errors`. |
| `exists` | `false`: no span has that name. Without `exists` or `count`, at least one span must. |
| `count` | Exactly this many spans have that name. `0` is the same as `exists: false`. |
| `max_duration` | No span of that name took longer (`200ms`, `1.5s`). |
| `attributes` | Every span of that name has these attributes with these values, compared as text (`201` equals `"201"`). A resource attribute such as `service.name` counts as an attribute of its spans. |
| `no_errors` | No span of that name (no span at all, without `span:`) has error status. |

`flowi validate` reports an entry that contradicts itself, such as `exists: false` with `max_duration`, or a bad
duration (`FLW-TRACE-001`), and a `trace:` on a message, gRPC or database request: only an HTTP request carries a
`traceparent` header.

## How the trace is found

- A request with `trace:` is sent with a `traceparent` header that names a **trace of its own**, so the checks see this
  request's trace and not every step of the run. This is so even when `otel.propagate` is off. A `traceparent` the
  request sets itself is kept, and its trace id is the one read.
- The service under test has to propagate the header and export to the backend you configure. Flowi does not create
  spans in the trace.
- After the response Flowi asks the backend for the trace, again and again, with waits that start at
  `trace.poll_interval` and double up to 2 seconds, until every check holds or `trace.timeout` has passed. A trace is
  exported in pieces, so a check that fails now may hold a moment later.
- If the trace is there but a check still fails when the window ends, the request **fails** (`FLW-TRACE-002`, with
  what was seen and the trace id to look up). If the trace never arrived, or no backend is set, the request is an
  **error** (`FLW-TRACE-003`): the checks could not be judged, which is not the same as the system being wrong.

## Settings

All of them are personal settings (your user settings, or an environment variable such as `FLOWI_TRACE_URL`), not
something a collection can set.

| Key | Meaning |
|---|---|
| `trace.url` | The backend's address, for example `http://localhost:3200` (Tempo) or `http://localhost:16686` (Jaeger query). Empty: checks cannot run. |
| `trace.backend` | `tempo` (default) or `jaeger`. Both are read with `GET /api/traces/{trace id}`. |
| `trace.headers` | Headers to send, as `Name=value` entries. |
| `trace.timeout` | How long to wait for the trace (default `10s`). |
| `trace.poll_interval` | The first wait between looks (default `250ms`). |

```yaml
# ~/.config/flowi/settings.yaml
trace.url: https://tempo.example.com
trace.headers:
  - "Authorization=Bearer {{secret.tempo_token}}"
secrets.allowed_hosts:
  - tempo.example.com
```

**Authentication.** Write a token as `{{secret.name}}`, so it stays in the vault. A secret that is sent to the backend
goes through the same check as any other (`secrets.host_check`): the backend's host must be loopback, a host your
environment names, or in `secrets.allowed_hosts`, or the request is refused (`FLW-SEC-005`). Secrets
are masked in everything Flowi shows.

## Backends

- **Tempo**: `GET /api/traces/{id}`, answered in OTLP JSON (`batches` or `resourceSpans`). A span has error status when
  `status.code` is `STATUS_CODE_ERROR` (or 2).
- **Jaeger**: `GET /api/traces/{id}` of the query service. A span has error status when it has the tag `error=true`, or
  `otel.status_code=ERROR`. The process's `serviceName` and tags are its resource attributes.

Not covered: Zipkin, Grafana Cloud's per-tenant headers beyond `trace.headers`, and checks on the order or parent of
spans.
