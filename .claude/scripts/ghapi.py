#!/usr/bin/env python3
"""Small GitHub REST helper for this repo's skills. Works with or without the gh CLI.

Token, first found: $GH_TOKEN / $GITHUB_TOKEN, `gh auth token`, `git credential fill` for github.com,
then one embedded in the remote URL. The token is never printed.

  ghapi.py ci <rev>                     latest completed run(s) for a commit + per-job conclusions
  ghapi.py ci-wait <rev> [minutes]      poll every 3 min until a run for <rev> completes (default 60)
  ghapi.py pr-create <branch> <title> <body-file> [--draft]
  ghapi.py pr-for <branch>              open PR number for a branch (empty if none)
  ghapi.py pr-comment <n> <body-file>
  ghapi.py pr-comments <n>              print the PR's comments (verdicts start with GO / NOT YET)
  ghapi.py pr-close <n>
  ghapi.py rate                         remaining API budget
"""
import json, os, re, subprocess, sys, time, urllib.error, urllib.request

def sh(*cmd, inp=None):
    try:
        return subprocess.run(cmd, input=inp, capture_output=True, text=True, timeout=20).stdout.strip()
    except (OSError, subprocess.TimeoutExpired):
        return ""

def repo_and_url():
    url = sh("git", "remote", "get-url", "origin")
    m = re.search(r"github\.com[:/]([^/]+/[^/.]+?)(?:\.git)?$", url)
    if not m:
        sys.exit("origin is not a github.com remote")
    return m.group(1), url

def token(url):
    for k in ("GH_TOKEN", "GITHUB_TOKEN"):
        if os.environ.get(k):
            return os.environ[k]
    t = sh("gh", "auth", "token")
    if t:
        return t
    out = sh("git", "credential", "fill", inp="protocol=https\nhost=github.com\n\n")
    m = re.search(r"^password=(.+)$", out, re.M)
    if m:
        return m.group(1)
    m = re.search(r"https://(?:[^:@/]+:)?([^@/]+)@github\.com", url)
    if m:
        return m.group(1)
    sys.exit("no GitHub token: install gh and run `gh auth login`, or set GH_TOKEN")

REPO, URL = repo_and_url()
TOKEN = token(URL)

def api(method, path, body=None):
    req = urllib.request.Request(
        f"https://api.github.com{path}", method=method,
        data=None if body is None else json.dumps(body).encode(),
        headers={"Authorization": f"token {TOKEN}", "Accept": "application/vnd.github+json",
                 "User-Agent": "troubastack-skill"})
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            raw = r.read()
            return json.loads(raw) if raw else {}
    except urllib.error.HTTPError as e:
        sys.exit(f"{method} {path} -> {e.code}: {e.read().decode()[:400]}")

def full_sha(rev):
    s = sh("git", "rev-parse", rev)          # ?head_sha= needs all 40 chars
    if not re.fullmatch(r"[0-9a-f]{40}", s):
        sys.exit(f"cannot resolve {rev} to a full sha (fetch first?)")
    return s

def ci(rev, quiet=False):
    sha = full_sha(rev)
    runs = api("GET", f"/repos/{REPO}/actions/runs?head_sha={sha}&per_page=20")["workflow_runs"]
    if not runs:
        print(f"{sha[:10]}: no run yet (check it was pushed)")
        return None
    done = True
    for r in runs:
        jobs = api("GET", f"/repos/{REPO}/actions/runs/{r['id']}/jobs?per_page=50")["jobs"]
        print(f"{r['name']} #{r['id']} {r['event']} {r['status']}/{r['conclusion']} jobs={len(jobs)} {r['html_url']}")
        if r["status"] != "completed":
            done = False
        if r["conclusion"] == "cancelled" and not jobs:
            print("  (cancelled with 0 jobs = evicted while queued; a later run on a descendant may cover it)")
        for j in jobs:
            print(f"  {j['conclusion'] or j['status']:<10} {j['name']}")
    return done

def main(a):
    if not a:
        sys.exit(__doc__)
    c = a[0]
    if c == "ci":
        ci(a[1])
    elif c == "ci-wait":
        deadline = time.time() + 60 * float(a[2] if len(a) > 2 else 60)
        while True:
            if ci(a[1]):
                return
            if time.time() > deadline:
                sys.exit("timed out waiting for CI")
            time.sleep(180)
    elif c == "pr-create":
        body = open(a[3]).read()
        pr = api("POST", f"/repos/{REPO}/pulls", {"head": a[1], "base": "main", "title": a[2],
                                                    "body": body, "draft": "--draft" in a})
        print(pr["number"], pr["html_url"])
    elif c == "pr-for":
        owner = REPO.split("/")[0]
        prs = api("GET", f"/repos/{REPO}/pulls?state=open&head={owner}:{a[1]}")
        print(prs[0]["number"] if prs else "")
    elif c == "pr-comment":
        r = api("POST", f"/repos/{REPO}/issues/{a[1]}/comments", {"body": open(a[2]).read()})
        print(r["html_url"])
    elif c == "pr-comments":
        for cm in api("GET", f"/repos/{REPO}/issues/{a[1]}/comments?per_page=100"):
            print(f"--- {cm['created_at']} {cm['html_url']}\n{cm['body']}\n")
    elif c == "pr-close":
        api("PATCH", f"/repos/{REPO}/pulls/{a[1]}", {"state": "closed"})
        print("closed", a[1])
    elif c == "rate":
        print(api("GET", "/rate_limit")["resources"]["core"])
    else:
        sys.exit(__doc__)

if __name__ == "__main__":
    main(sys.argv[1:])
