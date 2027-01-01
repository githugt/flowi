# Contributing to Flowi

Thank you for helping. This repository has three parts that build on each other: `lib` (the core library), `cli`
(the command line) and `app` (the desktop app). Each has an `AGENTS.md` that lists its rules. Read the one for the
part you change. The rules apply to people too.

## Before you start

- Open an issue for a large change, so the design can be agreed before the work is done.
- Do not report security problems in a public issue. See `SECURITY.md`.

## Making a change

1. Work in the part that owns the behaviour. Logic goes in `lib`; `cli` and `app` stay thin.
2. Add a test for every behaviour change. Say in a comment why the old behaviour was wrong (`// Before: …`).
3. Run the checks for the part you changed: `just check` in `lib`, `cli` or `app`. They tidy, lint and run the tests
   with the race detector. They take a few minutes.
4. Use [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `docs:`, …). The changelog is
   generated from them.
5. Open a pull request. Say what changed and how you checked it.

## Releasing the command line

`cli/go.mod` names the `lib` that `go install` builds with. Day to day it may be behind, because `go.work` builds with
`lib/`. A release may not: it is refused unless `go.mod` names a released `lib` that is the code in `lib/`.

From an up to date `master`:

```bash
just release-cli 0.11.0
```

When `lib/` has not changed, this tags `cli/v0.11.0` and pushes the tag, which publishes the release. When it has, it
tags `lib/v0.11.0`, pushes a branch that requires it, and stops. Open that pull request, merge it, `git pull`, and run
the same command again. A second number gives `lib` its own version (`just release-cli 0.11.0 0.12.0`). It asks before
it pushes a tag, because a released version cannot be taken back.

## Releasing the app

The app builds with the `lib/` in this repository, so it needs no `lib` release first. From an up to date `master`:

```bash
just release-app 0.11.0
```

This tags `app/v0.11.0` and, after asking, pushes the tag, which builds the packages and publishes them. That workflow
runs no tests, so check that CI passed on the commit. To build the packages without releasing, run the `release`
workflow by hand from the Actions tab.

The "What's new" of the welcome screen comes from `app/CHANGELOG.md`. Add a `## [0.11.0] - <date>` section and merge
it first when the release should be described there. The command says when there is none.

## What not to do

- Do not put secrets in files, logs, tests or fixtures. Use obviously fake values.
- Do not add a dependency without a reason. Every dependency must build with `CGO_ENABLED=0` in `lib`.
- Do not hide an error. If you ignore one, write why.

## Licences

`lib` is Apache-2.0. `cli` and `app` are AGPL-3.0. A file carries the licence of the part it is in. By
sending a change you agree that it is licensed the same way.
