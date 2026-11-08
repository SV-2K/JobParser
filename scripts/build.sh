#!/usr/bin/env bash
# Build bin/jobparser. On macOS, also sign it with the local certificate from
# scripts/make-signing-cert.sh: a stable signature keeps the launchd agents'
# "access files in your Documents folder" permission across rebuilds. Without
# the certificate the binary is left unsigned and macOS asks again.
# Usage: scripts/build.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
NAME="${JOBPARSER_SIGN_IDENTITY:-JobParser Local Signing}"
BIN="$ROOT/bin/jobparser"
NEW="$BIN.new"

(cd "$ROOT" && CGO_ENABLED=0 go build -o "$NEW" .)
if [ "$(uname)" = Darwin ]; then
	if security find-certificate -c "$NAME" >/dev/null 2>&1; then
		codesign --force --sign "$NAME" --identifier com.jobparser --timestamp=none "$NEW"
	else
		echo "warning: no \"$NAME\" certificate; run scripts/make-signing-cert.sh" \
			"or macOS will ask for Documents access again after this build" >&2
	fi
fi
# A rename, not an overwrite: a scan that is running keeps its old copy.
mv -f "$NEW" "$BIN"
echo "built $BIN"
