---
name: land
description: Land an approved PR of this repo onto main with linear history (rebase + fast-forward), then verify the content reached main and main's CI is green, and clean up. Use when a PR has a GO (reviewer comment or VLL's OK) and the user or the thread says to land / merge / "atterrir".
---

# Land a PR

Precondition: a **GO** on the PR (a comment starting with `GO`, read it with
`python3 .claude/scripts/ghapi.py pr-comments <n>`) or VLL's OK in the thread. The GO must be on the
head you land: if you changed code after it, get a new one. A rebase alone is fine.

Network steps need the sandbox disabled. Keep each multi-step sequence in **one `&&` chain**, so a failed
rebase stops everything after it.

1. **Fill the ledger entry** (`docs/ledger/<task>.md`): *Verdict* with the link to the GO comment or
   message. Amend it into the branch's ledger commit (or a small new commit on the branch).
2. **Rebase and push the branch first**, so the PR head is the commit that will be on main (GitHub then
   marks the PR merged by itself):
   ```
   git fetch origin && git rebase origin/main && git push --force-with-lease origin HEAD:<branch>
   ```
   If the rebase conflicts, resolve it, re-run the affected checks, and tell the reviewer if the
   resolution touched code.
3. **Wait for the PR run on that head to be green** (`ghapi.py ci-wait <branch>`), all jobs.
4. **Fast-forward main**, refusing anything else:
   ```
   git fetch origin && git merge-base --is-ancestor origin/main HEAD && git push origin HEAD:main
   ```
   If main moved, go back to step 2.
5. **Verify it reached main**: `git fetch origin && git merge-base --is-ancestor <sha> origin/main`, and
   `git log origin/main -1` shows your commit. Don't trust the push exit code alone.
6. **Main's CI** for the landed sha: `ghapi.py ci-wait <sha>`. Red main is top priority: say so in the
   thread and fix forward before anything else lands.
7. **Clean up** only after step 5: the PR should show merged (if not, `ghapi.py pr-close <n>` with a
   comment naming the sha). Delete the remote branch (`git push origin --delete <branch>`). Remove the
   worktree from **outside** it: `git worktree remove <path> && git worktree prune`. If
   `core/internal/webassets/dist/index.html` is modified by a build, `git checkout --` it first.
8. **Report** in the thread: landed sha, main CI result. If the land touched what the :8080 demo
   serves, offer the `redeploy-demo` skill (VLL usually wants it).

Never land with a merge commit, never land a red PR run, never delete a branch before step 5.
