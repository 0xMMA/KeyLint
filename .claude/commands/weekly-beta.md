---
description: Weekly upkeep — resolve Dependabot and similar, then publish a beta
---

# Weekly beta

**Standing instruction (Michael, 2026-12-18):** every Saturday, resolve open
Dependabot PRs and similar upkeep, then publish a beta he installs from the
app (his update channel is Pre-release). He later says which beta becomes a
release; that promotion is never part of this run.

The Saturday 00:00 timer (`scripts/weekly-beta/`) opened this session in a
tab of herdr's `keylint` workspace. **Nobody is there to answer:** never ask
a question or wait for input. Where a step needs Michael, skip it and put it
in the report. He reads the report in this tab.

## Rules

- **Leave the main checkout alone.** `/home/dev/projects/keylint` may be on
  someone's branch with uncommitted work: don't switch, stash, reset or clean
  it. Read main through `git fetch origin` and `origin/main`. Make any change
  in a worktree: `git worktree add .claude/worktrees/weekly-<date> -b
  chore/weekly-<date> origin/main`.
- CLAUDE.md and `.claude/rules/` apply: `-tags gtk3`, the verification steps,
  a guard test for every fix, the never-stage list, conventional commits.
- **Never** force-push, delete or move a tag, publish a non-prerelease, merge
  a Wails bump or a framework major (Angular, TypeScript, Tailwind, Vitest),
  edit `.github/dependabot.yml` ignores, or change repo settings.
- If the permission system denies a command, don't retry it in another form.
  Note it for the report.

## 1. Survey

- Open PRs: `gh pr list --state open --json
  number,title,author,headRefName,mergeable,statusCheckRollup`. Dependabot's
  author is `app/dependabot`.
- Open security alerts: `gh api 'repos/0xMMA/KeyLint/dependabot/alerts?state=open'
  --jq '.[] | [.number, .security_advisory.severity, .dependency.package.name,
  .security_advisory.summary] | @tsv'`.
- Main's CI: `gh run list --branch main --workflow build-linux.yml --limit 1`.
  Look at every job, `vulncheck` included.
- `docs/roadmap.md`, housekeeping section: the quarterly dependency check's
  "Next due". If it is past due, report it. Don't do it here.

## 2. Resolve

**Dependabot PRs** — follow the `dependabot-autonomy` memory:

1. Check CI, the diff and the changelog for behaviour changes.
2. Squash-merge (`gh pr merge <n> --squash`) when green and non-breaking.
3. Escalate (leave the PR open and report it) for a major, a licence change,
   a held or fenced dependency, or anything that needs a Windows smoke test
   (Wails).
4. Known traps:
   - The Tailwind pair can be split across two groups. Merge one, then
     comment `@dependabot recreate` on the other, and check the lockfile ends
     with exactly one `node_modules/tailwindcss`.
   - After a merge, the remaining PRs may conflict. Comment `@dependabot
     rebase`, wait for its new CI (poll, up to ~30 min), then merge.
   - A failure that looks flaky: rerun the failed jobs once
     (`gh run rerun <id> --failed`). If it passes, name the test in the report
     as flaky.

**A failure you can fix** — an API change in a minor, a lockfile conflict, a
test that assumed the old behaviour, a red main, a `govulncheck` finding, a
security alert with no PR:

1. Fix it in the weekly worktree with a guard test.
2. Run the CLAUDE.md verification.
3. Open a PR and run one `review-pr` as an Opus subagent. Check its findings
   yourself and fix the real ones.
4. Squash-merge once CI is green. Michael's standing instruction covers this
   run's own maintenance PRs.

If the fix grows beyond adapting to a dependency (new behaviour, UI, more than
a small change), leave the PR open and report it.

## 3. Beta

Publish a beta **only if main now ships something the newest release or beta
does not.** Code that only changes tests doesn't count.

```bash
git fetch origin --tags
LAST=$(git describe --tags --abbrev=0 --exclude 'v0.0.0-*' origin/main)
git diff --name-only "$LAST" origin/main -- go.mod go.sum main.go internal \
  frontend/src frontend/package.json frontend/package-lock.json build \
  | grep -vE '_test\.go$|\.spec\.ts$|/testdata/'
```

Empty output means no beta; say so in the report. Otherwise:

1. **CI first.** Every job of main's `build-linux.yml` run for the commit you
   will tag must be green. Wait for it if it is running (up to ~30 min). Note
   that SHA, and tag exactly that SHA.
2. **Version.**
   - `STABLE=$(git describe --tags --abbrev=0 --exclude 'v0.0.0-*' --exclude '*-*' origin/main)`.
   - Base: bump STABLE's patch, or its minor (patch 0) when `git log
     "$STABLE"..origin/main --format=%s` has a subject starting `feat:` or
     `feat(`.
   - `feat!` or `BREAKING CHANGE`: no beta; report it. A major is Michael's
     call.
   - N = 1 + the highest existing `v<base>-beta<N>` (`git tag -l
     "v<base>-beta*"`); a bare `-beta` counts as 0.
   - Tag `v<base>-beta<N>`, **no dot before N**: the updater reads `beta.2` as
     0, so it would never offer it.
3. **Tag.** `git tag "$TAG" <sha> && git push origin "$TAG"`. `release.yml`
   then builds a draft prerelease (~10 min): `gh run list --workflow
   release.yml --limit 1`, wait until it is green.
4. **Notes.** Write them the way `.claude/commands/publish.md` step 4 does
   (What's new / What's fixed, user-facing), covering everything since
   `$LAST`. For a week with only dependency bumps, one line: "Dependency
   updates: …" with the groups or packages.
5. **Publish** as a prerelease:
   - `gh release edit "$TAG" --notes-file <file> --draft=false`. No `--latest`
     and no `--prerelease=false`.
   - Check `gh release view "$TAG" --json isDraft,isPrerelease` gives
     false/true.
   - Check `curl -sI https://github.com/0xMMA/KeyLint/releases/latest` still
     lands on the last stable.

## 4. Report

The report is for Michael, so write it **in German**, short:

- Merged: one line each.
- Held back: what he has to decide, and why.
- The beta: tag, link, what changed for him, anything worth trying. Or
  "keine Beta — nichts Neues seit <LAST>".
- Anything denied, flaky or past due.

Then send a one-line `herdr notification show "KeyLint weekly" --body "<…>"`.
Remove the weekly worktree unless a PR from it is still open.

## Later: promoting a beta (not this run)

Michael names the beta. Tag the stable `v<base>` on that beta's commit
(`git rev-list -n1 <beta-tag>`), not on a newer main: he tested that one.
Then follow `/publish`, with notes covering every beta since the last stable.
See `.claude/docs/versioning.md#weekly-beta`.
