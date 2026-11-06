#!/bin/sh
printf '%s\n' "$@" > "$FAKE_ARGS"; pwd > "$FAKE_PWD"; printf '%s' "$CLAUDE_CODE_OAUTH_TOKEN" > "$FAKE_TOKEN"
cat > "$FAKE_STDIN"; [ -n "$FAKE_SLEEP" ] && sleep "$FAKE_SLEEP"; cat "$FAKE_OUT"; exit "${FAKE_EXIT:-0}"
