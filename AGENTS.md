# AGENTS.md: flowi

Instructions for AI coding agents (and a useful checklist for people) that apply to the whole repository. It has three
Go modules that build on each other: `lib`, `cli` and `app`. Each has its own `AGENTS.md` with the rules for that part:
read the one for the part you change, and this one before you commit or push.

## Before you commit or push

Commit or push only when the owner asks you to in that conversation, and then do this first.

1. **Run `just check` from this folder, not from one module.** The three modules are separate: each has its own
   `go.mod`, its own golangci-lint config and its own CI job. `just check` in `app/` lints and tests `app` only, so a
   finding in `lib` or `cli` passes it and then fails on CI. The root `just check` tidies, lints and tests all three. It
   takes minutes: run it in the background and write the output to a file. If you only ran one module's check, say so.
2. **Lint code that is built for other systems.** CI lints on Linux, so a file named `*_windows.go` or `*_darwin.go`,
   or with a `//go:build` line, is not linted there. Run `GOOS=windows golangci-lint run ./...` (and `darwin`) in the
   module you changed.
3. **Run the front end's checks** when you touched `app/frontend`: `npm run check` and `npm test` (the `app` check
   does both). Build it (`npm run build`) if you changed a binding, a token or a screen, and look at the change on
   screen as `app/AGENTS.md` says.
4. **Take out any local `replace` in `go.mod`.** A `replace github.com/githugt/flowi/lib => ../lib` is fine while you
   check something locally (`go.work` already does the same, so you rarely need it), but it must be gone before you
   commit: `go install github.com/githugt/flowi/cli/cmd/flowi@latest` refuses a module that has one, and CI fails the
   pull request. Point the `require` at a tagged `lib` version or a commit instead (see `cli/AGENTS.md`).
5. **Read `git status` and the diff.** Nothing generated or built (`bin/`, `frontend/dist`, `node_modules`), nothing
   from `.claude/`, no secrets, no stray scratch files. Stage what you mean to; a new file is untracked until you add it,
   and `git add -A` takes everything.
6. **Write a Conventional Commit** (`feat:`, `fix:`, `docs:`…) that says what changed and why. Group unrelated work
   into separate commits when the files allow it, so the history and the changelog stay readable.
7. **Expect conflicts after a squash merge.** Pull requests here are usually squash merged: the branch's commits become
   one new commit on `master`, and the branch's own commits are not in `master`'s history. A branch that is merged
   and then worked on further, or a branch started from another unmerged branch, no longer shares history with `master`:
   git sees the same changes twice and reports conflicts in files both sides touched, or tries to replay commits
   that are already in. So, once a branch has been merged: do not keep committing on it; fetch, and start the next
   change from the updated `master` (`git switch -c <name> origin/master`), and bring across only what is not merged yet
   (`git cherry-pick`, or `git diff` and apply). When the work has to build on an unmerged branch, say so in the pull
   request, and expect to rebase it with `git rebase --onto origin/master <old-base> <branch>` once the first is merged.
   Never force-push a shared branch to sort this out, and never resolve a conflict by taking one side whole.
8. **Say what you did not check.** After a push you cannot see CI from here: report the push, not a passing build.
