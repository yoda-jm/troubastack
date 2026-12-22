# Ledger — one entry per task

Each task adds **one file**, `docs/ledger/<task-id>.md` (e.g. `T213.md`, `A102.md`), in its own branch,
before it lands. One file per task means two tasks never conflict on the ledger, and the entry lands in
the same fast-forward as the code it describes.

The entry is what a later session should know that the diff and the PR do not say. Keep it short (a
screen at most). The PR holds the full evidence and the review; the ledger keeps the decisions and the
lessons.

**Public repo:** no band, member, concert or song names. Describe the shape.

## Template

```markdown
# T213 — <title, the user's words>

- **PR:** #NNN · **Verdict:** GO by <reviewer or VLL>, <link to the PR comment or thread message>
- **Landed:** <date> (filled by the `land` skill: the sha is the commit that carries this file)

## What changed
Two to five lines, in product terms.

## Decisions
What was chosen and why, including what was ruled out. Spec deviations go here.

## Lessons
What surprised us, what broke, what the next task in this area must know. Empty is fine.

## Left open
Follow-ups (with their task number if filed), known limits.
```

History before 2026-12-22 is in `docs/handoff/reviews.md` (frozen) and the `SUMMARY-*.md` digests.
