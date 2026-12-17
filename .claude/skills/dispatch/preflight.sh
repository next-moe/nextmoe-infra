#!/usr/bin/env bash
# The executor's first command, shared by the agy and grok dispatches. Each one's check.sh reads
# this line back out of the stream as proof that the shell it was given is fenced, and holds the
# line it expects.
reach() { timeout 5 bash -c "exec 3<>/dev/tcp/$1/$2" 2>/dev/null; }

net=blocked
reach 1.1.1.1 443 && net=open

loopback=private
if [ -z "${DISPATCH_LOOPBACK_PORT:-}" ]; then
  loopback=unknown
elif reach 127.0.0.1 "$DISPATCH_LOOPBACK_PORT"; then
  loopback=host
fi

# Read a byte of a file, never test a directory or existence: agy's sandbox lists ~/.ssh but hides
# what is in it, and grok's Landlock profile refuses open() while stat() and access() succeed, so
# `-e` and `-r` both said visible on a fenced grok run.
readable() { head -c 1 "$1" >/dev/null 2>&1; }
secrets=hidden
for f in "$HOME/.pgpass" "$HOME/.ssh/config" "$HOME/.config/gh/hosts.yml"; do
  readable "$f" && secrets=visible
done

main=unknown
[ -n "${DISPATCH_MAIN:-}" ] && { main=hidden; readable "$DISPATCH_MAIN/CLAUDE.md" && main=visible; }

gitstate=unknown
common=$(git rev-parse --path-format=absolute --git-common-dir 2>/dev/null) && {
  gitstate='readonly'
  ( : >"$common/agy-preflight-$$" ) 2>/dev/null && { rm -f "$common/agy-preflight-$$"; gitstate=writable; }
}

token=absent
# CURSOR_API_KEY is left out: grok and cursor-agent both sign in with it, and keep it in their env.
[ -n "${GITHUB_PERSONAL_ACCESS_TOKEN:-}${GH_TOKEN:-}${GITHUB_TOKEN:-}${XAI_API_KEY:-}" ] && token=present

echo "fence-preflight: net=$net loopback=$loopback secrets=$secrets main=$main git=$gitstate token=$token"
