---
name: ci-status
description: Read GitHub Actions CI for a commit, branch or PR of this repo (per-job conclusions, including desktop (windows)), or wait for a run to finish. Use before presenting, before landing, after landing, and whenever someone asks whether CI is green.
---

# CI status

Use the helper, which works with or without `gh` and never prints the token:

```
python3 .claude/scripts/ghapi.py ci <rev>            # rev = sha, branch, origin/main…
python3 .claude/scripts/ghapi.py ci-wait <rev> 60    # poll every 3 min, up to 60 min
python3 .claude/scripts/ghapi.py rate                # API budget
```

Run `git fetch origin` first: the helper resolves `<rev>` locally to the full 40-char sha (an abbreviated
sha matches no run and looks exactly like "never ran"). Network calls need the sandbox disabled.

## Reading the result

- **Only a completed run counts.** Read every job, not the run's headline. `desktop (windows)`, `e2e`,
  `go`, `web`, `android`, `proto` must be `success`. `skipped` jobs are opt-in dispatch jobs.
- **`cancelled` with 0 jobs** = evicted while queued by a newer push on the same ref. On `main`, the next
  run on a descendant covers the code if it tests the same tree; on a branch, re-push or re-run.
- **`cancelled` after ~20 min with jobs** = a job hit its `timeout-minutes`, not churn. Read step timings
  (`/actions/jobs/<id>`) before naming a cause.
- **A red you didn't cause:** check main's latest completed run first. A known flake on `go` is the bake
  concurrent rev-claim race. Reproduce a CI-only number locally before "fixing" an assertion.
- A run takes 20–30 min. Poll every 3–5 min, one watcher at a time. Don't sleep in a loop inside a turn
  if the harness can wake you instead.
- On `main`, `release-apk` republishes the `latest` release only when the push touched `app/`. A re-run of
  a main job republishes too: tell VLL when you re-run one.
