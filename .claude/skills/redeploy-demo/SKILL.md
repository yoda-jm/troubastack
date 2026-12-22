---
name: redeploy-demo
description: Rebuild and restart VLL's :8080 TroubaStack demo server from origin/main after a land, stamped with version and build time. Use when asked to redeploy, refresh or relaunch the demo / :8080, or after a land when VLL wants the demo current. Not for previewing unlanded work.
---

# Redeploy the :8080 demo

The demo runs from a runtime directory next to the repo (`$DEMO`, by default `../troubastack-demo`
relative to the main checkout; it is not a git checkout): `bin/troubacore`, `data/`, `start.sh`.
**Only landed code goes there.** To preview a branch, run it on another port (`TROUBACORE_ADDR=:80xx`,
`TROUBA_NO_MDNS=1`, a copy of `data/`).

1. **Clean worktree off `origin/main`**: `git worktree add .claude/worktrees/deploy origin/main`.
   Copy `web/studio/node_modules` and `web/ink/node_modules` from the main checkout with `cp -a`
   (never `npm install` there).
2. **Stamp before building** (the embed dirties a tracked file):
   ```
   V=$(git describe --always --dirty); case "$V" in *-dirty) echo abort; exit 1;; esac
   B=$(date -u +%Y-%m-%dT%H:%MZ)
   ```
3. `make embed` (mandatory: the committed `webassets/dist` is a stub), then
   ```
   cd core && go build -ldflags "-X troubastack/core/internal/buildinfo.version=$V -X troubastack/core/internal/buildinfo.builtAt=$B" -o bin/troubacore.new ./cmd/troubacore
   ```
   Smoke it on a scratch port with an empty data dir first.
4. **Find the PID by port and executable**, never by name: `ss -ltnp 'sport = :8080'`, then check
   `readlink /proc/<pid>/exe` is `$DEMO/bin/troubacore`.
5. **Order matters**: `cp -a $DEMO/bin/troubacore $DEMO/bin/troubacore.bak-<date>`, `kill <pid>`, wait
   until `/proc/<pid>` is gone, then copy the new binary in (copying over a running binary fails with
   "Text file busy"), then `cd $DEMO && setsid nohup bash start.sh >log 2>&1 </dev/null &`.
6. **Verify**: `curl -s localhost:8080/api/version` shows `$V` and today's `builtAt`; `/` answers 200.
7. **The bake worker is a separate artifact** (`TROUBA_BAKE_CLI`, built from `web/bake`). This procedure
   does not rebuild it. If the land touched `web/ink` or `web/bake`, say so, and rebuild it only with
   VLL's OK. Re-baking a real band needs VLL.
8. Clean up the deploy worktree (`git checkout -- core/internal/webassets/dist/index.html`, then remove
   it from outside).

All of steps 4–6 need the sandbox disabled.
