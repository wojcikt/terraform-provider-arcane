#!/usr/bin/env bash
set -euo pipefail

: "${GIT_USERNAME:?GIT_USERNAME is required}"
: "${GIT_PASSWORD:?GIT_PASSWORD is required}"
htpasswd -Bbc /etc/apache2/git.htpasswd "$GIT_USERNAME" "$GIT_PASSWORD" >/dev/null
ssh-keygen -q -t ed25519 -N '' -f /etc/ssh/ssh_host_ed25519_key

# Keep each daemon's process group separate from the wrapper.
setsid httpd -f /etc/apache2/git.conf -D FOREGROUND &
http_pid=$!
setsid /usr/sbin/sshd -D -e &
ssh_pid=$!

stop_services() {
  trap - TERM INT
  kill "$http_pid" "$ssh_pid" 2>/dev/null || true
  wait "$http_pid" 2>/dev/null || true
  wait "$ssh_pid" 2>/dev/null || true
}
trap 'stop_services; exit 0' TERM INT

status=0
wait -n "$http_pid" "$ssh_pid" || status=$?
stop_services
if (( status == 0 )); then status=1; fi
exit "$status"
