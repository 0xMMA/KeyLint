#!/usr/bin/env bash
# Installs the weekly beta timer for the current user (Michael's dev machine).
# Needs lingering (`loginctl show-user "$USER" -p Linger` = yes) so the timer
# runs without a login, and a running herdr server at the time it fires.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
install -Dm755 "$here/launch.sh" "$HOME/.local/bin/keylint-weekly-beta"
install -Dm644 "$here/keylint-weekly-beta.service" "$HOME/.config/systemd/user/keylint-weekly-beta.service"
install -Dm644 "$here/keylint-weekly-beta.timer" "$HOME/.config/systemd/user/keylint-weekly-beta.timer"
systemctl --user daemon-reload
systemctl --user enable --now keylint-weekly-beta.timer
systemctl --user list-timers keylint-weekly-beta.timer --no-pager
