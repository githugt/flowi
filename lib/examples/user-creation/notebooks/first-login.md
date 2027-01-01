# Sign up and verify

This page is a notebook: Markdown with blocks you can run. It walks through the first calls of the user-creation example, one kind of block at a time. Run a block with its **Run** button, or the whole page with **Run all**. Opening it sends nothing, and the demo server on your own machine answers every call.

## 1. Log in

A block runs a request. Exchange an email and password for an access token. The password comes from the environment, so only the email is asked for. The block is named `login`, so the blocks below can use what it leaves.

```flowi
name: login
request: auth/login
with:
  email: ada@example.com
expect: 200
assert:
  - response.body.data.token != empty
```

## 2. Verify the account

Confirm the account with the code. The token and subject come from the `login` block above; the code is any value, as the demo server accepts one.

```flowi
name: verify
request: auth/verify
with:
  token: "{{blocks.login.token}}"
  subject: "{{blocks.login.subject}}"
  code: "123456"
expect: 204
```

## 3. Run a flow

A block can also run a whole flow. This one is the shared login flow the bigger flows use as a subflow, so its steps are listed under the result. It gives back a token and a subject, as the request does.

```flowi
name: session
flow: shared/login
inputs:
  email: grace@example.com
```

## 4. Ask with GraphQL

A GraphQL request is a block like any other: the form asks for the name the query is sent with, and the response shows what the demo server saw. The Advanced view adds the checks.

```flowi
name: hello
request: graphql/echo
with:
  name: Ada
expect: 200
assert:
  - response.body.data.echo.operationName == "Hello"
```

## Try it

Change the email, or set `expect` to `401` on the first block and run it again to see a failed check. Use the cog on a block to run it in another environment or version. In the Advanced view each block also shows its checks. `flowi notebook new` makes a page like this one from the requests and flows you pick.

Requests that are not plain HTTP are blocks in the same way: the page `other-protocols` runs a GraphQL query and a subscription. A message request (WebSocket, MQTT and the like), a database query or a gRPC call is picked with **Add block** too; the example has none of them because they need a broker, a database or a gRPC server of their own.
