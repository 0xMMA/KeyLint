---
description: Weekly upkeep — resolve Dependabot and similar, then publish a beta
disable-model-invocation: true
---

# Weekly beta

**Standing instruction (Michael, 2026-12-18):** every Saturday, resolve open
Dependabot PRs and similar upkeep, then publish a beta that he installs from
the app (his update channel is Pre-release). He says which beta becomes a
release, usually days later in another session. If he says it here, the
promotion is part of this run: see "Promoting a beta".

**Your mandate, and nothing beyond it:**
- Squash-merge PRs by `app/dependabot`, and PRs this run opened itself
  (`chore/weekly-<date>`).
- Push one `v<base>-beta<N>` tag.
- Publish its release as a prerelease.
- Promote a beta to stable only when Michael asks for it in this session
  ("Promoting a beta").

Don't comment on, push to, rebase or close any other PR, and never push to
main.

The Saturday 00:00 timer (`scripts/weekly-beta/`) opened this session in a
tab of herdr's `keylint` workspace. **Nobody is there to answer:** never ask
a question or wait for input. Where a step needs Michael, skip it and put it
in the report. He reads the report in this tab, and he may answer there: once
he does, he is present, and what he asks for counts.

## Rules

- **Leave the main checkout alone.** `/home/dev/projects/keylint` may be on
  someone's branch with uncommitted work. Don't switch, stash, reset or clean
  it. First thing:

  ```bash
  git fetch --force origin --tags   # --force: the dev tag v0.0.0-main moves on every push
  git worktree add .claude/worktrees/weekly-<date> -b chore/weekly-<date> origin/main
  ```

  Then work in the worktree.
- CLAUDE.md and `.claude/rules/` apply: `-tags gtk3`, the verification steps,
  a guard test for every fix, the never-stage list, conventional commits.
- **Never** force-push, delete or move a tag on GitHub, publish a
  non-prerelease unless Michael asked for it in this session, merge a Wails bump or a framework major (Angular,
  TypeScript, Tailwind, Vitest), edit `.github/dependabot.yml` ignores, or
  change repo settings. Local tags may be overwritten by the fetch.
- If the permission system denies a command, don't retry it in another form.
  Note it for the report.

## 1. Survey

- **Open PRs:** `gh pr list --state open --json
  number,title,author,headRefName,mergeable,statusCheckRollup`.
- **Unfinished betas from an earlier run:** `gh release list --limit 30 --json
  tagName,isDraft,isPrerelease`. Look for a `v*-beta*` draft, or a `v*-beta*`
  tag with no release at all (`git tag -l 'v*-beta*'`). See "Finishing an
  earlier beta" below.
- **Security:**
  - `gh api 'repos/0xMMA/KeyLint/dependabot/alerts?state=open'`. A 403
    "Dependabot alerts are disabled" means the repo has them off: note it and
    move on.
  - In the worktree: `cd frontend && npm audit --omit=dev`. It reads only the
    lockfile.
- **Main's CI:** `gh run list --branch main --workflow build-linux.yml
  --limit 1`. Look at every job, `vulncheck` included.
- **Housekeeping:** `docs/roadmap.md` has a quarterly dependency check with a
  "Next due" date. If it is past due, report it. Don't do it here.

## 2. Resolve

**Dependabot PRs** follow the `dependabot-autonomy` memory:

1. Check CI, the diff and the changelog for behaviour changes.
2. Squash-merge when it is green and nothing breaks.
3. Escalate instead (leave the PR open and report it) for any of these: a
   major, a licence change, a held or fenced dependency, or anything that
   needs a Windows smoke test, such as Wails.

Known traps:
- **The Tailwind pair** can be split across two groups. Merge one, then
  comment `@dependabot recreate` on the other. Check that the lockfile ends up
  with exactly one `node_modules/tailwindcss`.
- **Conflicts after a merge:** the remaining PRs may conflict. Comment
  `@dependabot rebase`, wait for its new CI (poll for up to ~30 min), then
  merge.
- **A failure that looks flaky:** rerun the failed jobs once (`gh run rerun
  <id> --failed`). If it passes, name the test in the report as flaky.

**A failure you can fix.** This covers an API change in a minor, a lockfile
conflict, a test that assumed the old behaviour, a red main, a govulncheck or
`npm audit` finding with a fixed version available, or a security alert with
no PR:

1. Fix it in the worktree, with a guard test.
2. Run the CLAUDE.md verification.
3. Open a PR, then run one `review-pr` as an Opus subagent. Check its findings
   yourself and fix the real ones.
4. Squash-merge once CI is green.

If the fix grows beyond adapting to a dependency (new behaviour, UI, more than
a small change), leave the PR open and report it.

## 3. Beta

Publish a beta **only if main now ships something the newest published
release or beta does not.** Tests, docs and CI files don't count.

```bash
LAST=$(gh release list --exclude-drafts --limit 50 --json tagName \
  --jq '[.[].tagName | select(startswith("v0.0.0-") | not)][0]')
