# Beyond HTTP

A block runs any kind of request, not only an HTTP one: the pill in front of its name says what kind it is. Everything on this page runs on your own machine with nothing to install: the demo server answers the network requests, and the files the queries read are in the collection's `data` folder. Run a block with its **Run** button, or the whole page with **Run all**.

## 1. A GraphQL query

A query is an HTTP request with a GraphQL body, and its pill reads `GQL`. The form asks for the name the query is sent with; the demo server answers with the operation it saw.

```flowi
name: hello
request: graphql/echo
with:
  name: Ada
expect: 200
assert:
  - response.body.data.echo.operationName == "Hello"
```

## 2. A GraphQL subscription

A subscription is not an HTTP exchange: Flowi opens a WebSocket, sends the operation and keeps what the server sends back. This one stops after three messages.

```flowi
name: ticks
request: graphql/ticks
assert:
  - received == 3
  - messages[2].body.data.tick == 3
```

## 3. Server-sent events

The server keeps the response open and sends events down it. This one waits for three events named `tick`.

```flowi
name: events
request: live/events
assert:
  - received == 3
  - messages[2].body.tick == 3
```

## 4. A WebSocket

Flowi connects, sends one message and waits for one back. The demo server returns whatever it gets.

```flowi
name: socket
request: live/socket
with:
  name: Ada
assert:
  - messages[0].body.hello == "Ada"
```

## 5. A query over a CSV file

`data/people.csv` is a text file; the query reads it as a table named after the file.

```flowi
name: people
request: data/people
assert:
  - response.body.row_count == 2
  - response.body.rows[0].name == "Ines"
```

## 6. A query over a SQLite database

`data/shop.sql` is the script that built `data/shop.sqlite`. Change the script, rebuild the file with `sqlite3 data/shop.sqlite < data/shop.sql`, and run this again.

```flowi
name: orders
request: data/orders
assert:
  - response.body.row_count == 3
  - response.body.rows[0].customer == "Grace"
  - response.body.rows[0].total_cents == 4200
```

## Other kinds

PostgreSQL, NATS and AWS queues need a server of their own: the page `services` has a block for each and the command that starts it. gRPC, MQTT, Kafka and the rest are blocks in the same way.
