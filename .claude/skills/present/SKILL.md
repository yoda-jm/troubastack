---
name: present
description: Present a finished task at the review gate of this repo by opening its PR with the template, evidence and ledger entry. Use when a task branch is done and needs review, or when asked to "open the PR", "présenter", "submit for review".
---

# Present a task (open the PR)

The gate is the PR. A pushed branch with no PR is invisible to the reviewer.

1. **Re-read your own diff** cold (`git diff origin/main...HEAD`). Look for leftovers, wrong names,
   untrusted input reaching a throwing API, comments that describe removed behaviour.
2. **Band-data check.** No band, member, concert or song names in the diff, commit messages or PR text.
3. **Ledger entry.** Add `docs/ledger/<task>.md` from the template in `docs/ledger/README.md` (leave
   *Verdict* and *Landed* to fill at land time). Commit it in the task branch.
4. **Rebase on fresh main**: `git fetch origin && git rebase origin/main`, then re-run the checks the
   task names (`CLAUDE.md` § Verify). Visible web/studio change: `make e2e`.
5. **Push the branch**: `git push -u origin <branch>` (sandbox disabled).
6. **Open the PR** with a body that follows `.github/pull_request_template.md`. Write it with the Write
   tool to a scratch file, then:
   ```
   python3 .claude/scripts/ghapi.py pr-create <branch> "<Txx: title>" <body-file>
   ```
   If `pr-for <branch>` already returns a number, update that PR instead of opening a second one.
7. **CI**: the PR run starts by itself. You may present while it runs; post the run's result as a PR
   comment when it completes (`ci-status` skill). `desktop (windows)` must be green for any `app/shared`
   change.
8. **Reply in the thread** with the PR link and one line on what to look at. The coordinator starts the
   review.

Addressing a NOT YET: fix in the same branch, push, then comment on the PR with what changed and the
new run. Don't open a new PR.