git diff --name-only "$LAST" origin/main | grep -vE \
  '^(docs/|test-data/|\.claude/|scripts/weekly-beta/|frontend/e2e/|frontend/src/testing/|\.github/(dependabot\.yml|workflows/build-linux\.yml))|\.md$|_test\.go$|\.spec\.ts$|/testdata/' \
  || true
```

Empty output means no beta, and the report says so. Otherwise:

**1. CI first.**
- Every job of main's `build-linux.yml` run for the commit you will tag must
  be green. If it is running, wait (up to ~30 min).
- One exception: a `vulncheck` finding that has no fixed version yet. Report
  it, and don't let it hold the beta.
- Note that SHA. You tag exactly that SHA.

**2. Version.**
- `STABLE=$(git describe --tags --abbrev=0 --exclude 'v0.0.0-*' --exclude '*-*' origin/main)`.
- Read `git log "$STABLE"..origin/main --format=%B` (full messages):
  - A subject `type!:` or `type(scope)!:`, or a `BREAKING CHANGE` footer: no
    beta. A major is Michael's call; report it.
  - A subject starting with `feat:` or `feat(`: bump STABLE's minor and set
    the patch to 0.
  - Otherwise bump the patch.
- If a prerelease tag with a higher base already exists, use that base: it
  was published, and a lower one would never be offered.
- N = 1 + the highest existing N among `git tag -l "v<base>-beta*" --sort=-v:refname`.
  A bare `-beta` counts as 0.
- Tag `v<base>-beta<N>` **with no dot before N**: the updater reads `beta.2`
  as 0 and would never offer it.
- Before tagging, check that the new tag is newer than every existing non-dev
  tag by the updater's rules (`isNewer` in
  `internal/features/updater/service.go`).

**3. Tag.**
- `git tag "$TAG" <sha> && git push origin "$TAG"`.
- `release.yml` now builds a draft prerelease (~10 min). Watch it with
  `gh run list --workflow release.yml --limit 1`.
- If it fails, `gh run rerun <id> --failed` once. If it fails again, report
  it and stop the beta here. The tag stays, and next week continues with
  N+1.

**4. Notes.**
- Write them the way `.claude/commands/publish.md` step 4 does: What's new /
  What's fixed, written for users.
- Cover everything since `$LAST`.
- A week with only dependency bumps gets one line: "Dependency updates: …",
  naming the groups or packages.

**5. Publish** as a prerelease:
- `gh release edit "$TAG" --notes-file <file> --draft=false`. Don't pass
  `--latest` or `--prerelease=false`.
- Check `gh release view "$TAG" --json isDraft,isPrerelease,assets`:
  - `isDraft` false, `isPrerelease` true.
  - Four assets: `…-linux-amd64`, `…-windows-amd64.exe`,
    `…-windows-amd64-setup.exe`, `latest.json`.
- Check that `curl -sI https://github.com/0xMMA/KeyLint/releases/latest`
  still lands on the last stable.

### Finishing an earlier beta

A `v*-beta*` from an earlier run that never got published (the session died,
or release.yml failed):

- **Draft with all four assets:** write its notes and publish it as step 5
  says. It becomes `$LAST`.
- **Draft missing assets, or tag with no release:** rerun its failed
  `release.yml` run once. Otherwise report it and carry on: the new beta's N
  counts past it.

## 4. Report

The report is for Michael, so write it **in German**, short:

- Merged: one line each.
- Held back: what he has to decide, and why.
- The beta: tag, link, what changed for him, anything worth trying. Or
  "keine Beta — nichts Neues seit <LAST>".
- Anything denied, flaky, past due or failed.

Then send a one-line `herdr notification show "KeyLint weekly" --body "<…>"`.

Remove the worktree and its local branch, unless a PR from it is still open.

## Promoting a beta

Michael names the beta, here or in a later session. **Testing it and saying
it is fine is his word to promote** ("getestet", "sieht gut aus", "lgtm",
"works"): he expects the stable release, not another beta, and does not want
to be asked again. On 2026-12-19 a run took his "lgtm works" as approval to
merge #150, cut `v5.1.0-beta1` and stop; he had expected `v5.1.0`.

If his OK was about a PR build, merge that PR, cut its beta as section 3
says, then promote that beta in the same go. Then:

1. If he names one that a newer beta on the same base has replaced, say so
   first. The stable would sort above the newer beta, and pre-release users
   would get older code.
2. Tag the stable `v<base>` on that beta's commit (`git rev-list -n1
   <beta-tag>`), not on a newer main: that is the one he tested.
3. Follow `/publish`. Its notes must cover every beta since the last stable,
   so pass that stable explicitly: `git describe --tags --abbrev=0 --exclude
   'v0.0.0-*' --exclude '*-*' <tag>^`. Step 4 in `/publish` and release.yml
   would otherwise start from the previous beta. His OK is the confirmation
   `/publish` step 5 asks for; don't ask again.
4. Check that `curl -sI https://github.com/0xMMA/KeyLint/releases/latest`
   lands on the new stable, and add its row to the release table in
   `docs/roadmap.md` (in this run, through the `chore/weekly-<date>` PR).

See `.claude/docs/versioning.md#weekly-beta`.
