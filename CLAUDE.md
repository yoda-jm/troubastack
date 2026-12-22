# TroubaStack — working rules for Claude sessions

Read this first. It replaces the per-lane bootstrap handoffs (`docs/handoff/*-agent.md`,
`architect-reviewer.md`), which are now history. Then read `docs/ARCHITECTURE.md` (invariants
I1–I15 are normative: if a change would violate one, stop and say so) and the ground rules in
`docs/tasks/README.md`.

## How work is organised

VLL drives the project from a Claude app project: a **coordinator** in the project chat starts one
**thread per task**. Threads run on VLL's machine over Remote Control.

- **One thread = one task = one branch = one PR.** Task specs stay in `docs/tasks/` (`Txx` web/core/infra,
  `Axx` mobile app, `Bxx` bake/distribute, `WINxx`, `IOSxx`). Number = filing order, not priority.
- **Work in your own worktree**, never in the main checkout (other threads share it):
  `git worktree add .claude/worktrees/<task> -b <branch> origin/main`. Remove it when the task has
  landed or been dropped (see `land` skill). A worktree holds either an open PR or nothing.
- **Lanes are scope, not sessions.** `app/` (Kotlin/Compose) and `core/` + `web/` + `proto/` are
  different areas: a task that crosses both says so in its spec, and two tasks that edit the same file
  do not run in parallel.
- **Roles per thread.** An *executor* thread implements a spec. A *reviewer* thread ("Fable") reviews a
  PR. A *spec* thread writes a new `docs/tasks/` file. New designs are validated before they are built.
- **Continue by default.** Inside an approved task, keep going through its parts; stop only for a real
  issue (spec ambiguity, a blocker, a red you cannot explain, an attended step, a reversal of a decision).

## The gate is the PR

1. **Present** = open a PR (skill `present`). Its body follows `.github/pull_request_template.md`: what
   changed, how it was verified (commands + results, pixels for UI), the PR CI run, what was not done.
   Then reply in the thread with the PR link. A pushed branch without a PR is not presented.
2. **Review** = a reviewer thread re-verifies the acceptance criteria with tools (never from the report
   alone) and posts its verdict as a PR comment starting with **GO** or **NOT YET**. (GitHub does not let
   an account approve its own PR, so the verdict is a comment, not an "approve" review.) VLL's own OK in
   the thread also counts as a GO; cite it.
3. **Land** = skill `land`: rebase on `origin/main`, push the branch, wait for the PR run to be green,
   fast-forward `main`, check the content reached main, read main's CI for that sha.
4. **Ledger** (VLL wants it kept): every task adds **one short entry** to `docs/ledger/<task>.md` in its
   own branch, before the land. Format in `docs/ledger/README.md`. No separate docs commits on `main`.
   `docs/handoff/reviews.md` is the frozen ledger up to 2026-12-22: read it, don't append to it.

Commenting on and closing PRs of this repo is part of this workflow (VLL, 2026-12-22). Anything else on
VLL's accounts (releases, settings, other repos, live data on :8080) still needs his ask.

## Hard rules

- **Linear history.** No merge commits. Rebase + fast-forward.
- **Public repo: no band data in any committed file** — band, member, concert or song names, handles,
  domains. Write the shape ("the 22nd song"), never the name. This includes PR text and ledger entries.
- **CI must be green**, including `desktop (windows)`: every PR run has it. A change to `app/shared` is
  not presented without that job green.
- **Never kill processes by name** (browsers, node, java, gradle, adb): VLL's desktop runs on this box.
  Kill one PID you have resolved by its executable, or free a port with `fuser -k <port>/tcp`. Never
  `./gradlew --stop`.
- **Gradle:** `cd app && ./gradlew --no-daemon …` — no daemon left behind.
- **npm:** `web/` is a nominal workspace with no root lockfile. Always `--no-workspaces`. In a worktree,
  copy `node_modules` (studio **and** ink) with `cp -a`; never `npm install` through a symlink.
- **Never commit** `core/internal/webassets/dist/` rebuilds or anything under `gen/`.
- **Never use `git stash`** (shared across worktrees). Use a WIP commit or `cp f f.bak`.
- **No backticks in `git commit -m`**: use `-F` with a file.
- **:8080 is VLL's demo**, not a preview server. Preview on another port with `TROUBACORE_ADDR=:80xx`
  and `TROUBA_NO_MDNS=1`. Redeploy :8080 only after a land, with the `redeploy-demo` skill.
- Go: `gofmt -l .` must be empty (the `go` job gates on it). Live writes on VLL's real bands need his OK.

## Verify

```
make test                                  # Go: engine, stores, HTTP API
make check                                 # go vet + gofmt
cd web && studio/node_modules/.bin/tsc --noEmit -p ink && studio/node_modules/.bin/tsc -b studio \
       && studio/node_modules/.bin/tsc --noEmit -p bake      # -b studio: its tsconfig is a solution file
make test-web                              # vitest units
make e2e                                   # Playwright; required for any visible change in web/studio
cd app && ./gradlew --no-daemon :shared:check :androidApp:assembleDebug
```

UI claims are checked on pixels (Playwright screenshots, light and dark). CI status: skill `ci-status`.

## Where knowledge lives

- `docs/ARCHITECTURE.md`, `docs/design/`, `docs/glossary.md` — the product and its rules.
- `docs/tasks/` — specs. `docs/ledger/` — what each task decided and learned.
- `.claude/skills/` — procedures: `present`, `land`, `ci-status`, `redeploy-demo`.
- Status of work in flight lives in the threads and the PRs, not in docs.
