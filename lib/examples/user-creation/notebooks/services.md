# With your own services

These blocks need a server that the demo server is not: PostgreSQL, NATS and AWS queues. Each section starts one in a throwaway container. Run its commands in a terminal, from the collection's folder, then run the blocks under them. `docker` works in place of `podman`. Without its container a block fails and says that nothing answers; the other pages of this collection do not need any of them. The addresses are variables of the environment (`postgres_url`, `nats_url`, `localstack_url`), so you can point them at servers of your own instead.

## 1. PostgreSQL

Start the server, wait a few seconds for it, then load the tables the SQLite file is built from:

```sh
podman run --rm -d --name flowi-postgres -p 5433:5432 -e POSTGRES_USER=flowi -e POSTGRES_PASSWORD=flowi -e POSTGRES_DB=flowi docker.io/library/postgres:17
podman exec -i flowi-postgres psql -U flowi -d flowi < data/shop.sql
```

```flowi
name: totals
request: services/postgres-totals
assert:
  - response.body.row_count == 3
  - response.body.rows[0].customer == "Grace"
  - response.body.rows[0].total_cents == 4200
```

Stop it with `podman stop flowi-postgres`.

## 2. NATS

```sh
podman run --rm -d --name flowi-nats -p 4222:4222 docker.io/library/nats:2 -js
```

The first block asks JetStream, NATS's message store, for a stream. It is a request: one message out, one back.

```flowi
name: stream
request: services/nats-stream
assert:
  - messages[0].body.config.name == "FLOWI"
```

The second publishes an order into the stream, which keeps it, and the third reads the last one back.

```flowi
name: order
request: services/nats-order
with:
  name: Ada
```

```flowi
name: kept
request: services/nats-read
assert:
  - messages[0].body.customer == "Ada"
```

Stop it with `podman stop flowi-nats`.

## 3. AWS: SNS and SQS on LocalStack

LocalStack stands in for AWS on your machine. Start it, wait until it is ready, then make a topic, a queue, and the subscription that copies the topic's messages into the queue:

```sh
podman run --rm -d --name flowi-localstack -p 4566:4566 -e SERVICES=sqs,sns docker.io/localstack/localstack:3.8
podman exec flowi-localstack awslocal sqs create-queue --queue-name flowi-demo
podman exec flowi-localstack awslocal sns create-topic --name flowi-demo
podman exec flowi-localstack awslocal sns subscribe --topic-arn arn:aws:sns:us-east-1:000000000000:flowi-demo --protocol sqs --notification-endpoint arn:aws:sqs:us-east-1:000000000000:flowi-demo --attributes RawMessageDelivery=true
```

```flowi
name: publish
request: services/sns-order
with:
  name: Grace
```

```flowi
name: receive
request: services/sqs-orders
assert:
  - messages[0].body.customer == "Grace"
```

Stop it with `podman stop flowi-localstack`.
