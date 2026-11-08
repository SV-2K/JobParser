#!/usr/bin/env bash
# Build JobParser and install its launchd agents (scan hourly, serve always).
# Usage: scripts/install-launchd.sh [config] [datadir]
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CONFIG="${1:-$ROOT/config/config.yaml}"
DATA="${2:-$ROOT/data}"

abspath() {
	case "$1" in
	/*) printf '%s\n' "$1" ;;
	*) printf '%s/%s\n' "$PWD" "${1#./}" ;;
	esac
}
CONFIG="$(abspath "$CONFIG")"
DATA="$(abspath "$DATA")"

if [ ! -f "$CONFIG" ]; then
	echo "error: config file not found: $CONFIG" >&2
	echo "hint: cp config/config.example.yaml config/config.yaml" >&2
	exit 1
fi
if ! command -v claude >/dev/null 2>&1; then
	echo "error: 'claude' CLI not found on PATH" >&2
	exit 1
fi

BIN="$ROOT/bin/jobparser"
"$ROOT/scripts/build.sh" # signs the binary when the local certificate exists

mkdir -p "$DATA/logs"
AGENT_PATH="$(dirname "$(command -v claude)"):/usr/local/bin:/usr/bin:/bin"
AGENTS_DIR="$HOME/Library/LaunchAgents"
mkdir -p "$AGENTS_DIR"

# XML-escape (& < >), then escape characters special in a sed replacement
# (& | \; the delimiter is |).
esc() {
	printf '%s' "$1" |
		sed -e 's/&/\&amp;/g' -e 's/</\&lt;/g' -e 's/>/\&gt;/g' |
		sed -e 's/[&|\\]/\\&/g'
}

for name in scan serve; do
	label="com.jobparser.$name"
	tmpl="$ROOT/deploy/launchd/$label.plist.tmpl"
	plist="$AGENTS_DIR/$label.plist"
	sed -e "s|__BIN__|$(esc "$BIN")|g" \
		-e "s|__CONFIG__|$(esc "$CONFIG")|g" \
		-e "s|__DATA__|$(esc "$DATA")|g" \
		-e "s|__PATH__|$(esc "$AGENT_PATH")|g" \
		"$tmpl" >"$plist"
	launchctl bootout "gui/$(id -u)/$label" 2>/dev/null || true
	launchctl bootstrap "gui/$(id -u)" "$plist"
	echo "installed $plist"
done

echo "binary: $BIN"
echo "config: $CONFIG"
echo "data:   $DATA (logs in $DATA/logs)"
