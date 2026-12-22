# WORKFLOW-2026-12 — adapt the way of working to the Claude app project

- **PR:** see the PR that carries this file · **Verdict:** VLL's OK in the project thread (2026-12-22)
- **Landed:** filled at land time

## What changed
A root `CLAUDE.md` is the entry point for every session. The gate moves from `docs/handoff/reviews.md`
to the PR. Each task leaves one ledger file here. Four repo skills (`present`, `land`, `ci-status`,
`redeploy-demo`) and a GitHub helper (`.claude/scripts/ghapi.py`) replace procedures that lived only in
agent memory.

## Decisions
- **One thread per task instead of three long-lived lane sessions.** The coordinator relays between
  threads, so VLL no longer carries "Txx committed, review" by hand.
- **No more docs commits on main for the gate.** Every submission and verdict was a separate push to
  main (7 of the last 11 commits). Each one started a main CI run and could evict a queued code run.
  Verdicts are now PR comments, and the ledger entry lands with the code in the same fast-forward.
- **Ledger kept, per task, one file each** (VLL: keep the ledger, it keeps memory). One file per task
  means no rebase conflicts, which was the most common cause of broken lands on `reviews.md`.
- **Verdict is a comment, not a GitHub "approve":** all sessions use VLL's account, and GitHub refuses
  to approve your own PR.
- **`reviews.md` frozen, not moved:** many docs and commits link to its path.
- **`ghapi.py` works with or without `gh`** (token from `GH_TOKEN`, `gh auth token` or the git
  credential helper), so the skills don't depend on one tool.

## Lessons
None yet: this is the first task under the new rules.

## Left open
- Prune agent memory: move rules into `CLAUDE.md` / skills, drop task-status notes.
- Clean up stale worktrees and the ~80 remote branches, most already landed.
