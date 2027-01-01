# 0032: Capturing and forwarding messages

- **Status:** Accepted
- **Date:** 2026-12-28
- **Builds on:** 0013 (OpenAPI and AsyncAPI), the message requests (`async`) and the dataset requests

## Context

Recording and replay covered HTTP only. A message request could listen, but what it heard was gone when the send ended,
and there was no way to send it on, so copying a topic or capturing a queue's traffic for a test meant a script.

## Decision

- **No new connection layer.** A capture is a send of the message request the person already has. The request keeps
  deciding where to listen, with which credentials and which messages count (its `match`); a capture adds only a limit
  (`Max`, `For`), a place for the result and a live callback. Every protocol the transports support is covered at once.
- **What arrives is read from the run's events**, not from the final record, because a send that is stopped (by the limit
  or Ctrl-C) keeps no record of its messages.
- **The file is a CSV inside the collection**, the one format a dataset request reads, so a capture can be queried
  with SQL. Its path is relative to the collection and refused when it leaves it. A credential-named header or JSON field
  is `(redacted)` in it, as in every file Flowi writes into a collection.
- **Forward sends with another message request** that reads `{{payload}}`, `{{key}}`, `{{type}}` and `{{seq}}`. The
  values are used as they are, so a message holding `{{ }}` arrives as it was and is not rendered.
- **A binary message keeps its bytes.** It is held and written in base64, marked by an `encoding` column (files without
  the column are all text), and sent as the bytes again. Values are passed to the sending request as they are
  (`engine.SendInput.Literal`), not as templates, so nothing re-encodes them. Before, a binary message was captured
  with an empty body.
- **A message that carries the mask of a secret is not forwarded.** The run masks declared secrets in what it records, so
  forwarding it would send the mask in place of the secret and corrupt the message. It is listed instead.
- **Forward listens, then sends**, rather than streaming through. That bounds it, keeps the order, makes `--dry` possible and
  keeps the two requests' failures apart; a continuous relay is a different tool.

- **Messages a caller holds can be saved and sent** (`Streams.Save`, `Streams.Publish`), for the app, which records the
  messages of a connection it keeps open itself and lets the person edit them first. They share the file format, the
  credential redaction, the masked-secret skip and the `{{payload}}` literals with capture, forward and replay.

- **A message must suit the destination's type, and Go decides.** A destination whose message is a JSON body takes only
  messages that are valid JSON; a text one takes anything. The check is made once for each message, before it is sent or
  counted in a dry run, and the result (`Replay.Invalid`, with the reason) is told apart from a masked secret and from a
  failed send, so a dry run shows what a real send would skip. The rule is the body kind and no more: a template that
  wraps `{{payload}}` in a string of a JSON body gets text refused too.
- **Progress comes from the send**, as the count does for a recording: `OnProgress(done, total)` is called after each
  message is dealt with, and the app tells the window now and then (not for every message), always at the end.
- **A saved capture is data like any other CSV.** "Use as data" saves the file when needed and then points a data file
  request at it (an existing request as an unsaved change, or a new one over the file); nothing new reads captures.
  Replaying a file from the collection page reads it with `Streams.Messages` and sends it as a recording is sent; a file
  is a capture when its header holds the capture columns (`IsCaptureFile`).

## Consequences

- Forwarding to a destination that acknowledges nothing cannot be undone. `--dry` shows the plan first.
- A replayed capture has `(redacted)` where a credential-named field was: the file never held the value.
- Reaching a limit cancels the request. What a protocol does with a message it had taken but not delivered to the capture (an
  acknowledgement, say) is that protocol's own behaviour, which a capture neither adds to nor undoes; use a request that
  matches only what is wanted.
