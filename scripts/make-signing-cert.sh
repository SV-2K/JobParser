#!/usr/bin/env bash
# One-time macOS setup: create a self-signed code-signing certificate in the
# login keychain. scripts/build.sh signs bin/jobparser with it, so the binary
# keeps the same identity across rebuilds and macOS remembers its "access files
# in your Documents folder" permission instead of asking after every build.
# The private key never leaves the keychain; the temporary files are deleted.
# Usage: scripts/make-signing-cert.sh
set -euo pipefail

NAME="${JOBPARSER_SIGN_IDENTITY:-JobParser Local Signing}"
KEYCHAIN="$HOME/Library/Keychains/login.keychain-db"
OPENSSL=/usr/bin/openssl # LibreSSL: writes a PKCS#12 file that `security import` reads

if [ "$(uname)" != Darwin ]; then
	echo "error: code signing is macOS only" >&2
	exit 1
fi
if security find-certificate -c "$NAME" "$KEYCHAIN" >/dev/null 2>&1; then
	echo "certificate \"$NAME\" already exists"
	exit 0
fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
cat >"$TMP/cert.cnf" <<EOF
[req]
distinguished_name = dn
prompt = no
x509_extensions = ext
[dn]
CN = $NAME
[ext]
basicConstraints = critical, CA:false
keyUsage = critical, digitalSignature
extendedKeyUsage = critical, codeSigning
EOF
"$OPENSSL" req -x509 -newkey rsa:2048 -nodes -days 3650 -config "$TMP/cert.cnf" \
	-keyout "$TMP/key.pem" -out "$TMP/cert.pem" 2>/dev/null
PASS="$("$OPENSSL" rand -hex 16)"
"$OPENSSL" pkcs12 -export -inkey "$TMP/key.pem" -in "$TMP/cert.pem" -name "$NAME" \
	-passout "pass:$PASS" -out "$TMP/identity.p12"
# -T lets codesign use the key without asking each time.
security import "$TMP/identity.p12" -k "$KEYCHAIN" -P "$PASS" -T /usr/bin/codesign >/dev/null
echo "created certificate \"$NAME\" in $KEYCHAIN (valid 10 years)"
