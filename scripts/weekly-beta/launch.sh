#!/usr/bin/env bash
# Opens the weekly beta session: a new tab in herdr's "keylint" workspace with
# Claude Code started in it on the runbook (.claude/commands/weekly-beta.md).
# Visible on purpose — the run happens where Michael works, not headless.
#
# Started by keylint-weekly-beta.timer (systemd --user), Saturdays 00:00
# Europe/Berlin. Install: scripts/weekly-beta/install.sh.
#
# KEYLINT_WEEKLY_PROMPT overrides the prompt (for a test of the launcher
# itself, e.g. "Reply OK and nothing else.").
set -euo pipefail

# The user manager's PATH after a reboot is /etc/environment's, without
# ~/.local/bin (herdr, claude).
export PATH="$HOME/.local/bin:/usr/local/bin:/usr/bin:/bin:$PATH"

REPO=/home/dev/projects/keylint
WORKSPACE_LABEL=keylint
today=$(TZ=Europe/Berlin date +%F)
name="kl-weekly-$(TZ=Europe/Berlin date +%Y%m%d)"
prompt=${KEYLINT_WEEKLY_PROMPT:-"Weekly beta run, started by the Saturday timer. Run \`git fetch origin\`, then follow the runbook \`git show origin/main:.claude/commands/weekly-beta.md\` exactly."}

log() { printf '%s %s\n' "$(date -Is)" "$*" >&2; }

# Tells Michael in herdr when a start fails (herdr itself may be what is down).
fail() {
  log "$1"
  herdr notification show "KeyLint weekly beta" --body "$1 — the timer retries every 15 min" \
    --sound request >/dev/null 2>&1 || true
  exit 1
}

# A retry after a run that already started must not start a second one.
herdr agent list >/dev/null 2>&1 || fail "herdr is not running"
if herdr agent list | jq -e --arg n "$name" '.result.agents[] | select(.name == $n)' >/dev/null; then
  log "agent $name already running, nothing to do"
  exit 0
fi

ws=$(herdr workspace list | jq -r --arg l "$WORKSPACE_LABEL" \
  '[.result.workspaces[] | select(.label == $l)][0].workspace_id // empty')
if [[ -z $ws ]]; then
  ws=$(herdr workspace create --cwd "$REPO" --label "$WORKSPACE_LABEL" --no-focus \
    | jq -r '.result.workspace.workspace_id')
  log "created workspace $ws"
fi

tab_json=$(herdr tab create --workspace "$ws" --cwd "$REPO" --label "weekly-beta $today" --no-focus)
tab=$(jq -r '.result.tab.tab_id' <<<"$tab_json")
pane=$(jq -r '.result.root_pane.pane_id' <<<"$tab_json")
log "tab $tab, pane $pane"

# The new pane's shell needs a moment before it takes an agent.
started=
for _ in 1 2 3 4 5 6; do
  if herdr agent start "$name" --kind claude --pane "$pane" --timeout 120000 \
    -- --name "KeyLint weekly beta $today" >/dev/null; then
    started=1
    break
  fi
  sleep 5
done
if [[ -z $started ]]; then
  herdr tab close "$tab" >/dev/null || true
  fail "Claude did not start in a new tab"
fi

# A failed prompt must not leave an idle agent behind: the retry would find
# its name and take the week as done.
if ! herdr agent prompt "$name" "$prompt" >/dev/null; then
  herdr tab close "$tab" >/dev/null || true
  fail "the run's prompt did not reach Claude"
fi
log "prompted $name"
