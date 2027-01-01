# A tour of notebooks

> [!idea] What this page shows
> Numbering that restarts and carries on, blocks that feed each other, checks, flows, and the ways text can be written.
> Press **Run all**: the demo server on your own machine answers every block. Opening the page sends nothing.

## 1. Numbering

Blocks are numbered in the order they are on the page. Reading down, these two are **1** and **2**.

```flowi
name: login
request: auth/login
with:
  email: ada@example.com
expect: 200
```

```flowi
name: verify
request: auth/verify
with:
  token: "{{blocks.login.token}}"
  subject: "{{blocks.login.subject}}"
  code: "123456"
expect: 204
```

### Start a new part at 1

`number: 1` on a block starts the count again, so each part of a page can have its own steps. These are **1** and **2** once more.

```flowi
number: 1
name: again
request: auth/login
with:
  email: grace@example.com
```

```flowi
name: settings
request: config
expect: 200
```

### Carry on from any number

`number: 10` jumps ahead, and the blocks below count on from it: **10** and **11**. Add, remove or move a block and the numbers below follow by themselves.

```flowi
number: 10
name: hello
request: graphql/echo
with:
  name: Ada
assert:
  - response.body.data.echo.operationName == "Hello"
```

```flowi
name: session
flow: shared/login
inputs:
  email: linus@example.com
```

## 2. Using what a block left

A named block leaves its values for the blocks below it. A block that reads one which has not run says so, and sends nothing.

| Write | What you get |
| --- | --- |
| `{{blocks.login.token}}` | the token that `login` extracted |
| `{{blocks.login.status}}` | its status code |
| `{{blocks.hello.body.data.echo.operationName}}` | any value of its response body |

## 3. Checks

`expect:` says which status the answer should have, and `assert:` takes checks written as a request's are. They count for that block on this page only.

> [!tip] See one fail
> Change `expect: 200` on the first block to `401` and run it again.

## 4. Callouts

> [!note] Note
> Something worth knowing.

> [!warning] Warning
> Something to be careful with.

> [!formula] Pass rate
> blocks that passed ÷ blocks that ran × 100

> [!example] Example
> `{{blocks.login.token}}` becomes the token itself when the block is sent.

> [!success]+ Open to start
> A `+` after the type makes a callout that folds, shown open.

> [!question]- Closed until you open it
> A `-` after the type makes one that starts closed.

## 5. Writing

Text can be **bold**, *in italics*, ~~struck out~~, ==highlighted==, or `code`. A line break here is a line break on the page.

- [x] Read the page
- [ ] Run all
- A list can nest:
  1. first
  2. second

> A quote.
> > And one inside it.

```json
{ "email": "ada@example.com", "remember": true }
```

---

**Edit text** changes any of this, the cog on a block holds its number, name, environment and version, and **Export** writes the page as one HTML file.
